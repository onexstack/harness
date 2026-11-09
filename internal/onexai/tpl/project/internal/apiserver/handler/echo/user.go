package handler

import (
	"github.com/labstack/echo/v4"
	"github.com/onexstack/onexstack/pkg/errorsx"
	{{- if .Web.WithOTel}}
	"go.opentelemetry.io/otel"

	"{{.M.ModuleName}}/internal/{{.Web.Name}}/pkg/metrics"
	{{- end}}

	{{.Web.APIImportPath}}
)

// Login logs in a user and returns a JWT Token.
func (h *Handler) Login(c echo.Context) error {
	var rq {{.M.APIAlias}}.LoginRequest
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateLoginRequest(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().Login(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// RefreshToken refreshes the JWT Token.
func (h *Handler) RefreshToken(c echo.Context) error {
	var rq {{.M.APIAlias}}.RefreshTokenRequest
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}

	resp, err := h.biz.UserV1().RefreshToken(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// ChangePassword changes the user's password.
func (h *Handler) ChangePassword(c echo.Context) error {
	var rq {{.M.APIAlias}}.ChangePasswordRequest
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateChangePasswordRequest(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().ChangePassword(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// CreateUser handles the HTTP request to create a new user.
func (h *Handler) CreateUser(c echo.Context) error {
	{{- if .Web.WithOTel}}
	ctx, span := otel.Tracer("handler").Start(c.Request().Context(), "Handler.CreateUser")
	defer span.End()

	c.SetRequest(c.Request().WithContext(ctx))

	metrics.M.RecordResourceCreate(ctx, "user")
	{{- end}}

	var rq {{.M.APIAlias}}.CreateUserRequest
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateCreateUserRequest(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().Create(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// UpdateUser handles the HTTP request to update an existing user's details.
func (h *Handler) UpdateUser(c echo.Context) error {
	var rq {{.M.APIAlias}}.UpdateUserRequest
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateUpdateUserRequest(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().Update(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// DeleteUser handles the HTTP request to delete a single user specified by URI parameters.
func (h *Handler) DeleteUser(c echo.Context) error {
	var rq {{.M.APIAlias}}.DeleteUserRequest
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateDeleteUserRequest(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().Delete(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// GetUser retrieves details of a specific user based on the request parameters.
func (h *Handler) GetUser(c echo.Context) error {
	{{- if .Web.WithOTel}}
	ctx, span := otel.Tracer("handler").Start(c.Request().Context(), "Handler.GetUser")
	defer span.End()

	c.SetRequest(c.Request().WithContext(ctx))

	metrics.M.RecordResourceGet(ctx, "user")
	{{- end}}

	var rq {{.M.APIAlias}}.GetUserRequest
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateGetUserRequest(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().Get(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// ListUser retrieves a list of users based on query parameters.
func (h *Handler) ListUser(c echo.Context) error {
	var rq {{.M.APIAlias}}.ListUserRequest
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateListUserRequest(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().List(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

func init() {
	Register(func(group *echo.Group, handler *Handler, mws ...echo.MiddlewareFunc) {
		rg := group.Group("/users")
		rg.POST("", handler.CreateUser)
		rg.Use(mws...)
		rg.PUT("/:userID/change-password", handler.ChangePassword)
		rg.PUT("/:userID", handler.UpdateUser)
		rg.DELETE("/:userID", handler.DeleteUser)
		rg.GET("/:userID", handler.GetUser)
		rg.GET("", handler.ListUser)
	})
}
