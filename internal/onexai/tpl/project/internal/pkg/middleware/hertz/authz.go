package hertz

import (
	"context"
	"log/slog"

	"github.com/cloudwego/hertz/pkg/app"

	"{{.M.ModuleName}}/internal/pkg/contextx"
	"{{.M.ModuleName}}/internal/pkg/errno"
)

// Authorizer defines the interface for authorization implementation.
type Authorizer interface {
	Authorize(subject, object, action string) (bool, error)
}

// AuthzMiddleware is a Hertz middleware for request authorization.
func AuthzMiddleware(authorizer Authorizer) app.HandlerFunc {
	return func(c context.Context, ctx *app.RequestContext) {
		subject := contextx.UserID(c)
		object := string(ctx.Path())
		action := string(ctx.Method())

		// Log authorization context information.
		slog.Info("build authorize context", "subject", subject, "object", object, "action", action)

		// Call the authorization interface for verification.
		if allowed, err := authorizer.Authorize(subject, object, action); err != nil || !allowed {
			writeError(ctx, errno.ErrPermissionDenied.WithMessage(
				"access denied: subject=%s, object=%s, action=%s, reason=%v",
				subject,
				object,
				action,
				err,
			))
			return
		}

		ctx.Next(c) // Continue processing the request.
	}
}
