package ide

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestMCPPath pins down where each IDE expects its MCP config. Claude Code is
// the important one: it reads project-scope servers from .mcp.json and
// user-scope servers from ~/.claude.json, never from settings*.json.
func TestMCPPath(t *testing.T) {
	tests := []struct {
		name     string
		ide      string
		global   bool
		homeDir  string
		expected string
	}{
		{name: "claude project", ide: "claude", expected: ".mcp.json"},
		{name: "claude global", ide: "claude", global: true, homeDir: "/home/u", expected: "/home/u/.claude.json"},
		{name: "cursor project", ide: "cursor", expected: ".cursor/mcp.json"},
		{name: "cursor global", ide: "cursor", global: true, homeDir: "/home/u", expected: "/home/u/.cursor/mcp.json"},
		{name: "crush project", ide: "crush", expected: ".crush/mcp.json"},
		{name: "opencode global", ide: "opencode", global: true, homeDir: "/home/u",
			expected: "/home/u/.config/opencode/mcp.json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := &InitOptions{Global: tt.global, homeDir: tt.homeDir}
			var cfg ideConfig
			for _, c := range ideConfigs {
				if c.name == tt.ide {
					cfg = c
				}
			}
			if cfg.name == "" {
				t.Fatalf("unknown ide %q", tt.ide)
			}
			if got := o.mcpPath(cfg); filepath.ToSlash(got) != tt.expected {
				t.Errorf("mcpPath(%s, global=%v) = %q, want %q", tt.ide, tt.global, got, tt.expected)
			}
		})
	}
}

// TestMergeMCPConfig preserves unrelated keys and hand-registered servers while
// upserting the generated ones.
func TestMergeMCPConfig(t *testing.T) {
	dir := t.TempDir()
	existing := `{
  "numStartups": 42,
  "mcpServers": {
    "mine": {"command": "other", "args": ["serve"]},
    "harness": {"command": "stale"}
  }
}`
	content := []byte(`{"mcpServers":{"harness":{"command":"harness","args":["mcp"]}}}`)
	path := filepath.Join(dir, ".claude.json")
	if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	merged, existed, err := mergeMCPConfig(path, content)
	if err != nil {
		t.Fatalf("mergeMCPConfig returned error: %v", err)
	}
	if !existed {
		t.Error("expected existed=true for an existing file")
	}

	var got struct {
		NumStartups int `json:"numStartups"`
		MCPServers  map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatalf("merged output is not valid JSON: %v", err)
	}

	if got.NumStartups != 42 {
		t.Errorf("unrelated key lost: numStartups = %d, want 42", got.NumStartups)
	}
	if _, ok := got.MCPServers["mine"]; !ok {
		t.Error("hand-registered server \"mine\" was dropped")
	}
	if got.MCPServers["harness"].Command != "harness" {
		t.Errorf("generated entry did not win: %+v", got.MCPServers["harness"])
	}
	if len(got.MCPServers["harness"].Args) != 1 || got.MCPServers["harness"].Args[0] != "mcp" {
		t.Errorf("generated args not merged: %+v", got.MCPServers["harness"])
	}
}

// TestMergeMCPConfig_NewFile verifies a missing or empty file is written as-is.
func TestMergeMCPConfig_NewFile(t *testing.T) {
	content := []byte(`{"mcpServers":{"harness":{"command":"harness","args":["mcp"]}}}`)

	path := filepath.Join(t.TempDir(), ".mcp.json")
	merged, existed, err := mergeMCPConfig(path, content)
	if err != nil {
		t.Fatalf("missing file: %v", err)
	}
	if existed || string(merged) != string(content) {
		t.Errorf("missing file: existed=%v merged=%s", existed, merged)
	}

	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	merged, existed, err = mergeMCPConfig(path, content)
	if err != nil {
		t.Fatalf("empty file: %v", err)
	}
	if existed || string(merged) != string(content) {
		t.Errorf("empty file: existed=%v merged=%s", existed, merged)
	}
}

// TestMergeMCPConfig_InvalidJSON refuses to clobber a broken config file.
func TestMergeMCPConfig_InvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".mcp.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, _, err := mergeMCPConfig(path, []byte(`{"mcpServers":{}}`)); err == nil {
		t.Fatal("expected an error for an unparseable existing config")
	}
}
