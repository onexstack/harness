package standard

import (
	"strings"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/standard"
	"code.feizaonet.com/ai/harness/internal/harness/standard/engine"
)

const validateLong = `Validate one or more names against the double-layer naming rules.

A name is checked against the regex for its kind (format) and then each segment
is checked against the closed dictionaries (enumeration), so a name that is
well-formed but misspelled is still rejected (00a §七). Pass names via --name
(repeatable/comma-separated) or as positional arguments.

Examples:
  harness standard validate -k namespace infra-mw infra-iam
  harness standard validate -k resource user-api-prod-mysql-01 -o json
  harness standard validate -k cmdb infra.mw.kafka --verbose
`

// ValidateOptions holds the flags for the validate command.
type ValidateOptions struct {
	Kind    string
	Names   []string
	Verbose bool
	Output  string

	genericiooptions.IOStreams
}

// NewCmdValidate returns the "validate" command.
func NewCmdValidate(_ cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	opts := &ValidateOptions{IOStreams: ioStreams, Output: "table"}

	cmd := &cobra.Command{
		Use:                   "validate -k KIND [--name NAME...]",
		Short:                 "Validate names against the double-layer naming rules",
		Long:                  validateLong,
		SilenceUsage:          true,
		SilenceErrors:         true,
		DisableFlagsInUseLine: true,
		Args:                  cobra.ArbitraryArgs,
		Annotations:           toolAnnotations("Validate Naming Standard"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(opts.Complete(cmd))
			cmdutil.CheckErr(opts.Validate(cmd))
			cmdutil.CheckErr(opts.Run(cmd, args))
		},
	}

	cmd.Flags().StringVarP(&opts.Kind, "kind", "k", "", "Name kind: namespace/service/cmdb/resource/cluster/topic/zke-env")
	cmd.Flags().StringSliceVar(&opts.Names, "name", nil, "Name(s) to validate (repeatable or comma-separated)")
	cmd.Flags().BoolVar(&opts.Verbose, "verbose", false, "Show full issues and suggestions")
	addOutputFlag(cmd, &opts.Output, "table")

	cmdutil.RegisterEnumCompletion(cmd, "kind", kindNames())
	return cmd
}

// Complete normalises the kind to lowercase.
func (o *ValidateOptions) Complete(_ *cobra.Command) error {
	o.Kind = strings.ToLower(strings.TrimSpace(o.Kind))
	return nil
}

// Validate checks the inputs.
func (o *ValidateOptions) Validate(cmd *cobra.Command) error {
	if !standard.Kind(o.Kind).Valid() {
		return usageErrorf(cmd, "invalid --kind %q; must be one of %s", o.Kind, strings.Join(kindNames(), ", "))
	}
	return nil
}

// Run validates each name and renders the results.
func (o *ValidateOptions) Run(cmd *cobra.Command, args []string) error {
	names := append([]string{}, o.Names...)
	names = append(names, args...)
	if len(names) == 0 {
		return usageErrorf(cmd, "at least one name is required (via --name or positional argument)")
	}

	set, err := loadSet()
	if err != nil {
		return err
	}

	kind := standard.Kind(o.Kind)
	results := make([]standard.Result, 0, len(names))
	for _, n := range names {
		results = append(results, engine.Validate(set, kind, strings.TrimSpace(n)))
	}
	return renderResults(o.Out, o.Output, results, o.Verbose, len(results) == 1)
}
