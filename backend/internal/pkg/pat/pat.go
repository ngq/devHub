package pat

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
)

const Prefix = "dh_pat_"

// Scope 定义 PAT 令牌的细粒度能力范围。
type Scope string

const (
	ScopeRead    Scope = "read"
	ScopeComment Scope = "comment"
	ScopeWrite   Scope = "write"
	ScopeReview  Scope = "review"
	ScopeAdvance Scope = "advance"
)

var allScopes = []Scope{ScopeRead, ScopeComment, ScopeWrite, ScopeReview, ScopeAdvance}

// Effective 表示「令牌 scopes ∩ 账号角色 ∩ actor_kind 限制」后的最终生效权限。
type Effective struct {
	Read    bool `json:"read"`
	Comment bool `json:"comment"`
	Write   bool `json:"write"`
	Review  bool `json:"review"`
	Advance bool `json:"advance"`
}

// Generate 生成一个新的 PAT 明文令牌及其 sha256 哈希（明文仅创建时展示一次）。
func Generate() (plaintext, hash string, err error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("pat generate random: %w", err)
	}
	plaintext = Prefix + base64.RawURLEncoding.EncodeToString(buf)
	return plaintext, Hash(plaintext), nil
}

// Hash 计算 PAT 明文的 sha256 十六进制哈希。
func Hash(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

// IsPATFormat 校验令牌是否具备合法前缀。
func IsPATFormat(plaintext string) bool {
	return strings.HasPrefix(plaintext, Prefix) && len(plaintext) > len(Prefix)+8
}

// ParseScopes 校验并规范化请求的 scopes，始终包含 read。
func ParseScopes(raw []string) ([]Scope, error) {
	seen := map[Scope]bool{ScopeRead: true}
	for _, item := range raw {
		s := Scope(strings.ToLower(strings.TrimSpace(item)))
		if s == "" {
			continue
		}
		if !slices.Contains(allScopes, s) {
			return nil, fmt.Errorf("invalid PAT scope %q", item)
		}
		seen[s] = true
	}
	out := make([]Scope, 0, len(seen))
	for _, s := range allScopes {
		if seen[s] {
			out = append(out, s)
		}
	}
	return out, nil
}

// AllowedByRoles 计算一组角色所允许的最大能力集合（支持一人多角取并集）。
// 硬不变量：actorKind == "ai" 时永不允许 review 与 advance。
func AllowedByRoles(roles []string, actorKind string) Effective {
	var e Effective
	isAI := strings.EqualFold(strings.TrimSpace(actorKind), "ai")

	for _, r := range roles {
		norm := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(r)), "-", "_")
		switch norm {
		case "admin", "super_admin", "superadmin":
			e.Read, e.Comment, e.Write, e.Review, e.Advance = true, true, true, true, true
		case "product", "pm", "dev", "backend", "frontend", "qa":
			e.Read, e.Comment, e.Write, e.Review, e.Advance = true, true, true, true, true
		case "ai":
			e.Read, e.Comment, e.Write = true, true, true
		case "viewer":
			e.Read = true
		}
	}

	if isAI {
		e.Review = false
		e.Advance = false
	}
	return e
}

// Intersect 计算「令牌 scopes ∩ 账号角色能力」的最终生效权限。
func Intersect(tokenScopes []Scope, roles []string, actorKind string) Effective {
	roleCap := AllowedByRoles(roles, actorKind)
	has := func(s Scope) bool { return slices.Contains(tokenScopes, s) }
	return Effective{
		Read:    has(ScopeRead) && roleCap.Read,
		Comment: has(ScopeComment) && roleCap.Comment,
		Write:   has(ScopeWrite) && roleCap.Write,
		Review:  has(ScopeReview) && roleCap.Review,
		Advance: has(ScopeAdvance) && roleCap.Advance,
	}
}
