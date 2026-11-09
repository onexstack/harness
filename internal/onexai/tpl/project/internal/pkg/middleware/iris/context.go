package iris

import (
	"github.com/kataras/iris/v12"
	"go.opentelemetry.io/otel/trace"

	"{{.M.ModuleName}}/internal/pkg/contextx"
)

// Context is a middleware that injects common prefix fields to iris.Context.
func Context() iris.Handler {
	return func(ctx iris.Context) {
		// Extract the TraceID from the current OpenTelemetry span in the request context.
		// If no span is present, a zero-value TraceID will be returned, which is still a valid string.
		traceID := trace.SpanFromContext(ctx.Request().Context()).SpanContext().TraceID().String()

		// Create a new context with the extracted TraceID.
		// This makes the TraceID available via contextx.TraceID(ctx).
		ctx.ResetRequest(ctx.Request().WithContext(contextx.WithTraceID(ctx.Request().Context(), traceID)))

		// Proceed to the next middleware or handler in the Iris chain.
		ctx.Next()
	}
}
