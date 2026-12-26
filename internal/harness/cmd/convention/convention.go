// Package convention exposes all Go development conventions from
// internal/harness/tpl/knowledgebase/conventions/ as cobra commands.
// Each subcommand returns that convention's compact rule card; cobrax surfaces
// each as an MCP tool so AI coding assistants can fetch and apply these
// conventions during code generation — turning AI Coding into Harness AI Coding.
// The long-form documents stay embedded for the OneX console and the RAG corpus.
package convention

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/convention/card"
	"code.feizaonet.com/ai/harness/internal/harness/tpl"
)

// defaultConventionDir is the default directory scanned for user-authored
// convention YAML/Markdown files. Used when --convention-dir is not passed.
const defaultConventionDir = ".harness/conventions"

// conventionsRoot is the embedded directory holding all convention markdown
// files. Each file (except overview) carries a YAML frontmatter header that is
// the single source of truth for its subcommand metadata.
const conventionsRoot = "/knowledgebase/conventions"

// mcpToolNamingRule is the shared statement of how a convention subcommand maps
// to its MCP tool name. It is surfaced verbatim in both the overview and the
// routing table because an LLM that reconstructs the tool name from a
// convention's human-readable Title will otherwise rewrite the subcommand's
// hyphens as underscores (e.g. `convention_error_return`) and the call fails.
// cobrax builds the tool name with only spaces → `_`, so hyphens inside the
// subcommand stay hyphens: `convention_error-return`.
const mcpToolNamingRule = "MCP tool name is `convention_<subcommand>`: the underscore joins `convention` to the subcommand, and hyphens inside the subcommand are preserved (never rewritten as `_`). For example Error Return → `convention_error-return`, Dependency Injection → `convention_dependency-injection`."

// Convention describes a single convention document exposed as a cobra command
// and MCP tool. It is derived at runtime from each markdown file's frontmatter,
// so adding/editing a convention markdown file is all that is needed to change
// the subcommand tree, MCP tool list, and IDE routing tables.
//
// Levels (强制/建议/参考, i.e. mandatory/recommended/reference) are deliberately
// NOT a field here: a single convention command represents one *category*, and
// its document may contain rules of one or more levels (e.g. "misc" has both
// 强制 (mandatory) pointer rules and 建议 (recommended) nil-check rules). The
// level notation lives inside each document's body.
type Convention struct {
	Use     string // subcommand name (e.g., "error-return")
	Title   string // MCP tool title (also used in Short description)
	Short   string // one-line description (MCP tool description)
	Group   string // category (e.g., "Coding Standards", "API & Error Handling")
	DocPath string // path relative to "/knowledgebase/conventions/"
}

// conventionFrontmatter is the YAML header of an embedded convention markdown
// file. Files without this header (e.g. legacy/unwired docs) are not part of
// the catalog.
type conventionFrontmatter struct {
	Use   string `yaml:"use"`
	Title string `yaml:"title"`
	Short string `yaml:"short"`
	Group string `yaml:"group"`
}

var (
	catalogOnce sync.Once
	catalog     []Convention
)

// Catalog returns the full convention catalog (the single source of truth),
// discovered at runtime from the embedded markdown files' frontmatter and
// sorted alphabetically by subcommand name. overview is the meta index and is
// registered separately (first) by NewCmdConvention.
// catalogErr records a failure to read the embedded catalog. Encryption turns
// a missing key into an ordinary filesystem error; swallowing it would leave
// the command tree empty and make "convention coding" look like an unknown
// command instead of a configuration failure.
var catalogErr error

// CatalogError returns the error encountered while loading the embedded
// catalog, if any. It forces the lazy load first.
func CatalogError() error {
	Catalog()
	return catalogErr
}

func Catalog() []Convention {
	catalogOnce.Do(func() {
		catalog = loadCatalog()
	})
	return catalog
}

// loadCatalog walks the embedded conventions tree, parses frontmatter from
// every markdown file, and returns the sorted catalog. Files lacking a valid
// frontmatter header are skipped so legacy/unwired docs never leak in.
func loadCatalog() []Convention {
	var convs []Convention
	if err := tpl.WalkDir(conventionsRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if catalogErr == nil {
				catalogErr = err
			}
			return nil // skip unreadable entries; the error is reported at execution time
		}
		if d.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}

		data, rerr := tpl.ReadFile(path)
		if rerr != nil {
			if catalogErr == nil {
				catalogErr = rerr
			}
			return nil
		}

		fm, _, ok, ferr := parseConventionMarkdown(data)
		if ferr != nil || !ok || fm.Use == "" {
			return nil
		}

		convs = append(convs, Convention{
			Use:     fm.Use,
			Title:   fm.Title,
			Short:   fm.Short,
			Group:   fm.Group,
			DocPath: strings.TrimPrefix(path, conventionsRoot+"/"),
		})
		return nil
	}); err != nil && catalogErr == nil {
		catalogErr = err
	}

	sort.Slice(convs, func(i, j int) bool { return convs[i].Use < convs[j].Use })
	return convs
}

// parseConventionMarkdown splits an embedded markdown file into its YAML
// frontmatter header and body. ok is false when the file has no frontmatter
// (it is then not a catalog convention). body is the content after the
// frontmatter, used as the command output.
func parseConventionMarkdown(data []byte) (fm conventionFrontmatter, body string, ok bool, err error) {
	s := string(data)
	if !strings.HasPrefix(s, "---\n") {
		return fm, s, false, nil
	}
	parts := strings.SplitN(s, "---", 3)
	if len(parts) < 3 {
		return fm, "", false, fmt.Errorf("invalid frontmatter: expected closing ---")
	}
	if err := yaml.Unmarshal([]byte(parts[1]), &fm); err != nil {
		return fm, "", false, fmt.Errorf("invalid frontmatter: %w", err)
	}
	return fm, strings.TrimSpace(parts[2]), true, nil
}

// RoutingTable returns a markdown routing index of all conventions, grouped by
// category. It is used to generate the always-loaded IDE conventions file and
// the routing skill. Each row maps a convention to its
// "harness convention <name>" fetch command (an MCP tool).
//
// Levels (强制/建议/参考, i.e. mandatory/recommended/reference) are
// intentionally NOT used as a grouping dimension:
// a single convention document may contain rules of several levels. They are
// described at the top so the reader understands the notation used inside each
// document.
func RoutingTable() string {
	var b strings.Builder

	b.WriteString("## OneX Development Conventions\n\n")
	b.WriteString("Follow these conventions when developing Go projects. Each convention is\n")
	b.WriteString("available as an MCP tool that returns a compact rule card — invoke it before\n")
	b.WriteString("writing or reviewing code of the relevant kind, then run `harness convention check`.\n\n")
	b.WriteString(mcpToolNamingRule + "\n\n")
	b.WriteString("### Convention Levels (规范级别)\n\n")
	b.WriteString("Each document marks its rules with one or more levels:\n")
	b.WriteString("- **强制 (Mandatory)** — must be followed in all projects.\n")
	b.WriteString("- **建议 (Recommended)** — follow unless there is a justified reason not to.\n")
	b.WriteString("- **参考 (Reference)** — adopt as guidance; adapt to context.\n\n")

	for _, g := range conventionGroups() {
		var rows []Convention
		for _, c := range Catalog() {
			if c.Group == g {
				rows = append(rows, c)
			}
		}
		if len(rows) == 0 {
			continue
		}
		fmt.Fprintf(&b, "### %s\n\n", g)
		b.WriteString("| MCP tool | Convention | CLI command |\n")
		b.WriteString("|-----------|-----------|---------|\n")
		for _, c := range rows {
			fmt.Fprintf(&b, "| `convention_%s` | %s | `harness convention %s` |\n", c.Use, c.Title, c.Use)
		}
		b.WriteString("\n")
	}

	return b.String()
}

// conventionGroups returns the category ordering used when rendering the
// catalog (overview and routing tables). Categories absent from the catalog
// are simply skipped.
func conventionGroups() []string {
	return []string{
		"Core Principles",
		"Coding Standards",
		"API & Error Handling",
		"Architecture & Design",
		"Operations",
		"Platform & Development",
		"AI & Methodology",
		"Scaffold & Tooling",
		"Web Backend",
		"Web Frontend",
	}
}

// SourceToConventionMap returns a mapping from embedded source path to the
// "harness convention <subcommand>" fetch command. AI assistants use this to
// retrieve the full convention document after a RAG search returns a chunk.
// It includes both built-in conventions and custom conventions from
// .harness/conventions/.
func SourceToConventionMap() map[string]string {
	m := make(map[string]string, len(Catalog()))
	for _, c := range Catalog() {
		m["conventions/"+c.DocPath] = "harness convention " + c.Use
	}
	// Add custom conventions (best-effort; does not fail on missing directory).
	if cc, err := loadCustomConventions(parseConventionDirFlag()); err == nil {
		for _, cmd := range cc {
			m[".harness/conventions/"+cmd.Use+".yaml"] = "harness convention " + cmd.Use
		}
	}
	return m
}

// parseConventionDirFlag scans os.Args for --convention-dir and returns the
// value. Used at command-tree construction time, before cobra parses flags,
// so custom subcommands are registered before dispatch.
// Handles both "--convention-dir=value" and "--convention-dir value" syntax.
func parseConventionDirFlag() string {
	for i := 0; i < len(os.Args); i++ {
		a := os.Args[i]
		if a == "--convention-dir" && i+1 < len(os.Args) {
			val := os.Args[i+1]
			os.Args = append(os.Args[:i], os.Args[i+2:]...)
			return val
		}
		if strings.HasPrefix(a, "--convention-dir=") {
			val := strings.TrimPrefix(a, "--convention-dir=")
			os.Args = append(os.Args[:i], os.Args[i+1:]...)
			return val
		}
	}
	return defaultConventionDir
}

// NewCmdConvention returns the "convention" parent command with all
// convention subcommands registered underneath it.
//
// The parent itself is excluded from MCP tool registration via
// AnnotationMCPTool — only the leaf subcommands become tools.
func NewCmdConvention(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	conventionDir := parseConventionDirFlag()

	cmd := &cobra.Command{
		Use:   "convention [command]",
		Short: "Query Go development conventions and coding standards used by the OneX team",
		Long: `Access the complete set of Go development conventions maintained by the
OneX / BKE team. Each subcommand returns the full text of a specific
convention document covering coding style, error handling, logging,
REST API design, software architecture, commit conventions, and more.

These conventions are organised by importance level:
  强制 (Mandatory) — must be followed in all projects.
  建议 (Recommended) — follow unless there is a justified reason not to.
  参考 (Reference)   — adopt as guidance; adapt to context.

Start with "overview" to see the full index. Then load the conventions
relevant to your current task.`,
		Annotations: map[string]string{
			cobrax.AnnotationMCPTool: "false",
		},
		Run: func(cmd *cobra.Command, args []string) {
			_ = cmd.Help()
		},
	}

	// TraverseChildren ensures the parent parses its local flags (like
	// --convention-dir) even when a child subcommand is the dispatch
	// target (e.g. "harness convention my-custom --convention-dir /path").
	cmd.TraverseChildren = true

	// Membership gate: every leaf-command execution is billed to the platform
	// first, and a failure rejects it. Parent commands and --help are not counted.
	//
	// The catalog check runs first so a missing asset key is reported as a
	// configuration error rather than as an empty command tree ("unknown
	// command").
	gate := cmdutil.GatePreRunE(cmd, f)
	cmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if err := CatalogError(); err != nil {
			return err
		}
		return gate(cmd, args)
	}

	// --convention-dir is a local flag so it is NOT inherited by
	// subcommands — it only appears in "harness convention --help".
	cmd.Flags().String("convention-dir", defaultConventionDir,
		"Directory containing custom convention YAML/Markdown files")

	// overview is the meta index (generated dynamically) and is registered
	// first; every other convention is generated from the Catalog.
	cmd.AddCommand(newOverviewCmd())
	// check is the local verifier, not a document: it is registered beside the
	// catalog so card mode has a way to close the loop.
	cmd.AddCommand(newCheckCmd())
	for _, c := range Catalog() {
		cmd.AddCommand(newConventionCmd(c))
	}

	// Dynamically load custom conventions from the --convention-dir directory
	// (or the default ./.harness/conventions/). These are not embedded —
	// end-users drop YAML files into that directory to register additional
	// convention tools visible both in the CLI and as MCP tools.
	customCmds, err := loadCustomConventions(conventionDir)
	if err != nil {
		fmt.Fprintf(ioStreams.ErrOut, "Warning: failed to load custom conventions: %v\n", err)
	} else {
		cmd.AddCommand(customCmds...)
	}

	return cmd
}

// --------------------------------------------------------------------------
// helpers for convention commands
// --------------------------------------------------------------------------

// toolAnnotations returns a pre-filled Annotations map for a convention
// tool. Convention tools are always read-only and idempotent.
func toolAnnotations(title string) map[string]string {
	return map[string]string{
		cobrax.AnnotationTitle:      title,
		cobrax.AnnotationReadOnly:   "true",
		cobrax.AnnotationIdempotent: "true",
	}
}

// readCard loads and renders the compact rule card for a convention. It is the
// only body a convention tool returns: the long-form document stays in the
// embedded tree for the OneX console and for the RAG corpus, but is no longer
// what an AI client receives.
func readCard(use string) (string, error) {
	c, err := card.Load(use)
	if err != nil {
		return "", err
	}
	return card.Render(c)
}

// runConventionCmd returns a RunE closure that calls getContent to obtain the
// convention body and writes it to stdout. Admission and billing are handled
// uniformly by the parent command's GatePreRunE, so nothing is reported here.
func runConventionCmd(_ string, getContent func() (string, error)) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		content, err := getContent()
		if err != nil {
			return err
		}
		fmt.Fprint(cmd.OutOrStdout(), content)
		return nil
	}
}

// readCmd returns a RunE closure that renders one convention card and writes it
// to the command's stdout.
func readCmd(use string) func(*cobra.Command, []string) error {
	return runConventionCmd(use, func() (string, error) { return readCard(use) })
}

// newConventionCmd builds a cobra command (and thus an MCP tool) from a
// Convention entry in the Catalog.
func newConventionCmd(c Convention) *cobra.Command {
	return &cobra.Command{
		Use:         c.Use,
		Short:       c.Short,
		Long:        fmt.Sprintf("%s\n\n%s", c.Title, c.Short),
		Args:        cobra.NoArgs,
		Annotations: toolAnnotations(c.Title),
		RunE:        readCmd(c.Use),
	}
}

// --------------------------------------------------------------------------
// custom (dynamic) conventions
// --------------------------------------------------------------------------

// customConventionFile describes the YAML header of a custom convention.
type customConventionFile struct {
	Use              string `yaml:"use"`
	ShortDescription string `yaml:"shortDescription"`
	LongDescription  string `yaml:"longDescription"`
}

// loadCustomConventions scans dir for *.yaml / *.yml files,
// parses their YAML header + Markdown body, and returns the corresponding
// cobra.Commands.  If the directory doesn't exist, nil is returned with no error.
// Invalid or unparseable files are skipped with a warning to stderr rather than
// failing the entire load.
func loadCustomConventions(dir string) ([]*cobra.Command, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read custom conventions dir %q: %w", dir, err)
	}

	var cmds []*cobra.Command
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".yml") {
			continue
		}

		path := filepath.Join(dir, name)
		header, body, err := parseConventionFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: skipping %s: %v\n", path, err)
			continue
		}

		if header.Use == "" {
			fmt.Fprintf(os.Stderr, "Warning: skipping %s: 'use' field is required\n", path)
			continue
		}

		cmds = append(cmds, newCustomConventionCmd(header, body))
	}
	return cmds, nil
}

// parseConventionFile parses a YAML-header convention file of the form:
//
//	---
//	use: my-convention
//	shortDescription: A short summary.
//	longDescription: |-
//	  A longer description that may span multiple lines.
//	---
//	# Markdown body ...
func parseConventionFile(path string) (customConventionFile, string, error) {
	var header customConventionFile

	data, err := os.ReadFile(path)
	if err != nil {
		return header, "", fmt.Errorf("read file: %w", err)
	}

	// Split on the first two "---" lines to extract YAML header.
	parts := strings.SplitN(string(data), "---", 3)
	if len(parts) < 3 {
		return header, "", fmt.Errorf("invalid format: expected YAML header between --- markers")
	}

	if err := yaml.Unmarshal([]byte(parts[1]), &header); err != nil {
		return header, "", fmt.Errorf("invalid YAML header: %w", err)
	}

	body := strings.TrimSpace(parts[2])
	return header, body, nil
}

// newCustomConventionCmd creates a cobra.Command from a parsed custom
// convention.  Annotations match the built-in conventions (ReadOnly +
// Idempotent) so the command is automatically registered as an MCP tool.
func newCustomConventionCmd(header customConventionFile, body string) *cobra.Command {
	return &cobra.Command{
		Use:         header.Use,
		Short:       header.ShortDescription,
		Long:        header.LongDescription,
		Args:        cobra.NoArgs,
		Annotations: toolAnnotations(header.ShortDescription),
		RunE:        runConventionCmd(header.Use, func() (string, error) { return body, nil }),
	}
}
