package iris

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/kataras/iris/v12"
)

// NoCache is an Iris middleware that prevents clients from caching HTTP responses.
// It sets standard Cache-Control, Expires, and Last-Modified headers to
// ensure the client always fetches the fresh content.
func NoCache(ctx iris.Context) {
	ctx.Header("Cache-Control", "no-cache, no-store, max-age=0, must-revalidate")
	ctx.Header("Expires", "Thu, 01 Jan 1970 00:00:00 GMT")
	ctx.Header("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
	ctx.Next()
}

// CorsConfig holds configuration options for the CORS middleware.
type CorsConfig struct {
	// AllowedOrigins specifies a list of origins that may access the resource.
	// If set to ["*"], all origins are allowed.
	AllowedOrigins []string
	// AllowedMethods specifies the methods allowed when accessing the resource.
	AllowedMethods []string
	// AllowedHeaders specifies the headers that can be used when making the actual request.
	AllowedHeaders []string
	// AllowCredentials indicates whether or not the response to the request
	// can be exposed when the credentials flag is true.
	AllowCredentials bool
	// MaxAge indicates how long the results of a preflight request can be cached.
	MaxAge time.Duration
}

// DefaultCorsConfig provides a sensible default configuration for CORS.
func DefaultCorsConfig() CorsConfig {
	return CorsConfig{
		AllowedOrigins:   []string{"*"}, // Allow all origins by default
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Origin", "Content-Type", "Accept", "Authorization"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}
}

// Cors is an Iris middleware that handles Cross-Origin Resource Sharing (CORS) requests.
// It configures the necessary HTTP headers based on the provided CorsConfig.
func Cors(config CorsConfig) iris.Handler {
	return func(ctx iris.Context) {
		origin := ctx.GetHeader("Origin")
		var allowedOrigin string

		// Check if the origin is allowed
		if len(config.AllowedOrigins) == 0 || (len(config.AllowedOrigins) == 1 && config.AllowedOrigins[0] == "*") {
			allowedOrigin = "*"
		} else {
			for _, o := range config.AllowedOrigins {
				if o == origin {
					allowedOrigin = origin
					break
				}
			}
		}

		// Set response headers for all requests
		ctx.Header("Access-Control-Allow-Origin", allowedOrigin)
		ctx.Header("Access-Control-Allow-Methods", strings.Join(config.AllowedMethods, ", "))
		ctx.Header("Access-Control-Allow-Headers", strings.Join(config.AllowedHeaders, ", "))
		ctx.Header("Access-Control-Max-Age", fmt.Sprintf("%.0f", config.MaxAge.Seconds()))

		if config.AllowCredentials {
			ctx.Header("Access-Control-Allow-Credentials", "true")
		}

		// Handle preflight requests (OPTIONS method)
		if ctx.Method() == http.MethodOptions {
			ctx.StatusCode(http.StatusNoContent) // Use 204 No Content for preflight success
			return
		}

		ctx.Next() // Continue processing the actual request
	}
}

// Secure is an Iris middleware that adds security-related HTTP headers to responses.
// These headers help mitigate common web vulnerabilities.
func Secure(ctx iris.Context) {
	ctx.Header("X-Frame-Options", "DENY")           // Prevents clickjacking by forbidding embedding in iframes
	ctx.Header("X-Content-Type-Options", "nosniff") // Prevents browsers from MIME-sniffing a response away from the declared Content-Type
	ctx.Header("X-XSS-Protection", "1; mode=block") // Enables the XSS filter in browsers

	// Only apply HSTS over TLS connections
	if ctx.Request().TLS != nil {
		ctx.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains; preload")
	}
	ctx.Next()
}
