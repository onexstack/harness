// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package chat

import (
	"os"
	"path/filepath"

	"code.feizaonet.com/ai/harness/internal/onexai/store"
	"gopkg.in/yaml.v3"
)

const configFile = ".onexai/onexai.yaml"

// Config is the persistent client configuration stored in ~/.onexai/onexai.yaml.
type Config struct {
	// Server is the default oai-chat-apiserver URL.
	Server string `yaml:"server"`
	// Backend selects the IM backend: "lark".
	Backend string `yaml:"backend"`
	// ChatCmdsDir is the path to the local .onexai/commands/ directory.
	ChatCmdsDir string `yaml:"chat_cmds_dir"`
}

// LoadConfig reads the client config from the local SQLite store. Returns an
// empty Config (not an error) when no config has been persisted, migrating any
// legacy ~/.onexai/onexai.yaml file on first read.
func LoadConfig() (*Config, error) {
	path, err := store.DefaultPath()
	if err != nil {
		return &Config{}, nil
	}
	st, err := store.Open(path)
	if err != nil {
		return &Config{}, nil
	}
	defer st.Close()

	cfg, err := st.GetConfig()
	if err != nil {
		return nil, err
	}
	if cfg.Server != "" || cfg.Backend != "" || cfg.ChatCmdsDir != "" {
		return toChatConfig(cfg), nil
	}

	// Legacy migration from ~/.onexai/onexai.yaml.
	if legacy, lerr := loadLegacyConfig(); lerr == nil {
		_ = st.PutConfig(&store.Config{
			Server:      legacy.Server,
			Backend:     legacy.Backend,
			ChatCmdsDir: legacy.ChatCmdsDir,
		})
		return legacy, nil
	}
	return toChatConfig(cfg), nil
}

// SaveConfig writes cfg to the local SQLite store.
func SaveConfig(cfg *Config) error {
	path, err := store.DefaultPath()
	if err != nil {
		return err
	}
	st, err := store.Open(path)
	if err != nil {
		return err
	}
	defer st.Close()

	return st.PutConfig(&store.Config{
		Server:      cfg.Server,
		Backend:     cfg.Backend,
		ChatCmdsDir: cfg.ChatCmdsDir,
	})
}

// toChatConfig converts a store.Config into the chat Config.
func toChatConfig(c *store.Config) *Config {
	return &Config{
		Server:      c.Server,
		Backend:     c.Backend,
		ChatCmdsDir: c.ChatCmdsDir,
	}
}

// loadLegacyConfig reads the old ~/.onexai/onexai.yaml file (migration only).
func loadLegacyConfig() (*Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(home, configFile))
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
