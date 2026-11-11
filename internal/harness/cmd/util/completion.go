// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package util

import "github.com/spf13/cobra"

// RegisterEnumCompletion registers a static set of allowed values as shell
// completion candidates for the named flag, disabling file-name completion.
// It is a thin wrapper around cobra's RegisterFlagCompletionFunc for the common
// case of enum-valued string flags (e.g. --output yaml|json).
func RegisterEnumCompletion(cmd *cobra.Command, flagName string, values []string) {
	_ = cmd.RegisterFlagCompletionFunc(flagName, func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return values, cobra.ShellCompDirectiveNoFileComp
	})
}
