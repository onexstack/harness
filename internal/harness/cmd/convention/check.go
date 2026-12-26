package convention

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/convention/check"
)

// newCheckCmd is the local, deterministic half of a convention: after a model
// (or a person) writes code, this says which rules the code breaks. It runs
// offline and costs nothing, which is why it exists at all — the alternative
// is sending the document to a model, and that is the thing the card mode is
// trying to avoid.
func newCheckCmd() *cobra.Command {
	var (
		format   string
		minLevel string
		rules    string
		fail     bool
	)
	annotations := toolAnnotations("Convention Check")
	annotations[cmdutil.AnnotationNoQuota] = "true"
	cmd := &cobra.Command{
		Use:   "check [paths...]",
		Short: "Check Go code against the machine-checkable convention rules",
		Long: `Run the convention rules that have a deterministic checker against Go
files. Paths may be files or directories; with none, the current directory is
walked. Only rules whose card entry carries a "check" are evaluated — the rest
are advice a model follows on its own.

Exit status is zero even when findings exist, so an MCP client receives the
list. Pass --fail-on-findings in CI to turn findings into a non-zero status.`,
		Args:        cobra.ArbitraryArgs,
		Annotations: annotations,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				args = []string{"."}
			}
			var ids []string
			for _, id := range strings.Split(rules, ",") {
				if id = strings.TrimSpace(id); id != "" {
					ids = append(ids, id)
				}
			}
			findings, err := check.Run(args, check.Options{MinLevel: minLevel, Rules: ids})
			if err != nil {
				return err
			}
			if findings == nil {
				findings = []check.Finding{}
			}

			switch strings.ToLower(format) {
			case "json":
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				if err := enc.Encode(findings); err != nil {
					return err
				}
			case "", "text":
				out := cmd.OutOrStdout()
				for _, f := range findings {
					fmt.Fprintf(out, "%s:%d: [%s] %s", f.File, f.Line, f.RuleID, f.Message)
					if f.Suggestion != "" {
						fmt.Fprintf(out, " — %s", f.Suggestion)
					}
					fmt.Fprintln(out)
				}
				if len(findings) == 0 {
					fmt.Fprintln(out, "no convention violations")
				}
			default:
				return fmt.Errorf("unknown format %q (want text or json)", format)
			}

			if fail && len(findings) > 0 {
				return fmt.Errorf("%d convention violation(s)", len(findings))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&format, "format", "text", "Output format: text or json")
	cmd.Flags().StringVar(&minLevel, "min-level", "mandatory", "Weakest rule level to evaluate: mandatory, recommended, or reference")
	cmd.Flags().StringVar(&rules, "rules", "", "Comma-separated rule IDs to evaluate (default: all)")
	cmd.Flags().BoolVar(&fail, "fail-on-findings", false, "Exit non-zero when any finding is reported")
	return cmd
}
