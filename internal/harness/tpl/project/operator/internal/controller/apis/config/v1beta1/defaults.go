// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package v1beta1

import (
	"k8s.io/apimachinery/pkg/runtime"

	genericconfigv1beta1 "{{ .M.ModuleName }}/pkg/config/v1beta1"
)

func addDefaultingFuncs(scheme *runtime.Scheme) error {
	return RegisterDefaults(scheme)
}

// SetDefaults_{{ .Op.ConfigName }} sets additional defaults.
func SetDefaults_{{ .Op.ConfigName }}(obj *{{ .Op.ConfigName }}) {
	genericconfigv1beta1.RecommendedDefaultGenericControllerManagerConfiguration(&obj.Generic)
}