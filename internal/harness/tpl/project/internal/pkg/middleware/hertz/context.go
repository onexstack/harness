package hertz

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"go.opentelemetry.io/otel/trace"

	"{{.M.ModuleName}}/internal/pkg/contextx"
)

// Context is a middleware that injects common prefix fields to hertz.RequestContext.
func Context() app.HandlerFunc {
	return func(c context.Context, ctx *app.RequestContext) {
		// Extract the TraceID from the current OpenTelemetry span in the request context.
		// If no span is present, a zero-value TraceID will be returned, which is still a valid string.
		traceID := trace.SpanFromContext(c).SpanContext().TraceID().String()

		// Create a new context with the extracted TraceID.
		// This makes the TraceID available via contextx.TraceID(ctx).
		c = contextx.WithTraceID(c, traceID)

		// Proceed to the next middleware or handler in the Hertz chain.
		ctx.Next(c)
	}
}
