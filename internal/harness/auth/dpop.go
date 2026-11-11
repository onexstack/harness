// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// ProofType is the `typ` a DPoP proof's JOSE header must carry (RFC 9449 §4.2).
//
// It is what stops a proof being passed off as a token and a token as a proof,
// which is why the platform's verifier checks it before anything else.
const ProofType = "dpop+jwt"

// ProofAlgorithm is the signature algorithm this client uses.
//
// ES256 is the only one that matters here: the platform accepts ES256 and EdDSA,
// and the access-key exchange rejects a proof whose alg and key do not describe
// the same thing. P-256 is also what `openssl ecparam -name prime256v1` in the
// platform's own documentation produces, so the key an operator makes by hand
// works with the same code path.
const ProofAlgorithm = "ES256"

// proofHeader is a proof's JOSE header.
//
// The JWK is raw JSON rather than a typed struct because the platform's verifier
// treats an unexpected member as a *rejectable* fact: a JWK carrying `d` is a
// leaked private key, not a malformed one. Marshalling a struct that models only
// the public members would make it impossible to send such a member at all —
// which is fine — and would also hide the question of whether it is being sent.
// Keeping raw bytes in one place makes "what goes on the wire" answerable by
// reading this file.
type proofHeader struct {
	Typ string          `json:"typ"`
	Alg string          `json:"alg"`
	JWK json.RawMessage `json:"jwk"`
}

// proofClaims is a proof's payload.
//
// `omitempty` on ATH is load-bearing rather than cosmetic: a proof presented
// *with* an access token must carry `ath`, and one presented *without* must not.
// An empty-string `ath` is JSON-present and would be refused by the platform's
// verifier as a proof for a request that did not happen.
type proofClaims struct {
	JTI string `json:"jti"`
	HTM string `json:"htm"`
	HTU string `json:"htu"`
	IAT int64  `json:"iat"`
	ATH string `json:"ath,omitempty"`
}

// Proof builds one RFC 9449 proof over a request.
//
// # The two arguments that are not what they look like
//
// htu is the path the **server** will see, not the URL this process addresses.
// Every OneX service sits behind the zlink gateway, which is configured with
// `strip_listen_path: true`: a request to `/onex/agent/v1/usage` reaches the
// service as `/v1/usage`, and the verifier compares against what it sees. Sending
// the gateway path produces a proof that is well-formed, correctly signed, and
// refused every time — which is why the caller passes the path explicitly rather
// than letting this function read it off a URL. OneX's verifier compares only the
// path (it strips scheme, host, query and fragment from both sides), so a bare
// path is exactly the right thing to send.
//
// accessToken is empty for the two requests that *obtain* a credential — the
// access-key exchange and nothing else. A proof for those must carry no `ath`,
// because there is no token yet to hash. Passing the empty string is therefore
// the correct call, not an omission.
//
// # Why a fresh jti every time
//
// RFC 9449 §4.3 requires the server to refuse a second use of the same `jti`
// within the freshness window, and the platform does that with a Redis guard. So
// a proof is a single-use value: it must be built per request, never cached and
// re-sent. The transport does this for every request it authenticates.
func (k *ClientKey) Proof(method, htu, accessToken string) (string, error) {
	if method == "" || htu == "" {
		return "", fmt.Errorf("a proof needs both a method and a uri")
	}

	header, err := json.Marshal(proofHeader{
		Typ: ProofType,
		Alg: ProofAlgorithm,
		JWK: k.marshalJWK(),
	})
	if err != nil {
		return "", fmt.Errorf("encode proof header: %w", err)
	}

	claims := proofClaims{
		JTI: uuid.NewString(),
		HTM: method,
		HTU: htu,
		IAT: time.Now().Unix(),
	}
	if accessToken != "" {
		sum := sha256.Sum256([]byte(accessToken))
		claims.ATH = base64.RawURLEncoding.EncodeToString(sum[:])
	}

	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("encode proof claims: %w", err)
	}

	// RawURLEncoding, no padding. The platform decodes every segment with
	// RawURLEncoding, so a padded proof fails at `split` with an error that
	// names base64 rather than the padding.
	b64 := base64.RawURLEncoding.EncodeToString
	signing := b64(header) + "." + b64(payload)

	return signing + "." + b64(k.sign([]byte(signing))), nil
}

// sign produces the JWS signature over the signing input.
//
// # R‖S, not ASN.1 DER
//
// This is the mistake the platform's own documentation calls out (RFC 22 §5.2),
// and it is worth restating here because the standard library's most obvious
// function is the wrong one: `ecdsa.SignASN1` returns a DER SEQUENCE whose length
// varies with the values of r and s, while JWS defines an ES256 signature as
// exactly 64 bytes — r and s each left-padded to 32. A DER signature is
// well-formed, verifies under `ecdsa.VerifyASN1`, and is rejected by every JWS
// verifier, including this platform's, with an error about the signature's
// length. There is a test asserting it cannot be re-introduced here.
func (k *ClientKey) sign(signingInput []byte) []byte {
	digest := sha256.Sum256(signingInput)

	// Sign (not SignASN1): returns the two integers, whose encoding is ours to
	// choose.
	r, s, err := ecdsa.Sign(rand.Reader, k.priv, digest[:])
	if err != nil {
		// crypto/ecdsa only fails when the randomness source does, which is a
		// condition this process cannot continue past anyway.
		panic(fmt.Sprintf("ecdsa.Sign: %v", err))
	}

	size := (k.priv.Curve.Params().BitSize + 7) / 8
	sig := make([]byte, 2*size)
	r.FillBytes(sig[:size])
	s.FillBytes(sig[size:])
	return sig
}

// ProofAgeWindow is the freshness window the platform applies to a proof's `iat`.
//
// It is the verifier's default (dpop.DefaultMaxAge, five minutes) and it is
// restated here only so a caller can explain a refusal that is really a clock
// problem: "iat is 7m12s away, beyond the 5m0s window" is what a machine whose
// clock has drifted receives, and it reads like an authentication failure.
const ProofAgeWindow = 5 * time.Minute

// ExplainIATSkew returns a non-empty hint when t is far enough from now that a
// proof built with it would be refused for no reason an operator would guess.
func ExplainIATSkew(t time.Time) string {
	if skew := time.Since(t); skew > ProofAgeWindow || skew < -ProofAgeWindow {
		return "本机时钟与平台相差 " + strconv.FormatInt(int64(skew.Round(time.Second)/time.Second), 10) +
			" 秒，超出 DPoP 允许的 " + ProofAgeWindow.String() + " 窗口"
	}
	return ""
}
