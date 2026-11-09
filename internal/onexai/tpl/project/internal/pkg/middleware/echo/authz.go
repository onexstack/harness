package echo

import (
	"log/slog"

	"github.com/labstack/echo/v4"

	"{{.M.ModuleName}}/internal/pkg/contextx"
	"{{.M.ModuleName}}/internal/pkg/errno"
)

// Authorizer defines the interface for authorization implementation.
type Authorizer interface {
	Authorize(subject, object, action string) (bool, error)
}

// AuthzMiddleware is an Echo middleware for request authorization.
func AuthzMiddleware(authorizer Authorizer) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			subject := contextx.UserID(c.Request().Context())
			object := c.Request().URL.Path
			action := c.Request().Method

			// Log authorization context information.
			slog.Info("build authorize context", "subject", subject, "object", object, "action", action)

			// Call the authorization interface for verification.
			if allowed, err := authorizer.Authorize(subject, object, action); err != nil || !allowed {
				return writeError(c, errno.ErrPermissionDenied.WithMessage(
					"access denied: subject=%s, object=%s, action=%s, reason=%v",
					subject,
					object,
					action,
					err,
				))
			}

			return next(c) // Continue processing the request.
		}
	}
}
