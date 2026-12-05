package setup

import (
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// Handler handles setup status, connection testing, and database initialization endpoints.
type Handler struct {
	svc *Service
}

// NewHandler creates a setup HTTP Handler.
func NewHandler(svc *Service) *Handler {
	if svc == nil {
		svc = NewService(Options{Initialized: true})
	}
	return &Handler{svc: svc}
}

// Status returns whether the database is already initialized.
func (h *Handler) Status(ctx gorp.Context) {
	httpx.Success(ctx, h.svc.GetStatus())
}

// TestConnection tests database server connectivity without modifying data or config.
func (h *Handler) TestConnection(ctx gorp.Context) {
	if h.svc.IsInitialized() {
		httpx.Error(ctx, errors.Forbidden("数据库已完成初始化，禁止重复操作"))
		return
	}

	var req DatabaseInitInput
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请完整填写有效的数据库连接参数"))
		return
	}
	res, err := h.svc.TestConnection(ctx.Context(), req)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

// InitializeDatabase creates the database if needed, applies goose migrations, seeds initial data,
// persists configuration to config/app.yaml, and triggers service readiness.
func (h *Handler) InitializeDatabase(ctx gorp.Context) {
	if h.svc.IsInitialized() {
		httpx.Error(ctx, errors.Forbidden("数据库已完成初始化，禁止重复初始化"))
		return
	}

	var req DatabaseInitInput
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请完整填写有效的数据库连接参数"))
		return
	}
	res, err := h.svc.InitializeDatabase(ctx.Context(), req)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}
