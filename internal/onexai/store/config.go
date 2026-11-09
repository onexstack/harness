// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

// Config is the persistent chat client configuration.
type Config struct {
	Server      string
	Backend     string
	ChatCmdsDir string
}

// configKeys maps Config fields to their app_config KV keys.
var configKeys = []struct {
	key   string
	get   func(*Config) string
	apply func(*Config, string)
}{
	{"server", func(c *Config) string { return c.Server }, func(c *Config, v string) { c.Server = v }},
	{"backend", func(c *Config) string { return c.Backend }, func(c *Config, v string) { c.Backend = v }},
	{"chat_cmds_dir", func(c *Config) string { return c.ChatCmdsDir }, func(c *Config, v string) { c.ChatCmdsDir = v }},
}

// GetConfig reads the app config. Missing keys yield zero values; a store with
// no config rows returns an empty Config (not an error).
func (s *Store) GetConfig() (*Config, error) {
	cfg := &Config{}
	if s == nil {
		return cfg, nil
	}
	for _, k := range configKeys {
		var v string
		err := s.db.QueryRow(`SELECT value FROM app_config WHERE key = ?`, k.key).Scan(&v)
		if err != nil {
			continue // absent key: keep zero value
		}
		k.apply(cfg, v)
	}
	return cfg, nil
}

// PutConfig writes the app config as individual KV rows.
func (s *Store) PutConfig(cfg *Config) error {
	if s == nil {
		return nil
	}
	for _, k := range configKeys {
		if _, err := s.db.Exec(`INSERT INTO app_config (key, value) VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
			k.key, k.get(cfg)); err != nil {
			return err
		}
	}
	return nil
}
