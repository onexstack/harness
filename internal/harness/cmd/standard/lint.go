package standard

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/standard"
	"code.feizaonet.com/ai/harness/internal/harness/standard/engine"
)

const lintLong = `Batch-validate names read from a file or stdin (one name per line).

This is the CI gate entry point: it prints the results to stdout and exits
non-zero when any name is invalid (so it can "中断构建", 00a §八.1). Blank lines
and # comments are ignored.

Examples:
  harness standard lint -k namespace -f names.txt
  echo -e 'infra-mw\nInfra-MW' | harness standard lint -k namespace -o json
`

// LintOptions holds the flags for the lint command.
type LintOptions struct {
	Kind     string
	File     string
	ExitCode bool
	Output   string

	genericiooptions.IOStreams
}

// NewCmdLint returns the "lint" command.
func NewCmdLint(_ cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	opts := &LintOptions{IOStreams: ioStreams, Output: "table", ExitCode: true}

	cmd := &cobra.Command{
		Use:                   "lint -k KIND [-f FILE]",
		Short:                 "Batch-validate names from a file or stdin",
		Long:                  lintLong,
		SilenceUsage:          true,
		SilenceErrors:         true,
		DisableFlagsInUseLine: true,
		Args:                  cobra.NoArgs,
		Annotations:           toolAnnotations("Lint Naming Standard"),
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(opts.Complete(cmd))
			cmdutil.CheckErr(opts.Validate(cmd))
			cmdutil.CheckErr(opts.Run(cmd))
		},
	}

	cmd.Flags().StringVarP(&opts.Kind, "kind", "k", "", "Name kind: namespace/service/cmdb/resource/cluster/topic/zke-env")
	cmd.Flags().StringVarP(&opts.File, "file", "f", "", "File to read names from (default stdin)")
	cmd.Flags().BoolVar(&opts.ExitCode, "exit-code", opts.ExitCode, "Exit non-zero when any name is invalid")
	addOutputFlag(cmd, &opts.Output, "table")

	cmdutil.RegisterEnumCompletion(cmd, "kind", kindNames())
	return cmd
}

// Complete normalises the kind.
func (o *LintOptions) Complete(_ *cobra.Command) error {
	o.Kind = strings.ToLower(strings.TrimSpace(o.Kind))
	return nil
}

// Validate checks the inputs.
func (o *LintOptions) Validate(cmd *cobra.Command) error {
	if !standard.Kind(o.Kind).Valid() {
		return usageErrorf(cmd, "invalid --kind %q; must be one of %s", o.Kind, strings.Join(kindNames(), ", "))
	}
	return nil
}

// Run reads names, validates each, renders results, and optionally fails.
func (o *LintOptions) Run(cmd *cobra.Command) error {
	names, err := readNames(o.File, o.In)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return usageErrorf(cmd, "no names to validate (provide --file or pipe names to stdin)")
	}

	set, err := loadSet()
	if err != nil {
		return err
	}
	kind := standard.Kind(o.Kind)
	results := make([]standard.Result, 0, len(names))
	invalid := 0
	for _, n := range names {
		r := engine.Validate(set, kind, n)
		if !r.Valid {
			invalid++
		}
		results = append(results, r)
	}

	if err := renderResults(o.Out, o.Output, results, false, false); err != nil {
		return err
	}
	if o.ExitCode && invalid > 0 {
		return fmt.Errorf("%d of %d name(s) invalid", invalid, len(names))
	}
	return nil
}

// readNames reads one name per line from path, or from r when path is empty.
// Blank lines and #-comments are skipped.
func readNames(path string, r io.Reader) ([]string, error) {
	var reader io.Reader = r
	if path != "" {
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", path, err)
		}
		defer f.Close()
		reader = f
	}
	var names []string
	sc := bufio.NewScanner(reader)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		names = append(names, line)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return names, nil
}
