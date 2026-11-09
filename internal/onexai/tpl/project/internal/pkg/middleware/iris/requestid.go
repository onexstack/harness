package iris

import (
	"github.com/google/uuid"
	"github.com/kataras/iris/v12"

	"{{.M.ModuleName}}/internal/pkg/contextx"
	"{{.M.ModuleName}}/internal/pkg/known"
)

// RequestIDMiddleware is an Iris middleware that ensures every HTTP request
// has a unique request ID. It extracts the `x-request-id` from the incoming
// request headers, or generates a new UUID if one is not present.
// This request ID is then injected into the request's `context.Context` for
// downstream access and also added to the HTTP response headers.
func RequestIDMiddleware() iris.Handler {
	return func(ctx iris.Context) {
		// Attempt to retrieve the request ID from the incoming `x-request-id` header.
		requestID := ctx.GetHeader(string(known.XRequestID))

		// If no request ID is provided in the header, generate a new UUID.
		if requestID == "" {
			requestID = uuid.New().String()
		}

		// Store the request ID in the request's context.Context using `contextx`.
		// This makes the request ID accessible to subsequent handlers and business logic.
		ctx.ResetRequest(ctx.Request().WithContext(contextx.WithRequestID(ctx.Request().Context(), requestID)))

		// Set the `x-request-id` header in the HTTP response, ensuring the client
		// receives the request ID for tracing and correlation.
		ctx.Header(string(known.XRequestID), requestID)

		// Proceed to the next middleware or handler in the Iris chain.
		ctx.Next()
	}
}
