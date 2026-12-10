// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package util

import (
	"encoding/json"
	"testing"

	"github.com/spf13/cobra"
)

func TestRegisterEnumCompletionPublishesSchemaEnum(t *testing.T) {
	cmd := &cobra.Command{Use: "demo", Run: func(*cobra.Command, []string) {}}
	cmd.Flags().String("output", "table", "output format")
	RegisterEnumCompletion(cmd, "output", []string{"table", "json"})

	flag := cmd.Flags().Lookup("output")
	schema := flag.Annotations[jsonschemaAnnotation]
	if len(schema) != 1 {
		t.Fatalf("jsonschema annotation = %v, want one value", schema)
	}

	var got struct {
		Type    string   `json:"type"`
		Enum    []string `json:"enum"`
		Default string   `json:"default"`
	}
	if err := json.Unmarshal([]byte(schema[0]), &got); err != nil {
		t.Fatalf("unmarshal annotation: %v", err)
	}
	if got.Type != "string" {
		t.Errorf("type = %q, want string", got.Type)
	}
	if len(got.Enum) != 2 || got.Enum[0] != "table" || got.Enum[1] != "json" {
		t.Errorf("enum = %v, want [table json]", got.Enum)
	}
	if got.Default != "table" {
		t.Errorf("default = %q, want table", got.Default)
	}
}

func TestRegisterEnumCompletionRegistersCompletions(t *testing.T) {
	cmd := &cobra.Command{Use: "demo", Run: func(*cobra.Command, []string) {}}
	cmd.Flags().String("kind", "", "kind")
	RegisterEnumCompletion(cmd, "kind", []string{"a", "b"})

	values, _ := cmd.GetFlagCompletionFunc("kind")
	got, d := values(cmd, nil, "")
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("completion values = %v, want [a b]", got)
	}
	if d != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("directive = %v, want ShellCompDirectiveNoFileComp", d)
	}
}
