package iris

import (
	"context"
	"log/slog"
	"strings"

	"github.com/kataras/iris/v12"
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
func writeError(ctx iris.Context, err error) {
	errx := errorsx.FromError(err)
	ctx.StopWithJSON(errx.Code, core.ErrorResponse{
		Reason:   errx.Reason,
		Message:  errx.Message,
		Metadata: errx.Metadata,
	})
}

// AuthnMiddleware is an authentication middleware used to extract and validate the token from iris.Context.
func AuthnMiddleware(retriever UserRetriever) iris.Handler {
	return func(ctx iris.Context) {
		// Extract the bearer token from the Authorization header.
		header := ctx.GetHeader("Authorization")
		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			writeError(ctx, errno.ErrTokenInvalid.WithMessage("missing or malformed Authorization header"))
			return
		}

		// Parse the JWT Token and extract the user ID from its claims.
		claims, err := token.GetClaims(parts[1])
		if err != nil {
			slog.Error("failed to parse request", "error", err)
			writeError(ctx, errno.ErrTokenInvalid.WithMessage("%s", err.Error()))
			return
		}

		userID, _ := claims[string(known.XUserID)].(string)
		if userID == "" {
			writeError(ctx, errno.ErrTokenInvalid)
			return
		}

		slog.Info("token parsing successful", "user_id", userID)

		user, err := retriever.GetUser(ctx.Request().Context(), userID)
		if err != nil {
			writeError(ctx, errno.ErrUnauthenticated.WithMessage("%s", err.Error()))
			return
		}

		c := contextx.WithUserID(ctx.Request().Context(), user.UserID)
		c = contextx.WithUsername(c, user.Username)
		ctx.ResetRequest(ctx.Request().WithContext(c))

		ctx.Next()
	}
}
