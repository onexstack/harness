package convention

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// --------------------------------------------------------------------------
// overview — Go development convention overview (generated dynamically)
// --------------------------------------------------------------------------

// newOverviewCmd returns the "overview" meta index. Its body is generated at
// call time from Catalog(), so it always reflects the current convention set
// without any manual maintenance.
func newOverviewCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "overview",
		Short: "Get the complete index of Go development conventions grouped by category",
		Long: `Go Development Conventions Overview (Go 开发规范总览)

Returns the complete conventions index listing all available conventions
grouped by category. Use this tool FIRST to understand what conventions
exist and which ones apply to your current task, then call the specific
convention tools you need.`,
		Args:        cobra.NoArgs,
		Annotations: toolAnnotations("Go Conventions Overview"),
		RunE:        runConventionCmd("overview", func() (string, error) { return OverviewContent(), nil }),
	}
}

// OverviewContent returns the dynamically generated overview index markdown.
func OverviewContent() string {
	var b strings.Builder

	b.WriteString("> Every convention below is available as an MCP tool. " + mcpToolNamingRule + "\n")
	b.WriteString("> Invoke the exact MCP tool name from the table (or the equivalent CLI form `harness convention <subcommand>`).\n")
	b.WriteString("> Each tool returns a compact rule card, not the full document. Run `harness convention check <paths>` after writing code.\n")
	b.WriteString("\n")

	b.WriteString("## Convention Levels (规范级别)\n\n")
	b.WriteString("Each convention document marks its rules with one or more levels. Levels are\n")
	b.WriteString("NOT a command-level classification — a single convention may contain 强制,\n")
	b.WriteString("建议, and 参考 rules together.\n\n")
	b.WriteString("| Level | Label | Description |\n")
	b.WriteString("|---|---|---|\n")
	b.WriteString("| **Mandatory** | 强制 | Must be followed in all projects. Only affects product function. Exceptions require formal review approval. Existing projects: phased improvement. New projects: enforced from design stage. |\n")
	b.WriteString("| **Recommended** | 建议 | Follow unless there is a justified reason not to. Existing projects: adopt incrementally. New projects: default follow, exceptions require review. |\n")
	b.WriteString("| **Reference** | 参考 | Guidance only, not hard requirements. Adopt flexibly per project context. |\n\n")

	b.WriteString("## Conventions by Category (按类别)\n\n")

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
		b.WriteString("|---|---|---|\n")
		for _, c := range rows {
			fmt.Fprintf(&b, "| `convention_%s` | %s | `harness convention %s` |\n", c.Use, c.Title, c.Use)
		}
		b.WriteString("\n")
	}

	return b.String()
}
