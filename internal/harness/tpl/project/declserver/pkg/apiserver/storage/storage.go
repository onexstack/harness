// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package storage

import (
	"k8s.io/apiserver/pkg/authorization/authorizer"
	"k8s.io/apiserver/pkg/registry/generic"
	genericapiserver "k8s.io/apiserver/pkg/server"
	serverstorage "k8s.io/apiserver/pkg/server/storage"
	"k8s.io/client-go/tools/record"
)

// WriteAuthorizerSetter is implemented by a storage whose write path has to
// consult the server's authorizer and report what it decided.
//
// The server calls it after every storage is built, for every API group, so a
// resource that needs the check does not have to be special-cased in the
// scaffolded provider: the provider stays generic, and the behaviour lives in
// the resource's own package.
type WriteAuthorizerSetter interface {
	SetWriteAuthorizer(authorizer.Authorizer, record.EventRecorder)
}

// RESTStorageProvider is a factory type for REST storage.
type RESTStorageProvider interface {
	GroupName() string
	NewRESTStorage(apiResourceConfigSource serverstorage.APIResourceConfigSource, restOptionsGetter generic.RESTOptionsGetter) (genericapiserver.APIGroupInfo, error)
}
