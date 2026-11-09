// Copyright 2024 孔令飞 <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/miniblog. The professional
// version of this repository is https://github.com/onexstack/onex.

// Package system registers the "system" namespace: tools that expose
// read-only information about the host process, e.g. the current time and
// environment variables.
package system

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// Namespace is the tool namespace this package registers under.
const Namespace = "system"

// TimeNowResult is the output of the "time.now" tool.
type TimeNowResult struct {
	RFC3339 string `json:"rfc3339"`
	Unix    int64  `json:"unix"`
}

// TimeNow returns the current server time.
func TimeNow(_ context.Context, _ json.RawMessage) (any, error) {
	now := time.Now()
	return TimeNowResult{RFC3339: now.Format(time.RFC3339), Unix: now.Unix()}, nil
}

// EnvGetArgs is the input schema for the "env.get" tool.
type EnvGetArgs struct {
	Name string `json:"name"`
}

// EnvGet returns the value of the named environment variable.
func EnvGet(_ context.Context, args json.RawMessage) (any, error) {
	var in EnvGetArgs
	if err := json.Unmarshal(args, &in); err != nil {
		return nil, fmt.Errorf("system_env.get: invalid arguments: %w", err)
	}

	if in.Name == "" {
		return nil, fmt.Errorf("system_env.get: %q argument is required", "name")
	}

	value, ok := os.LookupEnv(in.Name)
	return map[string]any{"name": in.Name, "value": value, "set": ok}, nil
}
