package handler

import (
	"github.com/kataras/iris/v12"
	"github.com/onexstack/onexstack/pkg/errorsx"
	{{- if .Web.WithOTel}}
	"go.opentelemetry.io/otel"

	"{{.M.ModuleName}}/internal/{{.Web.Name}}/pkg/metrics"
	{{- end}}

	{{.Web.APIImportPath}}
)

// Login logs in a user and returns a JWT Token.
func (h *Handler) Login(ctx iris.Context) {
	var rq {{.M.APIAlias}}.LoginRequest
	if err := ctx.ReadJSON(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateLoginRequest(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().Login(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// RefreshToken refreshes the JWT Token.
func (h *Handler) RefreshToken(ctx iris.Context) {
	var rq {{.M.APIAlias}}.RefreshTokenRequest
	if err := ctx.ReadJSON(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}

	resp, err := h.biz.UserV1().RefreshToken(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// ChangePassword changes the user's password.
func (h *Handler) ChangePassword(ctx iris.Context) {
	var rq {{.M.APIAlias}}.ChangePasswordRequest
	rq.UserID = ctx.Params().GetString("userID")
	if err := ctx.ReadJSON(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateChangePasswordRequest(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().ChangePassword(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// CreateUser handles the HTTP request to create a new user.
func (h *Handler) CreateUser(ctx iris.Context) {
	{{- if .Web.WithOTel}}
	c, span := otel.Tracer("handler").Start(ctx.Request().Context(), "Handler.CreateUser")
	defer span.End()

	ctx.ResetRequest(ctx.Request().WithContext(c))

	metrics.M.RecordResourceCreate(c, "user")
	{{- end}}

	var rq {{.M.APIAlias}}.CreateUserRequest
	if err := ctx.ReadJSON(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateCreateUserRequest(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().Create(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// UpdateUser handles the HTTP request to update an existing user's details.
func (h *Handler) UpdateUser(ctx iris.Context) {
	var rq {{.M.APIAlias}}.UpdateUserRequest
	rq.UserID = ctx.Params().GetString("userID")
	if err := ctx.ReadJSON(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateUpdateUserRequest(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().Update(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// DeleteUser handles the HTTP request to delete a single user specified by URI parameters.
func (h *Handler) DeleteUser(ctx iris.Context) {
	var rq {{.M.APIAlias}}.DeleteUserRequest
	rq.UserID = ctx.Params().GetString("userID")
	if err := h.val.ValidateDeleteUserRequest(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().Delete(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// GetUser retrieves details of a specific user based on the request parameters.
func (h *Handler) GetUser(ctx iris.Context) {
	{{- if .Web.WithOTel}}
	c, span := otel.Tracer("handler").Start(ctx.Request().Context(), "Handler.GetUser")
	defer span.End()

	ctx.ResetRequest(ctx.Request().WithContext(c))

	metrics.M.RecordResourceGet(c, "user")
	{{- end}}

	var rq {{.M.APIAlias}}.GetUserRequest
	rq.UserID = ctx.Params().GetString("userID")
	if err := h.val.ValidateGetUserRequest(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().Get(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// ListUser retrieves a list of users based on query parameters.
func (h *Handler) ListUser(ctx iris.Context) {
	var rq {{.M.APIAlias}}.ListUserRequest
	if err := ctx.ReadQuery(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateListUserRequest(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().List(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

func init() {
	Register(func(party iris.Party, handler *Handler, mws ...iris.Handler) {
		rg := party.Party("/users")
		rg.Post("/", handler.CreateUser)
		rg.Use(mws...)
		rg.Put("/{userID}/change-password", handler.ChangePassword)
		rg.Put("/{userID}", handler.UpdateUser)
		rg.Delete("/{userID}", handler.DeleteUser)
		rg.Get("/{userID}", handler.GetUser)
		rg.Get("/", handler.ListUser)
	})
}
