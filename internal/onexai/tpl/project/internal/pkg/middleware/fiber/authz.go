package fiber

import (
	"log/slog"

	"github.com/gofiber/fiber/v2"

	"{{.M.ModuleName}}/internal/pkg/contextx"
	"{{.M.ModuleName}}/internal/pkg/errno"
)

// Authorizer defines the interface for authorization implementation.
type Authorizer interface {
	Authorize(subject, object, action string) (bool, error)
}

// AuthzMiddleware is a Fiber middleware for request authorization.
func AuthzMiddleware(authorizer Authorizer) fiber.Handler {
	return func(c *fiber.Ctx) error {
		subject := contextx.UserID(c.UserContext())
		object := c.Path()
		action := c.Method()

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

		return c.Next() // Continue processing the request.
	}
}
