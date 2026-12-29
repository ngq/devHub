package model

import (
	"encoding/json"
	"time"
)

// DevHub 阶段常量（全系统统一 8 阶段）。
const (
	StageClarify = "s1_clarify"
	StageFreeze  = "s2_freeze"
	StageDesign  = "s3_design"
	StagePlan    = "s4_plan"
	StageImplBE  = "s5_impl_be"
	StageImplFE  = "s6_impl_fe"
	StageTest    = "s7_test"
	StageAccept  = "s8_accept"
)

// Block Origin 三态（授权语义）。
const (
	OriginAI        = "ai"
	OriginHuman     = "human"
	OriginConfirmed = "confirmed"
)

// 漂移四态（视图输出统一枚举）。
const (
	DriftUnprobed = "unprobed"
	DriftClean    = "clean"
	DriftFile     = "file"
	DriftSymbol   = "symbol"
)

// 需求风险档位三态（控制门禁严格程度）。
const (
	RiskLight    = "light"
	RiskStandard = "standard"
	RiskStrict   = "strict"
)

// 门禁执行四态。
const (
	GateStatusReady       = "ready"
	GateStatusBlocked     = "blocked"
	GateStatusPending     = "pending_verification"
	GateStatusCheckFailed = "check_failed"
)

// 核实事项状态枚举。
const (
	VerifyOpen          = "open"
	VerifyVerified      = "verified"
	VerifyEscalated     = "escalated"
	VerifyNotApplicable = "not_applicable"
	VerifyStale         = "stale"
)

// 来源覆盖状态枚举。
const (
	CoverageLinked     = "linked"
	CoverageBackground = "background"
	CoverageDuplicate  = "duplicate"
	CoverageExcluded   = "excluded"
	CoverageUnreadable = "unreadable"
	CoverageUnchecked  = "unchecked"
)

// 增量复审候选目标类型与动作枚举。
const (
	CandidateTargetEntry          = "entry"
	CandidateTargetVerification   = "verification"
	CandidateTargetSourceCoverage = "source_coverage"
	CandidateTargetChangePoint    = "change_point"
	CandidateTargetAcceptance     = "acceptance"
	CandidateTargetAssumption     = "assumption"

	CandidateActionKeep         = "keep"
	CandidateActionRevise       = "revise"
	CandidateActionDismiss      = "dismiss"
	CandidateActionReviewNeeded = "review_needed"
	CandidateActionAdd          = "add"

	BatchStatusDraft    = "draft"
	BatchStatusPartial  = "partial"
	BatchStatusMerged   = "merged"
	BatchStatusArchived = "archived"

	MergeStatusPending  = "pending"
	MergeStatusMerged   = "merged"
	MergeStatusSkipped  = "skipped"
	MergeStatusConflict = "conflict"
	MergeStatusFailed   = "failed"
)

// APIToken 个人访问令牌（dh_api_token）。
type APIToken struct {
	ID         string     `gorm:"column:id;primaryKey" json:"id"`
	UserID     uint64     `gorm:"column:user_id;not null" json:"user_id"`
	Name       string     `gorm:"column:name;not null" json:"name"`
	TokenHash  string     `gorm:"column:token_hash;not null;uniqueIndex" json:"-"`
	Scopes     string     `gorm:"column:scopes;type:text[]" json:"scopes"`
	LastUsedAt *time.Time `gorm:"column:last_used_at" json:"last_used_at,omitempty"`
	ExpiresAt  *time.Time `gorm:"column:expires_at" json:"expires_at,omitempty"`
	RevokedAt  *time.Time `gorm:"column:revoked_at" json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `gorm:"column:created_at" json:"created_at"`
}

func (APIToken) TableName() string { return "dh_api_token" }

// Workspace 工作区（dh_workspace）。
type Workspace struct {
	ID        string    `gorm:"column:id;primaryKey" json:"id"`
	Name      string    `gorm:"column:name;not null;uniqueIndex" json:"name"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
}

func (Workspace) TableName() string { return "dh_workspace" }

// Repo 仓库只读探测落点（dh_repo）。
type Repo struct {
	ID            string     `gorm:"column:id;primaryKey" json:"id"`
	WorkspaceID   string     `gorm:"column:workspace_id;not null" json:"workspace_id"`
	Name          string     `gorm:"column:name;not null" json:"name"`
	LocalPath     string     `gorm:"column:local_path;not null" json:"local_path"`
	RemoteURL     string     `gorm:"column:remote_url" json:"remote_url,omitempty"`
	AuthToken     string     `gorm:"column:auth_token;not null;default:''" json:"-"`
	HasAuthToken  bool       `gorm:"-" json:"has_auth_token"`
	DefaultBranch string     `gorm:"column:default_branch;not null" json:"default_branch"`
	HeadCommit    string     `gorm:"column:head_commit" json:"head_commit,omitempty"`
	HeadBranch    string     `gorm:"column:head_branch" json:"head_branch,omitempty"`
	ProbeMode     string     `gorm:"column:probe_mode;not null" json:"probe_mode"`
	SyncStatus    string     `gorm:"column:sync_status;not null;default:'idle'" json:"sync_status"`
	SyncError     string     `gorm:"column:sync_error;not null;default:''" json:"sync_error,omitempty"`
	LastSyncedAt  *time.Time `gorm:"column:last_synced_at" json:"last_synced_at,omitempty"`
	LastProbedAt  *time.Time `gorm:"column:last_probed_at" json:"last_probed_at,omitempty"`
	CreatedAt     time.Time  `gorm:"column:created_at" json:"created_at"`
}

func (Repo) TableName() string { return "dh_repo" }

// Req 需求主实体（dh_req，需求间零依赖）。
type Req struct {
	ID           string    `gorm:"column:id;primaryKey" json:"id"`
	WorkspaceID  string    `gorm:"column:workspace_id;not null" json:"workspace_id"`
	Key          string    `gorm:"column:key;not null" json:"key"`
	Title        string    `gorm:"column:title;not null" json:"title"`
	Status       string    `gorm:"column:status;not null" json:"status"`
	CurrentStage string    `gorm:"column:current_stage;not null" json:"current_stage"`
	Version      string    `gorm:"column:version;not null" json:"version"`
	VersionMajor int       `gorm:"column:version_major;not null" json:"version_major"`
	VersionMinor int       `gorm:"column:version_minor;not null" json:"version_minor"`
	TargetRepoID string    `gorm:"column:target_repo_id;not null;default:''" json:"target_repo_id,omitempty"`
	TargetBranch string    `gorm:"column:target_branch;not null;default:''" json:"target_branch,omitempty"`
	RiskLevel    string     `gorm:"column:risk_level;not null;default:'standard'" json:"risk_level"`
	ArchivedAt   *time.Time `gorm:"column:archived_at" json:"archived_at,omitempty"`
	CreatedAt    time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (Req) TableName() string { return "dh_req" }

// LLMConfig 方式 B 内置大模型配置（dh_llm_config，支持 OpenAI 兼容协议）。
type LLMConfig struct {
	ID        string    `gorm:"column:id;primaryKey" json:"id"`
	Name      string    `gorm:"column:name;not null" json:"name"`
	BaseURL   string    `gorm:"column:base_url;not null" json:"base_url"`
	APIKey    string    `gorm:"column:api_key;not null" json:"-"`
	HasAPIKey bool      `gorm:"-" json:"has_api_key"`
	Model     string    `gorm:"column:model;not null" json:"model"`
	Enabled   bool      `gorm:"column:enabled;not null" json:"enabled"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (LLMConfig) TableName() string { return "dh_llm_config" }

// Entry 澄清条目（融合 spec-clarify 分组/严重度/内容快照）。
type Entry struct {
	ID          string    `gorm:"column:id;primaryKey" json:"id"`
	ReqID       string    `gorm:"column:req_id;not null" json:"req_id"`
	Code        string    `gorm:"column:code;not null" json:"code"`
	GroupKey    string    `gorm:"column:group_key;not null" json:"group_key"`
	Severity    string    `gorm:"column:severity;not null" json:"severity"`
	Title       string    `gorm:"column:title;not null" json:"title"`
	Kind        string    `gorm:"column:kind;not null" json:"kind"`
	BodyMD      string    `gorm:"column:body_md;not null" json:"body_md"`
	ContentHash string    `gorm:"column:content_hash;not null" json:"content_hash"`
	SortOrder   int       `gorm:"column:sort_order;not null" json:"sort_order"`
	Rev         int       `gorm:"column:rev;not null" json:"rev"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (Entry) TableName() string { return "dh_entry" }

// Artifact 通用产物容器（dh_artifact）。
type Artifact struct {
	ID          string    `gorm:"column:id;primaryKey" json:"id"`
	ReqID       string    `gorm:"column:req_id;not null" json:"req_id"`
	Kind        string    `gorm:"column:kind;not null" json:"kind"`
	Stage       string    `gorm:"column:stage;not null" json:"stage"`
	Title       string    `gorm:"column:title;not null" json:"title"`
	Status      string    `gorm:"column:status;not null" json:"status"`
	OwnerRole   string    `gorm:"column:owner_role;not null" json:"owner_role"`
	OwnerActor  string    `gorm:"column:owner_actor" json:"owner_actor,omitempty"`
	Version     string    `gorm:"column:version;not null" json:"version"`
	ContentHash string    `gorm:"column:content_hash;not null" json:"content_hash"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (Artifact) TableName() string { return "dh_artifact" }

// Block 产物内最小可寻址、可编辑、可评审单元（dh_block）。
type Block struct {
	ID          string    `gorm:"column:id;primaryKey" json:"id"`
	ArtifactID  string    `gorm:"column:artifact_id;not null" json:"artifact_id"`
	EntryID     *string   `gorm:"column:entry_id" json:"entry_id,omitempty"`
	Anchor      string    `gorm:"column:anchor;not null" json:"anchor"`
	ContentMD   string    `gorm:"column:content_md;not null" json:"content_md"`
	ContentHash string    `gorm:"column:content_hash;not null" json:"content_hash"`
	Origin      string    `gorm:"column:origin;not null" json:"origin"`
	Rev         int       `gorm:"column:rev;not null" json:"rev"`
	UpdatedBy   string    `gorm:"column:updated_by" json:"updated_by,omitempty"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (Block) TableName() string { return "dh_block" }

// GateRun 门禁执行只追加记录（dh_gate_run）。
type GateRun struct {
	ID          string          `gorm:"column:id;primaryKey" json:"id"`
	ReqID       string          `gorm:"column:req_id;not null" json:"req_id"`
	Stage       string          `gorm:"column:stage;not null" json:"stage"`
	Passed      bool            `gorm:"column:passed;not null" json:"passed"`
	Missing     json.RawMessage `gorm:"column:missing;type:jsonb" json:"missing"`
	Warnings    json.RawMessage `gorm:"column:warnings;type:jsonb" json:"warnings"`
	EvaluatedAt time.Time       `gorm:"column:evaluated_at" json:"evaluated_at"`
}

func (GateRun) TableName() string { return "dh_gate_run" }

// VerificationItem 独立于产品业务问答的「待核实事项」（dh_verification_item）。
type VerificationItem struct {
	ID               string     `gorm:"column:id;primaryKey" json:"id"`
	ReqID            string     `gorm:"column:req_id;not null" json:"req_id"`
	Code             string     `gorm:"column:code;not null" json:"code"`
	CPID             string     `gorm:"column:cp_id;not null;default:''" json:"cp_id,omitempty"`
	FactNeeded       string     `gorm:"column:fact_needed;not null" json:"fact_needed"`
	RequiredMaterial string     `gorm:"column:required_material;not null;default:''" json:"required_material,omitempty"`
	OwnerRole        string     `gorm:"column:owner_role;not null;default:'dev'" json:"owner_role"`
	DueStage         string     `gorm:"column:due_stage;not null;default:'s2_freeze'" json:"due_stage"`
	Impact           string     `gorm:"column:impact;not null;default:''" json:"impact,omitempty"`
	Status           string     `gorm:"column:status;not null;default:'open'" json:"status"`
	Result           string     `gorm:"column:result;not null;default:''" json:"result,omitempty"`
	Evidence         string     `gorm:"column:evidence;not null;default:''" json:"evidence,omitempty"`
	LinkedEntryID    string     `gorm:"column:linked_entry_id;not null;default:''" json:"linked_entry_id,omitempty"`
	VerifiedBy       string     `gorm:"column:verified_by;not null;default:''" json:"verified_by,omitempty"`
	VerifiedAt       *time.Time `gorm:"column:verified_at" json:"verified_at,omitempty"`
	CreatedAt        time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (VerificationItem) TableName() string { return "dh_verification_item" }

// SourceCoverage 来源段落与附件覆盖登记（dh_source_coverage）。
type SourceCoverage struct {
	ID         string          `gorm:"column:id;primaryKey" json:"id"`
	ReqID      string          `gorm:"column:req_id;not null" json:"req_id"`
	SourceKey  string          `gorm:"column:source_key;not null" json:"source_key"`
	SourceKind string          `gorm:"column:source_kind;not null;default:'section'" json:"source_kind"`
	Status     string          `gorm:"column:status;not null;default:'unchecked'" json:"status"`
	CPRefs     json.RawMessage `gorm:"column:cp_refs;type:jsonb;default:'[]'" json:"cp_refs"`
	Note       string          `gorm:"column:note;not null;default:''" json:"note,omitempty"`
	UpdatedAt  time.Time       `gorm:"column:updated_at" json:"updated_at"`
}

func (SourceCoverage) TableName() string { return "dh_source_coverage" }

// ReviewBatch 单需求增量复审批次（dh_review_batch）。
type ReviewBatch struct {
	ID               string          `gorm:"column:id;primaryKey" json:"id"`
	ReqID            string          `gorm:"column:req_id;not null" json:"req_id"`
	ReqVersion       string          `gorm:"column:req_version;not null;default:''" json:"req_version"`
	TriggerReasons   json.RawMessage `gorm:"column:trigger_reasons;type:jsonb;default:'[]'" json:"trigger_reasons"`
	PRDHash          string          `gorm:"column:prd_hash;not null;default:''" json:"prd_hash"`
	SkillVersion     string          `gorm:"column:skill_version;not null;default:''" json:"skill_version"`
	CodeCommit       string          `gorm:"column:code_commit;not null;default:''" json:"code_commit"`
	IdempotencyKey   string          `gorm:"column:idempotency_key;not null;default:''" json:"idempotency_key,omitempty"`
	Status           string          `gorm:"column:status;not null;default:'draft'" json:"status"`
	Summary          json.RawMessage `gorm:"column:summary;type:jsonb;default:'{}'" json:"summary"`
	UncheckedSources json.RawMessage `gorm:"column:unchecked_sources;type:jsonb;default:'[]'" json:"unchecked_sources"`
	CreatedBy        string          `gorm:"column:created_by;not null;default:''" json:"created_by"`
	ActorKind        string          `gorm:"column:actor_kind;not null;default:'human'" json:"actor_kind"`
	ReviewedAt       time.Time       `gorm:"column:reviewed_at" json:"reviewed_at"`
	MergedAt         *time.Time      `gorm:"column:merged_at" json:"merged_at,omitempty"`
	MergedBy         string          `gorm:"column:merged_by;not null;default:''" json:"merged_by,omitempty"`
	CreatedAt        time.Time       `gorm:"column:created_at" json:"created_at"`
	UpdatedAt        time.Time       `gorm:"column:updated_at" json:"updated_at"`
}

func (ReviewBatch) TableName() string { return "dh_review_batch" }

// ReviewCandidate 多成果统一复审差异候选条目（dh_review_candidate）。
type ReviewCandidate struct {
	ID             string          `gorm:"column:id;primaryKey" json:"id"`
	BatchID        string          `gorm:"column:batch_id;not null" json:"batch_id"`
	ReqID          string          `gorm:"column:req_id;not null" json:"req_id"`
	TargetType     string          `gorm:"column:target_type;not null" json:"target_type"`
	Action         string          `gorm:"column:action;not null" json:"action"`
	TargetID       string          `gorm:"column:target_id;not null;default:''" json:"target_id,omitempty"`
	TargetCode     string          `gorm:"column:target_code;not null;default:''" json:"target_code,omitempty"`
	ExpectRev      int             `gorm:"column:expect_rev;not null;default:0" json:"expect_rev"`
	Title          string          `gorm:"column:title;not null;default:''" json:"title"`
	Evidence       string          `gorm:"column:evidence;not null;default:''" json:"evidence,omitempty"`
	Reason         string          `gorm:"column:reason;not null;default:''" json:"reason,omitempty"`
	BeforeSnapshot json.RawMessage `gorm:"column:before_snapshot;type:jsonb;default:'{}'" json:"before_snapshot"`
	AfterPayload   json.RawMessage `gorm:"column:after_payload;type:jsonb;default:'{}'" json:"after_payload"`
	OwnerRole      string          `gorm:"column:owner_role;not null;default:'product'" json:"owner_role"`
	DueStage       string          `gorm:"column:due_stage;not null;default:'s2_freeze'" json:"due_stage"`
	ImpactSummary  string          `gorm:"column:impact_summary;not null;default:''" json:"impact_summary,omitempty"`
	MergeStatus    string          `gorm:"column:merge_status;not null;default:'pending'" json:"merge_status"`
	MergedTargetID string          `gorm:"column:merged_target_id;not null;default:''" json:"merged_target_id,omitempty"`
	MergeMessage   string          `gorm:"column:merge_message;not null;default:''" json:"merge_message,omitempty"`
	CreatedAt      time.Time       `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      time.Time       `gorm:"column:updated_at" json:"updated_at"`
}

func (ReviewCandidate) TableName() string { return "dh_review_candidate" }

// IdempotencyReceipt 写操作幂等回执（dh_idempotency_receipt）。
type IdempotencyReceipt struct {
	ReqID          string          `gorm:"column:req_id;primaryKey" json:"req_id"`
	Scope          string          `gorm:"column:scope;primaryKey" json:"scope"`
	IdempotencyKey string          `gorm:"column:idempotency_key;primaryKey" json:"idempotency_key"`
	ResponseJSON   json.RawMessage `gorm:"column:response_json;type:jsonb;default:'{}'" json:"response_json"`
	CreatedBy      string          `gorm:"column:created_by;not null;default:''" json:"created_by"`
	CreatedAt      time.Time       `gorm:"column:created_at" json:"created_at"`
}

func (IdempotencyReceipt) TableName() string { return "dh_idempotency_receipt" }
