package fiber

import (
	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel/trace"

	"{{.M.ModuleName}}/internal/pkg/contextx"
)

// Context is a middleware that injects common prefix fields to fiber.Ctx.
func Context() fiber.Handler {
	return func(c *fiber.Ctx) error {
		// Extract the TraceID from the current OpenTelemetry span in the request context.
		// If no span is present, a zero-value TraceID will be returned, which is still a valid string.
		traceID := trace.SpanFromContext(c.UserContext()).SpanContext().TraceID().String()

		// Create a new context with the extracted TraceID.
		// This makes the TraceID available via contextx.TraceID(ctx).
		ctx := contextx.WithTraceID(c.UserContext(), traceID)

		// Update the Fiber request's context with the new context containing the TraceID.
		c.SetUserContext(ctx)

		// Proceed to the next middleware or handler in the Fiber chain.
		return c.Next()
	}
}
