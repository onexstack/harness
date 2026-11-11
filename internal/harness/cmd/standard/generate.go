package standard

import (
	"strings"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/standard"
	"code.feizaonet.com/ai/harness/internal/harness/standard/engine"
)

const generateLong = `Generate a compliant name (and mandatory tags) from structured inputs.

This is the IaC naming module (06-v2 §八): it normalises the inputs, enum-checks
every segment, assembles the name from the formula, and attaches the mandatory
tag/label set. With --all it generates the whole family for a logical service
(namespace + cmdb + service + resource + cluster, the 17 号 runbook chains).

Examples:
  harness standard generate -k resource --scope user-api --env prod --region sh --type mysql --seq 01
  harness standard generate -k namespace --bu infra --subdomain mw
  harness standard generate --all --bu infra --subdomain mw --service kafka --env stg --region sh
  harness standard generate --interactive
`

// GenerateOptions holds the flags for the generate command.
type GenerateOptions struct {
	Kind        string
	All         bool
	BU          string
	Subdomain   string
	Scope       string
	Service     string
	Env         string
	Region      string
	Type        string
	Seq         string
	Role        string
	Provider    string
	Interactive bool
	Output      string

	genericiooptions.IOStreams
}

// NewCmdGenerate returns the "generate" command.
func NewCmdGenerate(_ cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	opts := &GenerateOptions{IOStreams: ioStreams, Output: "table"}

	cmd := &cobra.Command{
		Use:                   "generate",
		Short:                 "Generate a compliant name and mandatory tags",
		Long:                  generateLong,
		SilenceUsage:          true,
		SilenceErrors:         true,
		DisableFlagsInUseLine: true,
		Args:                  cobra.NoArgs,
		Annotations:           toolAnnotations("Generate Naming Standard"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(opts.Complete(cmd))
			cmdutil.CheckErr(opts.Validate(cmd))
			cmdutil.CheckErr(opts.Run(cmd))
		},
	}

	cmd.Flags().StringVarP(&opts.Kind, "kind", "k", "", "Target kind: namespace/service/cmdb/resource/cluster (empty = --all)")
	cmd.Flags().BoolVar(&opts.All, "all", false, "Generate the whole family (namespace+cmdb+service+resource+cluster)")
	cmd.Flags().StringVar(&opts.BU, "bu", "", "一级 BU (namespace/cmdb)")
	cmd.Flags().StringVar(&opts.Subdomain, "subdomain", "", "子域 (namespace/cmdb)")
	cmd.Flags().StringVar(&opts.Scope, "scope", "", "服务标识 scope = CMDB s (resource)")
	cmd.Flags().StringVar(&opts.Service, "service", "", "微服务名 s (cmdb/service)")
	cmd.Flags().StringVar(&opts.Env, "env", "", "环境 (dev/test/stg/prod)")
	cmd.Flags().StringVar(&opts.Region, "region", "", "地域 (sh/bj/gz/sz/hk/sg)")
	cmd.Flags().StringVar(&opts.Type, "type", "", "资源类型 (resource)")
	cmd.Flags().StringVar(&opts.Seq, "seq", "", "实例序号 (01/02/...)")
	cmd.Flags().StringVar(&opts.Role, "role", "", "中间件角色 (service, optional)")
	cmd.Flags().StringVar(&opts.Provider, "provider", "", "云厂商 (预留，暂未生效)")
	cmd.Flags().BoolVar(&opts.Interactive, "interactive", false, "交互式向导生成 (TUI)")
	addOutputFlag(cmd, &opts.Output, "table")

	cmdutil.RegisterEnumCompletion(cmd, "kind", kindNames())
	return cmd
}

// Complete normalises inputs.
func (o *GenerateOptions) Complete(_ *cobra.Command) error {
	o.Kind = strings.ToLower(o.Kind)
	o.Env = strings.ToLower(o.Env)
	o.Region = strings.ToLower(o.Region)
	o.Type = strings.ToLower(o.Type)
	return nil
}

// Validate checks the inputs.
func (o *GenerateOptions) Validate(cmd *cobra.Command) error {
	if o.All && o.Kind != "" {
		return usageErrorf(cmd, "--all and --kind are mutually exclusive")
	}
	if o.Kind != "" && !standard.Kind(o.Kind).Valid() {
		return usageErrorf(cmd, "invalid --kind %q; must be one of %s", o.Kind, strings.Join(kindNames(), ", "))
	}
	return nil
}

// Run generates the requested name(s) and renders them.
func (o *GenerateOptions) Run(cmd *cobra.Command) error {
	if o.Interactive {
		req, err := runGenerateWizard(o)
		if err != nil {
			return err
		}
		return o.generateAndRender(req)
	}

	kind := standard.Kind(o.Kind)
	if o.All {
		kind = ""
	}
	req := standard.GenerateRequest{
		Kind:      kind,
		BU:        o.BU,
		Subdomain: o.Subdomain,
		Scope:     o.Scope,
		Service:   o.Service,
		Env:       o.Env,
		Region:    o.Region,
		Type:      o.Type,
		Seq:       o.Seq,
		Role:      o.Role,
		Provider:  o.Provider,
	}
	return o.generateAndRender(req)
}

func (o *GenerateOptions) generateAndRender(req standard.GenerateRequest) error {
	set, err := loadSet()
	if err != nil {
		return err
	}
	generated, err := engine.Generate(set, req)
	// Render whatever was generated (even on partial failure) so the user keeps
	// the valid names; the error is returned afterwards and printed to stderr.
	if len(generated) > 0 {
		if rerr := renderGenerated(o.Out, o.Output, generated); rerr != nil {
			return rerr
		}
	}
	return err
}
