// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package config

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	genericconfig "{{ .M.ModuleName }}/pkg/config"
)

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

// {{ .Op.ConfigName }} configures the {{ .Op.BinaryName }} operator.
type {{ .Op.ConfigName }} struct {
	// TypeMeta contains the API version and kind.
	metav1.TypeMeta `json:",inline"`

	// Generic holds configuration for a generic controller-manager.
	Generic genericconfig.GenericControllerManagerConfiguration
}