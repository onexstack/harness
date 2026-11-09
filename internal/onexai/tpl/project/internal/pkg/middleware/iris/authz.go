package iris

import (
	"log/slog"

	"github.com/kataras/iris/v12"

	"{{.M.ModuleName}}/internal/pkg/contextx"
	"{{.M.ModuleName}}/internal/pkg/errno"
)

// Authorizer defines the interface for authorization implementation.
type Authorizer interface {
	Authorize(subject, object, action string) (bool, error)
}

// AuthzMiddleware is an Iris middleware for request authorization.
func AuthzMiddleware(authorizer Authorizer) iris.Handler {
	return func(ctx iris.Context) {
		subject := contextx.UserID(ctx.Request().Context())
		object := ctx.Request().URL.Path
		action := ctx.Request().Method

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

		ctx.Next() // Continue processing the request.
	}
}
