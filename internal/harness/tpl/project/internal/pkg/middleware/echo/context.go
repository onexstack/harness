package echo

import (
	"github.com/labstack/echo/v4"
	"go.opentelemetry.io/otel/trace"

	"{{.M.ModuleName}}/internal/pkg/contextx"
)

// Context is a middleware that injects common prefix fields to echo.Context.
func Context() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			// Extract the TraceID from the current OpenTelemetry span in the request context.
			// If no span is present, a zero-value TraceID will be returned, which is still a valid string.
			traceID := trace.SpanFromContext(c.Request().Context()).SpanContext().TraceID().String()

			// Create a new context with the extracted TraceID.
			// This makes the TraceID available via contextx.TraceID(ctx).
			ctx := contextx.WithTraceID(c.Request().Context(), traceID)

			// Update the Echo request's context with the new context containing the TraceID.
			c.SetRequest(c.Request().WithContext(ctx))

			// Proceed to the next middleware or handler in the Echo chain.
			return next(c)
		}
	}
}
