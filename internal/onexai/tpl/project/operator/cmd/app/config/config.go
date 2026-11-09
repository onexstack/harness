// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package config

import (
	restclient "k8s.io/client-go/rest"

	operatorconfig "{{ .M.ModuleName }}/internal/controller/{{ .Op.Set }}/apis/config"
)

// Config is the main context object for the operator.
type Config struct {
	ComponentConfig *operatorconfig.{{ .Op.ConfigName }}

	// the rest config for the master
	Kubeconfig *restclient.Config
}