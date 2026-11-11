// Copyright 2026 Lingfei Kong <colin404@foxmail.com>
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package bearer authenticates requests carrying the HS256 bearer token this
// platform issues at POST /v1/auth/login, and answers the one authorization
// question a browser-facing surface asks: is this caller an administrator?
//
// # Why it is not under a service
//
// The token is minted by oai-chat-apiserver and validated by more than one
// service — chat's own routes, and the agent service's management surface. This
// package began as internal/chat/pkg/middleware/auth.go. Leaving it there would
// have made the agent service depend on a chat-owned package, which is the wrong
// direction (the agent is not chat's downstream), and it is the kind of
// duplicate that drifts: two parsers, two claim structs, and an "authenticated
// here, 401 there" that only shows up in production.
//
// # What is still weak, and where that is fixed
//
// This package decides *who* the caller is from the token, and nothing about
// whether the token was earned: the login endpoint's providers do not verify
// credentials, so the identity is asserted, not proven. That is a property of
// the issuer, documented there (see biz/v1/auth). What this package must get
// right is the opposite direction — that a caller cannot *claim* a role it was
// not granted — which is why roles travel inside the signed token and are never
// read from the request.
package bearer

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
)

// Claims holds the custom claims this platform's tokens carry.
//
// IsSRE and IsAdmin are two independent grants, not two names for one thing:
// the command tree gates different commands on each (x-sre-only / x-admin-only),
// and collapsing them would make x-sre-only mean x-admin-only. A token may carry
// either, both, or neither.
type Claims struct {
	UserID string `json:"user_id"`
	// Name is the display name the login provider reported, so a surface that
	// has to name the caller in a record can name a person rather than an
	// identifier. It is empty on tokens minted before the claim existed, and
	// callers fall back to UserID.
	Name     string `json:"name,omitempty"`
	OpenID   string `json:"open_id,omitempty"`
	Provider string `json:"provider"`
	IsSRE    bool   `json:"is_sre,omitempty"`
	// IsAdmin marks a platform administrator. It is set by the issuer from the
	// deployment's configured admin list, and it is what the management surface
	// requires. A token minted before this claim existed carries it as false,
	// which is the safe direction: unknown privileges are not granted.
	IsAdmin bool `json:"is_admin,omitempty"`
	jwt.RegisteredClaims
}

const claimsKey = "jwt_claims"

// AuthWithMode validates the Bearer JWT token in the Authorization header or the
// "token" query parameter (used by the WebSocket upgrade path).
//
// When anonymousAuth is true, requests without a valid token are not rejected;
// instead they are assigned a default anonymous identity (user_id="anonymous",
// Provider="anonymous"). This is the equivalent of Kubernetes
// --anonymous-auth=true, and the platform's option validation refuses to start
// with it on (pkg/options/auth_options.go) — a token-less caller that receives
// an identity is the one outcome an identity check must not produce.
//
// When authzMode is "AlwaysAllow", the middleware injects admin-level claims
// unconditionally and never blocks. Useful for local debugging, and likewise
// refused at startup by the option validation.
//
// When authzMode is "AlwaysDeny", **every** request is refused with 403 —
// including one carrying a perfectly valid token. The name suggests "deny what
// fails validation"; it does not mean that, and a deployment that sets it to
// "lock things down" locks them down completely. Any other value (including "")
// means standard token validation.
func AuthWithMode(secret string, anonymousAuth bool, authzMode string) gin.HandlerFunc {
	// AlwaysAllow: inject admin claims and let everything through.
	if authzMode == "AlwaysAllow" {
		return func(c *gin.Context) {
			c.Set(claimsKey, &Claims{
				UserID:   "admin",
				Provider: "always-allow",
				IsSRE:    true,
				IsAdmin:  true,
			})
			c.Next()
		}
	}

	// AlwaysDeny: block every request.
	if authzMode == "AlwaysDeny" {
		return func(c *gin.Context) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    "Forbidden",
				"message": "Authorization mode is AlwaysDeny",
			})
		}
	}

	return func(c *gin.Context) {
		tokenStr := extractToken(c)

		// Anonymous auth: inject anonymous claims and proceed.
		if tokenStr == "" && anonymousAuth {
			c.Set(claimsKey, &Claims{
				UserID:   "anonymous",
				Provider: "anonymous",
			})
			c.Next()
			return
		}

		if tokenStr == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    "Unauthorized",
				"message": "Missing authorization token",
			})
			return
		}

		claims := &Claims{}
		token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(secret), nil
		})
		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    "Unauthorized",
				"message": "Invalid or expired token",
			})
			return
		}

		c.Set(claimsKey, claims)
		c.Next()
	}
}

// Auth validates the Bearer JWT token. It is AuthWithMode(secret, false, "") and
// exists because most call sites want exactly that.
func Auth(secret string) gin.HandlerFunc {
	return AuthWithMode(secret, false, "")
}

// RequireAdmin refuses a request whose caller is not an administrator.
//
// It must be installed **after** AuthWithMode: that middleware is what puts the
// claims in the context, and gin runs a group's handlers in the order they were
// given.
//
// # Why it answers 500 when no claims are present
//
// That case means the route was mounted without AuthWithMode — a wiring bug, not
// a permission decision. Reporting it as 403 would file our bug under the
// caller's name and hide it in a log of refused requests; 500 says whose problem
// it is. The direction is the safe one either way: no claims, no access.
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := ClaimsFrom(c)
		if !ok {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"code":    "Internal",
				"message": "the administrator check ran without an authenticated caller",
			})
			return
		}
		if !claims.IsAdmin {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    "Forbidden",
				"message": "administrator role required",
			})
			return
		}
		c.Next()
	}
}

// ClaimsFrom retrieves the JWT claims stored by the Auth middleware.
func ClaimsFrom(c *gin.Context) (*Claims, bool) {
	v, exists := c.Get(claimsKey)
	if !exists {
		return nil, false
	}
	claims, ok := v.(*Claims)
	return claims, ok
}

func extractToken(c *gin.Context) string {
	// Prefer Authorization header.
	h := c.GetHeader("Authorization")
	if after, ok := strings.CutPrefix(h, "Bearer "); ok {
		return strings.TrimSpace(after)
	}
	// Fall back to query param (WebSocket upgrade doesn't send headers).
	return c.Query("token")
}
