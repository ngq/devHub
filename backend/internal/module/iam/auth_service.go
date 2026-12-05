package iam

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/mojocn/base64Captcha"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/errors"
	securitycontract "github.com/ngq/gorp/framework/contract/security"
	"golang.org/x/crypto/bcrypt"
)

const (
	loginStatusSuccess int8 = 1
	loginStatusFail    int8 = 2
)

// SysParamReader 最小跨模块系统参数读取接口（由 cmd/app/wire.go 绑定 *system.ParamStore）。
type SysParamReader interface {
	GetValueByKey(ctx context.Context, key string) (string, error)
}

// LoginLogRecorder 最小跨模块登录日志写入接口（由 cmd/app/wire.go 绑定 *audit.LoginLogStore）。
type LoginLogRecorder interface {
	Create(ctx context.Context, log *model.LoginLogPO) error
}

// AuthService 认证服务：协调登录、登出、令牌刷新、验证码与当前用户权限码查询。
type AuthService struct {
	userStore    *UserStore
	roleStore    *RoleStore
	buttonStore  *ButtonStore
	blacklist    *TokenBlacklistStore
	loginLogs    LoginLogRecorder
	paramReader  SysParamReader
	jwtSvc       securitycontract.JWTService
	captchaStore base64Captcha.Store
	captchaMaker *base64Captcha.Captcha
}

func NewAuthService(
	userStore *UserStore,
	roleStore *RoleStore,
	buttonStore *ButtonStore,
	blacklist *TokenBlacklistStore,
	loginLogs LoginLogRecorder,
	paramReader SysParamReader,
	jwtSvc securitycontract.JWTService,
	captchaStore base64Captcha.Store,
) *AuthService {
	store := captchaStore
	if store == nil {
		store = base64Captcha.DefaultMemStore
	}
	return &AuthService{
		userStore:    userStore,
		roleStore:    roleStore,
		buttonStore:  buttonStore,
		blacklist:    blacklist,
		loginLogs:    loginLogs,
		paramReader:  paramReader,
		jwtSvc:       jwtSvc,
		captchaStore: store,
		captchaMaker: base64Captcha.NewCaptcha(base64Captcha.DefaultDriverDigit, store),
	}
}

func (s *AuthService) Login(ctx context.Context, username, password, captchaID, captchaCode, ip string) (*TokenPair, error) {
	captchaEnabled := true
	if s.paramReader != nil {
		if val, err := s.paramReader.GetValueByKey(ctx, "captcha_enabled"); err == nil {
			captchaEnabled = val == "true"
		}
	}

	if captchaEnabled {
		if captchaID == "" || captchaCode == "" {
			return nil, errors.BadRequest("请输入验证码")
		}
		if !s.captchaStore.Verify(captchaID, captchaCode, true) {
			return nil, errors.BadRequest("验证码错误或已过期")
		}
	}

	user, err := s.userStore.GetByUsername(ctx, username)
	if err != nil {
		s.recordLoginLog(ctx, 0, username, "", "", loginStatusFail, "登录失败")
		return nil, errors.UserTokenInvalid("用户名或密码错误")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		s.recordLoginLog(ctx, user.ID, username, "", "", loginStatusFail, "登录失败")
		return nil, errors.UserPasswordWrong("用户名或密码错误")
	}

	if !user.IsNormal() {
		s.recordLoginLog(ctx, user.ID, username, "", "", loginStatusFail, "用户已被禁用")
		return nil, errors.UserDisabled()
	}

	_ = s.userStore.UpdateLastLogin(ctx, user.ID, ip)

	roles := make([]string, 0, len(user.Roles))
	for _, r := range user.Roles {
		roles = append(roles, r.Code)
	}
	accessClaims := s.jwtSvc.NewClaims(user.ID, "user", user.Username, roles, 7200)
	accessToken, err := s.jwtSvc.Sign(accessClaims)
	if err != nil {
		return nil, errors.InternalError("签发令牌失败")
	}

	refreshClaims := s.jwtSvc.NewClaims(user.ID, "refresh", user.Username, nil, 604800)
	refreshToken, err := s.jwtSvc.Sign(refreshClaims)
	if err != nil {
		return nil, errors.InternalError("签发刷新令牌失败")
	}

	s.recordLoginLog(ctx, user.ID, username, "", "", loginStatusSuccess, "登录成功")

	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    time.Unix(accessClaims.ExpiresAt, 0),
	}, nil
}

func (s *AuthService) Logout(ctx context.Context, tokenString string) error {
	claims, err := s.jwtSvc.Verify(tokenString)
	if err != nil {
		return nil
	}
	return s.blacklist.TokenBlacklist(ctx, tokenString, claims.ExpiresAt)
}

func (s *AuthService) GenerateCaptcha(_ context.Context) (*Captcha, error) {
	id, b64s, _, err := s.captchaMaker.Generate()
	if err != nil {
		return nil, errors.InternalError("生成验证码失败")
	}
	return &Captcha{ID: id, Image: b64s}, nil
}

func (s *AuthService) VerifyCaptcha(captchaID, captchaCode string, clear bool) bool {
	return s.captchaStore.Verify(captchaID, captchaCode, clear)
}

func (s *AuthService) GetCurrentUser(ctx context.Context, userID int64) (*User, error) {
	user, err := s.userStore.GetByID(ctx, userID)
	if err != nil {
		return nil, errors.NotFound("用户不存在")
	}
	return user, nil
}

func (s *AuthService) RefreshToken(ctx context.Context, refreshToken string) (*TokenPair, error) {
	claims, err := s.jwtSvc.Verify(refreshToken)
	if err != nil {
		return nil, errors.UserTokenInvalid("刷新令牌无效")
	}

	blacklisted, err := s.blacklist.IsTokenBlacklisted(ctx, refreshToken)
	if err != nil {
		return nil, errors.InternalError("令牌校验失败")
	}
	if blacklisted {
		return nil, errors.UserTokenInvalid("刷新令牌已失效")
	}

	if claims.SubjectType != "refresh" {
		return nil, errors.UserTokenInvalid("令牌类型错误")
	}

	user, err := s.userStore.GetByID(ctx, claims.SubjectID)
	if err != nil {
		return nil, errors.NotFound("用户不存在")
	}

	roles := make([]string, 0, len(user.Roles))
	for _, r := range user.Roles {
		roles = append(roles, r.Code)
	}
	newAccessClaims := s.jwtSvc.NewClaims(user.ID, "user", user.Username, roles, 7200)
	newAccessToken, err := s.jwtSvc.Sign(newAccessClaims)
	if err != nil {
		return nil, errors.InternalError("签发令牌失败")
	}

	newRefreshClaims := s.jwtSvc.NewClaims(user.ID, "refresh", user.Username, nil, 604800)
	newRefreshToken, err := s.jwtSvc.Sign(newRefreshClaims)
	if err != nil {
		return nil, errors.InternalError("签发刷新令牌失败")
	}

	_ = s.blacklist.TokenBlacklist(ctx, refreshToken, claims.ExpiresAt)

	return &TokenPair{
		AccessToken:  newAccessToken,
		RefreshToken: newRefreshToken,
		ExpiresAt:    time.Unix(newAccessClaims.ExpiresAt, 0),
	}, nil
}

func (s *AuthService) ChangePassword(ctx context.Context, userID int64, oldPassword, newPassword string) error {
	user, err := s.userStore.GetByID(ctx, userID)
	if err != nil {
		return errors.UserNotFound()
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(oldPassword)); err != nil {
		return errors.UserPasswordWrong("旧密码错误")
	}

	if err := validatePasswordComplexity(ctx, s.paramReader, newPassword); err != nil {
		return err
	}

	hashedPwd, err := HashPassword(newPassword)
	if err != nil {
		return errors.InternalError("密码哈希失败")
	}

	return s.userStore.SetPassword(ctx, userID, hashedPwd)
}

func (s *AuthService) GetUserPermissionCodes(ctx context.Context, userID int64) ([]string, error) {
	roles, err := s.roleStore.GetByUserID(ctx, userID)
	if err != nil {
		return nil, errors.InternalError("查询用户角色失败")
	}
	if len(roles) == 0 {
		return []string{}, nil
	}

	roleIDs := make([]int64, 0, len(roles))
	for _, r := range roles {
		roleIDs = append(roleIDs, r.ID)
	}

	buttons, err := s.buttonStore.GetByRoleIDs(ctx, roleIDs)
	if err != nil {
		return nil, errors.InternalError("查询按钮权限失败")
	}

	codeSet := make(map[string]struct{})
	for _, b := range buttons {
		if b.Code != "" {
			codeSet[b.Code] = struct{}{}
		}
	}

	codes := make([]string, 0, len(codeSet))
	for code := range codeSet {
		codes = append(codes, code)
	}
	return codes, nil
}

// HashPassword 使用 bcrypt 对明文密码进行哈希。
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func validatePasswordComplexity(ctx context.Context, paramReader SysParamReader, password string) error {
	minLength := 6
	if paramReader != nil {
		if val, err := paramReader.GetValueByKey(ctx, "password_min_length"); err == nil {
			if length, err := strconv.Atoi(val); err == nil && length > 0 {
				minLength = length
			}
		}
	}

	if len(password) < minLength {
		return errors.BadRequest(fmt.Sprintf("密码长度不能少于 %d 位", minLength))
	}

	hasLetter := false
	hasDigit := false
	for _, c := range password {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			hasLetter = true
		}
		if c >= '0' && c <= '9' {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return errors.BadRequest("密码必须同时包含字母和数字")
	}
	return nil
}

func (s *AuthService) recordLoginLog(ctx context.Context, userID int64, username, ip, userAgent string, status int8, message string) {
	if s.loginLogs == nil {
		return
	}
	_ = s.loginLogs.Create(ctx, &model.LoginLogPO{
		UserID:    userID,
		Username:  username,
		IP:        ip,
		UserAgent: userAgent,
		Status:    status,
		Message:   message,
	})
}
