package handler

import (
	"github.com/gofiber/fiber/v2"
	"github.com/onexstack/onexstack/pkg/errorsx"
	{{- if .Web.WithOTel}}
	"go.opentelemetry.io/otel"

	"{{.M.ModuleName}}/internal/{{.Web.Name}}/pkg/metrics"
	{{- end}}

	{{.Web.APIImportPath}}
)

// Login logs in a user and returns a JWT Token.
func (h *Handler) Login(c *fiber.Ctx) error {
	var rq {{.M.APIAlias}}.LoginRequest
	if err := c.BodyParser(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateLoginRequest(c.UserContext(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().Login(c.UserContext(), &rq)
	return writeResponse(c, resp, err)
}

// RefreshToken refreshes the JWT Token.
func (h *Handler) RefreshToken(c *fiber.Ctx) error {
	var rq {{.M.APIAlias}}.RefreshTokenRequest
	if err := c.BodyParser(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}

	resp, err := h.biz.UserV1().RefreshToken(c.UserContext(), &rq)
	return writeResponse(c, resp, err)
}

// ChangePassword changes the user's password.
func (h *Handler) ChangePassword(c *fiber.Ctx) error {
	var rq {{.M.APIAlias}}.ChangePasswordRequest
	rq.UserID = c.Params("userID")
	if err := c.BodyParser(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateChangePasswordRequest(c.UserContext(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().ChangePassword(c.UserContext(), &rq)
	return writeResponse(c, resp, err)
}

// CreateUser handles the HTTP request to create a new user.
func (h *Handler) CreateUser(c *fiber.Ctx) error {
	{{- if .Web.WithOTel}}
	ctx, span := otel.Tracer("handler").Start(c.UserContext(), "Handler.CreateUser")
	defer span.End()

	c.SetUserContext(ctx)

	metrics.M.RecordResourceCreate(ctx, "user")
	{{- end}}

	var rq {{.M.APIAlias}}.CreateUserRequest
	if err := c.BodyParser(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateCreateUserRequest(c.UserContext(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().Create(c.UserContext(), &rq)
	return writeResponse(c, resp, err)
}

// UpdateUser handles the HTTP request to update an existing user's details.
func (h *Handler) UpdateUser(c *fiber.Ctx) error {
	var rq {{.M.APIAlias}}.UpdateUserRequest
	rq.UserID = c.Params("userID")
	if err := c.BodyParser(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateUpdateUserRequest(c.UserContext(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().Update(c.UserContext(), &rq)
	return writeResponse(c, resp, err)
}

// DeleteUser handles the HTTP request to delete a single user specified by URI parameters.
func (h *Handler) DeleteUser(c *fiber.Ctx) error {
	var rq {{.M.APIAlias}}.DeleteUserRequest
	rq.UserID = c.Params("userID")
	if err := h.val.ValidateDeleteUserRequest(c.UserContext(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().Delete(c.UserContext(), &rq)
	return writeResponse(c, resp, err)
}

// GetUser retrieves details of a specific user based on the request parameters.
func (h *Handler) GetUser(c *fiber.Ctx) error {
	{{- if .Web.WithOTel}}
	ctx, span := otel.Tracer("handler").Start(c.UserContext(), "Handler.GetUser")
	defer span.End()

	c.SetUserContext(ctx)

	metrics.M.RecordResourceGet(ctx, "user")
	{{- end}}

	var rq {{.M.APIAlias}}.GetUserRequest
	rq.UserID = c.Params("userID")
	if err := h.val.ValidateGetUserRequest(c.UserContext(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().Get(c.UserContext(), &rq)
	return writeResponse(c, resp, err)
}

// ListUser retrieves a list of users based on query parameters.
func (h *Handler) ListUser(c *fiber.Ctx) error {
	var rq {{.M.APIAlias}}.ListUserRequest
	if err := c.QueryParser(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateListUserRequest(c.UserContext(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.UserV1().List(c.UserContext(), &rq)
	return writeResponse(c, resp, err)
}

func init() {
	Register(func(group fiber.Router, handler *Handler, mws ...fiber.Handler) {
		rg := group.Group("/users")
		rg.Post("/", handler.CreateUser)
		rg.Use(mws...)
		rg.Put("/:userID/change-password", handler.ChangePassword)
		rg.Put("/:userID", handler.UpdateUser)
		rg.Delete("/:userID", handler.DeleteUser)
		rg.Get("/:userID", handler.GetUser)
		rg.Get("/", handler.ListUser)
	})
}
