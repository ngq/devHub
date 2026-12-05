package iam

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ngq/admin-platform/internal/middleware"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/pat"
)

// PATRecord 表示脱敏后的个人访问令牌记录。
type PATRecord struct {
	ID         string      `json:"id"`
	UserID     uint64      `json:"user_id"`
	Name       string      `json:"name"`
	Scopes     []pat.Scope `json:"scopes"`
	LastUsedAt *time.Time  `json:"last_used_at,omitempty"`
	ExpiresAt  *time.Time  `json:"expires_at,omitempty"`
	RevokedAt  *time.Time  `json:"revoked_at,omitempty"`
	CreatedAt  time.Time   `json:"created_at"`
}

// PATStore 负责 dh_api_token 持久化并实现 middleware.PATAuthenticator。
type PATStore struct {
	data *datainfra.Data
}

func NewPATStore(data *datainfra.Data) *PATStore {
	return &PATStore{data: data}
}

func (s *PATStore) Create(ctx context.Context, userID uint64, name string, rawScopes []string, expiresDays int) (string, *PATRecord, error) {
	cleanName := strings.TrimSpace(name)
	if len(cleanName) == 0 || len(cleanName) > 80 {
		return "", nil, errors.BadRequest("令牌名称长度须为 1-80 字")
	}
	scopes, err := pat.ParseScopes(rawScopes)
	if err != nil {
		return "", nil, errors.BadRequest(err.Error())
	}
	plaintext, hash, err := pat.Generate()
	if err != nil {
		return "", nil, errors.InternalError("生成令牌失败")
	}

	now := time.Now().UTC()
	var expiresAt *time.Time
	if expiresDays > 0 {
		t := now.Add(time.Duration(expiresDays) * 24 * time.Hour)
		expiresAt = &t
	}

	rec := &model.APIToken{
		ID:        "pat_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
		UserID:    userID,
		Name:      cleanName,
		TokenHash: hash,
		Scopes:    formatPGTextArray(scopes),
		ExpiresAt: expiresAt,
		CreatedAt: now,
	}
	if err := s.data.DB(ctx).Create(rec).Error; err != nil {
		return "", nil, errors.InternalError(fmt.Sprintf("保存令牌失败: %v", err))
	}
	return plaintext, toPATRecord(rec), nil
}

func (s *PATStore) ListByUser(ctx context.Context, userID uint64) ([]*PATRecord, error) {
	var rows []model.APIToken
	if err := s.data.DB(ctx).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询令牌列表失败: %v", err))
	}
	out := make([]*PATRecord, 0, len(rows))
	for i := range rows {
		out = append(out, toPATRecord(&rows[i]))
	}
	return out, nil
}

func (s *PATStore) Revoke(ctx context.Context, tokenID string, userID uint64, isAdmin bool) error {
	now := time.Now().UTC()
	q := s.data.DB(ctx).Model(&model.APIToken{}).
		Where("id = ? AND revoked_at IS NULL", tokenID)
	if !isAdmin {
		q = q.Where("user_id = ?", userID)
	}
	res := q.Update("revoked_at", &now)
	if res.Error != nil {
		return errors.InternalError(fmt.Sprintf("吊销令牌失败: %v", res.Error))
	}
	if res.RowsAffected == 0 {
		return errors.NotFound("令牌不存在或已吊销")
	}
	return nil
}

// AuthenticatePAT 实现 middleware.PATAuthenticator：校验哈希、有效期、用户启用状态，并计算 scopes ∩ roles。
func (s *PATStore) AuthenticatePAT(ctx context.Context, plaintext string) (*middleware.PATIdentity, error) {
	if !pat.IsPATFormat(plaintext) || s.data == nil {
		return nil, errors.Unauthorized("无效的 PAT 令牌")
	}
	hash := pat.Hash(plaintext)
	now := time.Now().UTC()

	type authRow struct {
		TokenID    string
		UserID     uint64
		Scopes     string
		LastUsedAt *time.Time
		ExpiresAt  *time.Time
		RevokedAt  *time.Time
		Username   string
		Nickname   string
		Status     int8
		ActorKind  string
	}
	var row authRow
	err := s.data.DB(ctx).Raw(`
		SELECT t.id AS token_id, t.user_id, t.scopes, t.last_used_at, t.expires_at, t.revoked_at,
		       u.username, COALESCE(u.nickname, u.username) AS nickname, u.status,
		       COALESCE(u.actor_kind, 'human') AS actor_kind
		FROM dh_api_token t
		JOIN sys_users u ON u.id = t.user_id
		WHERE t.token_hash = ?
		  AND t.revoked_at IS NULL
		  AND u.deleted_at IS NULL
		LIMIT 1
	`, hash).Scan(&row).Error
	if err != nil || row.TokenID == "" {
		return nil, errors.Unauthorized("PAT 令牌无效")
	}
	if row.Status != UserStatusNormal {
		return nil, errors.Unauthorized("账号已停用")
	}
	if row.ExpiresAt != nil && now.After(*row.ExpiresAt) {
		return nil, errors.Unauthorized("PAT 令牌已过期")
	}

	var roles []string
	_ = s.data.DB(ctx).Raw(`
		SELECT r.code
		FROM sys_roles r
		JOIN sys_user_roles ur ON ur.role_id = r.id
		WHERE ur.user_id = ? AND r.status = 1 AND r.deleted_at IS NULL
	`, row.UserID).Scan(&roles).Error

	parsedScopes := parsePGTextArray(row.Scopes)
	eff := pat.Intersect(parsedScopes, roles, row.ActorKind)

	// 30 秒节流更新 last_used_at，避免高频读请求放大写压力
	if row.LastUsedAt == nil || now.Sub(*row.LastUsedAt) >= 30*time.Second {
		_ = s.data.DB(ctx).Model(&model.APIToken{}).
			Where("id = ?", row.TokenID).
			Update("last_used_at", &now).Error
	}

	return &middleware.PATIdentity{
		TokenID:         row.TokenID,
		UserID:          row.UserID,
		Username:        row.Username,
		Nickname:        row.Nickname,
		ActorKind:       row.ActorKind,
		Roles:           roles,
		EffectiveScopes: eff,
	}, nil
}

func formatPGTextArray(scopes []pat.Scope) string {
	parts := make([]string, 0, len(scopes))
	for _, s := range scopes {
		parts = append(parts, string(s))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func parsePGTextArray(raw string) []pat.Scope {
	trimmed := strings.Trim(strings.TrimSpace(raw), "{}")
	if trimmed == "" {
		return []pat.Scope{pat.ScopeRead}
	}
	parts := strings.Split(trimmed, ",")
	scopes, err := pat.ParseScopes(parts)
	if err != nil {
		return []pat.Scope{pat.ScopeRead}
	}
	return scopes
}

func toPATRecord(m *model.APIToken) *PATRecord {
	return &PATRecord{
		ID:         m.ID,
		UserID:     m.UserID,
		Name:       m.Name,
		Scopes:     parsePGTextArray(m.Scopes),
		LastUsedAt: m.LastUsedAt,
		ExpiresAt:  m.ExpiresAt,
		RevokedAt:  m.RevokedAt,
		CreatedAt:  m.CreatedAt,
	}
}
