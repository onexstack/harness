// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package latest

import (
	"{{ .M.ModuleName }}/internal/controller/{{ .Op.Set }}/apis/config"
	"{{ .M.ModuleName }}/internal/controller/{{ .Op.Set }}/apis/config/scheme"
	"{{ .M.ModuleName }}/internal/controller/{{ .Op.Set }}/apis/config/v1beta1"
)

// Default creates a default configuration of the latest versioned type.
func Default() (*config.{{ .Op.ConfigName }}, error) {
	versioned := v1beta1.{{ .Op.ConfigName }}{}

	scheme.Scheme.Default(&versioned)
	cfg := config.{{ .Op.ConfigName }}{}
	if err := scheme.Scheme.Convert(&versioned, &cfg, nil); err != nil {
		return nil, err
	}

	cfg.TypeMeta.APIVersion = v1beta1.SchemeGroupVersion.String()
	return &cfg, nil
}