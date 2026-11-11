// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package asset

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	remoteTimeout = 30 * time.Second
	defaultTTL    = 60 * time.Second
	maxTTL        = 5 * time.Minute
)

// RemoteConfig configures the online key service client.
//
// Authorization and Proof are callbacks so this package does not depend on the
// auth stack. Production wiring passes the DPoP token and
// auth.ClientKey.Proof; a local test can pass a bearer token and a nil Proof.
type RemoteConfig struct {
	Endpoint      string
	HTTPClient    *http.Client
	Device        *DeviceKey
	BuildID       string
	BuildHash     string
	Authorization func() (string, error)
	Proof         func(method, url string) (string, error)
}

// RemoteProvider fetches per-bundle keys from POST /v1/assets/keys and unwraps
// them to the device key. It caches only unwrapped keys, with the server's TTL
// capped at five minutes.
type RemoteProvider struct {
	cfg   RemoteConfig
	mu    sync.Mutex
	cache map[string]cachedKey
}

type cachedKey struct {
	key     []byte
	expires time.Time
}

// NewRemoteProvider validates cfg and returns a provider.
func NewRemoteProvider(cfg RemoteConfig) (*RemoteProvider, error) {
	if cfg.Endpoint == "" {
		return nil, fmt.Errorf("asset: remote key endpoint is empty")
	}
	if cfg.Device == nil {
		return nil, fmt.Errorf("asset: remote key provider needs a device key")
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: remoteTimeout}
	}
	return &RemoteProvider{cfg: cfg, cache: make(map[string]cachedKey)}, nil
}

// ManifestKey implements KeyProvider.
func (p *RemoteProvider) ManifestKey() ([]byte, error) { return p.fetch("manifest") }

// Key implements KeyProvider.
func (p *RemoteProvider) Key(bundle string) ([]byte, error) { return p.fetch(bundle) }

type remoteRequest struct {
	Bundles         []string `json:"bundles,omitempty"`
	IncludeManifest bool     `json:"include_manifest,omitempty"`
	BuildID         string   `json:"build_id,omitempty"`
	BuildHash       string   `json:"build_hash,omitempty"`
	DeviceJKT       string   `json:"device_jkt"`
	DeviceKeyAlg    string   `json:"device_key_alg"`
	DevicePublicKey string   `json:"device_public_key"`
}

type remoteWrapped struct {
	EPK        string `json:"epk"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

type remoteKey struct {
	Bundle     string        `json:"bundle"`
	KeyID      string        `json:"key_id"`
	WrappedKey remoteWrapped `json:"wrapped_key"`
	TTLSeconds int           `json:"ttl_seconds"`
}

type remoteResponse struct {
	Keys        []remoteKey `json:"keys"`
	ManifestKey *remoteKey  `json:"manifest_key,omitempty"`
}

func (p *RemoteProvider) fetch(label string) ([]byte, error) {
	if key, ok := p.cached(label); ok {
		return key, nil
	}

	request := remoteRequest{
		BuildID:         p.cfg.BuildID,
		BuildHash:       p.cfg.BuildHash,
		DeviceJKT:       p.cfg.Device.JWKThumbprint(),
		DeviceKeyAlg:    "X25519",
		DevicePublicKey: base64.StdEncoding.EncodeToString(p.cfg.Device.PublicKey()),
	}
	if label == "manifest" {
		request.IncludeManifest = true
	} else {
		request.Bundles = []string{label}
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("asset: encode key request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, p.cfg.Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("asset: build key request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if p.cfg.Authorization != nil {
		authorization, err := p.cfg.Authorization()
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", authorization)
	}
	if p.cfg.Proof != nil {
		proof, err := p.cfg.Proof(http.MethodPost, p.cfg.Endpoint)
		if err != nil {
			return nil, err
		}
		req.Header.Set("DPoP", proof)
	}

	resp, err := p.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("asset: key service: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("asset: read key response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("asset: key service returned %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}

	var decoded remoteResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("asset: decode key response: %w", err)
	}
	remote := selectKey(decoded, label)
	if remote == nil {
		return nil, fmt.Errorf("asset: key service returned no key for %q", label)
	}

	wrapped, err := decodeWrapped(remote.WrappedKey)
	if err != nil {
		return nil, err
	}
	key, err := p.cfg.Device.Unwrap(wrapped, label)
	if err != nil {
		return nil, err
	}

	ttl := time.Duration(remote.TTLSeconds) * time.Second
	if ttl <= 0 {
		ttl = defaultTTL
	}
	if ttl > maxTTL {
		ttl = maxTTL
	}
	p.store(label, key, time.Now().Add(ttl))
	return clone(key), nil
}

func selectKey(response remoteResponse, label string) *remoteKey {
	if label == "manifest" {
		return response.ManifestKey
	}
	for i := range response.Keys {
		if response.Keys[i].Bundle == label {
			return &response.Keys[i]
		}
	}
	return nil
}

func decodeWrapped(in remoteWrapped) (WrappedKey, error) {
	epk, err := base64.StdEncoding.DecodeString(in.EPK)
	if err != nil {
		return WrappedKey{}, fmt.Errorf("asset: decode wrapped-key epk: %w", err)
	}
	nonce, err := base64.StdEncoding.DecodeString(in.Nonce)
	if err != nil {
		return WrappedKey{}, fmt.Errorf("asset: decode wrapped-key nonce: %w", err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(in.Ciphertext)
	if err != nil {
		return WrappedKey{}, fmt.Errorf("asset: decode wrapped-key ciphertext: %w", err)
	}
	return WrappedKey{EphemeralPublicKey: epk, Nonce: nonce, Ciphertext: ciphertext}, nil
}

func (p *RemoteProvider) cached(label string) ([]byte, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.cache[label]
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expires) {
		delete(p.cache, label)
		return nil, false
	}
	return clone(entry.key), true
}

func (p *RemoteProvider) store(label string, key []byte, expires time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cache[label] = cachedKey{key: clone(key), expires: expires}
}
