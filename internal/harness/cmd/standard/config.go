package standard

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/render"
	"code.feizaonet.com/ai/harness/internal/harness/standard"
	"code.feizaonet.com/ai/harness/internal/harness/standard/dict"
)

const configLong = `Manage the naming standard configuration (dictionaries + formulas).

The dictionaries are layered: embedded defaults (the 00a SSOT) are merged with a
user overlay under ~/.harness/standard/ so enterprises can extend the closed sets
without editing the binary. Subcommands:

  show       display the effective (merged) configuration
  import     import a YAML/JSON overlay after validating it
  validate   validate an overlay file's syntax, structure and references
  edit       open the overlay in $EDITOR
  reset      clear the user overlay (back to embedded defaults)

Only show and validate are exposed as MCP tools; import/edit/reset mutate local
state and are CLI-only.`

// NewCmdConfig returns the "config" parent command.
func NewCmdConfig(_ cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "config [command]",
		Short:       "Manage the naming standard configuration",
		Long:        configLong,
		Annotations: map[string]string{cobrax.AnnotationMCPTool: "false"},
		Run: func(cmd *cobra.Command, _ []string) {
			_ = cmd.Help()
		},
	}
	cmd.AddCommand(
		newConfigShowCmd(ioStreams),
		newConfigValidateCmd(ioStreams),
		newConfigImportCmd(ioStreams),
		newConfigEditCmd(ioStreams),
		newConfigResetCmd(ioStreams),
	)
	return cmd
}

// overlayDirAbs returns the absolute user-overlay directory.
func overlayDirAbs() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, dict.OverlayDir), nil
}

// ---------------------------------------------------------------------------
// config show
// ---------------------------------------------------------------------------

type configShowOptions struct {
	Kind     string
	Dict     string
	Raw      bool
	SpecPath string
	Output   string
	genericiooptions.IOStreams
}

func newConfigShowCmd(ioStreams genericiooptions.IOStreams) *cobra.Command {
	opts := &configShowOptions{IOStreams: ioStreams, Output: "table"}
	cmd := &cobra.Command{
		Use:         "show",
		Short:       "Display the effective (merged) configuration",
		Annotations: toolAnnotations("Show Naming Configuration"),
		RunE: func(cmd *cobra.Command, _ []string) error {
			opts.Kind = strings.ToLower(strings.TrimSpace(opts.Kind))
			opts.Dict = strings.ToLower(strings.TrimSpace(opts.Dict))
			return opts.run()
		},
	}
	cmd.Flags().StringVarP(&opts.Kind, "kind", "k", "", "Show only this kind's formula")
	cmd.Flags().StringVarP(&opts.Dict, "dict", "d", "", "Show only this dictionary")
	cmd.Flags().BoolVar(&opts.Raw, "raw", false, "Output the merged raw YAML")
	cmd.Flags().StringVar(&opts.SpecPath, "spec-path", "", "Temporarily merge an extra overlay before showing")
	addOutputFlag(cmd, &opts.Output, "table")
	cmdutil.RegisterEnumCompletion(cmd, "kind", kindNames())
	cmdutil.RegisterEnumCompletion(cmd, "dict", dictNames)
	return cmd
}

func (o *configShowOptions) run() error {
	var set *dict.Set
	var err error
	if o.SpecPath != "" {
		set, err = dict.Load(o.SpecPath)
	} else {
		set, err = loadSet()
	}
	if err != nil {
		return err
	}

	if o.Raw {
		return render.Render(o.Out, o.Output, set, nil, nil)
	}
	if o.Dict != "" {
		if !containsStr(dictNames, o.Dict) {
			return fmt.Errorf("invalid --dict %q; must be one of %s", o.Dict, strings.Join(dictNames, ", "))
		}
		headers, rows, v := dictView(o.Dict, &set.Dictionary)
		return render.Render(o.Out, o.Output, v, headers, rows)
	}
	// Default: show the formula catalog (optionally filtered by --kind).
	rows := buildFormulaRows(set, o.Kind)
	headers := []string{"KIND", "FORMULA", "REGEX", "MAX LEN", "REC LEN"}
	table := make([][]string, 0, len(rows))
	for _, r := range rows {
		table = append(table, []string{r.Kind, r.Formula, r.Regex, intOrDash(r.MaxLen), intOrDash(r.RecLen)})
	}
	return render.Render(o.Out, o.Output, rows, headers, table)
}

// ---------------------------------------------------------------------------
// config validate
// ---------------------------------------------------------------------------

type configValidateOptions struct {
	genericiooptions.IOStreams
}

func newConfigValidateCmd(ioStreams genericiooptions.IOStreams) *cobra.Command {
	opts := &configValidateOptions{IOStreams: ioStreams}
	cmd := &cobra.Command{
		Use:         "validate FILE",
		Short:       "Validate an overlay file's syntax, structure and references",
		Args:        cobra.ExactArgs(1),
		Annotations: toolAnnotations("Validate Naming Configuration"),
		RunE: func(_ *cobra.Command, args []string) error {
			return opts.run(args[0])
		},
	}
	return cmd
}

func (o *configValidateOptions) run(path string) error {
	issues := validateSpecFile(path)
	if len(issues) == 0 {
		fmt.Fprintf(o.Out, "✓ 规范文件有效: %s\n", path)
		return nil
	}
	// Reuse the Issue shape so CI/LLMs get stable codes.
	headers := []string{"CODE", "MESSAGE"}
	rows := make([][]string, 0, len(issues))
	for _, is := range issues {
		rows = append(rows, []string{is.Code, is.Message})
	}
	if err := render.Render(o.Out, "table", issues, headers, rows); err != nil {
		return err
	}
	return fmt.Errorf("规范文件无效：%d 处问题", len(issues))
}

// validateSpecFile checks a spec file without mutating state. It is shared by
// config validate and config import.
func validateSpecFile(path string) []standard.Issue {
	var issues []standard.Issue

	raw, err := os.ReadFile(path)
	if err != nil {
		return append(issues, standard.Issue{Code: "io", Message: fmt.Sprintf("读取文件失败：%v", err)})
	}

	// 1. Syntax: must parse as YAML/JSON.
	var probe any
	if err := yaml.Unmarshal(raw, &probe); err != nil {
		return append(issues, standard.Issue{Code: "syntax", Message: fmt.Sprintf("YAML/JSON 语法错误：%v", err)})
	}

	// 2. Structure: must unmarshal into the typed dictionary/formula shapes.
	set, err := dict.Load(path)
	if err != nil {
		issues = append(issues, standard.Issue{Code: "structure", Message: err.Error()})
		return issues
	}

	// 3. Regex: every regex must compile.
	for name, f := range set.Formulas.Kinds {
		for _, re := range []string{f.Regex, f.RegexSingle, f.RegexMulti} {
			if re == "" {
				continue
			}
			if _, err := regexp.Compile(re); err != nil {
				issues = append(issues, standard.Issue{
					Code:    "regex",
					Message: fmt.Sprintf("kind %q 的正则无法编译：%v", name, err),
				})
			}
		}
	}

	// 4. References: transforms must reference known fields; kinds must be valid.
	for _, t := range set.Formulas.Transforms {
		if !containsStr([]string{"env", "region", "scope", "service", "bu", "subdomain", "type", "seq"}, t.Field) {
			issues = append(issues, standard.Issue{
				Code:    "reference",
				Message: fmt.Sprintf("transform 引用了未知字段 %q", t.Field),
			})
		}
	}
	for name := range set.Formulas.Kinds {
		if !standard.Kind(name).Valid() {
			issues = append(issues, standard.Issue{
				Code:    "reference",
				Message: fmt.Sprintf("未知的 kind %q", name),
			})
		}
	}

	return issues
}

// ---------------------------------------------------------------------------
// config import / edit / reset (CLI-only, not MCP tools)
// ---------------------------------------------------------------------------

type configImportOptions struct {
	Target  string
	Replace bool
	genericiooptions.IOStreams
}

func newConfigImportCmd(ioStreams genericiooptions.IOStreams) *cobra.Command {
	opts := &configImportOptions{IOStreams: ioStreams}
	cmd := &cobra.Command{
		Use:         "import FILE",
		Short:       "Import a YAML/JSON overlay after validating it",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{cobrax.AnnotationMCPTool: "false"},
		RunE: func(_ *cobra.Command, args []string) error {
			return opts.run(args[0])
		},
	}
	cmd.Flags().StringVar(&opts.Target, "target", "", "Destination directory (default ~/.harness/standard)")
	cmd.Flags().BoolVar(&opts.Replace, "replace", false, "Replace an existing overlay file of the same name")
	return cmd
}

func (o *configImportOptions) run(src string) error {
	if issues := validateSpecFile(src); len(issues) > 0 {
		return fmt.Errorf("拒绝导入：文件无效（%d 处问题）", len(issues))
	}
	dir := o.Target
	if dir == "" {
		var err error
		dir, err = overlayDirAbs()
		if err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建目录 %s：%w", dir, err)
	}
	dst := filepath.Join(dir, filepath.Base(src))
	if _, err := os.Stat(dst); err == nil && !o.Replace {
		return fmt.Errorf("目标已存在 %s（用 --replace 覆盖）", dst)
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, raw, 0o644); err != nil {
		return fmt.Errorf("写入 %s：%w", dst, err)
	}
	fmt.Fprintf(o.Out, "✓ 已导入规范到 %s\n", dst)
	return nil
}

type configEditOptions struct {
	genericiooptions.IOStreams
}

func newConfigEditCmd(ioStreams genericiooptions.IOStreams) *cobra.Command {
	opts := &configEditOptions{IOStreams: ioStreams}
	cmd := &cobra.Command{
		Use:         "edit",
		Short:       "Open the user overlay in $EDITOR",
		Annotations: map[string]string{cobrax.AnnotationMCPTool: "false"},
		RunE: func(_ *cobra.Command, _ []string) error {
			return opts.run()
		},
	}
	return cmd
}

func (o *configEditOptions) run() error {
	dir, err := overlayDirAbs()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file := filepath.Join(dir, "overlay.yaml")
	if _, err := os.Stat(file); os.IsNotExist(err) {
		// Seed from the embedded defaults so the user starts from the full config.
		set, lerr := loadSet()
		if lerr != nil {
			return lerr
		}
		b, merr := yaml.Marshal(set)
		if merr != nil {
			return merr
		}
		if werr := os.WriteFile(file, b, 0o644); werr != nil {
			return werr
		}
	}

	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}
	c := exec.Command(editor, file)
	c.Stdin, c.Stdout, c.Stderr = o.In, o.Out, o.ErrOut
	if err := c.Run(); err != nil {
		return fmt.Errorf("编辑器退出：%w", err)
	}

	if issues := validateSpecFile(file); len(issues) > 0 {
		return fmt.Errorf("编辑后的配置无效，已保留原文件（%d 处问题）", len(issues))
	}
	fmt.Fprintf(o.Out, "✓ 配置有效\n")
	return nil
}

type configResetOptions struct {
	genericiooptions.IOStreams
}

func newConfigResetCmd(ioStreams genericiooptions.IOStreams) *cobra.Command {
	opts := &configResetOptions{IOStreams: ioStreams}
	cmd := &cobra.Command{
		Use:         "reset",
		Short:       "Clear the user overlay (back to embedded defaults)",
		Annotations: map[string]string{cobrax.AnnotationMCPTool: "false"},
		RunE: func(_ *cobra.Command, _ []string) error {
			return opts.run()
		},
	}
	return cmd
}

func (o *configResetOptions) run() error {
	dir, err := overlayDirAbs()
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("清除覆盖层 %s：%w", dir, err)
	}
	fmt.Fprintf(o.Out, "✓ 已清除用户覆盖层，回退到内嵌默认\n")
	return nil
}
