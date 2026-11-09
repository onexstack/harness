// Copyright 2024 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package openapi exposes the OpenAPI definitions this API server serves.
//
// The generic apiserver refuses to start unless every served resource has a
// model: the built-in core/coordination/rbac groups, the apiextensions types the
// CRD sub-server serves, and the project's own resources. openapi-gen only
// produces the last group, so the built-in definitions are merged in here. This
// file is hand-maintained on purpose: zz_generated.openapi.go is rewritten by
// 'make gen-k8s' and must not be edited.
package openapi

import (
	common "k8s.io/kube-openapi/pkg/common"
	kubeopenapi "k8s.io/kubernetes/pkg/generated/openapi"
)

// GetOpenAPIDefinitionsWithBuiltin returns the built-in Kubernetes definitions
// with this project's definitions layered on top.
func GetOpenAPIDefinitionsWithBuiltin(ref common.ReferenceCallback) map[string]common.OpenAPIDefinition {
	definitions := kubeopenapi.GetOpenAPIDefinitions(ref)
	for name, definition := range GetOpenAPIDefinitions(ref) {
		definitions[name] = definition
	}
	return definitions
}
