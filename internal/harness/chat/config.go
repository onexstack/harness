// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package chat

import (
	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// Config is the persistent client configuration stored in the local SQLite store.
type Config struct {
	// Server is the default oai-chat-apiserver URL.
	Server string `yaml:"server"`
	// Backend selects the IM backend: "lark".
	Backend string `yaml:"backend"`
	// ChatCmdsDir is the path to the local .harness/commands/ directory.
	ChatCmdsDir string `yaml:"chat_cmds_dir"`
}

// LoadConfig reads the client config from the local SQLite store. Returns an
// empty Config (not an error) when no config has been persisted.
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
