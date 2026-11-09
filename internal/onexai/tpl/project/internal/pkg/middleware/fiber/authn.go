package fiber

import (
	"context"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/onexstack/onexstack/pkg/core"
	"github.com/onexstack/onexstack/pkg/errorsx"
	"github.com/onexstack/onexstack/pkg/token"

	"{{.M.ModuleName}}/internal/pkg/contextx"
	"{{.M.ModuleName}}/internal/pkg/errno"
	"{{.M.ModuleName}}/internal/pkg/known"
	"{{.M.ModuleName}}/internal/{{.Web.Name}}/model"
)

// UserRetriever is an interface for retrieving user information based on username.
type UserRetriever interface {
	// GetUser retrieves user information by user ID.
	GetUser(ctx context.Context, userID string) (*model.UserM, error)
}

// writeError writes a standardized JSON error response.
func writeError(c *fiber.Ctx, err error) error {
	errx := errorsx.FromError(err)
	return c.Status(errx.Code).JSON(core.ErrorResponse{
		Reason:   errx.Reason,
		Message:  errx.Message,
		Metadata: errx.Metadata,
	})
}

// AuthnMiddleware is an authentication middleware used to extract and validate the token from fiber.Ctx.
func AuthnMiddleware(retriever UserRetriever) fiber.Handler {
	return func(c *fiber.Ctx) error {
		// Extract the bearer token from the Authorization header.
		header := c.Get("Authorization")
		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			return writeError(c, errno.ErrTokenInvalid.WithMessage("missing or malformed Authorization header"))
		}

		// Parse the JWT Token and extract the user ID from its claims.
		claims, err := token.GetClaims(parts[1])
		if err != nil {
			slog.Error("failed to parse request", "error", err)
			return writeError(c, errno.ErrTokenInvalid.WithMessage("%s", err.Error()))
		}

		userID, _ := claims[string(known.XUserID)].(string)
		if userID == "" {
			return writeError(c, errno.ErrTokenInvalid)
		}

		slog.Info("token parsing successful", "user_id", userID)

		user, err := retriever.GetUser(c.UserContext(), userID)
		if err != nil {
			return writeError(c, errno.ErrUnauthenticated.WithMessage("%s", err.Error()))
		}

		ctx := contextx.WithUserID(c.UserContext(), user.UserID)
		ctx = contextx.WithUsername(ctx, user.Username)
		c.SetUserContext(ctx)

		return c.Next()
	}
}
