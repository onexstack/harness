// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ClientKey is the ES256 key pair a machine credential is bound to.
//
// # What it is for
//
// The OneX access-key exchange does not hand out a bearer token. It hands out a
// token carrying `cnf.jkt` (RFC 7800), the RFC 7638 thumbprint of a public key
// the caller registers during the exchange — and every subsequent request must
// carry a proof (RFC 9449) signed by the matching private key. The point is that
// a copied token is useless on its own: whoever copied it has no key.
//
// So this key is not an optimization. Without it there is no machine credential
// at all, only a long-lived AK/SK that would have to travel with every request.
//
// # The private half never leaves this file
//
// It is written to ~/.harness with mode 0600 and is never sent anywhere — the
// server sees only the public JWK, and rejects a proof whose JWK carries private
// members. Losing the file costs nothing important: run `harness auth login`
// again and the exchange binds the new key, evicting the old one.
type ClientKey struct {
	priv *ecdsa.PrivateKey

	// jwk is the canonical public JWK — the exact bytes RFC 7638 hashes, and
	// the exact bytes placed in a proof's JOSE header.
	jwk string
	jkt string
}

// ClientKeyFileName is the file this key is stored in, under ~/.harness.
const ClientKeyFileName = "onex-client-key.pem"

// DefaultClientKeyPath returns ~/.harness/onex-client-key.pem.
func DefaultClientKeyPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".harness", ClientKeyFileName), nil
}

// LoadOrCreateClientKey reads the client key at path, generating and storing one
// if it is not there yet.
//
// # Why generation is silent and unreported
//
// There is no useful decision for the caller to make: a machine credential
// cannot exist without a key, and the only alternative to creating one is
// failing. It is announced by the caller (see `harness auth login`) rather than
// here, where it would be printed by every command that touches OneX.
func LoadOrCreateClientKey(path string) (*ClientKey, error) {
	if path == "" {
		p, err := DefaultClientKeyPath()
		if err != nil {
			return nil, err
		}
		path = p
	}

	body, err := os.ReadFile(path)
	switch {
	case err == nil:
		key, err := parseClientKey(body)
		if err != nil {
			return nil, err
		}
		// Tightened on every load, not only on creation.
		//
		// A key made by an older version, or by an operator following the
		// platform's own `openssl ecparam` instructions under a permissive umask,
		// is world-readable and would stay that way: nothing else in this package
		// ever writes the file again. Best effort, because a filesystem that
		// refuses the change is not a reason to refuse to use a key the user
		// already has.
		_ = os.Chmod(path, 0o600)
		return key, nil
	case !errors.Is(err, os.ErrNotExist):
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	generated, err := generateClientKey()
	if err != nil {
		return nil, err
	}
	if err := writeClientKey(path, generated); err != nil {
		// Another process created the file between the read above and this write.
		// That is the ordinary outcome of two `harness` processes starting
		// together — a tool call's subprocess and a command the user typed — and
		// the right answer is to use the key that won rather than to fail, or to
		// exchange with a key that is not the one on disk (which would rebind the
		// access key and notify its owner, for no reason either process wanted).
		if errors.Is(err, os.ErrExist) {
			body, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil, readErr
			}
			return parseClientKey(body)
		}
		return nil, err
	}
	return generated, nil
}

// parseClientKey reads an unencrypted EC private key, in either of the two
// encodings an operator is likely to have produced.
//
// # Why both
//
// This package writes PKCS#8 (`-----BEGIN PRIVATE KEY-----`), which is what
// `openssl genpkey` emits. The platform's own documentation for an access-key
// client tells the reader to run `openssl ecparam -name prime256v1 -genkey`,
// which emits SEC 1 (`-----BEGIN EC PRIVATE KEY-----`) — a different encoding of
// the same key. Accepting only the first would refuse a key made by following
// that documentation, with a PEM error that says "expected PRIVATE KEY" and gives
// no hint that the key is fine and the wrapper is not.
//
// Both are checked against P-256, so the curve is a property of what is loaded
// rather than of which function parsed it.
func parseClientKey(body []byte) (*ClientKey, error) {
	block, _ := pem.Decode(body)
	if block == nil {
		return nil, fmt.Errorf("客户端密钥文件不是 PEM：期望一个私钥块")
	}

	var (
		priv *ecdsa.PrivateKey
		err  error
	)
	switch block.Type {
	case "PRIVATE KEY":
		var parsed any
		parsed, err = x509.ParsePKCS8PrivateKey(block.Bytes)
		if err == nil {
			var ok bool
			if priv, ok = parsed.(*ecdsa.PrivateKey); !ok {
				return nil, fmt.Errorf("客户端密钥是 %T，期望 ECDSA 密钥（ES256 需要 P-256）", parsed)
			}
		}
	case "EC PRIVATE KEY":
		priv, err = x509.ParseECPrivateKey(block.Bytes)
	default:
		return nil, fmt.Errorf("客户端密钥的 PEM 类型是 %q，期望 %q 或 %q",
			block.Type, "PRIVATE KEY", "EC PRIVATE KEY")
	}
	if err != nil {
		return nil, fmt.Errorf("解析客户端密钥失败: %w", err)
	}

	if priv.Curve != elliptic.P256() {
		return nil, fmt.Errorf("客户端密钥的曲线是 %s，需要 P-256", priv.Curve.Params().Name)
	}
	return newClientKey(priv), nil
}

func generateClientKey() (*ClientKey, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate client key: %w", err)
	}
	return newClientKey(priv), nil
}

// writeClientKey stores the key, creating ~/.harness if needed.
//
// 0600 on the file, and the directory is created 0700 rather than 0755: a
// private key readable by another local account is a private key that account
// can use, and neither mode costs anything here.
//
// # Why a temporary file, and then a link rather than a rename
//
// A rename is atomic but overwrites, and overwriting is the wrong answer here:
// two processes starting together — an MCP tool call's subprocess and a command
// the user typed — would each install a key, and the loser's key would still be
// the one it was about to exchange with. Two keys for one access key means the
// platform rebinds, evicts the other binding, and notifies the owner, for no
// reason either process wanted.
//
// A hard link fails when the target exists, so the loser learns it lost and the
// caller can use the winner's key instead. Content still arrives atomically:
// the path holds a fully written, fsynced file or nothing.
//
// Returns an error wrapping [os.ErrExist] when another process got there first.
func writeClientKey(path string, key *ClientKey) error {
	der, err := x509.MarshalPKCS8PrivateKey(key.priv)
	if err != nil {
		return fmt.Errorf("encode client key: %w", err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	body := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("create a temporary key file: %w", err)
	}
	tmpName := tmp.Name()

	// Any failure from here leaves the target untouched, and takes the temporary
	// file with it — a readable private key left in the directory is worse than
	// the failure being reported is bad.
	cleanup := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}

	if err := tmp.Chmod(0o600); err != nil {
		return cleanup(fmt.Errorf("set key file permissions: %w", err))
	}
	if _, err := tmp.Write(body); err != nil {
		return cleanup(fmt.Errorf("write %s: %w", path, err))
	}
	// Before publishing, so a crash cannot expose a file whose contents have not
	// reached the disk.
	if err := tmp.Sync(); err != nil {
		return cleanup(fmt.Errorf("flush %s: %w", path, err))
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close %s: %w", path, err)
	}

	if err := os.Link(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("client key %s: %w", path, os.ErrExist)
		}
		// A filesystem without hard links — some network and removable ones.
		// Falling back to the replace semantics loses only the tie-break, which
		// costs at worst one rebind; refusing to store the key would cost the
		// credential.
		if renameErr := os.Rename(tmpName, path); renameErr != nil {
			return fmt.Errorf("install %s: %w", path, err)
		}
	}
	return nil
}

// RemoveClientKey deletes the stored key, if any.
//
// It is what `harness auth logout --purge-key` calls. Removing it costs the next
// exchange a rebind (and therefore the owner a notification), which is why it is
// not what plain logout does.
func RemoveClientKey(path string) error {
	if path == "" {
		p, err := DefaultClientKeyPath()
		if err != nil {
			return err
		}
		path = p
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// newClientKey derives the canonical JWK and its thumbprint from the private key.
//
// # Why the canonical form is built here rather than by marshalling a struct
//
// RFC 7638 defines `jkt` over a JSON object containing only the required members,
// with no whitespace and in lexicographic order. The platform's verifier rebuilds
// that exact string from whatever JWK the client sent, so a client that hashed
// its own differently-ordered or pretty-printed bytes would compute a different
// thumbprint for the same key — and the failure would be a `cnf.jkt` mismatch on
// a perfectly valid proof.
//
// The literal below is therefore load-bearing: `crv`, `kty`, `x`, `y` in that
// order, no spaces. It matches internal/pkg/dpop.Thumbprint in the onex
// repository character for character.
func newClientKey(priv *ecdsa.PrivateKey) *ClientKey {
	// PublicKey.Bytes is SEC 1 uncompressed: 0x04 then X then Y, each mirrored
	// to the curve's coordinate size. Slicing at 33 gives the padded
	// coordinates, which is what a JWK carries — an unpadded big-endian
	// encoding would drop leading zero bytes and produce a coordinate the
	// server rejects for its length.
	//
	// The error is the one crypto/ecdsa returns for a point it cannot encode,
	// which for a key this package generated or parsed cannot happen; panicking
	// would be wrong and ignoring it would be worse, so it is folded into the
	// thumbprint as a value that can never match a proof.
	point, err := priv.PublicKey.Bytes()
	if err != nil {
		panic(fmt.Sprintf("encode client public key: %v", err))
	}
	x := base64.RawURLEncoding.EncodeToString(point[1:33])
	y := base64.RawURLEncoding.EncodeToString(point[33:])

	jwk := fmt.Sprintf(`{"crv":"P-256","kty":"EC","x":%q,"y":%q}`, x, y)
	sum := sha256.Sum256([]byte(jwk))

	return &ClientKey{
		priv: priv,
		jwk:  jwk,
		jkt:  base64.RawURLEncoding.EncodeToString(sum[:]),
	}
}

// Thumbprint returns the RFC 7638 thumbprint, which is the value `cnf.jkt`
// carries and the value the console's binding list shows.
func (k *ClientKey) Thumbprint() string { return k.jkt }

// JWK returns the canonical public JWK — no private members, which is what makes
// it safe to put in a proof header.
func (k *ClientKey) JWK() string { return k.jwk }

// marshalJWK returns the JWK as raw JSON for the JOSE header.
func (k *ClientKey) marshalJWK() json.RawMessage { return json.RawMessage(k.jwk) }
