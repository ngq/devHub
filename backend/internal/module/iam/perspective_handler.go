package iam

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

type PerspectiveHandler struct {
	svc *PerspectiveService
}

func NewPerspectiveHandler(svc *PerspectiveService) *PerspectiveHandler {
	return &PerspectiveHandler{svc: svc}
}

func perspectiveUser(ctx gorp.Context) (int64, bool) {
	claims, ok := gorp.ClaimsFromContext(ctx)
	if !ok || claims == nil || claims.SubjectID <= 0 {
		httpx.Error(ctx, errors.Unauthorized("未认证"))
		return 0, false
	}
	req := ctx.Request()
	if req.URL.RawQuery != "" || req.Method == http.MethodGet && req.ContentLength != 0 {
		httpx.Error(ctx, errors.BadRequest("工作视角接口不接受查询参数或读取请求体"))
		return 0, false
	}
	ctx.SetHeader("Cache-Control", "no-store")
	return claims.SubjectID, true
}

func (h *PerspectiveHandler) GetMine(ctx gorp.Context) {
	userID, ok := perspectiveUser(ctx)
	if !ok {
		return
	}
	prefs, err := h.svc.get(ctx.Context(), userID)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, prefs)
}

func (h *PerspectiveHandler) SaveMine(ctx gorp.Context) {
	userID, ok := perspectiveUser(ctx)
	if !ok {
		return
	}
	var patch perspectivePatch
	if !decodePerspectivePatch(http.MaxBytesReader(nil, ctx.Request().Body, 4096), &patch) {
		httpx.Error(ctx, errors.BadRequest("工作视角偏好参数错误"))
		return
	}
	prefs, err := h.svc.save(ctx.Context(), userID, patch)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, prefs)
}

// Struct binding accepts case-insensitive and duplicate keys, and conflates
// null with omission. Consume the exact field names and typed values instead.
func decodePerspectivePatch(body io.Reader, p *perspectivePatch) bool {
	dec := json.NewDecoder(body)
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return false
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return false
		}
		switch key {
		case "expected_revision":
			if p.expected != nil || dec.Decode(&p.expected) != nil || p.expected == nil {
				return false
			}
		case "selected_perspectives":
			if p.selected != nil || dec.Decode(&p.selected) != nil || p.selected == nil {
				return false
			}
		case "primary_perspective":
			if p.setPrimary || dec.Decode(&p.primary) != nil {
				return false
			}
			p.setPrimary = true
		case "startup_mode":
			if p.startupMode != nil || dec.Decode(&p.startupMode) != nil || p.startupMode == nil {
				return false
			}
		case "default_perspectives":
			if p.defaults != nil || dec.Decode(&p.defaults) != nil || p.defaults == nil {
				return false
			}
		case "default_primary":
			if p.setDefaultPrimary || dec.Decode(&p.defaultPrimary) != nil {
				return false
			}
			p.setDefaultPrimary = true
		case "onboarding_completed":
			if p.completed != nil || dec.Decode(&p.completed) != nil || p.completed == nil {
				return false
			}
		default:
			return false
		}
	}
	if token, err := dec.Token(); err != nil || token != json.Delim('}') {
		return false
	}
	_, err := dec.Token()
	return err == io.EOF
}
