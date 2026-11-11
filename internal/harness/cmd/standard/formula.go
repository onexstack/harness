package standard

import (
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/render"
	"code.feizaonet.com/ai/harness/internal/harness/standard"
	"code.feizaonet.com/ai/harness/internal/harness/standard/dict"
)

const formulaLong = `Show the naming formula, regex and length budget for a kind.

The regex is the format layer; the enumeration layer (segment dictionaries) is
applied by validate/generate. Use -k to limit to one kind.

Examples:
  harness standard formula
  harness standard formula -k resource -o json
`

// formulaRow is the flattened view of a formula for rendering and MCP output.
type formulaRow struct {
	Kind    string `json:"kind" yaml:"kind"`
	Formula string `json:"formula" yaml:"formula"`
	Regex   string `json:"regex" yaml:"regex"`
	MaxLen  int    `json:"max_len,omitempty" yaml:"max_len,omitempty"`
	RecLen  int    `json:"rec_len,omitempty" yaml:"rec_len,omitempty"`
}

// FormulaOptions holds the flags for the formula command.
type FormulaOptions struct {
	Kind   string
	Output string

	genericiooptions.IOStreams
}

// NewCmdFormula returns the "formula" command.
func NewCmdFormula(_ cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	opts := &FormulaOptions{IOStreams: ioStreams, Output: "table"}

	cmd := &cobra.Command{
		Use:                   "formula [-k KIND]",
		Short:                 "Show the naming formula, regex and length budget",
		Long:                  formulaLong,
		SilenceUsage:          true,
		SilenceErrors:         true,
		DisableFlagsInUseLine: true,
		Args:                  cobra.NoArgs,
		Annotations:           toolAnnotations("Show Naming Formula"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(opts.Complete(cmd))
			cmdutil.CheckErr(opts.Validate(cmd))
			cmdutil.CheckErr(opts.Run(cmd))
		},
	}

	cmd.Flags().StringVarP(&opts.Kind, "kind", "k", "", "Limit to one kind: "+strings.Join(kindNames(), "/"))
	addOutputFlag(cmd, &opts.Output, "table")
	cmdutil.RegisterEnumCompletion(cmd, "kind", kindNames())
	return cmd
}

// Complete normalises the kind.
func (o *FormulaOptions) Complete(_ *cobra.Command) error {
	o.Kind = strings.ToLower(strings.TrimSpace(o.Kind))
	return nil
}

// Validate checks the kind.
func (o *FormulaOptions) Validate(cmd *cobra.Command) error {
	if o.Kind != "" && !standard.Kind(o.Kind).Valid() {
		return usageErrorf(cmd, "invalid --kind %q; must be one of %s", o.Kind, strings.Join(kindNames(), ", "))
	}
	return nil
}

// Run renders the formulas.
func (o *FormulaOptions) Run(_ *cobra.Command) error {
	set, err := loadSet()
	if err != nil {
		return err
	}

	rows := buildFormulaRows(set, o.Kind)

	headers := []string{"KIND", "FORMULA", "REGEX", "MAX LEN", "REC LEN"}
	table := make([][]string, 0, len(rows))
	for _, r := range rows {
		table = append(table, []string{r.Kind, r.Formula, r.Regex, intOrDash(r.MaxLen), intOrDash(r.RecLen)})
	}
	return render.Render(o.Out, o.Output, rows, headers, table)
}

func buildFormulaRows(set *dict.Set, kind string) []formulaRow {
	names := make([]string, 0, len(set.Formulas.Kinds))
	for k := range set.Formulas.Kinds {
		names = append(names, k)
	}
	sort.Strings(names)

	var rows []formulaRow
	for _, k := range names {
		if kind != "" && k != kind {
			continue
		}
		f := set.Formulas.Kinds[k]
		rows = append(rows, formulaRow{
			Kind:    k,
			Formula: formulaText(f),
			Regex:   regexText(f),
			MaxLen:  f.MaxLen,
			RecLen:  f.RecLen,
		})
	}
	return rows
}

func formulaText(f dict.Formula) string {
	switch {
	case f.Formula != "":
		return f.Formula
	case f.FormatSingle != "" && f.FormatMulti != "":
		return f.FormatSingle + " / " + f.FormatMulti
	case f.FormatSingle != "":
		return f.FormatSingle
	default:
		return ""
	}
}

func regexText(f dict.Formula) string {
	switch {
	case f.Regex != "":
		return f.Regex
	case f.RegexSingle != "" && f.RegexMulti != "":
		return f.RegexSingle + " / " + f.RegexMulti
	case f.RegexSingle != "":
		return f.RegexSingle
	default:
		return ""
	}
}

func intOrDash(n int) string {
	if n <= 0 {
		return "—"
	}
	return strconv.Itoa(n)
}
