package ide_test

import (
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	cmdide "code.feizaonet.com/ai/harness/internal/harness/cmd/ide"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/util/options"
	"k8s.io/cli-runtime/pkg/genericiooptions"
)

// dummyCmdFactory returns a minimal cobra command tree for tests.
func dummyCmdFactory() *cobra.Command {
	return &cobra.Command{Use: "harness"}
}

func TestIDECommandStructure(t *testing.T) {
	ioStreams := genericiooptions.IOStreams{}
	opts := options.NewOptions()
	f := cmdutil.NewFactory(opts)

	cmd := cmdide.NewCmdIDE(f, ioStreams, dummyCmdFactory)
	if cmd == nil {
		t.Fatal("NewCmdIDE returned nil")
	}
	if cmd.Use != "ide [command]" {
		t.Errorf("expected Use 'ide [command]', got %q", cmd.Use)
	}

	// Check that init subcommand is registered
	subs := cmd.Commands()
	if len(subs) != 1 {
		t.Fatalf("expected 1 subcommand, got %d", len(subs))
	}
	if subs[0].Name() != "init" {
		t.Errorf("expected subcommand 'init', got %q", subs[0].Name())
	}
}

func TestInitCommandFlags(t *testing.T) {
	ioStreams := genericiooptions.IOStreams{}
	opts := options.NewOptions()
	f := cmdutil.NewFactory(opts)

	cmd := cmdide.NewCmdInit(f, ioStreams, dummyCmdFactory)
	if cmd == nil {
		t.Fatal("NewCmdInit returned nil")
	}

	// Verify flags are registered
	flags := []string{"ide", "transport", "addr", "force", "dry-run", "global", "conventions"}
	for _, name := range flags {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("expected flag --%s to be registered", name)
		}
	}
}

func TestIDEConfigMapping(t *testing.T) {
	ioStreams := genericiooptions.IOStreams{}
	opts := options.NewOptions()
	f := cmdutil.NewFactory(opts)

	cmd := cmdide.NewCmdInit(f, ioStreams, dummyCmdFactory)

	// Test --ide flag default
	ideFlag := cmd.Flags().Lookup("ide")
	if ideFlag == nil {
		t.Fatal("--ide flag not found")
	}
	if ideFlag.DefValue != "all" {
		t.Errorf("expected default 'all', got %q", ideFlag.DefValue)
	}
}

func TestDiscoverMCPTools_FiltersHiddenAndNonRunnable(t *testing.T) {
	// Build a command tree with various tool types.
	root := &cobra.Command{Use: "harness"}
	create := &cobra.Command{Use: "create", Short: "Create resources"}
	ws := &cobra.Command{
		Use:   "webserver",
		Short: "Create a REST API backend",
		Run:   func(cmd *cobra.Command, args []string) {},
	}
	api := &cobra.Command{
		Use:   "api",
		Short: "Add REST API resources",
		RunE:  func(cmd *cobra.Command, args []string) error { return nil },
	}
	hidden := &cobra.Command{
		Use:    "internal",
		Short:  "Internal command",
		Hidden: true,
		Run:    func(cmd *cobra.Command, args []string) {},
	}
	create.AddCommand(ws, api, hidden)
	root.AddCommand(create)

	rag := &cobra.Command{
		Use:   "rag",
		Short: "Search the knowledge base",
		Run:   func(cmd *cobra.Command, args []string) {},
	}
	root.AddCommand(rag)

	factory := func() *cobra.Command { return root }

	groups := cmdide.DiscoverMCPTools(factory)

	if groups == nil {
		t.Fatal("expected non-nil groups")
	}

	// "create" group should have webserver and api, but not hidden.
	createGroup := groups["create"]
	if len(createGroup) != 2 {
		t.Fatalf("expected 2 tools in 'create' group, got %d", len(createGroup))
	}

	// Verify tool names follow MCP naming convention.
	toolNames := make(map[string]bool)
	for _, tool := range createGroup {
		toolNames[tool.Name] = true
	}
	if !toolNames["create_webserver"] {
		t.Errorf("expected tool 'create_webserver' in create group, got %v", createGroup)
	}
	if !toolNames["create_api"] {
		t.Errorf("expected tool 'create_api' in create group, got %v", createGroup)
	}

	// "rag" group should have one tool.
	ragGroup := groups["rag"]
	if len(ragGroup) != 1 {
		t.Fatalf("expected 1 tool in 'rag' group, got %d", len(ragGroup))
	}
	if ragGroup[0].Name != "rag" {
		t.Errorf("expected tool name 'rag', got %q", ragGroup[0].Name)
	}
}

func TestDiscoverMCPTools_ExcludesAnnotatedTools(t *testing.T) {
	root := &cobra.Command{Use: "harness"}
	ide := &cobra.Command{
		Use:   "ide",
		Short: "IDE configuration",
		Run:   func(cmd *cobra.Command, args []string) {},
		Annotations: map[string]string{
			"cobrax.mcp.tool": "false",
		},
	}
	init := &cobra.Command{
		Use:   "init",
		Short: "Initialize IDE config",
		Run:   func(cmd *cobra.Command, args []string) {},
		Annotations: map[string]string{
			"cobrax.mcp.tool": "false",
		},
	}
	ide.AddCommand(init)
	root.AddCommand(ide)

	factory := func() *cobra.Command { return root }

	groups := cmdide.DiscoverMCPTools(factory)
	if groups == nil {
		t.Fatal("expected non-nil groups")
	}

	// Both "ide" and "ide init" should be excluded because both have
	// AnnotationMCPTool: "false".
	for _, list := range groups {
		for _, tool := range list {
			if tool.CommandPath == "harness ide" || tool.CommandPath == "harness ide init" {
				t.Errorf("expected 'ide' commands to be excluded due to annotation, but found %q", tool.CommandPath)
			}
		}
	}
}

func TestDiscoverConventions(t *testing.T) {
	// DiscoverConventions now delegates to convention.Catalog(); verify it
	// returns the expected built-in conventions with correct groups and titles.
	convs := cmdide.DiscoverConventions(nil)
	if len(convs) == 0 {
		t.Fatal("expected non-empty convention catalog")
	}

	groupMap := make(map[string]string)
	titleMap := make(map[string]string)
	for _, c := range convs {
		groupMap[c.Use] = c.Group
		titleMap[c.Use] = c.Title
	}

	if groupMap["error-return"] != "API & Error Handling" {
		t.Errorf("expected 'error-return' in API & Error Handling, got %q", groupMap["error-return"])
	}
	if groupMap["coding"] != "Coding Standards" {
		t.Errorf("expected 'coding' in Coding Standards, got %q", groupMap["coding"])
	}
	if titleMap["coding"] != "Go Coding Standard" {
		t.Errorf("expected title 'Go Coding Standard', got %q", titleMap["coding"])
	}
	if titleMap["error-return"] != "Error Return Conventions" {
		t.Errorf("expected title 'Error Return Conventions', got %q", titleMap["error-return"])
	}
}

func TestUpsertMarkedBlock_Idempotent(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/CLAUDE.md"

	// First write: file does not exist → creates with block.
	content, err := cmdide.UpsertMarkedBlock(path, "# conventions\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}

	// Add user content around the block.
	user := "# My Project\n\nSome user rules.\n"
	raw, _ := os.ReadFile(path)
	merged := user + string(raw)
	if err := os.WriteFile(path, []byte(merged), 0o644); err != nil {
		t.Fatal(err)
	}

	// Second upsert with different content should replace the block, keep user content.
	content2, err := cmdide.UpsertMarkedBlock(path, "# NEW conventions\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	final := string(content2)

	if !strings.Contains(final, "# My Project") {
		t.Errorf("expected user content preserved, got:\n%s", final)
	}
	if !strings.Contains(final, "# NEW conventions") {
		t.Errorf("expected new block content, got:\n%s", final)
	}
	if strings.Count(final, "BEGIN harness-conventions") != 1 {
		t.Errorf("expected exactly one marker block, got %d", strings.Count(final, "BEGIN harness-conventions"))
	}
}
