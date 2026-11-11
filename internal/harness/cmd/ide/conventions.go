package ide

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fatih/color"

	"code.feizaonet.com/ai/harness/internal/harness/cmd/convention"
)

const (
	// conventionsMarkerBegin / conventionsMarkerEnd delimit the injected
	// conventions block in always-loaded files (CLAUDE.md / AGENTS.md). The
	// block is idempotent: re-running ide init replaces the marked block
	// without touching user content outside it.
	conventionsMarkerBegin = "<!-- BEGIN harness-conventions -->"
	conventionsMarkerEnd   = "<!-- END harness-conventions -->"

	// skillName is the filename (without extension) of the routing skill.
	skillName = "harness-conventions"

	// commitCmdName is the filename (without extension) of the commit command.
	commitCmdName = "onex-commit"

	// reviewCmdName is the filename (without extension) of the review command.
	reviewCmdName = "onex-review"
)

// buildConventionsPointer returns the short, always-loaded conventions pointer.
// The full routing index lives in the `harness-conventions` skill and in
// `harness convention overview`; always-loaded files (CLAUDE.md / AGENTS.md) only
// carry this pointer to avoid paying the full table's token cost every session.
func buildConventionsPointer() string {
	return "Follow the OneX development conventions when writing or reviewing Go code.\n" +
		"- Run `harness convention overview` for the full convention index.\n" +
		"- Invoke the `harness-conventions` skill for a categorized routing table.\n" +
		"- Fetch any convention's full text with `harness convention <name>`.\n" +
		"- MCP tool names keep hyphens: `convention_error-return`, not `convention_error_return`.\n" +
		"- Prefer known design patterns over hand-rolled code: `harness convention design-patterns` for selection, `harness rag \"<scenario>\"` for the full 58-pattern reference.\n"
}

// buildConventionsBlock returns the injected conventions markdown block
// (short pointer, no frontmatter). It is wrapped in markers by the caller.
func buildConventionsBlock() []byte {
	return []byte(buildConventionsPointer())
}

// isManagedFile reports whether an existing file is one we manage and thus safe
// to replace on re-run: it contains our marker block, or (for Cursor) the
// alwaysApply frontmatter of our dedicated rules file.
func isManagedFile(content string) bool {
	return strings.Contains(content, conventionsMarkerBegin) ||
		strings.Contains(content, "alwaysApply: true")
}

// buildSkillContent returns the routing-skill markdown: a static preamble
// describing when to use the skill, followed by the generated routing table.
// The skill never inlines convention full-text — it points at the
// `harness convention <name>` MCP tools, which always return the latest content.
func buildSkillContent() []byte {
	var b strings.Builder
	b.WriteString("# OneX Development Conventions (Harness AI Coding)\n\n")
	b.WriteString("## Purpose\n\n")
	b.WriteString("OneX development conventions constrain and guide Go code generation.\n")
	b.WriteString("Before writing or reviewing Go code, look up the conventions that apply\n")
	b.WriteString("to the task and follow them. Mandatory (强制) rules must be applied\n")
	b.WriteString("unconditionally; Recommended (建议) rules unless there is a reasoned\n")
	b.WriteString("alternative; Reference (参考) rules as guidance.\n\n")
	b.WriteString("## How to use this skill\n\n")
	b.WriteString("1. Identify the kind of work (coding, logging, REST API, error handling, etc.).\n")
	b.WriteString("2. Look it up in the routing table below.\n")
	b.WriteString("3. Invoke the corresponding `harness convention <name>` tool to fetch the\n")
	b.WriteString("   full document, then apply its rules.\n")
	b.WriteString("4. When unsure which convention applies, run `harness convention overview`\n")
	b.WriteString("   or `harness rag \"<question>\"` first.\n")
	b.WriteString("5. When the task involves construction, concurrency, decoupling, resilience,\n")
	b.WriteString("   or data flow, pick a known pattern first: read `harness convention\n")
	b.WriteString("   design-patterns` for the selection table, then `harness rag \"<scenario>\"`\n")
	b.WriteString("   for the full pattern reference (intent / when-to-use / Go idiom).\n\n")
	b.WriteString(convention.RoutingTable())
	return []byte(b.String())
}

// buildCursorConventionsFile returns the full content for Cursor's dedicated
// rules file (.cursor/rules/harness-conventions.mdc), including the frontmatter
// that marks it alwaysApply so Cursor always loads it on startup.
func buildCursorConventionsFile() []byte {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("description: OneX Go development conventions routing index\n")
	b.WriteString("globs: **/*.go\n")
	b.WriteString("alwaysApply: true\n")
	b.WriteString("---\n\n")
	b.WriteString(buildConventionsPointer())
	return []byte(b.String())
}

// UpsertMarkedBlock ensures content exists inside the marker block within file.
// If the file already has a marker block, it is replaced; otherwise the block
// is appended (or the file is created). Returns the final bytes to write and
// whether the file already existed (so callers can skip overwriting unchanged
// content).
func UpsertMarkedBlock(path, content string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	block := conventionsMarkerBegin + "\n" + content + conventionsMarkerEnd + "\n"

	// File does not exist: create with the block.
	if os.IsNotExist(err) {
		return []byte(block), nil
	}

	text := string(raw)

	begin := strings.Index(text, conventionsMarkerBegin)
	end := strings.Index(text, conventionsMarkerEnd)

	if begin == -1 || end == -1 || end < begin {
		// No existing block: append.
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		return []byte(text + "\n" + block), nil
	}

	// Replace the existing block (end + len(markerEnd)).
	replaced := text[:begin] + strings.TrimRight(block, "\n") + text[end+len(conventionsMarkerEnd):]
	return []byte(replaced), nil
}

// writeConventionsFile injects the conventions routing table into the IDE's
// always-loaded file. For Cursor (.mdc rules file) it writes a full file with
// alwaysApply frontmatter; for plain files (CLAUDE.md / AGENTS.md) it upserts a
// marked block so user content is preserved.
func (o *InitOptions) writeConventionsFile(cfg ideConfig) error {
	// Cursor uses a dedicated rules file with frontmatter.
	if cfg.alwaysLoadedMdc {
		path := filepath.Join(".", cfg.alwaysLoadedFile)
		return o.writeUpsert(path, buildCursorConventionsFile())
	}

	// Claude/OpenCode/Crush share the project-root CLAUDE.md/AGENTS.md file.
	path := cfg.alwaysLoadedFile
	content, err := UpsertMarkedBlock(path, buildConventionsPointer())
	if err != nil {
		return err
	}
	return o.writeUpsert(path, content)
}

// writeUpsert writes content to path with the standard create/skip/force/dry-run
// behavior, but treats an existing marker block as replaceable (idempotent)
// rather than as a reason to skip.
func (o *InitOptions) writeUpsert(path string, content []byte) error {
	if o.DryRun {
		fmt.Fprintf(o.Out, "  %s %s\n", color.YellowString("→"), path)
		fmt.Fprintf(o.Out, "%s\n", color.WhiteString(string(content)))
		return nil
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}

	// If the file already exists and --force is not set, only overwrite it when
	// it is one we manage (contains our marker block / Cursor frontmatter);
	// otherwise preserve the user's existing file untouched.
	if _, err := os.Stat(path); err == nil && !o.Force {
		raw, rerr := os.ReadFile(path)
		if rerr == nil && !isManagedFile(string(raw)) {
			fmt.Fprintf(o.Out, "  %s %s (already exists, skipped)\n", color.YellowString("⊙"), path)
			return nil
		}
	}

	if err := os.WriteFile(path, content, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	fmt.Fprintf(o.Out, "  %s %s\n", color.GreenString("✓"), path)
	return nil
}
