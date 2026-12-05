package iam

import (
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

type LoginRequest struct {
	Username    string `json:"username" binding:"required"`
	Password    string `json:"password" binding:"required"`
	CaptchaID   string `json:"captchaId"`
	CaptchaCode string `json:"captchaCode"`
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refreshToken" binding:"required"`
}

type AuthChangePasswordRequest struct {
	OldPassword string `json:"oldPassword" binding:"required"`
	NewPassword string `json:"newPassword" binding:"required,min=6"`
}

type AuthHandler struct {
	svc *AuthService
}

func NewAuthHandler(svc *AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

func (h *AuthHandler) Login(ctx gorp.Context) {
	var req LoginRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}

	ip := ctx.GetHeader("X-Real-IP")
	if ip == "" {
		ip = ctx.GetHeader("X-Forwarded-For")
	}
	tokenPair, err := h.svc.Login(ctx.Context(), req.Username, req.Password, req.CaptchaID, req.CaptchaCode, ip)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, tokenPair)
}

func (h *AuthHandler) Logout(ctx gorp.Context) {
	token := extractToken(ctx)
	if token == "" {
		httpx.Error(ctx, errors.BadRequest("缺少认证令牌"))
		return
	}
	if err := h.svc.Logout(ctx.Context(), token); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *AuthHandler) RefreshToken(ctx gorp.Context) {
	var req RefreshTokenRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}
	tokenPair, err := h.svc.RefreshToken(ctx.Context(), req.RefreshToken)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, tokenPair)
}

func (h *AuthHandler) Captcha(ctx gorp.Context) {
	captcha, err := h.svc.GenerateCaptcha(ctx.Context())
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, captcha)
}

func (h *AuthHandler) GetCurrentUser(ctx gorp.Context) {
	jwtClaims, ok := gorp.ClaimsFromContext(ctx)
	if !ok {
		httpx.Error(ctx, errors.BadRequest("未获取到认证信息"))
		return
	}
	user, err := h.svc.GetCurrentUser(ctx.Context(), jwtClaims.SubjectID)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, user)
}

func (h *AuthHandler) ChangePassword(ctx gorp.Context) {
	claims, ok := gorp.ClaimsFromContext(ctx)
	if !ok || claims == nil {
		httpx.Error(ctx, errors.Unauthorized("未认证"))
		return
	}
	var req AuthChangePasswordRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}
	if err := h.svc.ChangePassword(ctx.Context(), claims.SubjectID, req.OldPassword, req.NewPassword); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *AuthHandler) GetAccessCodes(ctx gorp.Context) {
	claims, ok := gorp.ClaimsFromContext(ctx)
	if !ok || claims == nil {
		httpx.Error(ctx, errors.Unauthorized("未认证"))
		return
	}
	codes, err := h.svc.GetUserPermissionCodes(ctx.Context(), claims.SubjectID)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, codes)
}

func extractToken(ctx gorp.Context) string {
	authHeader := ctx.GetHeader("Authorization")
	if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
		return authHeader[7:]
	}
	return ""
}
