// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package assetkeyd implements the local asset key service command.
package assetkeyd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/asset"
	"code.feizaonet.com/ai/harness/internal/harness/asset/keyserver"
)

// Options configures the local key service.
type Options struct {
	KeysFile string
	Addr     string
	Token    string
	TTL      time.Duration

	genericiooptions.IOStreams
}

// NewCmdAssetKeyd returns the hidden local asset key service command.
func NewCmdAssetKeyd(streams genericiooptions.IOStreams) *cobra.Command {
	o := &Options{IOStreams: streams}
	cmd := &cobra.Command{
		Use:   "asset-keyd",
		Short: "Run the local asset key service",
		Long: `Run a loopback key service for local release testing.

The service reads the same JSON key file the template generator uses and
serves POST /v1/assets/keys, wrapping each data key to the caller's X25519
device key. Point a release build at it with:

  HARNESS_ASSET_KEY_ENDPOINT=http://127.0.0.1:9190/v1/assets/keys \
  HARNESS_ASSET_TOKEN=<token> harness convention coding

It is intentionally not a replacement for the production key service: it has
a shared token, no per-user quota or audit trail, and no TLS. Keep it on
loopback (the default) or put it behind a trusted reverse proxy.`,
		Hidden: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return o.Run(cmd.Context())
		},
	}
	cmd.Flags().StringVar(&o.KeysFile, "keys", "", "Asset key file (JSON, required)")
	cmd.Flags().StringVar(&o.Addr, "addr", "127.0.0.1:9190", "Listen address")
	cmd.Flags().StringVar(&o.Token, "token", "", "Bearer token (default: HARNESS_ASSET_KEYD_TOKEN)")
	cmd.Flags().DurationVar(&o.TTL, "ttl", 120*time.Second, "Key TTL returned to clients")
	_ = cmd.MarkFlagRequired("keys")
	return cmd
}

// Run starts the server and blocks until the context is cancelled.
func (o *Options) Run(ctx context.Context) error {
	if o.Token == "" {
		o.Token = os.Getenv("HARNESS_ASSET_KEYD_TOKEN")
	}
	if o.KeysFile == "" {
		return errors.New("asset-keyd: --keys is required")
	}
	if o.Token == "" {
		return errors.New("asset-keyd: --token or HARNESS_ASSET_KEYD_TOKEN is required")
	}
	if !loopback(o.Addr) {
		fmt.Fprintf(o.ErrOut, "warning: asset-keyd is bound to %s; use a trusted network and a reverse proxy for TLS\n", o.Addr)
	}

	provider, err := asset.LoadKeyFile(o.KeysFile)
	if err != nil {
		return err
	}
	handler, err := keyserver.Handler(keyserver.Config{
		Provider: provider,
		Token:    o.Token,
		TTL:      o.TTL,
	})
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:              o.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() { errCh <- server.ListenAndServe() }()
	fmt.Fprintf(o.Out, "asset key service listening on %s\n", o.Addr)

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

func loopback(addr string) bool {
	host := addr
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		host = addr[:i]
	}
	host = strings.Trim(host, "[]")
	switch host {
	case "127.0.0.1", "localhost", "::1":
		return true
	default:
		return false
	}
}
