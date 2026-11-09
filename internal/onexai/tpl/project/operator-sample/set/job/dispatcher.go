// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package job

import (
	"context"
	"fmt"

	"sigs.k8s.io/controller-runtime/pkg/client"

	_ "{{ .M.ModuleName }}/internal/controller/{{ .Op.Set }}/job/providers/all"
	kubernetes "{{ .M.ModuleName }}/internal/controller/{{ .Op.Set }}/job/providers/kubernetes"
	"{{ .M.ModuleName }}/internal/controller/{{ .Op.Set }}/job/providers/registry"
	{{ .Op.APIVersion }} "{{ .M.ModuleName }}/pkg/apis/{{ .Op.Group }}/{{ .Op.APIVersion }}"
)

// realProviderControl dispatches to the concrete provider registered for the
// Job's spec.type, defaulting to the kubernetes backend when the type is empty.
type realProviderControl struct {
	providers map[{{ .Op.APIVersion }}.JobType]registry.Provider
}

// newRealProviderControl returns a provider dispatcher wired to the given client.
func newRealProviderControl(c client.Client) registry.Provider {
	return &realProviderControl{providers: registry.Build(c)}
}

var _ registry.Provider = &realProviderControl{}

func (p *realProviderControl) Start(ctx context.Context, job *{{ .Op.APIVersion }}.Job) error {
	return p.providerFor(job).Start(ctx, job)
}

func (p *realProviderControl) Stop(ctx context.Context, job *{{ .Op.APIVersion }}.Job) error {
	return p.providerFor(job).Stop(ctx, job)
}

func (p *realProviderControl) Status(ctx context.Context, job *{{ .Op.APIVersion }}.Job) (registry.Status, error) {
	return p.providerFor(job).Status(ctx, job)
}

func (p *realProviderControl) Children(ctx context.Context, job *{{ .Op.APIVersion }}.Job) ([]client.Object, error) {
	return p.providerFor(job).Children(ctx, job)
}

func (p *realProviderControl) providerFor(job *{{ .Op.APIVersion }}.Job) registry.Provider {
	t := job.Spec.Type
	if t == "" {
		t = kubernetes.Type
	}
	if prov, ok := p.providers[t]; ok {
		return prov
	}
	return &unsupportedProvider{typ: t}
}

// unsupportedProvider is returned for Job types that have no backend registered.
type unsupportedProvider struct {
	typ {{ .Op.APIVersion }}.JobType
}

var _ registry.Provider = &unsupportedProvider{}

func (u *unsupportedProvider) Start(context.Context, *{{ .Op.APIVersion }}.Job) error {
	return fmt.Errorf("unsupported job type %q", u.typ)
}

func (u *unsupportedProvider) Stop(context.Context, *{{ .Op.APIVersion }}.Job) error { return nil }

func (u *unsupportedProvider) Status(context.Context, *{{ .Op.APIVersion }}.Job) (registry.Status, error) {
	return registry.Status{}, nil
}

func (u *unsupportedProvider) Children(context.Context, *{{ .Op.APIVersion }}.Job) ([]client.Object, error) {
	return nil, nil
}