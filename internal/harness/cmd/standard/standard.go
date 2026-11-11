// Package standard implements the "harness standard" command group: the
// deterministic tooling for the fz-new enterprise IT naming & grading
// standards (00a and its satellites). Every leaf command is read-only and is
// auto-exposed as an MCP tool by cobrax; the parent is excluded so only the
// concrete operations become tools.
package standard

import (
	"io"
	"sort"
	"strings"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/render"
	"code.feizaonet.com/ai/harness/internal/harness/standard"
	"code.feizaonet.com/ai/harness/internal/harness/standard/dict"
)

const standardLong = `Query and enforce the enterprise IT naming & grading standards (fz-new 00a).

The standard command group turns the deterministic rules of the 00a central
dictionary — naming formulas, closed dictionaries, regexes, length budgets and
the P/S/D/tier grading tables — into executable constraints:

  validate   double-layer check (regex format + dictionary enum) of a name
  generate   IaC naming module: produce a compliant name + mandatory tags
  lint       batch-validate names from a file/stdin for CI gates
  dict       query a closed dictionary or a grading table
  formula    show the naming formula, regex and length budget for a kind
  config     manage a user overlay that extends/overrides the dictionaries
  suggest    AI helper: describe a resource in words, get a compliant name

All commands accept -o/--output table|json|yaml. For machine/LLM consumption
prefer -o json.`

// NewCmdStandard returns the "standard" parent command with all subcommands
// registered. The parent is excluded from MCP tool registration (only the leaf
// subcommands become tools).
func NewCmdStandard(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "standard [command]",
		Short: "Query and enforce the enterprise IT naming & grading standards",
		Long:  standardLong,
		Annotations: map[string]string{
			cobrax.AnnotationMCPTool: "false",
		},
		Run: func(cmd *cobra.Command, _ []string) {
			_ = cmd.Help()
		},
	}

	// Membership gate: every leaf-command execution is billed to the platform
	// first, and a failure rejects it. Parent commands (including "standard
	// config") and --help are not counted.
	cmd.PersistentPreRunE = cmdutil.GatePreRunE(cmd, f)

	cmd.AddCommand(
		NewCmdValidate(f, ioStreams),
		NewCmdGenerate(f, ioStreams),
		NewCmdLint(f, ioStreams),
		NewCmdDict(f, ioStreams),
		NewCmdFormula(f, ioStreams),
		NewCmdConfig(f, ioStreams),
		NewCmdSuggest(f, ioStreams),
	)
	return cmd
}

// ---------------------------------------------------------------------------
// shared helpers
// ---------------------------------------------------------------------------

// toolAnnotations returns the MCP annotations for a read-only, idempotent tool.
func toolAnnotations(title string) map[string]string {
	return map[string]string{
		cobrax.AnnotationTitle:      title,
		cobrax.AnnotationReadOnly:   "true",
		cobrax.AnnotationIdempotent: "true",
	}
}

// kindNames returns the supported kind names as strings (for help/completion).
func kindNames() []string {
	out := make([]string, 0, len(standard.AllKinds))
	for _, k := range standard.AllKinds {
		out = append(out, string(k))
	}
	return out
}

// loadSet loads the merged dictionary set (embedded defaults + user overlay).
func loadSet() (*dict.Set, error) {
	return dict.Load()
}

// addOutputFlag registers the shared -o/--output flag with completion.
func addOutputFlag(cmd *cobra.Command, target *string, def string) {
	cmd.Flags().StringVarP(target, "output", "o", def, "Output format: table, json, yaml")
	cmdutil.RegisterEnumCompletion(cmd, "output", render.Formats)
}

// summaryOf renders a one-line detail for a result, expanding to full issues
// and suggestions when verbose.
func summaryOf(r standard.Result, verbose bool) string {
	if r.Valid {
		if verbose && len(r.Suggestions) > 0 {
			return strings.Join(r.Suggestions, "; ")
		}
		return "—"
	}
	parts := make([]string, 0, len(r.Issues))
	for _, is := range r.Issues {
		line := is.Code + ": " + is.Message
		if verbose && is.Fix != "" {
			line += " → " + is.Fix
		}
		parts = append(parts, line)
	}
	return strings.Join(parts, "; ")
}

// renderResults renders a slice of validation results. When single is true the
// structured json/yaml payload is a single object rather than an array.
func renderResults(w io.Writer, format string, results []standard.Result, verbose, single bool) error {
	headers := []string{"KIND", "NAME", "STATUS", "DETAIL"}
	rows := make([][]string, 0, len(results))
	for _, r := range results {
		// "✓ valid" is this feature's vocabulary, not a generic rendering
		// concern. Plain text only: ANSI colour in a data cell breaks
		// tablewriter's width calculation, so colour is reserved for the
		// header row.
		status := "✗ invalid"
		if r.Valid {
			status = "✓ valid"
		}
		rows = append(rows, []string{string(r.Kind), r.Name, status, summaryOf(r, verbose)})
	}
	var v any = results
	if single && len(results) == 1 {
		v = results[0]
	}
	return render.Render(w, format, v, headers, rows)
}

// renderGenerated renders generated names + tags.
func renderGenerated(w io.Writer, format string, generated []standard.Generated) error {
	headers := []string{"KIND", "NAME", "TAGS"}
	rows := make([][]string, 0, len(generated))
	for _, g := range generated {
		rows = append(rows, []string{string(g.Kind), g.Name, strings.Join(keyValue(g.Labels), ", ")})
	}
	return render.Render(w, format, generated, headers, rows)
}

// usageErrorf builds a usage error that points at the command help.
func usageErrorf(cmd *cobra.Command, format string, args ...any) error {
	return cmdutil.UsageErrorf(cmd, format, args...)
}

// keyValue renders a map as ordered "k=v" strings (sorted keys for stability).
func keyValue(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+m[k])
	}
	return out
}
