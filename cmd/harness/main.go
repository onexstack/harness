/*
Copyright 2014 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package main is the entry point for the harness CLI tool.
package main

import (
	"k8s.io/component-base/cli"
	"k8s.io/kubectl/pkg/cmd/util"

	"code.feizaonet.com/ai/harness/internal/harness/cmd"
	"code.feizaonet.com/ai/harness/internal/harness/securemem"
)

func main() {
	// Boot before the command tree exists so --help, --version and plugin
	// dispatch are covered too. Development builds make this a no-op.
	if err := securemem.Boot(); err != nil {
		util.CheckErr(err)
	}

	command := cmd.NewDefaultHarnessCommand()
	if err := cli.RunNoErrOutput(command); err != nil {
		// Pretty-print the error and exit with an error.
		util.CheckErr(err)
	}
}
