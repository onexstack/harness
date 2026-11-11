// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"encoding/json"
	"strings"

	"github.com/onexstack/onexstack/pkg/ptr"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/render"
	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

const configLong = `Print the catalog as the supervisor resolves it.

The catalog a run uses is not the file it was written in. Five things happen to
it on the way: the layers merge (built-in, the checkout's .harness.yaml, the
machine's home config, an explicit file, the environment); 'extends' fills in
what a process left out; 'vars' templates render; conventions supply what is
still missing (a port key, a health probe, a restart policy); and 'replicas'
expands into one process per copy. This prints the result — what a start would
actually be asked to do — which is otherwise something a reader works out in
their head from four files.

So the output is not the document that went in, and the differences are the
point:

  a process that said nothing about its port has one, and a readiness probe
  with it, because the conventions supplied both;

  'replicas: 3' appears as the three processes it became, one entry each,
  because that is what the supervisor sees;

  fields that only mean something while the catalog is being read — 'extends',
  the 'templates' block — are absent, having been applied;

  shell variables are already substituted, so a value that came from a .env or
  from the machine's environment appears as its value.

Nothing about a running service is read: this is the catalog, not the state.
"harness compose list" answers the questions about state.

The values of variables whose names look like credentials are masked, because
this is the kind of output that ends up pasted into a question. --reveal-secrets
prints them.

With -a every registered namespace is printed: YAML separates the documents with
"---", and JSON puts them in one array, each naming its namespace.`

const configExample = `  # The whole resolved catalog
  harness compose config

  # Two services out of it, as JSON
  harness compose config iam agent -o json

  # What agent will actually be run with, paths and all
  harness compose config agent

  # Every registered checkout, one document each
  harness compose config -a`

func newCmdConfig(o *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "config [service...]",
		Short:        "Print the catalog as the supervisor resolves it",
		Long:         configLong,
		Example:      configExample,
		Args:         cobra.ArbitraryArgs,
		SilenceUsage: true,
		Annotations:  verbAnnotations("Print the resolved OneX service catalog"),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Services = args
			return runConfig(cmd, o)
		},
	}
	addServiceConfigFlag(cmd, o)
	// The shared wording, and a different default: yaml rather than the table
	// every other verb prints, because this is a configuration document and a
	// table has no rows to put in it. "wide" is not offered — there are no extra
	// columns here to widen into.
	cmd.Flags().StringVarP(&o.ConfigOutput, "output", "o", "yaml", outputUsage)
	cmdutil.RegisterEnumCompletion(cmd, "output", render.Formats)
	cmd.Flags().BoolVar(&o.RevealSecrets, "reveal-secrets", false,
		"Print variable values that look like credentials instead of masking them")
	return cmd
}

func runConfig(cmd *cobra.Command, o *Options) error {
	scope, err := svc.ResolveTargets(svc.TargetOptions{
		All:       o.All,
		Namespace: o.Namespace,
		Explicit:  o.ServiceConfig,
		Names:     o.Services,
		Stderr:    o.streams.ErrOut,
	})
	if err != nil {
		return cmdutil.UsageErrorf(cmd, "%v", err)
	}

	docs := make([]configDoc, 0, len(scope))
	for _, t := range scope.Ordered(svc.ActionList) {
		doc, err := resolvedCatalog(t, o)
		if err != nil {
			return cmdutil.UsageErrorf(cmd, "%v", err)
		}
		docs = append(docs, doc)
	}

	out := o.streams.Out
	if render.ParseFormat(o.ConfigOutput) == render.FormatJSON {
		// One namespace prints as itself, so that `compose config -o json` pipes
		// straight into something that reads the catalog. Several need the array
		// to stay valid JSON.
		payload := any(docs[0])
		if len(docs) > 1 {
			payload = docs
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(payload)
	}

	enc := yaml.NewEncoder(out)
	enc.SetIndent(2)
	for _, doc := range docs {
		if err := enc.Encode(doc); err != nil {
			return err
		}
	}
	return enc.Close()
}

// configDoc is one namespace's catalog, as this command prints it.
//
// The namespace is an envelope rather than a field of the catalog, because a
// catalog is the contents of a file and a file does not know which checkout it
// was found in. Somebody who ran this with -a has to be told.
type configDoc struct {
	Namespace string `yaml:"namespace" json:"namespace"`
	Repo      string `yaml:"repo" json:"repo"`
	// Source is the file the catalog was read from, which is what makes "where
	// did this value come from" answerable when the answer is "a file that is
	// not the one in front of me".
	Source string `yaml:"source,omitempty" json:"source,omitempty"`
	// Catalog is the resolved catalog, in the catalog's own shape.
	Catalog *svc.Config `yaml:"catalog" json:"catalog"`
}

// resolvedCatalog narrows the catalog to the selection and masks what it should.
func resolvedCatalog(t svc.Target, o *Options) (configDoc, error) {
	cfg := t.Config
	if len(t.Names) > 0 {
		narrowed, err := cfg.Narrow(t.Names)
		if err != nil {
			return configDoc{}, err
		}
		cfg = narrowed
	}
	if !o.RevealSecrets {
		cfg = maskSecrets(cfg)
	}
	return configDoc{
		Namespace: t.Namespace.Name,
		Repo:      t.Config.RepoRoot(),
		Source:    t.Config.SourcePath(),
		Catalog:   cfg,
	}, nil
}

// secretish are the words that make a variable's value worth masking. It is not
// a security boundary — nothing here can be one — but a password in a bug
// report is a password, and this is the command whose output gets pasted.
var secretish = []string{"password", "passwd", "secret", "token", "apikey", "api_key",
	"credential", "private_key", "privatekey", "access_key", "accesskey"}

// maskSecrets returns a copy of the catalog with the values of credential-shaped
// variables replaced.
//
// A masked value is a word rather than an empty string, because the difference
// between "there is a value and you may not see it" and "there is no value" is
// exactly what a reader of this document is trying to find out.
func maskSecrets(c *svc.Config) *svc.Config {
	out := ptr.Clone(c)
	out.Environment = maskMap(c.Environment)
	if out.Environment == nil && c.Environment != nil {
		out.Environment = c.Environment
	}
	if len(c.EnvCmds) > 0 {
		out.EnvCmds = maskMap(c.EnvCmds)
	}
	out.Processes = make(map[string]*svc.Process, len(c.Processes))
	for name, p := range c.Processes {
		if p == nil {
			out.Processes[name] = nil
			continue
		}
		env := maskMap(p.Env)
		if sameMap(env, p.Env) {
			out.Processes[name] = p
			continue
		}
		clone := ptr.Clone(p)
		clone.Env = env
		out.Processes[name] = clone
	}
	return out
}

// maskMap masks one map of variables, returning the map it was given when
// nothing in it needed masking.
func maskMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return m
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if v != "" && looksSecret(k) {
			out[k] = "<masked>"
			continue
		}
		out[k] = v
	}
	return out
}

// sameMap reports whether masking changed nothing, which is the common case and
// the one worth not copying a process for.
func sameMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// looksSecret reports whether a variable's name says its value is a credential.
func looksSecret(name string) bool {
	lower := strings.ToLower(name)
	for _, word := range secretish {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}
