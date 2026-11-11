package ide

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fatih/color"
	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/cmd/convention"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/tpl"
)

const initLong = `Initialize AI coding IDE configurations for harness integration.

This command generates five types of files for each target IDE:

  1. MCP server connection config — so the IDE can invoke harness tools.
  2. harness slash command — teaches the AI assistant what harness can do,
     when to use each tool, and how to follow OneX development conventions.
  3. onex-commit slash command — an AI-driven git commit helper.
  4. onex-review slash command — reviews code against onex conventions.
  5. harness-conventions skill — a routing skill that points at the
     harness convention <name> tools (never inlines full convention text).

With --conventions it also injects the conventions routing table into each
IDE's always-loaded file (CLAUDE.md / AGENTS.md / .cursor/rules/*.mdc).

Supported IDEs: claude, opencode, crush, cursor (or "all" for every IDE).

MCP config locations: Claude Code reads .mcp.json (project) and ~/.claude.json
(global) — "mcpServers" in .claude/settings*.json is ignored; the other IDEs use
<prefix>/mcp.json. Existing files are merged rather than overwritten, so servers
you registered by hand and unrelated state are preserved.

Examples:
  # Initialize all IDEs with default stdio transport
  harness ide init

  # Initialize only Claude Code
  harness ide init --ide claude

  # Use SSE transport (harness mcp server must be running separately)
  harness ide init --transport sse --addr :8090

  # Inject conventions into always-loaded files (CLAUDE.md / AGENTS.md)
  harness ide init --conventions

  # Install to the global (user home) directory instead of the project
  harness ide init --global

  # Preview without writing files
  harness ide init --dry-run

  # Force overwrite existing config files
  harness ide init --force
`

// ideConfig defines the output paths and directories for a given IDE.
//
// All paths are split into a base prefix plus relative filenames so that the
// same generator loop can emit both project-level (cwd) and global-level
// (user home) files via a single resolve step.
type ideConfig struct {
	name          string // identifier: "claude", "opencode", "crush", "cursor"
	displayName   string // human-readable name
	projectPrefix string // project-relative base dir, e.g. ".claude"
	globalPrefix  string // home-relative base dir, e.g. ".config/opencode"
	// mcpFileProject / mcpFileGlobal are paths relative to the project root and
	// the home directory respectively. They are spelled out in full instead of
	// being joined onto the prefix because some IDEs keep MCP config outside the
	// prefix dir: Claude Code reads project-scope servers from .mcp.json and
	// user-scope servers from ~/.claude.json, and ignores "mcpServers" found in
	// settings.json / settings.local.json.
	mcpFileProject   string // MCP config path relative to the project root
	mcpFileGlobal    string // MCP config path relative to the home directory
	commandsDir      string // commands dir under prefix, e.g. "commands" or "command"
	skillsDir        string // skills dir under prefix, e.g. "skills"
	alwaysLoadedFile string // project-root-relative always-loaded file, e.g. "CLAUDE.md"
	alwaysLoadedMdc  bool   // whether alwaysLoadedFile is a Cursor .mdc rules file (needs frontmatter)
}

var ideConfigs = []ideConfig{
	{
		name:             "claude",
		displayName:      "Claude Code",
		projectPrefix:    ".claude",
		globalPrefix:     ".claude",
		mcpFileProject:   ".mcp.json",
		mcpFileGlobal:    ".claude.json",
		commandsDir:      "commands",
		skillsDir:        "skills",
		alwaysLoadedFile: "CLAUDE.md",
	},
	{
		name:             "opencode",
		displayName:      "OpenCode",
		projectPrefix:    ".opencode",
		globalPrefix:     filepath.Join(".config", "opencode"),
		mcpFileProject:   ".opencode/mcp.json",
		mcpFileGlobal:    filepath.Join(".config", "opencode", "mcp.json"),
		commandsDir:      "command",
		skillsDir:        "skills",
		alwaysLoadedFile: "AGENTS.md",
	},
	{
		name:             "crush",
		displayName:      "Crush",
		projectPrefix:    ".crush",
		globalPrefix:     ".crush",
		mcpFileProject:   ".crush/mcp.json",
		mcpFileGlobal:    ".crush/mcp.json",
		commandsDir:      "commands",
		skillsDir:        "skills",
		alwaysLoadedFile: "AGENTS.md",
	},
	{
		name:             "cursor",
		displayName:      "Cursor",
		projectPrefix:    ".cursor",
		globalPrefix:     ".cursor",
		mcpFileProject:   ".cursor/mcp.json",
		mcpFileGlobal:    ".cursor/mcp.json",
		commandsDir:      "commands",
		skillsDir:        "skills",
		alwaysLoadedFile: filepath.Join(".cursor", "rules", "harness-conventions.mdc"),
		alwaysLoadedMdc:  true,
	},
}

// InitOptions holds all flags and runtime state for the "ide init" command.
type InitOptions struct {
	IDE         string
	Transport   string
	Addr        string
	Force       bool
	DryRun      bool
	ChatCmdsDir string // path to .harness/commands/ for custom chat command discovery
	OAIServer   string // oai-chat-apiserver base URL for MCP entry generation
	Global      bool   // install integration artifacts to the user-global directory
	Conventions bool   // inject the conventions routing table into always-loaded files

	selected   []ideConfig
	cmdFactory func() *cobra.Command
	homeDir    string

	genericiooptions.IOStreams
}

// NewCmdInit returns the "ide init" command.
func NewCmdInit(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, cmdFactory func() *cobra.Command) *cobra.Command {
	o := &InitOptions{
		IDE:         "all",
		Transport:   "stdio",
		Addr:        ":8090",
		ChatCmdsDir: filepath.Join(".harness", "commands"),
		IOStreams:   ioStreams,
		cmdFactory:  cmdFactory,
	}

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize AI IDE configurations for harness integration",
		Long:  initLong,
		Args:  cobra.NoArgs,
		Annotations: map[string]string{
			cobrax.AnnotationMCPTool: "false",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := o.Complete(f, cmd, args); err != nil {
				return err
			}
			if err := o.Validate(cmd, args); err != nil {
				return err
			}
			return o.Run(args)
		},
	}

	cmd.Flags().StringVar(&o.IDE, "ide", o.IDE,
		"Target IDE: claude, opencode, crush, cursor, or all")
	cmd.Flags().StringVarP(&o.Transport, "transport", "t", o.Transport,
		"MCP transport mode: stdio, sse, or streamable-http")
	cmd.Flags().StringVar(&o.Addr, "addr", o.Addr,
		"Listen address for sse/streamable-http transports")
	cmd.Flags().BoolVarP(&o.Force, "force", "f", o.Force,
		"Overwrite existing command/skill files (MCP configs are always merged, never overwritten)")
	cmd.Flags().BoolVar(&o.DryRun, "dry-run", o.DryRun,
		"Preview output without writing files")
	cmd.Flags().StringVar(&o.ChatCmdsDir, "chat-cmds-dir", o.ChatCmdsDir,
		"Directory containing harness-* custom chat command binaries (.meta.yaml files)")
	cmd.Flags().StringVar(&o.OAIServer, "oai-server", o.OAIServer,
		"oai-chat-apiserver base URL for chat command MCP entry (e.g. http://localhost:8181)")
	cmd.Flags().BoolVarP(&o.Global, "global", "g", o.Global,
		"Install MCP config, commands, and skills to the global (user home) directory instead of the project directory")
	cmd.Flags().BoolVar(&o.Conventions, "conventions", o.Conventions,
		"Write the harness conventions routing table into each IDE's always-loaded file (CLAUDE.md / AGENTS.md / .cursor/rules/*.mdc)")

	// Enum value shell completion.
	cmdutil.RegisterEnumCompletion(cmd, "ide", []string{"claude", "opencode", "crush", "cursor", "all"})
	cmdutil.RegisterEnumCompletion(cmd, "transport", []string{"stdio", "sse", "streamable-http"})

	return cmd
}

// Complete resolves the target IDE list and the user home directory.
func (o *InitOptions) Complete(_ cmdutil.Factory, _ *cobra.Command, _ []string) error {
	if o.IDE == "all" {
		o.selected = ideConfigs
	} else {
		for _, cfg := range ideConfigs {
			if cfg.name == o.IDE {
				o.selected = []ideConfig{cfg}
				break
			}
		}
		if len(o.selected) == 0 {
			return fmt.Errorf("unknown IDE %q; supported: claude, opencode, crush, cursor, all", o.IDE)
		}
	}

	if o.Global {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("resolve home directory for --global: %w", err)
		}
		o.homeDir = home
	}

	return nil
}

// resolvePath returns the absolute (global) or project-relative path for a
// file under cfg's prefix. rel is the path relative to the IDE's prefix dir.
func (o *InitOptions) resolvePath(cfg ideConfig, rel string) string {
	prefix := cfg.projectPrefix
	base := "."
	if o.Global {
		prefix = cfg.globalPrefix
		base = o.homeDir
	}
	return filepath.Join(base, prefix, rel)
}

// mcpPath returns the MCP config path for cfg's project scope (cwd-relative)
// or global scope (home-relative).
func (o *InitOptions) mcpPath(cfg ideConfig) string {
	name, base := cfg.mcpFileProject, "."
	if o.Global {
		name, base = cfg.mcpFileGlobal, o.homeDir
	}
	return filepath.Join(base, name)
}

// Validate checks flags and transport mode.
func (o *InitOptions) Validate(_ *cobra.Command, _ []string) error {
	validTransports := []string{"stdio", "sse", "streamable-http"}
	if !slices.Contains(validTransports, o.Transport) {
		return fmt.Errorf("unsupported transport %q; supported: stdio, sse, streamable-http", o.Transport)
	}
	return nil
}

// Run generates MCP config, commands, skills, and (optionally) the
// always-loaded conventions file for each selected IDE.
func (o *InitOptions) Run(_ []string) error {
	if o.DryRun {
		fmt.Fprintln(o.Out, color.YellowString("=== DRY RUN — no files will be written ===\n"))
	}

	customCmds := DiscoverCustomChatCmds(o.ChatCmdsDir)
	commitMD, err := tpl.ReadFile("/ide/onex-commit.md")
	if err != nil {
		return fmt.Errorf("read embedded onex-commit.md template: %w", err)
	}
	reviewMD, err := tpl.ReadFile("/ide/onex-review.md")
	if err != nil {
		return fmt.Errorf("read embedded onex-review.md template: %w", err)
	}
	skillMD := buildSkillContent()

	for _, cfg := range o.selected {
		fmt.Fprintf(o.Out, "%s %s\n", color.CyanString("▸"), cfg.displayName)

		// 1. MCP config JSON
		mcpJSON, err := o.buildMCPConfig(customCmds)
		if err != nil {
			return fmt.Errorf("build MCP config for %s: %w", cfg.displayName, err)
		}
		if err := o.writeMCPConfig(o.mcpPath(cfg), mcpJSON); err != nil {
			return fmt.Errorf("write MCP config for %s: %w", cfg.displayName, err)
		}

		// 2. Prompt/Skill Markdown (the "harness" slash command)
		rulesMD := buildRulesContent(o.cmdFactory, customCmds)
		if err := o.writeFile(o.resolvePath(cfg, filepath.Join(cfg.commandsDir, "harness.md")), rulesMD); err != nil {
			return fmt.Errorf("write rules file for %s: %w", cfg.displayName, err)
		}

		// 3. Commit command (shared template, written to every IDE).
		if err := o.writeFile(o.resolvePath(cfg, filepath.Join(cfg.commandsDir, commitCmdName+".md")), commitMD); err != nil {
			return fmt.Errorf("write commit command for %s: %w", cfg.displayName, err)
		}

		// 4. Review command (shared template, written to every IDE).
		if err := o.writeFile(o.resolvePath(cfg, filepath.Join(cfg.commandsDir, reviewCmdName+".md")), reviewMD); err != nil {
			return fmt.Errorf("write review command for %s: %w", cfg.displayName, err)
		}

		// 5. Routing skill (conventions lookup; always-on knowledge).
		if err := o.writeFile(o.resolvePath(cfg, filepath.Join(cfg.skillsDir, skillName+".md")), skillMD); err != nil {
			return fmt.Errorf("write conventions skill for %s: %w", cfg.displayName, err)
		}

		// 6. Always-loaded conventions file (only when --conventions).
		if o.Conventions {
			if err := o.writeConventionsFile(cfg); err != nil {
				return fmt.Errorf("write conventions for %s: %w", cfg.displayName, err)
			}
		}
	}

	if !o.DryRun {
		fmt.Fprintf(o.Out, "\n%s IDE initialization complete.\n", color.GreenString("✓"))
		fmt.Fprintf(o.Out, "Restart your IDE for changes to take effect.\n")
	}
	return nil
}

// buildMCPConfig returns the MCP server config JSON for the selected transport.
// If any custom chat commands have mcp.enabled=true and OAIServer is set, an
// additional "oai-chat" MCP server entry is added pointing to oai-chat-apiserver.
func (o *InitOptions) buildMCPConfig(customCmds []customChatCmd) ([]byte, error) {
	type mcpServerEntry struct {
		Command string   `json:"command,omitempty"`
		Args    []string `json:"args,omitempty"`
		URL     string   `json:"url,omitempty"`
	}

	cfg := struct {
		MCPServers map[string]mcpServerEntry `json:"mcpServers"`
	}{
		MCPServers: make(map[string]mcpServerEntry),
	}

	switch o.Transport {
	case "stdio":
		cfg.MCPServers["harness"] = mcpServerEntry{
			Command: "harness",
			Args:    []string{"mcp"},
		}
	case "sse":
		cfg.MCPServers["harness"] = mcpServerEntry{
			URL: fmt.Sprintf("http://localhost%s/sse", o.Addr),
		}
	case "streamable-http":
		cfg.MCPServers["harness"] = mcpServerEntry{
			URL: fmt.Sprintf("http://localhost%s/mcp", o.Addr),
		}
	}

	// If oai-chat-apiserver URL is provided and there are MCP-enabled chat commands,
	// add an entry so the IDE can also call chat commands as MCP tools.
	if o.OAIServer != "" {
		for _, cmd := range customCmds {
			if cmd.MCPEnabled {
				cfg.MCPServers["oai-chat"] = mcpServerEntry{
					URL: strings.TrimRight(o.OAIServer, "/") + "/mcp",
				}
				break
			}
		}
	}

	return json.MarshalIndent(cfg, "", "  ")
}

// writeFile writes content to path. In dry-run mode it prints a preview instead.
// If the file already exists and --force is not set, it skips with a message.
func (o *InitOptions) writeFile(path string, content []byte) error {
	if o.DryRun {
		fmt.Fprintf(o.Out, "  %s %s\n", color.YellowString("→"), path)
		fmt.Fprintf(o.Out, "%s\n", color.WhiteString(string(content)))
		return nil
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}

	if _, err := os.Stat(path); err == nil && !o.Force {
		fmt.Fprintf(o.Out, "  %s %s (already exists, skipped)\n", color.YellowString("⊙"), path)
		return nil
	}

	if err := os.WriteFile(path, content, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	fmt.Fprintf(o.Out, "  %s %s\n", color.GreenString("✓"), path)
	return nil
}

// writeMCPConfig writes the generated MCP server config to path, merging it
// into any document already there. An overwrite would be destructive for these
// files: ~/.claude.json also holds Claude Code's own state, and users commonly
// keep additional servers in .mcp.json / mcp.json. Only the top-level
// "mcpServers" entries are upserted; everything else is preserved.
func (o *InitOptions) writeMCPConfig(path string, content []byte) error {
	if o.DryRun {
		fmt.Fprintf(o.Out, "  %s %s\n", color.YellowString("→"), path)
		fmt.Fprintf(o.Out, "%s\n", color.WhiteString(string(content)))
		return nil
	}

	merged, existed, err := mergeMCPConfig(path, content)
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	if err := os.WriteFile(path, merged, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	if existed {
		fmt.Fprintf(o.Out, "  %s %s (merged)\n", color.GreenString("✓"), path)
		return nil
	}
	fmt.Fprintf(o.Out, "  %s %s\n", color.GreenString("✓"), path)
	return nil
}

// mergeMCPConfig merges the "mcpServers" entries of content into the JSON
// document at path. Generated entries win over pre-existing ones with the same
// name; all other top-level keys are carried over untouched. When path does
// not exist (or is empty) content is returned as-is and existed is false.
func mergeMCPConfig(path string, content []byte) (merged []byte, existed bool, err error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return content, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", path, err)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return content, false, nil
	}

	var document map[string]json.RawMessage
	if err = json.Unmarshal(raw, &document); err != nil {
		return nil, true, fmt.Errorf("parse existing %s: %w", path, err)
	}

	var generated struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err = json.Unmarshal(content, &generated); err != nil {
		return nil, true, fmt.Errorf("parse generated MCP config: %w", err)
	}

	servers := make(map[string]json.RawMessage, len(generated.MCPServers))
	if prev, ok := document["mcpServers"]; ok {
		if err = json.Unmarshal(prev, &servers); err != nil {
			return nil, true, fmt.Errorf("parse existing mcpServers in %s: %w", path, err)
		}
	}
	maps.Copy(servers, generated.MCPServers)

	serversJSON, err := json.Marshal(servers)
	if err != nil {
		return nil, true, fmt.Errorf("marshal mcpServers: %w", err)
	}
	document["mcpServers"] = serversJSON

	merged, err = json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, true, fmt.Errorf("marshal merged config: %w", err)
	}
	return append(merged, '\n'), true, nil
}

// mcpToolInfo holds extracted metadata for a single MCP tool discovered by
// walking the cobra command tree.
type mcpToolInfo struct {
	Name        string // MCP tool name, e.g. "create_webserver"
	CommandPath string // full cobra path, e.g. "harness create webserver"
	Short       string // Short description from the cobra command
	Group       string // first-level parent command name, e.g. "create"
}

// DiscoverMCPTools walks the cobra command tree returned by cmdFactory and
// returns every command that would be registered as an MCP tool, grouped by
// its first-level parent command name.
//
// It mirrors the filtering performed by the MCP server:
//   - Commands with cobrax.AnnotationMCPTool: "false" are skipped
//   - Hidden and deprecated commands are skipped
//   - Non-runnable commands (no Run/RunE/PreRun/PreRunE) are skipped
//   - Built-in help/completion commands are skipped
//   - "harness mcp" and "harness upgrade" are skipped (same as MCP server)
//
// If cmdFactory is nil, returns nil.
func DiscoverMCPTools(cmdFactory func() *cobra.Command) map[string][]mcpToolInfo {
	if cmdFactory == nil {
		return nil
	}

	root := cmdFactory()
	groups := make(map[string][]mcpToolInfo)

	// excludedPaths mirrors cobrax.ExcludeCmdsContaining("harness mcp", "harness upgrade")
	excludedPaths := map[string]bool{
		root.Name() + " mcp":     true,
		root.Name() + " upgrade": true,
	}

	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, child := range cmd.Commands() {
			// Always recurse into children — a non-runnable parent (e.g. "create")
			// may have runnable leaf children (e.g. "create webserver").
			walk(child)

			// Skip if explicitly marked as not an MCP tool.
			if v, ok := child.Annotations[cobrax.AnnotationMCPTool]; ok && v == "false" {
				continue
			}

			// Apply cobrax cmdFilter equivalents.
			if child.Hidden || child.Deprecated != "" {
				continue
			}
			if child.Run == nil && child.RunE == nil && child.PreRun == nil && child.PreRunE == nil {
				continue
			}

			path := child.CommandPath()

			// Skip help/completion commands (same as cobrax cmdFilter).
			if strings.Contains(path, "help") || strings.Contains(path, "completion") {
				continue
			}

			// Skip MCP server excluded paths.
			if excludedPaths[path] {
				continue
			}

			// Derive MCP tool name: strip root name, replace spaces with underscores.
			// Mirrors cobrax.toolName() with the root command name as prefix.
			mcpName := mcpToolName(root.Name(), path)

			// Determine group: first-level parent after root.
			group := firstLevelGroup(root.Name(), path)

			groups[group] = append(groups[group], mcpToolInfo{
				Name:        mcpName,
				CommandPath: path,
				Short:       child.Short,
				Group:       group,
			})
		}
	}
	walk(root)

	return groups
}

// mcpToolName derives the MCP tool name from a cobra CommandPath.
// Mirrors the logic in cobrax.toolName(): strips the root command name,
// then replaces all remaining spaces with underscores.
// E.g., "harness create webserver" → "create_webserver".
func mcpToolName(rootName, path string) string {
	spaceIdx := strings.IndexByte(path, ' ')
	if spaceIdx == -1 {
		return rootName
	}
	rest := path[spaceIdx+1:] // strip root name
	return strings.ReplaceAll(rest, " ", "_")
}

// firstLevelGroup extracts the first-level parent group name from a cobra
// CommandPath. E.g., "harness create webserver" → "create".
func firstLevelGroup(rootName, path string) string {
	rest := path
	if spaceIdx := strings.IndexByte(path, ' '); spaceIdx != -1 {
		rest = path[spaceIdx+1:]
	}
	// Take first word after root.
	if spaceIdx := strings.IndexByte(rest, ' '); spaceIdx != -1 {
		return rest[:spaceIdx]
	}
	return rest
}

// DiscoverConventions returns the harness convention catalog (the single source
// of truth for convention metadata). It is kept as a thin wrapper so callers
// need not import the convention package directly; level grouping and title
// extraction are delegated to convention.Catalog().
func DiscoverConventions(_ func() *cobra.Command) []convention.Convention {
	return convention.Catalog()
}

// buildRulesContent returns the Prompt/Skill Markdown content describing
// harness's development skill system. It dynamically discovers MCP tools and
// convention subcommands by walking the cobra command tree, keeping the
// content in sync with the actual command set. customCmds (from
// DiscoverCustomChatCmds) are appended as a "Custom Chat Commands" section.
func buildRulesContent(cmdFactory func() *cobra.Command, customCmds []customChatCmd) []byte {
	var b strings.Builder

	// byUse indexes the convention catalog by subcommand name. It is used to
	// keep hand-curated examples (in the workflow and "when to use" sections)
	// free of stale references: if a convention is renamed or removed, its
	// example is silently dropped rather than emitted as a dead command.
	byUse := make(map[string]convention.Convention, len(convention.Catalog()))
	for _, c := range convention.Catalog() {
		byUse[c.Use] = c
	}

	// Static: header and introduction.
	b.WriteString(`# harness Development Skills

## What is harness

harness is the CLI scaffolding tool for the [OneX](https://github.com/onexstack/onex) technology stack. It generates production-ready Go projects and can add REST API resources, CLI commands, async jobs, or message queue consumers to existing projects. All generated code follows the OneX Clean Architecture pattern (Handler → Biz → Store).

`)

	// Dynamic: Available MCP Tools.
	b.WriteString("## Available MCP Tools\n\n")
	b.WriteString("Use `harness` MCP tools to accelerate development:\n\n")

	tools := DiscoverMCPTools(cmdFactory)

	// Group order and section titles.
	type groupSection struct {
		key   string
		title string
	}
	groupOrder := []groupSection{
		{"create", "### Project Scaffolding & Resource Generation"},
		{"convention", "### Development Standards"},
		{"rag", "### Knowledge Base Search"},
		{"semver", "### Release Management"},
	}

	seenGroups := make(map[string]bool)
	for _, gs := range groupOrder {
		list, ok := tools[gs.key]
		if !ok || len(list) == 0 {
			continue
		}
		b.WriteString(gs.title)
		b.WriteString("\n")
		for _, t := range list {
			fmt.Fprintf(&b, "- `%s` — %s\n", t.CommandPath, t.Short)
		}
		b.WriteString("\n")
		seenGroups[gs.key] = true
	}

	// Emit any remaining groups not in the predefined order, under a single
	// "Utility Commands" heading.
	var remaining []mcpToolInfo
	for group, list := range tools {
		if seenGroups[group] || len(list) == 0 {
			continue
		}
		remaining = append(remaining, list...)
	}
	if len(remaining) > 0 {
		b.WriteString("### Utility Commands\n")
		for _, t := range remaining {
			fmt.Fprintf(&b, "- `%s` — %s\n", t.CommandPath, t.Short)
		}
		b.WriteString("\n")
	}

	// Static: Development Workflow.
	tick := "```"
	b.WriteString("## Development Workflow\n\n")
	b.WriteString("A typical development flow with harness:\n\n")
	b.WriteString("**1. Scaffold the project**\n")
	b.WriteString(tick + "bash\n")
	b.WriteString("harness create webserver ./my-project --binary-name mb-apiserver --storage-type mysql --with-user\n")
	b.WriteString("harness create jobserver ./my-project --binary-name mb-jobserver --storage-type mysql\n")
	b.WriteString("harness create clitool ./my-project --binary-name mbctl\n")
	b.WriteString(tick + "\n\n")
	b.WriteString("**2. Generate resources**\n")
	b.WriteString(tick + "bash\n")
	b.WriteString("harness create api --kinds post,comment --binary-name mb-apiserver\n")
	b.WriteString("harness create job --kinds post --binary-name mb-jobserver\n")
	b.WriteString("harness create cmd --kinds post-manage,user-manage --binary-name mbctl\n")
	b.WriteString(tick + "\n\n")
	b.WriteString("**3. Develop with conventions**\n")
	b.WriteString(tick + "bash\n")
	b.WriteString("# Before writing code, consult the relevant conventions\n")
	// Hand-curated examples; dropped if the convention no longer exists.
	for _, use := range []string{"coding", "error-return", "logging", "rest-api", "architecture", "directory", "design-patterns"} {
		if _, ok := byUse[use]; ok {
			b.WriteString("harness convention " + use + "\n")
		}
	}
	b.WriteString(tick + "\n\n")
	b.WriteString("**4. Commit with conventional commits**\n")
	b.WriteString(tick + "bash\n")
	b.WriteString("# Follow the commit convention\n")
	b.WriteString("harness convention commit\n")
	b.WriteString("git commit -m \"feat(post): add post creation API\"\n")
	b.WriteString(tick + "\n\n")
	b.WriteString("**5. Release**\n")
	b.WriteString(tick + "bash\n")
	b.WriteString("harness semver tag      # Tag the release\n")
	b.WriteString("harness semver release  # Full release pipeline\n")
	b.WriteString(tick + "\n\n")

	// Dynamic: Key Conventions Reference (grouped by category, not level).
	b.WriteString("## Key Conventions Reference\n\n")
	b.WriteString("When developing with harness-generated projects, always follow these conventions.\n")
	b.WriteString("Use `harness convention <name>` to retrieve the full document.\n\n")

	// Pointer to the routing index instead of inlining the full table: the full
	// table is surfaced once in the `harness-conventions` skill and at runtime by
	// `harness convention overview`, so inlining a third copy here only drifts.
	b.WriteString("Run `harness convention overview` for the full convention index, or invoke the `harness-conventions` skill for a categorized routing table.\n\n")

	// Static: When to Use Each Tool.
	b.WriteString("## When to Use Each Tool\n\n")
	b.WriteString("| Scenario | Command |\n")
	b.WriteString("|----------|---------|\n")
	b.WriteString("| \"I need to create a new web API service\" | `harness create webserver` |\n")
	b.WriteString("| \"I need to add a new REST resource (e.g., orders)\" | `harness create api --kinds order` |\n")
	b.WriteString("| \"I need background job processing\" | `harness create jobserver` + `create job` |\n")
	b.WriteString("| \"I need a CLI admin tool\" | `harness create clitool` |\n")
	// Convention examples; dropped if the convention no longer exists.
	if _, ok := byUse["coding"]; ok {
		b.WriteString("| \"I need to check Go coding standards\" | `harness convention coding` |\n")
	}
	if _, ok := byUse["rest-api"]; ok {
		b.WriteString("| \"I need to design a REST API\" | `harness convention rest-api` |\n")
	}
	if _, ok := byUse["error-return"]; ok {
		b.WriteString("| \"I need the correct error response format\" | `harness convention error-return` |\n")
	}
	if _, ok := byUse["logging"]; ok {
		b.WriteString("| \"I need to know the logging rules\" | `harness convention logging` |\n")
	}
	if _, ok := byUse["design-patterns"]; ok {
		b.WriteString("| \"I need a structure for construction/concurrency/decoupling/resilience\" | `harness convention design-patterns` or `harness rag \"<scenario>\"` |\n")
	}
	b.WriteString("| \"I want to search all conventions at once\" | `harness rag \"my question\"` |\n")
	b.WriteString("| \"I need to release a new version\" | `harness semver tag` |\n\n")

	// Static: Architecture Pattern.
	b.WriteString("## OneX Architecture Pattern\n\n")
	b.WriteString("Generated projects follow **Clean Architecture** with three layers:\n\n")
	b.WriteString(tick + "\n")
	b.WriteString("┌─────────────────────────────────┐\n")
	b.WriteString("│  Handler Layer (HTTP/gRPC)       │  ← Request parsing, response formatting\n")
	b.WriteString("│  internal/<app>/handler/         │\n")
	b.WriteString("├─────────────────────────────────┤\n")
	b.WriteString("│  Biz Layer (Business Logic)      │  ← Core domain logic, workflows\n")
	b.WriteString("│  internal/<app>/biz/v1/          │\n")
	b.WriteString("├─────────────────────────────────┤\n")
	b.WriteString("│  Store Layer (Data Access)       │  ← Database operations, caching\n")
	b.WriteString("│  internal/<app>/store/           │\n")
	b.WriteString("└─────────────────────────────────┘\n")
	b.WriteString(tick + "\n\n")
	b.WriteString("**Key principles:**\n")
	b.WriteString("- Inner layers never depend on outer layers\n")
	b.WriteString("- All interfaces defined at the biz layer, implemented at the store layer\n")
	b.WriteString("- Dependency injection via Google Wire\n")
	b.WriteString("- Models live in `internal/<app>/model/`\n")
	b.WriteString("- Proto definitions in `pkg/api/<app>/v1/`\n\n")
	b.WriteString("**Adding a new resource (e.g., \"order\"):**\n")
	b.WriteString(tick + "bash\n")
	b.WriteString("harness create api --kinds order --binary-name mb-apiserver\n")
	b.WriteString(tick + "\n")
	b.WriteString("This generates: proto, handler, validation, conversion, store, biz, model, and errno files — all wired together automatically.\n\n")

	// PRD-Driven Autonomous Development section.
	b.WriteString("## PRD-Driven Autonomous Development\n\n")
	b.WriteString("Execute a Product Requirements Document (PRD) autonomously from start to finish:\n\n")
	b.WriteString(tick + "bash\n")
	b.WriteString("# Create a complete PRD workspace\n")
	b.WriteString("harness prd init ./my-project --name \"Blog API\"\n\n")
	b.WriteString("# After filling in user stories, run the autonomous execution loop\n")
	b.WriteString("harness prd run ./my-project/prd.md\n")
	b.WriteString(tick + "\n\n")
	b.WriteString("`prd run` spawns a Claude Code agent for each story in sequence:\n")
	b.WriteString("- Each iteration has a fresh context window but inherits learnings\n")
	b.WriteString("- Automatic crash retry (3x with backoff) + watchdog timeout\n")
	b.WriteString("- Breakpoint resume: re-run the same command after interruption\n")
	b.WriteString("- Story-level Workflow tracking: 5-step checkboxes per story\n")
	b.WriteString("- Final report with story summary, patterns, and retry stats\n\n")
	b.WriteString("Manual control tools (for debugging or step-by-step execution):\n")
	b.WriteString("- `harness prd status <prd.md>` — overall completion status\n")
	b.WriteString("- `harness prd next <prd.md> --with-context` — next story + patterns\n")
	b.WriteString("- `harness prd step <prd.md> --story ID` — read workflow steps\n")
	b.WriteString("- `harness prd step <prd.md> --story ID --done N` — mark step done\n")
	b.WriteString("- `harness prd verify <prd.md> --story ID` — run quality checks\n")
	b.WriteString("- `harness prd retry <prd.md> --story ID` — reset for retry\n")
	b.WriteString("- `harness prd report <prd.md>` — generate final report\n")

	// Dynamic: Custom Chat Commands (from .harness/commands/).
	if len(customCmds) > 0 {
		b.WriteString("\n## Custom Chat Commands\n\n")
		b.WriteString("These commands are available in the `harness chat` TUI and via `oai-chat-apiserver`.\n")
		b.WriteString("Invoke them with a leading `/` in the chat interface.\n\n")
		b.WriteString("| Command | Description | MCP Tool |\n")
		b.WriteString("|---------|-------------|----------|\n")
		for _, cmd := range customCmds {
			mcpMark := ""
			if cmd.MCPEnabled {
				mcpMark = "✓"
			}
			fmt.Fprintf(&b, "| `/%s` | %s | %s |\n", cmd.Name, cmd.Short, mcpMark)
		}
		b.WriteString("\n")
		b.WriteString("To update this list, edit the `.meta.yaml` files in `.harness/commands/` ")
		b.WriteString("and re-run `harness ide init --force`.\n")

		// Emit per-command parameter tables for MCP-enabled commands that have flags.
		var hasMCPWithFlags bool
		for _, cmd := range customCmds {
			if cmd.MCPEnabled && len(cmd.Flags) > 0 {
				hasMCPWithFlags = true
				break
			}
		}
		if hasMCPWithFlags {
			b.WriteString("\n### MCP Tool Parameter Reference\n\n")
			b.WriteString("The following MCP-enabled commands expose structured parameters:\n\n")
			for _, cmd := range customCmds {
				if !cmd.MCPEnabled || len(cmd.Flags) == 0 {
					continue
				}
				fmt.Fprintf(&b, "#### `%s`\n\n", cmd.Name)
				if cmd.Description != "" {
					fmt.Fprintf(&b, "%s\n\n", cmd.Description)
				}
				b.WriteString("| Parameter | Type | Default | Description |\n")
				b.WriteString("|-----------|------|---------|-------------|\n")
				for _, f := range cmd.Flags {
					name := "--" + f.Name
					if f.Short != "" {
						name = "-" + f.Short + ", " + name
					}
					def := f.Default
					if def == "" {
						def = "—"
					}
					fmt.Fprintf(&b, "| `%s` | `%s` | `%s` | %s |\n", name, f.Type, def, f.Description)
				}
				b.WriteString("\n")
			}
		}
	}

	return []byte(b.String())
}
