// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package ide

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// customChatCmd holds metadata for one custom `.harness/commands/` binary.
type customChatCmd struct {
	Name        string // "deploy", "status", …
	Short       string // from .meta.yaml description, or first line of --help
	Description string // full description from --help
	MCPEnabled  bool
	ReadOnly    bool
	BinPath     string
	Flags       []FlagDef // parsed from --help output
}

// FlagDef holds metadata for one CLI flag extracted from --help output.
type FlagDef struct {
	Name        string // long flag name without leading "--"
	Short       string // single-char shorthand without leading "-", may be empty
	Type        string // "string", "int", "bool", "stringSlice", …
	Default     string // default value string, may be empty
	Description string // flag description text
}

// customMetaYAML mirrors the `.meta.yaml` schema.
type customMetaYAML struct {
	Description string `yaml:"description"`
	Group       string `yaml:"group"`
	MCP         struct {
		Enabled     bool   `yaml:"enabled"`
		Description string `yaml:"description"`
		ReadOnly    bool   `yaml:"read_only"`
	} `yaml:"mcp"`
}

// DiscoverCustomChatCmds scans dir for harness-* executables alongside their
// optional .meta.yaml files. Returns metadata for every discovered command;
// the MCPEnabled flag reflects the .meta.yaml mcp.enabled field.
func DiscoverCustomChatCmds(dir string) []customChatCmd {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var cmds []customChatCmd
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "harness-") || strings.HasSuffix(name, ".meta.yaml") {
			continue
		}
		info, _ := e.Info()
		if info == nil || info.Mode()&0o111 == 0 {
			continue
		}

		cmdName := strings.TrimPrefix(name, "harness-")
		cmdName = strings.TrimSuffix(cmdName, ".sh")
		binPath := filepath.Join(dir, name)

		meta := loadCustomMeta(binPath)

		short := meta.Description
		if short == "" {
			short = extractShortFromHelp(binPath)
		}
		mcpDesc := meta.MCP.Description
		if mcpDesc == "" {
			mcpDesc = short
		}

		var flags []FlagDef
		if meta.MCP.Enabled {
			flags = parseFlagsFromHelp(binPath)
		}

		cmds = append(cmds, customChatCmd{
			Name:        cmdName,
			Short:       short,
			Description: mcpDesc,
			MCPEnabled:  meta.MCP.Enabled,
			ReadOnly:    meta.MCP.ReadOnly,
			BinPath:     binPath,
			Flags:       flags,
		})
	}
	return cmds
}

func loadCustomMeta(binPath string) customMetaYAML {
	var m customMetaYAML
	raw, err := os.ReadFile(binPath + ".meta.yaml")
	if err != nil {
		return m
	}
	_ = yaml.Unmarshal(raw, &m)
	return m
}

// extractShortFromHelp runs `<binary> --help` and returns the first non-empty
// line after the "Usage:" line, or the first content line if Usage is absent.
func extractShortFromHelp(binPath string) string {
	out, err := exec.Command(binPath, "--help").Output()
	if err != nil {
		// Try -h as fallback.
		out, err = exec.Command(binPath, "-h").Output()
		if err != nil {
			return "Custom command"
		}
	}
	lines := strings.Split(string(bytes.TrimSpace(out)), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Usage:") ||
			strings.HasPrefix(line, "Flags:") ||
			strings.HasPrefix(line, "Options:") {
			continue
		}
		return line
	}
	return "Custom command"
}

// reFlagLine matches pflag/cobra --help flag lines in these forms:
//
//	-s, --name type    Description  (default "val")
//	    --name type    Description  (default val)
//	    --name         Description          (bool, no type token)
//
// Groups: [1]=short, [2]=long, [3]=type (may be ""), [4]=description, [5]=default (may be "")
var reFlagLine = regexp.MustCompile(
	`^\s{1,8}(?:-(\w),\s+)?--(\S+?)(?:\s+(string|int|int\d*|uint\d*|float\d*|bool|duration|stringSlice|stringArray|intSlice))?\s{2,}(.+?)(?:\s+\(default\s+"?([^")\s]+)"?\))?$`,
)

// parseFlagsFromHelp runs `<binary> --help`, locates the "Flags:" section, and
// returns one FlagDef per flag it can parse. Unknown or malformed flag lines are
// silently skipped. Returns nil when the binary cannot be executed.
func parseFlagsFromHelp(binPath string) []FlagDef {
	out, err := exec.Command(binPath, "--help").Output()
	if err != nil {
		out, err = exec.Command(binPath, "-h").Output()
		if err != nil {
			return nil
		}
	}
	lines := strings.Split(string(out), "\n")

	// Find the "Flags:" or "Options:" section header.
	inFlags := false
	var flags []FlagDef
	for _, raw := range lines {
		trimmed := strings.TrimRight(raw, " \t\r")

		// Section header detection.
		lower := strings.ToLower(strings.TrimSpace(trimmed))
		if lower == "flags:" || lower == "options:" || lower == "global flags:" {
			inFlags = true
			continue
		}
		// A non-indented non-empty line after flags started means a new section.
		if inFlags && len(trimmed) > 0 && trimmed[0] != ' ' && trimmed[0] != '\t' {
			inFlags = false
		}
		if !inFlags {
			continue
		}

		m := reFlagLine.FindStringSubmatch(trimmed)
		if m == nil {
			continue
		}
		short, name, typ, desc, def := m[1], m[2], m[3], strings.TrimSpace(m[4]), m[5]
		if typ == "" {
			// No explicit type token — check if it looks like a bool from the description.
			typ = "bool"
		}
		// Skip cobra's built-in help flag.
		if name == "help" {
			continue
		}
		flags = append(flags, FlagDef{
			Name:        name,
			Short:       short,
			Type:        typ,
			Default:     def,
			Description: desc,
		})
	}
	return flags
}
