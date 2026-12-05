package iam

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/mojocn/base64Captcha"
	datacontract "github.com/ngq/gorp/framework/contract/data"
)

// TokenPair JWT 令牌对。
type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// Captcha 验证码响应。
type Captcha struct {
	ID     string `json:"captcha_id"`
	Image  string `json:"image"`
	Answer string `json:"-"`
}

// TokenBlacklistStore 基于内存的 JWT 黑名单存储（满足 middleware.TokenBlacklistChecker）。
type TokenBlacklistStore struct {
	mu        sync.RWMutex
	blacklist map[string]int64
	stopCh    chan struct{}
}

func NewTokenBlacklistStore() *TokenBlacklistStore {
	s := &TokenBlacklistStore{
		blacklist: make(map[string]int64),
		stopCh:    make(chan struct{}),
	}
	go s.cleanupExpired()
	return s
}

func (s *TokenBlacklistStore) Close() {
	close(s.stopCh)
}

func (s *TokenBlacklistStore) TokenBlacklist(_ context.Context, tokenString string, expiresAt int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.blacklist[tokenString] = expiresAt
	return nil
}

func (s *TokenBlacklistStore) IsTokenBlacklisted(_ context.Context, tokenString string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	expiresAt, exists := s.blacklist[tokenString]
	if !exists {
		return false, nil
	}
	if time.Now().Unix() > expiresAt {
		return false, nil
	}
	return true, nil
}

func (s *TokenBlacklistStore) cleanupExpired() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.mu.Lock()
			now := time.Now().Unix()
			for tokenStr, expiresAt := range s.blacklist {
				if now > expiresAt {
					delete(s.blacklist, tokenStr)
				}
			}
			s.mu.Unlock()
		case <-s.stopCh:
			return
		}
	}
}

// RedisCaptchaStore 基于框架 Redis 契约实现 base64Captcha.Store，无 Redis 时安全降级为内存存储。
type RedisCaptchaStore struct {
	redis      datacontract.Redis
	prefix     string
	expiration time.Duration
}

func NewRedisCaptchaStore(redis datacontract.Redis, expiration ...time.Duration) base64Captcha.Store {
	if redis == nil {
		return base64Captcha.DefaultMemStore
	}
	exp := 5 * time.Minute
	if len(expiration) > 0 && expiration[0] > 0 {
		exp = expiration[0]
	}
	return &RedisCaptchaStore{
		redis:      redis,
		prefix:     "captcha:",
		expiration: exp,
	}
}

func (s *RedisCaptchaStore) Set(id, value string) error {
	if s.redis == nil {
		return base64Captcha.DefaultMemStore.Set(id, value)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return s.redis.Set(ctx, s.prefix+id, value, s.expiration)
}

func (s *RedisCaptchaStore) Get(id string, clear bool) string {
	if s.redis == nil {
		return base64Captcha.DefaultMemStore.Get(id, clear)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	val, err := s.redis.Get(ctx, s.prefix+id)
	if err != nil {
		return ""
	}
	if clear {
		_ = s.redis.Del(ctx, s.prefix+id)
	}
	return val
}

func (s *RedisCaptchaStore) Verify(id, answer string, clear bool) bool {
	if s.redis == nil {
		return base64Captcha.DefaultMemStore.Verify(id, answer, clear)
	}
	v := s.Get(id, clear)
	return strings.ToLower(v) == strings.ToLower(answer) && v != ""
}
