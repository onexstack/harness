// Copyright 2024 孔令飞 <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/miniblog. The professional
// version of this repository is https://github.com/onexstack/onex.

package errno

import (
	"net/http"

	"github.com/onexstack/onexstack/pkg/errorsx"
)

// ErrToolNotFound indicates that the requested tool does not exist in the given namespace.
var ErrToolNotFound = errorsx.New(http.StatusNotFound, "NotFound.ToolNotFound", "The requested tool was not found.")

// ErrMethodNotFound indicates that the requested JSON-RPC method is not supported.
var ErrMethodNotFound = errorsx.New(http.StatusNotFound, "NotFound.MethodNotFound", "The requested method was not found.")
