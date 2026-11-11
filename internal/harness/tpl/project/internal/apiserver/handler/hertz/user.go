package handler

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/route"
	"github.com/onexstack/onexstack/pkg/errorsx"
	{{- if .Web.WithOTel}}
	"go.opentelemetry.io/otel"

	"{{.M.ModuleName}}/internal/{{.Web.Name}}/pkg/metrics"
	{{- end}}

	{{.Web.APIImportPath}}
)

// Login logs in a user and returns a JWT Token.
func (h *Handler) Login(c context.Context, ctx *app.RequestContext) {
	var rq {{.M.APIAlias}}.LoginRequest
	if err := ctx.BindAndValidate(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateLoginRequest(c, &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().Login(c, &rq)
	writeResponse(ctx, resp, err)
}

// RefreshToken refreshes the JWT Token.
func (h *Handler) RefreshToken(c context.Context, ctx *app.RequestContext) {
	var rq {{.M.APIAlias}}.RefreshTokenRequest
	if err := ctx.BindAndValidate(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}

	resp, err := h.biz.UserV1().RefreshToken(c, &rq)
	writeResponse(ctx, resp, err)
}

// ChangePassword changes the user's password.
func (h *Handler) ChangePassword(c context.Context, ctx *app.RequestContext) {
	var rq {{.M.APIAlias}}.ChangePasswordRequest
	rq.UserID = ctx.Param("userID")
	if err := ctx.BindAndValidate(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateChangePasswordRequest(c, &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().ChangePassword(c, &rq)
	writeResponse(ctx, resp, err)
}

// CreateUser handles the HTTP request to create a new user.
func (h *Handler) CreateUser(c context.Context, ctx *app.RequestContext) {
	{{- if .Web.WithOTel}}
	c, span := otel.Tracer("handler").Start(c, "Handler.CreateUser")
	defer span.End()

	metrics.M.RecordResourceCreate(c, "user")
	{{- end}}

	var rq {{.M.APIAlias}}.CreateUserRequest
	if err := ctx.BindAndValidate(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateCreateUserRequest(c, &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().Create(c, &rq)
	writeResponse(ctx, resp, err)
}

// UpdateUser handles the HTTP request to update an existing user's details.
func (h *Handler) UpdateUser(c context.Context, ctx *app.RequestContext) {
	var rq {{.M.APIAlias}}.UpdateUserRequest
	rq.UserID = ctx.Param("userID")
	if err := ctx.BindAndValidate(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateUpdateUserRequest(c, &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().Update(c, &rq)
	writeResponse(ctx, resp, err)
}

// DeleteUser handles the HTTP request to delete a single user specified by URI parameters.
func (h *Handler) DeleteUser(c context.Context, ctx *app.RequestContext) {
	var rq {{.M.APIAlias}}.DeleteUserRequest
	rq.UserID = ctx.Param("userID")
	if err := h.val.ValidateDeleteUserRequest(c, &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().Delete(c, &rq)
	writeResponse(ctx, resp, err)
}

// GetUser retrieves details of a specific user based on the request parameters.
func (h *Handler) GetUser(c context.Context, ctx *app.RequestContext) {
	{{- if .Web.WithOTel}}
	c, span := otel.Tracer("handler").Start(c, "Handler.GetUser")
	defer span.End()

	metrics.M.RecordResourceGet(c, "user")
	{{- end}}

	var rq {{.M.APIAlias}}.GetUserRequest
	rq.UserID = ctx.Param("userID")
	if err := h.val.ValidateGetUserRequest(c, &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().Get(c, &rq)
	writeResponse(ctx, resp, err)
}

// ListUser retrieves a list of users based on query parameters.
func (h *Handler) ListUser(c context.Context, ctx *app.RequestContext) {
	var rq {{.M.APIAlias}}.ListUserRequest
	if err := ctx.BindAndValidate(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateListUserRequest(c, &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.UserV1().List(c, &rq)
	writeResponse(ctx, resp, err)
}

func init() {
	Register(func(group *route.RouterGroup, handler *Handler, mws ...app.HandlerFunc) {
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
