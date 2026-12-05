package workspace

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/gitprobe"
	"gorm.io/gorm/clause"
)

// UpdateRepoSync 更新仓库裸镜像同步状态与最新 HEAD。
func (s *Store) UpdateRepoSync(ctx context.Context, repoID, status, syncErr, headCommit string, syncedAt *time.Time) error {
	updates := map[string]any{
		"sync_status": status,
		"sync_error":  syncErr,
	}
	if headCommit != "" {
		updates["head_commit"] = headCommit
	}
	if syncedAt != nil {
		updates["last_synced_at"] = syncedAt
	}
	if err := s.data.DB(ctx).Model(&model.Repo{}).Where("id = ?", repoID).Updates(updates).Error; err != nil {
		return errors.InternalError(fmt.Sprintf("更新仓库同步状态失败: %v", err))
	}
	return nil
}

// GetLLMConfig 读取当前全局默认大模型配置（dh_llm_config）。
func (s *Store) GetLLMConfig(ctx context.Context) (*model.LLMConfig, error) {
	var cfg model.LLMConfig
	err := s.data.DB(ctx).Where("id = ?", "default").First(&cfg).Error
	if err != nil {
		return &model.LLMConfig{
			ID:      "default",
			Name:    "default",
			BaseURL: "https://api.openai.com/v1",
			Model:   "gpt-4o-mini",
			Enabled: false,
		}, nil
	}
	cfg.HasAPIKey = strings.TrimSpace(cfg.APIKey) != ""
	return &cfg, nil
}

// SaveLLMConfig 保存或更新大模型配置（api_key 为空时保留原值）。
func (s *Store) SaveLLMConfig(ctx context.Context, in *model.LLMConfig) (*model.LLMConfig, error) {
	existing, _ := s.GetLLMConfig(ctx)
	apiKey := strings.TrimSpace(in.APIKey)
	if apiKey == "" && existing != nil {
		apiKey = existing.APIKey
	}
	rec := &model.LLMConfig{
		ID:        "default",
		Name:      strings.TrimSpace(in.Name),
		BaseURL:   strings.TrimRight(strings.TrimSpace(in.BaseURL), "/"),
		APIKey:    apiKey,
		Model:     strings.TrimSpace(in.Model),
		Enabled:   in.Enabled,
		UpdatedAt: time.Now().UTC(),
	}
	if rec.Name == "" {
		rec.Name = "default"
	}
	if rec.BaseURL == "" {
		rec.BaseURL = "https://api.openai.com/v1"
	}
	if rec.Model == "" {
		rec.Model = "gpt-4o-mini"
	}
	if err := s.data.DB(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "base_url", "api_key", "model", "enabled", "updated_at"}),
	}).Create(rec).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("保存 LLM 配置失败: %v", err))
	}
	rec.HasAPIKey = rec.APIKey != ""
	return rec, nil
}

// RegisterRepoWithMirror 支持「本地路径」或「远程 Git URL + 可选只读 Token」登记仓库；
// 若仅传 remote_url，自动分配服务端只读裸仓库路径并立即拉取。
func (s *Service) RegisterRepoWithMirror(ctx context.Context, repo *model.Repo) (*model.Repo, error) {
	if strings.TrimSpace(repo.LocalPath) == "" && strings.TrimSpace(repo.RemoteURL) == "" {
		return nil, errors.BadRequest("local_path 与 remote_url 至少填写一项")
	}
	if strings.TrimSpace(repo.LocalPath) == "" && strings.TrimSpace(repo.RemoteURL) != "" {
		if repo.ID == "" {
			repo.ID = newID("repo")
		}
		repo.LocalPath = filepath.Join(gitprobe.MirrorRoot(), repo.ID+".git")
		if repo.ProbeMode == "" {
			repo.ProbeMode = "bare_mirror"
		}
	}
	created, err := s.CreateRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(created.RemoteURL) != "" && created.ProbeMode == "bare_mirror" {
		if synced, syncErr := s.SyncRepo(ctx, created.ID); syncErr == nil && synced != nil {
			return synced, nil
		}
	}
	created.HasAuthToken = strings.TrimSpace(created.AuthToken) != ""
	return created, nil
}

// SyncRepo 触发远程只读裸仓库同步（git clone --bare / git fetch --prune）。
func (s *Service) SyncRepo(ctx context.Context, repoID string) (*model.Repo, error) {
	repo, err := s.store.GetRepo(ctx, repoID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(repo.RemoteURL) == "" {
		// 本地挂载仓库仅刷新 HEAD
		head, hErr := gitprobe.NewProber(repo.LocalPath).Head(ctx)
		now := time.Now().UTC()
		if hErr != nil {
			_ = s.store.UpdateRepoSync(ctx, repo.ID, "error", hErr.Error(), "", &now)
			return nil, errors.BadRequest(fmt.Sprintf("本地仓库读取失败: %v", hErr))
		}
		_ = s.store.UpdateRepoSync(ctx, repo.ID, "ready", "", head, &now)
		repo.HeadCommit = head
		repo.SyncStatus = "ready"
		repo.LastSyncedAt = &now
		repo.HasAuthToken = strings.TrimSpace(repo.AuthToken) != ""
		return repo, nil
	}

	_ = s.store.UpdateRepoSync(ctx, repo.ID, "syncing", "", "", nil)
	head, syncErr := gitprobe.SyncBareMirror(ctx, repo.RemoteURL, repo.AuthToken, repo.LocalPath)
	now := time.Now().UTC()
	if syncErr != nil {
		_ = s.store.UpdateRepoSync(ctx, repo.ID, "error", syncErr.Error(), "", &now)
		return nil, errors.BadRequest(syncErr.Error())
	}
	_ = s.store.UpdateRepoSync(ctx, repo.ID, "ready", "", head, &now)
	repo.HeadCommit = head
	repo.SyncStatus = "ready"
	repo.SyncError = ""
	repo.LastSyncedAt = &now
	repo.HasAuthToken = strings.TrimSpace(repo.AuthToken) != ""
	return repo, nil
}

// ListRepoRefs 枚举仓库全部分支与标签（供前端像 GitHub 一样选择基准分支）。
func (s *Service) ListRepoRefs(ctx context.Context, repoID string) ([]gitprobe.GitRef, error) {
	repo, err := s.store.GetRepo(ctx, repoID)
	if err != nil {
		return nil, err
	}
	return gitprobe.ListRefs(ctx, repo.LocalPath)
}

// ListRepoTree 按指定分支/引用列出仓库文件列表。
func (s *Service) ListRepoTree(ctx context.Context, repoID, ref, prefix string, limit int) ([]string, error) {
	repo, err := s.store.GetRepo(ctx, repoID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(ref) == "" {
		ref = repo.DefaultBranch
	}
	return gitprobe.ListTreeFiles(ctx, repo.LocalPath, ref, prefix, limit)
}

func (s *Service) GetLLMConfig(ctx context.Context) (*model.LLMConfig, error) {
	return s.store.GetLLMConfig(ctx)
}

func (s *Service) SaveLLMConfig(ctx context.Context, in *model.LLMConfig) (*model.LLMConfig, error) {
	return s.store.SaveLLMConfig(ctx, in)
}
