package standard

import (
	"context"
	"io"
	"strings"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/render"
	"code.feizaonet.com/ai/harness/internal/harness/review"
	"code.feizaonet.com/ai/harness/internal/harness/standard/engine"
)

const suggestLong = `AI helper: describe a resource in words and get a compliant name.

The LLM proposes structured parameters, which are then re-checked against the
deterministic naming engine before any name is generated — the LLM proposes, the
engine decides. Requires the harness LLM gateway to be reachable; on failure use
` + "`harness standard generate`" + ` instead.

Examples:
  harness standard suggest "生产环境上海的支付服务要一台 MySQL"
  harness standard suggest "a redis instance for the chat service in staging" -o json
`

// SuggestOptions holds the flags for the suggest command.
type SuggestOptions struct {
	Output string

	genericiooptions.IOStreams
}

// NewCmdSuggest returns the "suggest" command.
func NewCmdSuggest(_ cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	opts := &SuggestOptions{IOStreams: ioStreams, Output: "table"}

	cmd := &cobra.Command{
		Use:                   "suggest DESCRIPTION...",
		Short:                 "AI helper: describe a resource and get a compliant name",
		Long:                  suggestLong,
		SilenceUsage:          true,
		SilenceErrors:         true,
		DisableFlagsInUseLine: true,
		Args:                  cobra.MinimumNArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:      "Suggest Naming Standard",
			cobrax.AnnotationReadOnly:   "true",
			cobrax.AnnotationIdempotent: "true",
			cobrax.AnnotationOpenWorld:  "true",
		},
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(opts.Run(cmd, args))
		},
	}
	addOutputFlag(cmd, &opts.Output, "table")
	return cmd
}

// Run invokes the suggest engine and renders the result.
func (o *SuggestOptions) Run(_ *cobra.Command, args []string) error {
	desc := strings.Join(args, " ")
	set, err := loadSet()
	if err != nil {
		return err
	}

	// The LLM caller is injected here (the shared review agent path); the engine
	// itself stays deterministic and testable.
	llm := func(ctx context.Context, prompt string) (string, error) {
		return review.RunAgent(ctx, ".", prompt)
	}

	res, err := engine.Suggest(set, llm, desc)
	if err != nil {
		return err
	}
	return renderSuggest(o.Out, o.Output, res)
}

// renderSuggest renders the suggest result: generated names when OK, otherwise
// the field issues with their nearest-match suggestions.
func renderSuggest(w io.Writer, format string, res *engine.SuggestResult) error {
	var headers []string
	var rows [][]string
	if res.OK {
		headers = []string{"KIND", "NAME", "TAGS"}
		for _, g := range res.Generated {
			rows = append(rows, []string{string(g.Kind), g.Name, strings.Join(keyValue(g.Labels), ", ")})
		}
	} else {
		headers = []string{"CODE", "MESSAGE", "SUGGESTION"}
		for i, is := range res.Issues {
			sugg := ""
			if i < len(res.Suggestions) {
				sugg = res.Suggestions[i]
			}
			rows = append(rows, []string{is.Code, is.Message, sugg})
		}
	}
	return render.Render(w, format, res, headers, rows)
}
