// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package keyserver implements the local asset key service.
//
// It is a deliberately small, loopback-oriented service: it reads the same key
// file the container generator uses, authenticates with a shared bearer token,
// and returns data keys wrapped to the caller's X25519 device key. It does not
// replace the production key service in the OneX backend; it makes local
// release builds exercise the real client path instead of a file shortcut.
package keyserver

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/asset"
)

// Config configures the handler.
type Config struct {
	Provider asset.KeyProvider
	Token    string
	TTL      time.Duration
}

type request struct {
	Bundles         []string `json:"bundles"`
	IncludeManifest bool     `json:"include_manifest"`
	BuildID         string   `json:"build_id"`
	BuildHash       string   `json:"build_hash"`
	DeviceJKT       string   `json:"device_jkt"`
	DeviceKeyAlg    string   `json:"device_key_alg"`
	DevicePublicKey string   `json:"device_public_key"`
}

type wrappedKey struct {
	EPK        string `json:"epk"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

type responseKey struct {
	Bundle     string     `json:"bundle"`
	KeyID      string     `json:"key_id"`
	WrappedKey wrappedKey `json:"wrapped_key"`
	TTLSeconds int        `json:"ttl_seconds"`
}

type response struct {
	Keys        []responseKey `json:"keys"`
	ManifestKey *responseKey  `json:"manifest_key,omitempty"`
}

// Handler returns the POST /v1/assets/keys handler.
func Handler(cfg Config) (http.Handler, error) {
	if cfg.Provider == nil {
		return nil, errors.New("keyserver: nil key provider")
	}
	if cfg.Token == "" {
		return nil, errors.New("keyserver: token is required")
	}
	if cfg.TTL <= 0 {
		cfg.TTL = 120 * time.Second
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !authorized(r, cfg.Token) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="asset-keys"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if req.DeviceKeyAlg != "" && req.DeviceKeyAlg != "X25519" {
			http.Error(w, "unsupported device key algorithm", http.StatusBadRequest)
			return
		}
		publicKey, err := base64.StdEncoding.DecodeString(req.DevicePublicKey)
		if err != nil || len(publicKey) != 32 {
			http.Error(w, "invalid device public key", http.StatusBadRequest)
			return
		}
		if req.DeviceJKT != "" && req.DeviceJKT != asset.JWKThumbprint(publicKey) {
			http.Error(w, "device thumbprint does not match the public key", http.StatusBadRequest)
			return
		}

		resp := response{}
		if req.IncludeManifest {
			key, err := cfg.Provider.ManifestKey()
			if err != nil {
				http.Error(w, "manifest key unavailable", http.StatusServiceUnavailable)
				return
			}
			wrapped, err := wrap(publicKey, key, "manifest", cfg.TTL)
			if err != nil {
				http.Error(w, "wrap failed", http.StatusInternalServerError)
				return
			}
			resp.ManifestKey = &wrapped
		}
		if len(req.Bundles) > 64 {
			http.Error(w, "too many bundles", http.StatusBadRequest)
			return
		}
		for _, bundle := range req.Bundles {
			key, err := cfg.Provider.Key(bundle)
			if err != nil {
				http.Error(w, "bundle key unavailable: "+bundle, http.StatusNotFound)
				return
			}
			wrapped, err := wrap(publicKey, key, bundle, cfg.TTL)
			if err != nil {
				http.Error(w, "wrap failed", http.StatusInternalServerError)
				return
			}
			resp.Keys = append(resp.Keys, wrapped)
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(resp)
	}), nil
}

func authorized(r *http.Request, token string) bool {
	header := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	got := strings.TrimPrefix(header, prefix)
	return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}

func wrap(publicKey, key []byte, label string, ttl time.Duration) (responseKey, error) {
	wrapped, err := asset.WrapKey(publicKey, key, label)
	if err != nil {
		return responseKey{}, err
	}
	return responseKey{
		Bundle: label,
		KeyID:  "local",
		WrappedKey: wrappedKey{
			EPK:        base64.StdEncoding.EncodeToString(wrapped.EphemeralPublicKey),
			Nonce:      base64.StdEncoding.EncodeToString(wrapped.Nonce),
			Ciphertext: base64.StdEncoding.EncodeToString(wrapped.Ciphertext),
		},
		TTLSeconds: int(ttl.Seconds()),
	}, nil
}
