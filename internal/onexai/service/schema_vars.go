// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// The syntax is deliberately the shell's and deliberately not the shell's:
// ${VAR}, ${VAR:-default} and $$ for a literal dollar, with $VAR accepted
// because everybody writes it. What is missing is the part that makes shell
// substitution dangerous — there is no command substitution, no arithmetic, no
// quoting rules — because the text being expanded comes from a file in a
// checkout, and a checkout is a thing people clone and run.

// expansionFor builds what ${VAR} is expanded against.
//
// # The order, and why it is this one
//
// A .env file is the repository's own statement of what the variables are for
// this project; the machine's environment is what the person running it has
// decided; the catalog's own `environment:` block is what the project says
// about itself. Later wins, which puts the machine over the file — the usual
// arrangement, and the one that lets somebody debug a checkout without editing
// it.
func expansionFor(merged map[string]any, repo string) func(string) (string, bool) {
	vars := map[string]string{}

	// Files first, in the order they are listed, so a later one can correct an
	// earlier one.
	for _, path := range stringList(merged["env_file"]) {
		loadDotEnvInto(vars, path, repo)
	}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			vars[k] = v
		}
	}
	for k, v := range stringMap(merged["environment"]) {
		vars[k] = v
	}

	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

// ProcessEnvFileValues reads the KEY=VALUE files one process names, later files
// winning.
//
// Paths resolve against the checkout, like the project-level list, so a process
// and its project agree about what `.env` means.
func (c *Config) ProcessEnvFileValues(p *Process) map[string]string {
	if p == nil || len(p.EnvFile) == 0 {
		return nil
	}
	vars := map[string]string{}
	for _, path := range p.EnvFile {
		loadDotEnvInto(vars, path, c.RepoRoot())
	}
	return vars
}

// ProjectEnv is the project-level half of a process's environment: the values a
// `.env` supplied, then `environment:`, then whatever `env_cmds` computed.
//
// # Why in that order
//
// Each step is a more deliberate statement than the one before it. A `.env` is
// the file a checkout carries; `environment:` is what the catalog says about
// this project; an `env_cmds` entry exists precisely because the value could
// not be written down. So the later ones win, and a process's own `env` wins
// over all of it — which is where ProcessEnv and the engine's environ() pick
// the stack up.
//
// It is deliberately not the same precedence `${VAR}` expansion uses, where the
// machine's environment beats the `.env`. Those answer different questions:
// expansion asks what text a value stands for (and a person overriding one for
// a single command is a normal thing to want), while this asks what the service
// sees (and the project's own declaration should hold).
func (c *Config) ProjectEnv() map[string]string {
	if len(c.EnvFile) == 0 && len(c.Environment) == 0 && len(c.envCmdValues) == 0 {
		return nil
	}
	env := make(map[string]string, len(c.Environment)+len(c.envCmdValues)+8)
	for _, path := range c.EnvFile {
		loadDotEnvInto(env, path, c.RepoRoot())
	}
	maps.Copy(env, c.Environment)
	maps.Copy(env, c.envCmdValues)
	return env
}

// ProcessEnv is the whole project-side environment one process is launched
// with: the project's half, then the process's own file, then its own values.
// Each step is more specific than the last, and the machine's environment is
// below all of it — Launch appends these to it.
//
// It exists so that the one-shot path and the supervisor build an environment
// the same way. They are two implementations of one catalog, and a service that
// saw different variables depending on which verb started it would make the
// catalog mean two things.
func (c *Config) ProcessEnv(p *Process) map[string]string {
	if p == nil {
		return c.ProjectEnv()
	}
	// The three things that may be added are all optional, and the common
	// process has none of them — so the nothing-to-do case is decided by asking
	// all three, and not by asking two of them and returning early.
	own := c.ProcessEnvFileValues(p)
	num, total, replica := ReplicaVars(p)
	if len(own) == 0 && len(p.Env) == 0 && !replica {
		return c.ProjectEnv()
	}
	env := c.ProjectEnv()
	if env == nil {
		env = make(map[string]string, len(own)+len(p.Env)+2)
	}
	maps.Copy(env, own)
	maps.Copy(env, p.Env)
	// Which copy this is goes on last, for the same reason the process's own
	// variables do: it is a fact about the run rather than a preference, and a
	// catalog that disagreed with it would be describing a different process.
	if replica {
		env[replicaNumEnv] = strconv.Itoa(num)
		env[replicasEnv] = strconv.Itoa(total)
	}
	return env
}

// RunEnv is what a process is told about the run it is part of, as opposed to
// the project it belongs to: which of several identical processes this is,
// which checkout it was started from, and which labels it carries.
//
// It is separate from ProcessEnv because a catalog cannot know any of it — the
// namespace is which checkout this is, and that is the caller's fact rather than
// the file's. Both ways of starting a service call it, so that a service sees
// the same variables whichever verb started it.
func RunEnv(name, namespace string, group []string) map[string]string {
	env := map[string]string{
		"ONEX_PROC_NAME": name,
		"ONEX_NAMESPACE": namespace,
	}
	if len(group) > 0 {
		env["ONEX_GROUP"] = strings.Join(group, ",")
	}
	return env
}

// loadDotEnvInto reads a file of KEY=VALUE lines into vars.
//
// A file that is not there is not an error: `env_file: [.env]` is in the
// built-in defaults, and every checkout that has not written one would
// otherwise fail to load.
func loadDotEnvInto(vars map[string]string, path, repo string) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(repo, path)
	}
	loaded, err := godotenv.Read(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		return
	}
	for k, v := range loaded {
		vars[k] = v
	}
}

// expandAll walks a decoded YAML tree and expands every string in it.
//
// The walk is over values rather than over the text, so a key is never
// expanded: a variable that named a process would make `compose ls` list something
// that depends on the machine's environment, and every error message that
// wanted to say which process it was about would have to say which environment
// it was read in.
func expandAll(v any, look func(string) (string, bool)) any {
	switch t := v.(type) {
	case string:
		return expand(t, look)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = expandAll(val, look)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = expandAll(val, look)
		}
		return out
	default:
		return v
	}
}

// expand is the substitution itself.
func expand(s string, look func(string) (string, bool)) string {
	if !strings.ContainsRune(s, '$') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != '$' || i+1 >= len(s) {
			b.WriteByte(s[i])
			i++
			continue
		}
		switch {
		case s[i+1] == '$':
			// An escape, so that a string that means to contain ${...} can.
			b.WriteByte('$')
			i += 2
		case s[i+1] == '{':
			end := strings.IndexByte(s[i+2:], '}')
			if end < 0 {
				// Unterminated: left alone rather than guessed at, because the
				// alternative is eating the rest of the value.
				b.WriteByte(s[i])
				i++
				continue
			}
			name, def, hasDefault := strings.Cut(s[i+2:i+2+end], ":-")
			if v, ok := look(name); ok {
				b.WriteString(v)
			} else if hasDefault {
				b.WriteString(def)
			}
			// An unset variable with no default expands to nothing, which is
			// what the shell does and what a catalog writing ${HOME} in an
			// argument expects.
			i += 2 + end + 1
		default:
			j := i + 1
			for j < len(s) && isNameByte(s[j]) {
				j++
			}
			if j == i+1 {
				b.WriteByte('$')
				i++
				continue
			}
			if v, ok := look(s[i+1 : j]); ok {
				b.WriteString(v)
			}
			i = j
		}
	}
	return b.String()
}

// truthy reads a YAML value that should be a bool. Anything else is false,
// which for `disable_env_expansion` means the useful default: a value the
// schema cannot read does not turn a safety-off switch on.
func truthy(v any) bool {
	b, _ := v.(bool)
	return b
}

// isNameByte is what may appear in a variable name: the shell's rules, because
// the syntax is the shell's.
func isNameByte(c byte) bool {
	return c == '_' ||
		(c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9')
}

// stringList reads a YAML value that should be a list of strings.
func stringList(v any) []string {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// stringMap reads a YAML value that should be a map of strings.
func stringMap(v any) map[string]string {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, val := range m {
		if s, ok := val.(string); ok {
			out[k] = s
		}
	}
	return out
}
