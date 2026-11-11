package standard

import (
	"strings"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/render"
	"code.feizaonet.com/ai/harness/internal/harness/standard/dict"
)

const dictLong = `Query a closed dictionary or a grading table from the 00a central dictionary.

Dictionaries (via -d/--dict):
  bu         first-level business units and their product lines/subdomains
  subdomain  every subdomain (flat) with its owning BU
  env        environment ids and aliases
  region     region ids
  type       resource-type abbreviations (with seq-exempt / global-unique flags)
  role       middleware roles
  abbrev     common abbreviations
  tier       architecture tier
  grade      all three grading tables (P/S/D)
  business   business grading P0~P3
  alert      alert severity S0~S3
  data       data classification D1~D4

Examples:
  harness standard dict -d type -o json
  harness standard dict -d bu
  harness standard dict -d grade
`

// DictOptions holds the flags for the dict command.
type DictOptions struct {
	Dict   string
	Output string

	genericiooptions.IOStreams
}

var dictNames = []string{"bu", "subdomain", "env", "region", "type", "role", "abbrev", "tier", "grade", "business", "alert", "data"}

// NewCmdDict returns the "dict" command.
func NewCmdDict(_ cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	opts := &DictOptions{IOStreams: ioStreams, Output: "table"}

	cmd := &cobra.Command{
		Use:                   "dict -d NAME",
		Short:                 "Query a closed dictionary or grading table",
		Long:                  dictLong,
		SilenceUsage:          true,
		SilenceErrors:         true,
		DisableFlagsInUseLine: true,
		Args:                  cobra.NoArgs,
		Annotations:           toolAnnotations("Query Standard Dictionary"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(opts.Complete(cmd))
			cmdutil.CheckErr(opts.Validate(cmd))
			cmdutil.CheckErr(opts.Run(cmd))
		},
	}

	cmd.Flags().StringVarP(&opts.Dict, "dict", "d", "", "Dictionary name: "+strings.Join(dictNames, "/"))
	addOutputFlag(cmd, &opts.Output, "table")
	cmdutil.RegisterEnumCompletion(cmd, "dict", dictNames)
	return cmd
}

// Complete normalises the dict name.
func (o *DictOptions) Complete(_ *cobra.Command) error {
	o.Dict = strings.ToLower(strings.TrimSpace(o.Dict))
	return nil
}

// Validate checks the dict name.
func (o *DictOptions) Validate(cmd *cobra.Command) error {
	if !containsStr(dictNames, o.Dict) {
		return usageErrorf(cmd, "invalid --dict %q; must be one of %s", o.Dict, strings.Join(dictNames, ", "))
	}
	return nil
}

// Run renders the requested dictionary.
func (o *DictOptions) Run(_ *cobra.Command) error {
	set, err := loadSet()
	if err != nil {
		return err
	}
	headers, rows, v := dictView(o.Dict, &set.Dictionary)
	return render.Render(o.Out, o.Output, v, headers, rows)
}

// dictView builds the table (headers/rows) and structured value for a named
// dictionary. It is shared by the dict command and config show --dict.
func dictView(name string, d *dict.Dictionary) ([]string, [][]string, any) {
	var headers []string
	var rows [][]string
	var v any

	switch name {
	case "bu":
		headers = []string{"BU", "PRODUCT LINE", "SUBDOMAIN", "NAMESPACE"}
		for _, bu := range d.BU {
			for _, pl := range bu.ProductLines {
				for _, sd := range pl.Subdomains {
					plID := pl.ID
					if plID == "" {
						plID = "—"
					}
					rows = append(rows, []string{bu.ID, plID, sd.ID, sd.Namespace})
				}
			}
		}
		v = d.BU
	case "subdomain":
		headers = []string{"SUBDOMAIN", "BU"}
		type subRow struct {
			Subdomain string `json:"subdomain" yaml:"subdomain"`
			BU        string `json:"bu" yaml:"bu"`
		}
		subs := make([]subRow, 0)
		for _, bu := range d.BU {
			for _, pl := range bu.ProductLines {
				for _, sd := range pl.Subdomains {
					subs = append(subs, subRow{Subdomain: sd.ID, BU: bu.ID})
					rows = append(rows, []string{sd.ID, bu.ID})
				}
			}
		}
		v = subs
	case "env":
		headers = []string{"ID", "NAME", "ALIAS"}
		for _, e := range d.Env {
			rows = append(rows, []string{e.ID, e.Name, strings.Join(e.Alias, ", ")})
		}
		v = d.Env
	case "region":
		headers = []string{"ID", "NAME"}
		for _, r := range d.Region {
			rows = append(rows, []string{r.ID, r.Name})
		}
		v = d.Region
	case "type":
		headers = []string{"ID", "NAME", "SEQ EXEMPT", "GLOBAL UNIQUE"}
		for _, rt := range d.ResourceType {
			rows = append(rows, []string{rt.ID, rt.Name, boolMark(rt.SeqExempt), boolMark(rt.GlobalUnique)})
		}
		v = d.ResourceType
	case "role":
		headers = []string{"ROLE"}
		for _, r := range d.Role {
			rows = append(rows, []string{r})
		}
		v = d.Role
	case "abbrev":
		headers = []string{"ID", "FULL"}
		for _, a := range d.Abbrev {
			rows = append(rows, []string{a.ID, a.Full})
		}
		v = d.Abbrev
	case "tier":
		headers = []string{"TIER"}
		for _, t := range d.Tier {
			rows = append(rows, []string{t})
		}
		v = d.Tier
	case "grade":
		headers = []string{"TABLE", "COLUMNS"}
		rows = [][]string{
			{"business", strings.Join(d.Grade.Business.Columns, ", ")},
			{"alert", strings.Join(d.Grade.Alert.Columns, ", ")},
			{"data", strings.Join(d.Grade.Data.Columns, ", ")},
		}
		v = d.Grade
	case "business":
		headers, rows = d.Grade.Business.Columns, d.Grade.Business.Rows
		v = d.Grade.Business
	case "alert":
		headers, rows = d.Grade.Alert.Columns, d.Grade.Alert.Rows
		v = d.Grade.Alert
	case "data":
		headers, rows = d.Grade.Data.Columns, d.Grade.Data.Rows
		v = d.Grade.Data
	}

	return headers, rows, v
}

func boolMark(b bool) string {
	if b {
		return "✓"
	}
	return ""
}

func containsStr(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
