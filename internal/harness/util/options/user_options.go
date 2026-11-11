// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package options

import (
	"github.com/spf13/pflag"
)

// UserOptions defines options for user client.
//
// # What authenticates
//
// OneX accepts exactly one kind of credential from this CLI: the access-key
// pair created in the console's 「密钥管理」 (Key Management) page. AccessKey and SecretKey are
// read by internal/harness/auth and exchanged for a short-lived machine token;
// Label names this client in the owner's binding list.
//
// There is deliberately nothing else here. A static bearer token, a username
// and password pair, and client certificates were all removed rather than kept
// as hidden fallbacks — a credential that is silently ignored is worse than one
// that is refused by the flag parser.
type UserOptions struct {
	AccessKey string `json:"access-key" mapstructure:"access-key"`
	SecretKey string `json:"secret-key" mapstructure:"secret-key"`
	// Label names this client in the owner's binding list — "ci", "colin-mbp".
	// It is optional on the wire and worth setting: after a rebind it is the only
	// way to tell which machine is bound. The default appends the client key's
	// thumbprint so two machines with the same hostname stay distinguishable.
	Label string `json:"label" mapstructure:"label"`
}

// NewUserOptions create a `zero` value instance.
func NewUserOptions() *UserOptions {
	return &UserOptions{}
}

// AddFlags adds the access-key pair's flags to the specified FlagSet.
func (o *UserOptions) AddFlags(fs *pflag.FlagSet) {
	fs.StringVar(&o.AccessKey, "user.access-key", o.AccessKey, "Access key for AK/SK authentication to the OneX platform")
	fs.StringVar(&o.SecretKey, "user.secret-key", o.SecretKey, "Secret key for AK/SK authentication to the OneX platform")
	fs.StringVar(&o.Label, "user.label", o.Label, "Label naming this client in the access key's binding list (defaults to harness@<hostname>-<key thumbprint>)")
}
