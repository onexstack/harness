// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Claims is what a platform token says about its holder, as far as this process
// can tell without verifying it.
//
// # Read this before using it for anything but output
//
// Nothing here is verified. The signature is not checked, the issuer is not
// checked, and the audience is not checked — this is the payload of a JWT that
// this process happens to hold, decoded so that `auth status` can answer "as
// whom, and until when" without a round trip. **It must never decide anything.**
//
// That is not a theoretical caution: the platform's whole design has the services
// verify tokens and the clients hold them, and a CLI that read a role out of this
// struct and acted on it would be a second, unverified authorization decision —
// one an attacker could satisfy by minting any unsigned token at all.
//
// What it is for: printing the account a credential belongs to, and reporting how
// long a token has left, on a command that must work while the platform is
// unreachable.
type Claims struct {
	// UserID is the platform account (`user-XXXXXX`), from the `x-user-id`
	// claim.
	//
	// It is deliberately not `sub`: the platform puts the business identifier in
	// `x-user-id` and every table references that, while `sub` is an identity
	// provider's name for something else. A CLI that displayed `sub` would show
	// an identifier that matches nothing a user can look up.
	UserID string
	// Username, Email and Name are the account's display fields, when present.
	Username string
	Email    string
	Name     string
	// Roles are the roles the *issuer* asserts. Reported, never acted on.
	Roles []string
	// AKSKID names the access key a machine token was bought with.
	AKSKID string
	// IssuedAt and ExpiresAt bound the token's life.
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// UnverifiedClaims decodes a JWT payload without verifying it.
//
// It returns the zero Claims and an error for anything that is not a JWT, so a
// caller can decide whether to report the omission or stay quiet.
func UnverifiedClaims(token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, fmt.Errorf("不是 JWT：应有 3 段，实际 %d 段", len(parts))
	}

	// The payload is base64url with no padding in every token this platform
	// issues; a padded one fails here rather than decoding to something wrong.
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, fmt.Errorf("JWT payload 不是 base64url: %w", err)
	}

	var payload struct {
		UserID   string   `json:"x-user-id"`
		Username string   `json:"username"`
		Email    string   `json:"email"`
		Name     string   `json:"name"`
		Roles    []string `json:"roles"`
		AKSKID   string   `json:"aksk"`
		IssuedAt int64    `json:"iat"`
		Expires  int64    `json:"exp"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return Claims{}, fmt.Errorf("JWT payload 不是 JSON: %w", err)
	}

	c := Claims{
		UserID:   payload.UserID,
		Username: payload.Username,
		Email:    payload.Email,
		Name:     payload.Name,
		Roles:    payload.Roles,
		AKSKID:   payload.AKSKID,
	}
	if payload.IssuedAt != 0 {
		c.IssuedAt = time.Unix(payload.IssuedAt, 0)
	}
	if payload.Expires != 0 {
		c.ExpiresAt = time.Unix(payload.Expires, 0)
	}
	return c, nil
}

// DisplayName is the most specific name the claims carry.
func (c Claims) DisplayName() string {
	for _, candidate := range []string{c.Name, c.Username, c.Email, c.UserID} {
		if candidate != "" {
			return candidate
		}
	}
	return ""
}

// MaskKey shortens an access key identifier for display.
//
// It is not a secret — the console renders it in full — but a list of full keys
// is harder to compare by eye than a list of prefixes, and the prefix is what
// distinguishes one from another.
func MaskKey(key string) string {
	if len(key) <= 10 {
		return key
	}
	return key[:10] + "…"
}

// MaskThumbprint shortens a key thumbprint for display.
//
// The full value is 43 characters of base64url; the console shows a shorter form
// too, and what a user compares against is the first few characters.
func MaskThumbprint(jkt string) string {
	if len(jkt) <= 8 {
		return jkt
	}
	return jkt[:8]
}
