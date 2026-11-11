// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package options

import (
	"strings"
	"time"

	"github.com/spf13/pflag"
)

// DefaultGatewayAddress is the platform gateway the CLI talks to when nothing
// overrides it.
//
// It is the default rather than a required flag because the address is the same
// for every user of this build; a per-user setting is the exception, and
// --gateway.address (hidden from `harness options`, still accepted) and
// HARNESS_GATEWAY_ADDRESS remain the ways to point at another deployment.
const DefaultGatewayAddress = "https://zlink.feizaonet.com"

// ServerOptions defines options for server client.
//
// # Every tag here names the same key the flag does
//
// `mapstructure` is the name viper decodes into, and the flag set published
// by AddFlags is the name viper's binding reads — so a struct tag that disagrees
// with its flag is a value that can be set and never arrives. `address` is
// spelled out rather than left as `addr` for exactly that reason: the flag has
// always been `gateway.address` (AddFlags joins the prefix to "address"), and
// the tag said `addr`, so the address was the one field of this group a flag or
// an environment variable could not reach. The environment name follows from the
// key: HARNESS_GATEWAY_ADDRESS.
type ServerOptions struct {
	Insecure bool          `json:"insecure-skip-tls-verify" mapstructure:"insecure-skip-tls-verify"`
	CAFile   string        `json:"certificate-authority" mapstructure:"certificate-authority"`
	Addr     string        `json:"address" mapstructure:"address"`
	Timeout  time.Duration `json:"timeout" mapstructure:"timeout"`
}

// NewServerOptions create a `zero` value instance.
func NewServerOptions() *ServerOptions {
	return &ServerOptions{}
}

// AddFlags adds the gateway's flags to the specified FlagSet.
func (o *ServerOptions) AddFlags(fs *pflag.FlagSet, prefixes ...string) {
	fs.BoolVar(&o.Insecure, join(prefixes...)+"insecure-skip-tls-verify", o.Insecure, ""+
		"If true, the server's certificate will not be checked for validity. This will make your HTTPS connections insecure")
	fs.StringVar(&o.CAFile, join(prefixes...)+"certificate-authority", o.CAFile, "Path to a cert file for the certificate authority")
	fs.StringVar(&o.Addr, join(prefixes...)+"address", o.Addr, "The address and port of the OneX API server")
	fs.DurationVar(&o.Timeout, join(prefixes...)+"timeout", o.Timeout, "The length of time to wait before giving up on a single "+
		"server request. Non-zero values should contain a corresponding time unit (e.g. 1s, 2m, 3h). A value of zero means don't timeout requests.")
}

func join(prefixes ...string) string {
	joined := strings.Join(prefixes, ".")
	if joined != "" {
		joined += "."
	}

	return joined
}
