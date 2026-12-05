package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"gorm.io/gorm/clause"
)

// CodeFact 表示某个 commit 下的已验证代码符号事实（dh_code_fact）。
type CodeFact struct {
	ID           string    `gorm:"column:id;primaryKey" json:"id"`
	RepoID       string    `gorm:"column:repo_id;not null" json:"repo_id"`
	CommitSHA    string    `gorm:"column:commit_sha;not null" json:"commit_sha"`
	Symbol       string    `gorm:"column:symbol;not null" json:"symbol"`
	FilePath     string    `gorm:"column:file_path;not null" json:"file_path"`
	LineStart    int       `gorm:"column:line_start" json:"line_start"`
	LineEnd      int       `gorm:"column:line_end" json:"line_end"`
	Kind         string    `gorm:"column:kind;not null" json:"kind"`
	Summary      string    `gorm:"column:summary;not null" json:"summary"`
	Constraint   string    `gorm:"column:constraint_" json:"constraint,omitempty"`
	EvidenceHash string    `gorm:"column:evidence_hash" json:"evidence_hash"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"created_at"`
}

func (CodeFact) TableName() string { return "dh_code_fact" }

// CodeDrift 表示一次漂移探测物化结果（dh_code_drift）。
type CodeDrift struct {
	ID           string          `gorm:"column:id;primaryKey" json:"id"`
	GroundingID  string          `gorm:"column:grounding_id;not null" json:"grounding_id"`
	ReqID        string          `gorm:"column:req_id;not null" json:"req_id"`
	RepoID       string          `gorm:"column:repo_id;not null" json:"repo_id"`
	BaseCommit   string          `gorm:"column:base_commit;not null" json:"base_commit"`
	HeadCommit   string          `gorm:"column:head_commit;not null" json:"head_commit"`
	DriftLevel   string          `gorm:"column:drift_level;not null" json:"drift_level"` // none|file|symbol
	ChangedFiles json.RawMessage `gorm:"column:changed_files;type:jsonb" json:"changed_files"`
	HitFiles     json.RawMessage `gorm:"column:hit_files;type:jsonb" json:"hit_files"`
	HitSymbols   json.RawMessage `gorm:"column:hit_symbols;type:jsonb" json:"hit_symbols"`
	ProbedAt     time.Time       `gorm:"column:probed_at" json:"probed_at"`
}

func (CodeDrift) TableName() string { return "dh_code_drift" }

// DriftWaiver 表示对 file 级漂移的只追加豁免记录（dh_drift_waiver）。
type DriftWaiver struct {
	ID          string    `gorm:"column:id;primaryKey" json:"id"`
	CodeDriftID string    `gorm:"column:code_drift_id;not null" json:"code_drift_id"`
	ReqID       string    `gorm:"column:req_id;not null" json:"req_id"`
	ActorID     string    `gorm:"column:actor_id;not null" json:"actor_id"`
	Reason      string    `gorm:"column:reason;not null" json:"reason"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"created_at"`
}

func (DriftWaiver) TableName() string { return "dh_drift_waiver" }

// DriftStatusView 对应 v_code_drift 派生视图行。
type DriftStatusView struct {
	ReqID        string          `json:"req_id"`
	GroundingID  string          `json:"grounding_id"`
	RepoID       string          `json:"repo_id"`
	BaseCommit   string          `json:"base_commit"`
	HeadCommit   string          `json:"head_commit"`
	CodeDriftID  string          `json:"code_drift_id,omitempty"`
	DriftLevel   string          `json:"drift_level,omitempty"`
	ChangedFiles json.RawMessage `json:"changed_files,omitempty"`
	HitFiles     json.RawMessage `json:"hit_files,omitempty"`
	HitSymbols   json.RawMessage `json:"hit_symbols,omitempty"`
	ProbedAt     *time.Time      `json:"probed_at,omitempty"`
	Waived       bool            `json:"waived"`
	DriftStatus  string          `json:"drift_status"` // unprobed|clean|file|symbol
	DriftReason  string          `json:"drift_reason"`
}

// GroundingRow 供漂移探测读取的接地信息。
type GroundingRow struct {
	ID        string          `gorm:"column:id"`
	ReqID     string          `gorm:"column:req_id"`
	RepoID    string          `gorm:"column:repo_id"`
	CommitSHA string          `gorm:"column:commit_sha"`
	ReadFiles json.RawMessage `gorm:"column:read_files"`
	Symbols   json.RawMessage `gorm:"column:symbols"`
}

// Store 封装 workspace / repo / code_fact / code_drift / drift_waiver 持久化。
type Store struct {
	data *datainfra.Data
}

func NewStore(data *datainfra.Data) *Store {
	return &Store{data: data}
}

func newID(prefix string) string {
	return prefix + "_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
}

func (s *Store) CreateWorkspace(ctx context.Context, name string) (*model.Workspace, error) {
	ws := &model.Workspace{
		ID:        newID("ws"),
		Name:      strings.TrimSpace(name),
		CreatedAt: time.Now().UTC(),
	}
	if err := s.data.DB(ctx).Create(ws).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("创建工作区失败: %v", err))
	}
	return ws, nil
}

func (s *Store) ListWorkspaces(ctx context.Context) ([]model.Workspace, error) {
	var rows []model.Workspace
	if err := s.data.DB(ctx).Order("created_at DESC").Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询工作区失败: %v", err))
	}
	return rows, nil
}

func (s *Store) CreateRepo(ctx context.Context, r *model.Repo) (*model.Repo, error) {
	if r.ID == "" {
		r.ID = newID("repo")
	}
	if r.DefaultBranch == "" {
		r.DefaultBranch = "main"
	}
	if r.ProbeMode == "" {
		r.ProbeMode = "server"
	}
	r.CreatedAt = time.Now().UTC()
	if err := s.data.DB(ctx).Create(r).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("创建仓库失败: %v", err))
	}
	return r, nil
}

func (s *Store) ListRepos(ctx context.Context, workspaceID string) ([]model.Repo, error) {
	var rows []model.Repo
	q := s.data.DB(ctx).Order("created_at DESC")
	if strings.TrimSpace(workspaceID) != "" {
		q = q.Where("workspace_id = ?", workspaceID)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询仓库列表失败: %v", err))
	}
	return rows, nil
}

func (s *Store) GetRepo(ctx context.Context, repoID string) (*model.Repo, error) {
	var row model.Repo
	if err := s.data.DB(ctx).Where("id = ?", repoID).First(&row).Error; err != nil {
		return nil, errors.NotFound("仓库不存在")
	}
	return &row, nil
}

func (s *Store) UpdateRepoHead(ctx context.Context, repoID, headCommit string) error {
	now := time.Now().UTC()
	return s.data.DB(ctx).Model(&model.Repo{}).
		Where("id = ?", repoID).
		Updates(map[string]any{
			"head_commit":    headCommit,
			"last_probed_at": &now,
		}).Error
}

func (s *Store) UpsertCodeFact(ctx context.Context, fact *CodeFact) (*CodeFact, error) {
	if fact.ID == "" {
		fact.ID = newID("cf")
	}
	if fact.CreatedAt.IsZero() {
		fact.CreatedAt = time.Now().UTC()
	}
	err := s.data.DB(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "repo_id"}, {Name: "commit_sha"}, {Name: "symbol"}},
		DoUpdates: clause.AssignmentColumns([]string{"file_path", "line_start", "line_end", "kind", "summary", "constraint_", "evidence_hash"}),
	}).Create(fact).Error
	if err != nil {
		return nil, errors.InternalError(fmt.Sprintf("写入 code_fact 失败: %v", err))
	}
	return fact, nil
}

func (s *Store) GetCodeFact(ctx context.Context, repoID, commitSHA, symbol string) (*CodeFact, error) {
	var row CodeFact
	if err := s.data.DB(ctx).
		Where("repo_id = ? AND commit_sha = ? AND symbol = ?", repoID, commitSHA, symbol).
		First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) ListGroundingsByReq(ctx context.Context, reqID string) ([]GroundingRow, error) {
	var rows []GroundingRow
	if err := s.data.DB(ctx).Table("dh_grounding").Where("req_id = ?", reqID).Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("读取接地清单失败: %v", err))
	}
	return rows, nil
}

func (s *Store) UpsertCodeDrift(ctx context.Context, d *CodeDrift) (*CodeDrift, error) {
	if d.ID == "" {
		d.ID = newID("cd")
	}
	d.ProbedAt = time.Now().UTC()
	err := s.data.DB(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "grounding_id"}, {Name: "head_commit"}},
		DoUpdates: clause.AssignmentColumns([]string{"drift_level", "changed_files", "hit_files", "hit_symbols", "probed_at"}),
	}).Create(d).Error
	if err != nil {
		return nil, errors.InternalError(fmt.Sprintf("写入漂移记录失败: %v", err))
	}
	return d, nil
}

func (s *Store) GetCodeDrift(ctx context.Context, codeDriftID string) (*CodeDrift, error) {
	var row CodeDrift
	if err := s.data.DB(ctx).Where("id = ?", codeDriftID).First(&row).Error; err != nil {
		return nil, errors.NotFound("漂移记录不存在")
	}
	return &row, nil
}

func (s *Store) CreateDriftWaiver(ctx context.Context, w *DriftWaiver) (*DriftWaiver, error) {
	if w.ID == "" {
		w.ID = newID("dw")
	}
	w.CreatedAt = time.Now().UTC()
	if err := s.data.DB(ctx).Create(w).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("保存漂移豁免记录失败: %v", err))
	}
	return w, nil
}

func (s *Store) GetDriftStatus(ctx context.Context, reqID string) ([]DriftStatusView, error) {
	var rows []DriftStatusView
	if err := s.data.DB(ctx).Raw(`SELECT * FROM v_code_drift WHERE req_id = ?`, reqID).Scan(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询漂移状态失败: %v", err))
	}
	return rows, nil
}
