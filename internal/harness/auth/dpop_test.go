// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
)

// These tests are about the one thing this package produces that another program
// has to accept: a DPoP proof. Everything else is local reasoning; a proof is a
// wire format, and a wire format that is wrong in a detail — a padded base64
// segment, an ASN.1 signature — is refused by the platform with an error that
// says "the proof is invalid" and names nothing.
//
// # Why the verifier below is written from the RFC and not imported
//
// The platform's verifier lives in another module, at
// github.com/feizaonet/onex/internal/pkg/dpop, and Go's internal-package rule
// makes it unimportable from here — the two modules do not share a path prefix.
// Copying it would be worse than reimplementing it: a copy drifts, and a copy
// that drifts fails in the same direction as the code it was copied into,
// because it encodes the same assumption.
//
// What is written below is therefore an independent reading of RFC 9449 §4.2–4.3
// and RFC 7638 §3.2. It is not a copy of the platform's rules; it is the same
// rules arrived at separately. Where the two are the only allowed reading — the
// ES256 signature is 64 bytes, the thumbprint is over a canonical JSON string —
// agreement is evidence; where they are not, the end-to-end run in the plan is
// the check that counts, and this file is what narrows a failure there to a
// handful of candidate lines.

// clientKeyForTest returns a key stored under a temporary home, so a test does
// not touch the developer's own ~/.harness.
func clientKeyForTest(t *testing.T) *auth.ClientKey {
	t.Helper()

	path := filepath.Join(t.TempDir(), "client-key.pem")

	key, err := auth.LoadOrCreateClientKey(path)
	require.NoError(t, err, "a key file should be created on first use")

	// Loaded twice to prove the second read returns the same key: a generator
	// that silently made a new one per call would produce a proof the server
	// cannot verify against the binding from an earlier exchange.
	again, err := auth.LoadOrCreateClientKey(path)
	require.NoError(t, err)
	require.Equal(t, key.Thumbprint(), again.Thumbprint(), "the stored key must be reused, not regenerated")

	return key
}

// -----------------------------------------------------------------------------
// An independent verifier
// -----------------------------------------------------------------------------

// verifyProof checks a proof the way the platform's verifier does and returns
// its claims.
func verifyProof(t *testing.T, proof, method, uri, accessToken string) map[string]any {
	t.Helper()

	parts := strings.Split(proof, ".")
	require.Len(t, parts, 3, "a JWS is three base64url segments")

	header := decodeSegment(t, parts[0])
	claims := decodeSegment(t, parts[1])

	// RFC 9449 §4.2: the type stops a token being passed off as a proof.
	assert.Equal(t, "dpop+jwt", header["typ"], "the typ is what distinguishes a proof from a token")
	assert.Equal(t, "ES256", header["alg"])

	jwk, ok := header["jwk"].(map[string]any)
	require.True(t, ok, "the header must carry the public key inline")

	// §4.3: the key must be public. A proof carrying private material is a leaked
	// key, not a malformed proof, and the platform rejects it for that reason.
	for _, private := range []string{"d", "p", "q", "dp", "dq", "qi"} {
		assert.NotContains(t, jwk, private, "a proof must never carry private key material")
	}
	assert.Equal(t, "EC", jwk["kty"])
	assert.Equal(t, "P-256", jwk["crv"])

	pub := publicKeyFromJWK(t, jwk)

	// The signature is over the first two segments exactly as they were sent —
	// not over their decoded bytes — which is what makes it a JWS.
	signingInput := parts[0] + "." + parts[1]

	// The padding check has to be on the encoded form: RawURLEncoding and
	// URLEncoding both decode `…` for many inputs, and only the encoder's output
	// tells them apart.
	assert.NotContains(t, parts[0], "=", "a JWS segment is base64url with no padding")
	assert.NotContains(t, parts[1], "=")
	assert.NotContains(t, parts[2], "=")

	sig := decodeSegmentRaw(t, parts[2])
	require.Len(t, sig, 64,
		"an ES256 signature is R‖S, 32 bytes each — an ASN.1 DER encoding is variable-length and this assertion is what catches it")

	digest := sha256.Sum256([]byte(signingInput))
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:])
	require.True(t, ecdsa.Verify(pub, digest[:], r, s),
		"the signature must verify against the key the proof names")

	// §4.3: the method and the target are covered, so a proof for one request
	// cannot be replayed onto another.
	assert.Equal(t, method, claims["htm"], "htm is compared case-sensitively")
	assert.Equal(t, uri, claims["htu"])
	assert.NotEmpty(t, claims["jti"], "a proof without a jti cannot be refused twice")
	_, hasIAT := claims["iat"]
	assert.True(t, hasIAT, "the freshness window is measured against iat")

	if accessToken == "" {
		assert.NotContains(t, claims, "ath",
			"a proof for the request that obtains a token must not hash a token that does not exist yet")
	} else {
		sum := sha256.Sum256([]byte(accessToken))
		assert.Equal(t, base64.RawURLEncoding.EncodeToString(sum[:]), claims["ath"],
			"ath binds the proof to the token it accompanies")
	}
	return claims
}

func decodeSegment(t *testing.T, segment string) map[string]any {
	t.Helper()
	var out map[string]any
	require.NoError(t, json.Unmarshal(decodeSegmentRaw(t, segment), &out))
	return out
}

func decodeSegmentRaw(t *testing.T, segment string) []byte {
	t.Helper()
	// RawURLEncoding, so a padded segment fails here rather than being silently
	// accepted — which is the difference between testing the encoder and
	// testing this test.
	raw, err := base64.RawURLEncoding.DecodeString(segment)
	require.NoError(t, err, "segments must be base64url with no padding")
	return raw
}

// publicKeyFromJWK rebuilds the P-256 point the JWK names.
func publicKeyFromJWK(t *testing.T, jwk map[string]any) *ecdsa.PublicKey {
	t.Helper()

	x := decodeSegmentRaw(t, jwk["x"].(string))
	y := decodeSegmentRaw(t, jwk["y"].(string))
	require.Len(t, x, 32, "a P-256 coordinate is 32 bytes, left-padded")
	require.Len(t, y, 32)

	return &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
}

// -----------------------------------------------------------------------------
// The proofs this client builds
// -----------------------------------------------------------------------------

func TestAnExchangeProofVerifies(t *testing.T) {
	key := clientKeyForTest(t)

	proof, err := key.Proof("POST", "/v1/aksk/token", "")
	require.NoError(t, err)

	verifyProof(t, proof, "POST", "/v1/aksk/token", "")
}

func TestAResourceProofCarriesTheTokenHash(t *testing.T) {
	key := clientKeyForTest(t)

	const token = "eyJhbGciOiJSUzI1NiJ9.payload.signature"
	proof, err := key.Proof("GET", "/v1/usage", token)
	require.NoError(t, err)

	verifyProof(t, proof, "GET", "/v1/usage", token)
}

// A proof is for one request and one moment.
//
// This is the property that makes it worth the format: a proof read off a log is
// not a credential, because it names a method and a path and carries a jti the
// server will refuse a second time.
func TestAProofDoesNotVerifyForAnotherRequest(t *testing.T) {
	key := clientKeyForTest(t)

	proof, err := key.Proof("GET", "/v1/usage", "")
	require.NoError(t, err)

	parts := strings.Split(proof, ".")
	require.Len(t, parts, 3)

	header := decodeSegment(t, parts[0])
	pub := publicKeyFromJWK(t, header["jwk"].(map[string]any))
	sig := decodeSegmentRaw(t, parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))

	// The signature itself is fine — that is the point. What makes the proof
	// unusable elsewhere is the claim it covers, and a verifier that skipped the
	// claim comparison would accept this.
	require.True(t, ecdsa.Verify(pub, digest[:],
		new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])))

	claims := decodeSegment(t, parts[1])
	assert.NotEqual(t, "POST", claims["htm"])
	assert.NotEqual(t, "/v1/aksk/token", claims["htu"])
}

func TestEachProofHasItsOwnJTI(t *testing.T) {
	key := clientKeyForTest(t)

	seen := map[string]bool{}
	for i := 0; i < 16; i++ {
		proof, err := key.Proof("GET", "/v1/usage", "")
		require.NoError(t, err)

		jti, _ := decodeSegment(t, strings.Split(proof, ".")[1])["jti"].(string)
		require.NotEmpty(t, jti)
		require.False(t, seen[jti], "a repeated jti is refused by the platform's replay guard")
		seen[jti] = true
	}
}

// knownKeyPEM is a P-256 key, and knownJWK / knownThumbprint are what an
// implementation that is not this one says about it.
//
// # Why a literal, and not the package's own arithmetic
//
// A test that rebuilds the canonical JSON the way the implementation does agrees
// with the implementation by construction: reorder the members in both and it
// still passes, while the platform rejects every proof. The values below were
// produced outside Go — the public point by scalar multiplication in Python over
// the P-256 parameters, the canonical string by hand per RFC 7638 §3.2, and the
// digest by hashlib — so agreement between them and this package is evidence
// rather than tautology.
//
// The thumbprint is what `cnf.jkt` carries and what the owner's binding list
// shows, so an implementation that is merely self-consistent is not enough.
const (
	knownKeyPEM = `-----BEGIN PRIVATE KEY-----
MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgp8EnRuwQZfD+U4Tw
mZoGTnI6bnByGkFV1/x52R1akmehRANCAAQmBy8zGp4LFF+pPc0JxYLj+HOwfVqc
ETzrlqjgbJgZz8FPQXz4qsenN9pvtMQ69ebcpB4b5SscRWvhUG0smr33
-----END PRIVATE KEY-----
`
	knownJWK        = `{"crv":"P-256","kty":"EC","x":"JgcvMxqeCxRfqT3NCcWC4_hzsH1anBE865ao4GyYGc8","y":"wU9BfPiqx6c32m-0xDr15tykHhvlKxxFa-FQbSyavfc"}`
	knownThumbprint = "Kf-y4af5ZtyDQrdbIfL85QOeWsTtkvY-QtqEFAvEFVA"
)

func TestTheJWKAndThumbprintMatchAnIndependentComputation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client-key.pem")
	require.NoError(t, os.WriteFile(path, []byte(knownKeyPEM), 0o600))

	key, err := auth.LoadOrCreateClientKey(path)
	require.NoError(t, err)

	// The exact bytes, not a parsed comparison: the platform hashes this string,
	// so member order and the absence of whitespace are part of the value.
	assert.Equal(t, knownJWK, key.JWK())
	assert.Equal(t, knownThumbprint, key.Thumbprint())

	// And the proof carries that same JWK, so what the platform binds is what the
	// console shows.
	proof, err := key.Proof("POST", "/v1/aksk/token", "")
	require.NoError(t, err)

	header := decodeSegment(t, strings.Split(proof, ".")[0])
	encoded, err := json.Marshal(header["jwk"])
	require.NoError(t, err)
	assert.JSONEq(t, knownJWK, string(encoded))

	assert.NotContains(t, key.JWK(), `"d"`, "the public JWK must not carry the private scalar")
}

// The key file is a credential and is written as one.
func TestTheClientKeyIsStoredWithOwnerOnlyPermissions(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/nested/client-key.pem"

	_, err := auth.LoadOrCreateClientKey(path)
	require.NoError(t, err)

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(),
		"a private key another local account can read is a key that account can use")
}

// A key that is already on disk with looser permissions is tightened when it is
// loaded.
//
// Creating it 0600 covers the files this package writes. It does not cover the
// ones it did not: a key made by an earlier version, or by an operator following
// the platform's own `openssl` instructions under a permissive umask. Nothing
// else in this package ever writes the file again, so without this the loose mode
// is permanent — and it is invisible, because the key works.
func TestALooselyPermittedKeyIsTightenedOnLoad(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/client-key.pem"

	// A key as an operator would have made it, world-readable.
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	writeKeyFile(t, path, priv)
	require.NoError(t, os.Chmod(path, 0o644))

	key, err := auth.LoadOrCreateClientKey(path)
	require.NoError(t, err, "a loose mode is not a reason to refuse a key the user already has")
	require.NotEmpty(t, key.Thumbprint())

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

// Loading an existing key must not replace it.
//
// A regenerated key would be a key the platform has never seen bound: the next
// exchange would rebind, evict whatever other machine was bound, and notify the
// owner — for a command that only meant to read its own status.
func TestLoadingAKeyTwiceKeepsTheSameKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client-key.pem")

	first, err := auth.LoadOrCreateClientKey(path)
	require.NoError(t, err)
	second, err := auth.LoadOrCreateClientKey(path)
	require.NoError(t, err)

	assert.Equal(t, first.Thumbprint(), second.Thumbprint())
	assert.Equal(t, first.JWK(), second.JWK())
}

// writeKeyFile stores an EC key as an unencrypted PKCS#8 PEM, the form the
// loader accepts.
func writeKeyFile(t *testing.T, path string, key *ecdsa.PrivateKey) {
	t.Helper()

	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path,
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600))
}

// A key in either of the encodings an operator is likely to have made is read.
//
// # Why both, and why it is not tidiness
//
// This package writes PKCS#8, which is what `openssl genpkey` emits. The
// platform's own documentation for an access-key client tells the reader to run
// `openssl ecparam -name prime256v1 -genkey`, which emits SEC 1 — the same key in
// a different wrapper. Accepting one and not the other refuses a key that is
// perfectly correct, with an error that names the PEM block rather than the
// encoding, so the reader checks the key instead of the file format.
func TestBothPrivateKeyEncodingsAreRead(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	pkcs8, err := x509.MarshalPKCS8PrivateKey(priv)
	require.NoError(t, err)
	sec1, err := x509.MarshalECPrivateKey(priv)
	require.NoError(t, err)

	// The same key, so the thumbprint the platform would bind is the same one.
	// That is the property being asserted: not "both parse" but "both are the
	// same key".
	want := ""
	for _, tc := range []struct {
		name  string
		block *pem.Block
	}{
		{"PKCS#8 (openssl genpkey)", &pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}},
		{"SEC 1 (openssl ecparam, the platform's own instructions)", &pem.Block{Type: "EC PRIVATE KEY", Bytes: sec1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "client-key.pem")
			require.NoError(t, os.WriteFile(path, pem.EncodeToMemory(tc.block), 0o600))

			key, err := auth.LoadOrCreateClientKey(path)
			require.NoError(t, err, "a key this correct must not be refused over its wrapper")

			if want == "" {
				want = key.Thumbprint()
			}
			assert.Equal(t, want, key.Thumbprint(), "both encodings are the same key")
		})
	}
}

// A PEM block of the wrong type says so, rather than being passed to a parser
// that will fail with something less specific.
func TestAnUnrecognisedPEMTypeIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client-key.pem")
	require.NoError(t, os.WriteFile(path,
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("not a key")}), 0o600))

	_, err := auth.LoadOrCreateClientKey(path)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "CERTIFICATE", "the message must name what it found")
}

// A key file that is not an EC P-256 key must be refused rather than used.
//
// The alternative — accepting it and failing at the server — is the failure this
// check exists to move forward: a proof signed with the wrong curve is rejected
// as "invalid proof", which says nothing about the file.
func TestANonP256KeyFileIsRejected(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/client-key.pem"

	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	writeKeyFile(t, path, key)

	_, err = auth.LoadOrCreateClientKey(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "P-256")
}
