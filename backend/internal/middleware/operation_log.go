// Package middleware - 操作日志中间件。
package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/gorp"
)

type multiReadCloser struct {
	io.Reader
	io.Closer
}

// OperationLogWriter 最小操作日志写入接口，避免基础层反向依赖业务模块。
type OperationLogWriter interface {
	CreateOperationLog(ctx context.Context, log *model.OperationLogPO) error
}

// OperationLogConfig 操作日志中间件配置。
type OperationLogConfig struct {
	SkipPaths   []string
	SkipMethods []string
	RecordBody  bool
	MaxBodySize int64
}

// DefaultOperationLogConfig 默认操作日志配置（只记录写操作并脱敏敏感字段）。
func DefaultOperationLogConfig() *OperationLogConfig {
	return &OperationLogConfig{
		SkipMethods: []string{"GET", "OPTIONS", "HEAD"},
		RecordBody:  true,
		MaxBodySize: 4096,
	}
}

// OperationLog 创建操作日志中间件。
func OperationLog(writer OperationLogWriter, config *OperationLogConfig) gorp.Middleware {
	if config == nil {
		config = DefaultOperationLogConfig()
	}

	return func(next gorp.Handler) gorp.Handler {
		return func(ctx gorp.Context) {
			method := ""
			if ctx.Request() != nil {
				method = ctx.Request().Method
			}

			skipMethod := false
			for _, m := range config.SkipMethods {
				if m == method {
					skipMethod = true
					break
				}
			}

			path := ""
			if ctx.Request() != nil {
				path = ctx.Request().URL.Path
			}
			for _, p := range config.SkipPaths {
				if p == path {
					skipMethod = true
					break
				}
			}

			// Drafts, selections and model instructions are private to document members.
			isDoc := path == "/api/v1/devhub/docs" || strings.HasPrefix(path, "/api/v1/devhub/docs/")
			if isDoc && strings.HasSuffix(path, "/sync") {
				skipMethod = true // periodic presence exchange, not an audited publication
			}
			startTime := time.Now()

			var requestBody string
			if config.RecordBody && !isDoc && !skipMethod && ctx.Request() != nil && ctx.Request().Body != nil {
				ct := strings.ToLower(strings.TrimSpace(ctx.GetHeader("Content-Type")))
				if strings.HasPrefix(ct, "multipart/") || strings.HasPrefix(ct, "application/octet-stream") {
					requestBody = "[binary/multipart body omitted]"
				} else {
					origBody := ctx.Request().Body
					bodyBytes, _ := io.ReadAll(io.LimitReader(origBody, config.MaxBodySize))
					requestBody = sanitizeOperationLogBody(bodyBytes)
					// 关键：仅预读前 MaxBodySize 字节用于日志，完整还原剩余 Body 流，绝不截断大请求体（如大篇幅 PRD）
					ctx.Request().Body = &multiReadCloser{
						Reader: io.MultiReader(bytes.NewReader(bodyBytes), origBody),
						Closer: origBody,
					}
				}
			}

			if next != nil {
				next(ctx)
			}

			if skipMethod || writer == nil {
				return
			}

			var userID int64
			var username string
			if claims, ok := gorp.ClaimsFromContext(ctx); ok {
				userID = claims.SubjectID
				username = claims.SubjectName
			}

			var ip string
			if ctx.Request() != nil {
				ip = ctx.GetHeader("X-Real-IP")
				if ip == "" {
					ip = ctx.GetHeader("X-Forwarded-For")
				}
				if ip == "" && ctx.Request().RemoteAddr != "" {
					idx := len(ctx.Request().RemoteAddr) - 1
					for idx >= 0 && ctx.Request().RemoteAddr[idx] != ':' {
						idx--
					}
					if idx >= 0 {
						ip = ctx.Request().RemoteAddr[:idx]
					} else {
						ip = ctx.Request().RemoteAddr
					}
				}
			}

			var userAgent string
			if ctx.Request() != nil {
				userAgent = ctx.Request().UserAgent()
			}

			responseStatus := 0
			if ctx.Response() != nil {
				if status := ctx.ResponseStatus(); status > 0 {
					responseStatus = status
				}
			}

			latencyMs := int(time.Since(startTime).Milliseconds())

			record := &model.OperationLogPO{
				UserID:         userID,
				Username:       username,
				Method:         method,
				Path:           path,
				IP:             ip,
				UserAgent:      userAgent,
				RequestBody:    requestBody,
				ResponseStatus: responseStatus,
				LatencyMs:      latencyMs,
				CreatedAt:      time.Now(),
			}

			go func() {
				_ = writer.CreateOperationLog(context.Background(), record)
			}()
		}
	}
}

func sanitizeOperationLogBody(body []byte) string {
	// 去除 NUL 字节并确保有效 UTF-8，防止 PostgreSQL text 字段写入报错
	cleaned := bytes.ReplaceAll(body, []byte{0}, nil)
	raw := strings.TrimSpace(strings.ToValidUTF8(string(cleaned), ""))
	if raw == "" {
		return ""
	}

	var payload any
	if err := json.Unmarshal(body, &payload); err == nil {
		sanitized := sanitizeOperationLogValue(payload)
		result, err := json.Marshal(sanitized)
		if err == nil {
			return string(result)
		}
		return raw
	}

	values, err := url.ParseQuery(raw)
	if err == nil && len(values) > 0 {
		for key := range values {
			if isSensitiveOperationLogKey(key) {
				values.Set(key, "***")
			}
		}
		return values.Encode()
	}

	return raw
}

func sanitizeOperationLogValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		next := make(map[string]any, len(v))
		for key, item := range v {
			if isSensitiveOperationLogKey(key) {
				next[key] = "***"
				continue
			}
			next[key] = sanitizeOperationLogValue(item)
		}
		return next
	case []any:
		next := make([]any, 0, len(v))
		for _, item := range v {
			next = append(next, sanitizeOperationLogValue(item))
		}
		return next
	default:
		return value
	}
}

func isSensitiveOperationLogKey(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(key))
	sensitiveParts := []string{
		"password",
		"passwd",
		"pwd",
		"token",
		"secret",
		"authorization",
		"credential",
		"captcha",
		"apikey",
	}
	for _, part := range sensitiveParts {
		if strings.Contains(normalized, part) {
			return true
		}
	}
	return false
}
