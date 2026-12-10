// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package util

import (
	"encoding/json"

	"github.com/spf13/cobra"
)

// jsonschemaAnnotation is the pflag annotation key the MCP bridge (cobrax)
// reads to refine a flag's published input schema.
const jsonschemaAnnotation = "jsonschema"

// RegisterEnumCompletion registers a static set of allowed values as shell
// completion candidates for the named flag, disabling file-name completion,
// and publishes the same set as the flag's JSON Schema `enum` so MCP clients
// can validate and autocomplete it.
//
// It is a thin wrapper around cobra's RegisterFlagCompletionFunc for the common
// case of enum-valued string flags (e.g. --output yaml|json). Without the
// schema annotation the MCP tool advertises a free-form string and the CLI is
// the first place an invalid value is rejected.
func RegisterEnumCompletion(cmd *cobra.Command, flagName string, values []string) {
	_ = cmd.RegisterFlagCompletionFunc(flagName, func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return values, cobra.ShellCompDirectiveNoFileComp
	})

	if len(values) == 0 {
		return
	}
	flag := cmd.Flags().Lookup(flagName)
	if flag == nil {
		return
	}

	payload, err := json.Marshal(struct {
		Type    string   `json:"type"`
		Enum    []string `json:"enum"`
		Default string   `json:"default,omitempty"`
	}{Type: "string", Enum: values, Default: flag.DefValue})
	if err != nil {
		return
	}
	if flag.Annotations == nil {
		flag.Annotations = map[string][]string{}
	}
	flag.Annotations[jsonschemaAnnotation] = []string{string(payload)}
}
