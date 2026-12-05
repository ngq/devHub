-- +goose Up
-- ============================================================================
--  DevHub · 多角色研发协同平台 · PostgreSQL 16+ Schema (v2.0)
--
--  基于 ngq/admin-platform (00001_init_schema.sql) 扩展：
--    - 复用 sys_users / sys_roles / sys_user_roles / casbin_rule
--    - 全量采用 JSONB + GIN 索引、TIMESTAMPTZ
--    - 7 张只追加表由 PL/pgSQL 触发器在 DB 层物理锁死 UPDATE / DELETE
--    - 融合 spec-clarify 大需求澄清（group_key/severity/entry_receipt/awaiting_reply）
--    - 支撑 PAT 个人访问令牌（dh_api_token）、file 级漂移豁免（dh_drift_waiver）
-- ============================================================================

-- 0. 扩展 sys_users 标识人/AI 角色类型
ALTER TABLE sys_users
    ADD COLUMN IF NOT EXISTS actor_kind VARCHAR(16) NOT NULL DEFAULT 'human';

-- 个人访问令牌（PAT，供远程 /mcp 与 devhub-cli 鉴权）
-- 明文仅创建时展示一次，库内仅存 sha256；最终权限 = scopes ∩ 用户角色
CREATE TABLE IF NOT EXISTS dh_api_token (
    id           TEXT PRIMARY KEY,
    user_id      BIGINT NOT NULL REFERENCES sys_users(id) ON DELETE CASCADE,
    name         VARCHAR(80) NOT NULL,
    token_hash   VARCHAR(64) NOT NULL UNIQUE,
    scopes       TEXT[] NOT NULL DEFAULT ARRAY['read']::TEXT[],
    last_used_at TIMESTAMPTZ NULL DEFAULT NULL,
    expires_at   TIMESTAMPTZ NULL DEFAULT NULL,
    revoked_at   TIMESTAMPTZ NULL DEFAULT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_api_token_user ON dh_api_token(user_id);

-- ============================================================================
--  ① 事实层（共享只读 · 全角色引用 · 不含任何决策）
-- ============================================================================

CREATE TABLE IF NOT EXISTS dh_workspace (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS dh_repo (
    id             TEXT PRIMARY KEY,
    workspace_id   TEXT NOT NULL REFERENCES dh_workspace(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    local_path     TEXT NOT NULL,
    remote_url     TEXT,
    default_branch TEXT NOT NULL DEFAULT 'main',
    head_commit    TEXT,
    head_branch    TEXT,
    probe_mode     VARCHAR(16) NOT NULL DEFAULT 'server', -- local|server|remote
    last_probed_at TIMESTAMPTZ NULL DEFAULT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, name)
);

CREATE TABLE IF NOT EXISTS dh_code_fact (
    id            TEXT PRIMARY KEY,
    repo_id       TEXT NOT NULL REFERENCES dh_repo(id) ON DELETE CASCADE,
    commit_sha    TEXT NOT NULL,
    symbol        TEXT NOT NULL,
    file_path     TEXT NOT NULL,
    line_start    INTEGER,
    line_end      INTEGER,
    kind          VARCHAR(32) NOT NULL, -- struct|func|const|field|table|api|route
    summary       TEXT NOT NULL,
    constraint_   TEXT,
    evidence_hash TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (repo_id, commit_sha, symbol)
);
CREATE INDEX IF NOT EXISTS idx_dh_code_fact_symbol ON dh_code_fact(symbol);
CREATE INDEX IF NOT EXISTS idx_dh_code_fact_repo ON dh_code_fact(repo_id, commit_sha);

CREATE TABLE IF NOT EXISTS dh_term_candidate (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES dh_workspace(id) ON DELETE CASCADE,
    req_term     TEXT NOT NULL,
    code_term    TEXT NOT NULL,
    note         TEXT,
    origin_req   TEXT,
    UNIQUE (workspace_id, req_term, code_term)
);

CREATE TABLE IF NOT EXISTS dh_source_doc (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES dh_workspace(id) ON DELETE CASCADE,
    path         TEXT NOT NULL,
    content_hash TEXT NOT NULL,
    body         TEXT,
    imported_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, path)
);

-- 源文档引用：锚点 + 行号 + 防漂移上下文（relocateAnchor）
CREATE TABLE IF NOT EXISTS dh_source_ref (
    id             TEXT PRIMARY KEY,
    workspace_id   TEXT NOT NULL REFERENCES dh_workspace(id) ON DELETE CASCADE,
    doc_id         TEXT NOT NULL REFERENCES dh_source_doc(id) ON DELETE CASCADE,
    anchor         TEXT NOT NULL,
    line_start     INTEGER,
    line_end       INTEGER,
    line_text      TEXT,
    context_before TEXT,
    context_after  TEXT,
    text_hash      TEXT,
    status         VARCHAR(16) NOT NULL DEFAULT 'valid' -- valid|relocated|drifted|invalid
);
CREATE INDEX IF NOT EXISTS idx_dh_source_ref_anchor ON dh_source_ref(anchor);

-- ============================================================================
--  ② 需求层（需求之间零依赖）
-- ============================================================================

CREATE TABLE IF NOT EXISTS dh_req (
    id            TEXT PRIMARY KEY,
    workspace_id  TEXT NOT NULL REFERENCES dh_workspace(id) ON DELETE CASCADE,
    key           TEXT NOT NULL, -- REQ-A
    title         TEXT NOT NULL,
    status        VARCHAR(32) NOT NULL DEFAULT 'draft',
    -- draft|analyzing|clarifying|confirmed|frozen|implementing|testing|accepted|reopened
    current_stage VARCHAR(32) NOT NULL DEFAULT 's1_clarify',
    version       VARCHAR(32) NOT NULL DEFAULT 'v0.0',
    version_major INTEGER NOT NULL DEFAULT 0,
    version_minor INTEGER NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, key)
);
CREATE INDEX IF NOT EXISTS idx_dh_req_stage ON dh_req(status, current_stage);

CREATE TABLE IF NOT EXISTS dh_grounding (
    id          TEXT PRIMARY KEY,
    req_id      TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    repo_id     TEXT NOT NULL REFERENCES dh_repo(id) ON DELETE CASCADE,
    commit_sha  TEXT NOT NULL,
    read_files  JSONB NOT NULL DEFAULT '[]'::jsonb,
    symbols     JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (req_id, repo_id, commit_sha)
);
CREATE INDEX IF NOT EXISTS idx_dh_grounding_repo ON dh_grounding(repo_id, commit_sha);
CREATE INDEX IF NOT EXISTS idx_dh_grounding_symbols_gin ON dh_grounding USING GIN (symbols);

CREATE TABLE IF NOT EXISTS dh_code_drift (
    id            TEXT PRIMARY KEY,
    grounding_id  TEXT NOT NULL REFERENCES dh_grounding(id) ON DELETE CASCADE,
    req_id        TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    repo_id       TEXT NOT NULL REFERENCES dh_repo(id) ON DELETE CASCADE,
    base_commit   TEXT NOT NULL,
    head_commit   TEXT NOT NULL,
    drift_level   VARCHAR(16) NOT NULL, -- none|file|symbol
    changed_files JSONB NOT NULL DEFAULT '[]'::jsonb,
    hit_files     JSONB NOT NULL DEFAULT '[]'::jsonb,
    hit_symbols   JSONB NOT NULL DEFAULT '[]'::jsonb,
    probed_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (grounding_id, head_commit)
);
CREATE INDEX IF NOT EXISTS idx_dh_drift_req ON dh_code_drift(req_id, drift_level);
CREATE INDEX IF NOT EXISTS idx_dh_drift_grounding ON dh_code_drift(grounding_id);

-- file 级漂移显式人工豁免（只追加，绑定具体 code_drift 记录；HEAD 变化自动失效）
CREATE TABLE IF NOT EXISTS dh_drift_waiver (
    id            TEXT PRIMARY KEY,
    code_drift_id TEXT NOT NULL REFERENCES dh_code_drift(id) ON DELETE CASCADE,
    req_id        TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    actor_id      TEXT NOT NULL,
    reason        TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_drift_waiver_drift ON dh_drift_waiver(code_drift_id);

CREATE TABLE IF NOT EXISTS dh_change_point (
    id            TEXT PRIMARY KEY,
    req_id        TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    entry_id      TEXT,
    code          TEXT NOT NULL, -- cp_01
    type          VARCHAR(16) NOT NULL, -- reuse|modify|conflict|add
    req_text      TEXT,
    current_      TEXT,
    target        TEXT,
    symbol_refs   JSONB NOT NULL DEFAULT '[]'::jsonb,
    gap           TEXT,
    affects       JSONB NOT NULL DEFAULT '[]'::jsonb,
    cost_if_wrong VARCHAR(16) NOT NULL DEFAULT 'medium',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_cp_req ON dh_change_point(req_id, type);

-- 条目树：融合 spec-clarify 大需求分组、严重度分级与内容快照哈希
CREATE TABLE IF NOT EXISTS dh_entry (
    id           TEXT PRIMARY KEY,
    req_id       TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    code         TEXT NOT NULL, -- R1 / C1 / L1
    group_key    TEXT NOT NULL DEFAULT 'general',
    severity     VARCHAR(16) NOT NULL DEFAULT 'medium', -- blocking|high|medium|low
    title        TEXT NOT NULL,
    kind         VARCHAR(32) NOT NULL DEFAULT 'requirement', -- requirement|conflict|constraint
    body_md      TEXT NOT NULL DEFAULT '',
    content_hash TEXT NOT NULL DEFAULT '',
    sort_order   INTEGER NOT NULL DEFAULT 0,
    rev          INTEGER NOT NULL DEFAULT 1,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (req_id, code)
);
CREATE INDEX IF NOT EXISTS idx_dh_entry_req_group ON dh_entry(req_id, group_key, severity);

CREATE TABLE IF NOT EXISTS dh_question (
    id            TEXT PRIMARY KEY,
    req_id        TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    entry_id      TEXT REFERENCES dh_entry(id) ON DELETE CASCADE,
    code          TEXT NOT NULL,
    round         INTEGER NOT NULL DEFAULT 1,
    text          TEXT NOT NULL,
    options       JSONB NOT NULL DEFAULT '[]'::jsonb,
    recommended   TEXT,
    affects       JSONB NOT NULL DEFAULT '[]'::jsonb,
    reason        TEXT,
    cost_if_wrong VARCHAR(16) NOT NULL DEFAULT 'medium',
    blocking      BOOLEAN NOT NULL DEFAULT FALSE,
    depends_on    JSONB NOT NULL DEFAULT '[]'::jsonb,
    answer_status VARCHAR(16) NOT NULL DEFAULT 'unanswered', -- unanswered|answered|unknown
    answer        TEXT,
    answer_note   TEXT,
    answered_by   TEXT,
    answered_at   TIMESTAMPTZ NULL DEFAULT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_question_req ON dh_question(req_id);

-- 澄清结论（只追加）：支持 resolved / reopened / ack_reply + 追问评论（comment）
CREATE TABLE IF NOT EXISTS dh_resolution (
    id          TEXT PRIMARY KEY,
    req_id      TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    entry_id    TEXT REFERENCES dh_entry(id) ON DELETE CASCADE,
    question_id TEXT REFERENCES dh_question(id) ON DELETE SET NULL,
    conclusion  TEXT NOT NULL,
    evidence    TEXT,
    source_refs JSONB NOT NULL DEFAULT '[]'::jsonb,
    resolved_by TEXT NOT NULL, -- actor_id 或 human|ai_default
    actor_role  VARCHAR(32) NOT NULL DEFAULT 'product',
    base_rev    INTEGER,
    base_hash   TEXT,
    supersedes  TEXT REFERENCES dh_resolution(id) ON DELETE SET NULL,
    action      VARCHAR(16) NOT NULL DEFAULT 'resolved', -- resolved|reopened|ack_reply|comment
    resolved_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_resolution_req ON dh_resolution(req_id);
CREATE INDEX IF NOT EXISTS idx_dh_resolution_entry ON dh_resolution(entry_id, resolved_at DESC);
CREATE INDEX IF NOT EXISTS idx_dh_resolution_supersedes ON dh_resolution(supersedes);

-- 澄清结论合入 req_spec 基线回执（只追加，借鉴 spec-clarify applied/reopened）
CREATE TABLE IF NOT EXISTS dh_entry_receipt (
    id            TEXT PRIMARY KEY,
    req_id        TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    entry_id      TEXT NOT NULL REFERENCES dh_entry(id) ON DELETE CASCADE,
    resolution_id TEXT NOT NULL REFERENCES dh_resolution(id) ON DELETE CASCADE,
    action        VARCHAR(16) NOT NULL DEFAULT 'applied', -- applied|reopened
    actor_id      TEXT NOT NULL,
    note          TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_receipt_entry ON dh_entry_receipt(entry_id, created_at DESC);

CREATE TABLE IF NOT EXISTS dh_assumption (
    id            TEXT PRIMARY KEY,
    req_id        TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    entry_id      TEXT REFERENCES dh_entry(id) ON DELETE CASCADE,
    decision      TEXT NOT NULL,
    source_refs   JSONB NOT NULL DEFAULT '[]'::jsonb,
    trigger_cond  TEXT,
    cost_if_wrong VARCHAR(16) NOT NULL DEFAULT 'medium',
    affects       JSONB NOT NULL DEFAULT '[]'::jsonb,
    origin        VARCHAR(16) NOT NULL DEFAULT 'ai',
    status        VARCHAR(16) NOT NULL DEFAULT 'open', -- open|accepted|overridden|rejected
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS dh_decision (
    id            TEXT PRIMARY KEY,
    req_id        TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    entry_id      TEXT REFERENCES dh_entry(id) ON DELETE CASCADE,
    code          TEXT NOT NULL,
    statement     TEXT NOT NULL,
    observable    BOOLEAN NOT NULL DEFAULT TRUE,
    resolved_by   VARCHAR(16) NOT NULL DEFAULT 'unresolved', -- human|ai_default|unresolved
    affects       JSONB NOT NULL DEFAULT '[]'::jsonb,
    trigger_cond  TEXT,
    cost_if_wrong VARCHAR(16) NOT NULL DEFAULT 'medium',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_decision_req ON dh_decision(req_id, resolved_by);

CREATE TABLE IF NOT EXISTS dh_req_version (
    id             TEXT PRIMARY KEY,
    req_id         TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    version        VARCHAR(32) NOT NULL,
    parent_version VARCHAR(32),
    state          VARCHAR(16) NOT NULL, -- draft|confirmed|frozen
    snapshot       JSONB NOT NULL,
    changelog      TEXT,
    created_by     TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (req_id, version)
);

CREATE TABLE IF NOT EXISTS dh_change_request (
    id           TEXT PRIMARY KEY,
    req_id       TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    origin_req   TEXT, -- 仅文本溯源，不建跨需求外键
    reason       TEXT NOT NULL,
    baseline_ref TEXT,
    status       VARCHAR(16) NOT NULL DEFAULT 'open', -- open|accepted|dismissed
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at  TIMESTAMPTZ NULL DEFAULT NULL
);

-- ============================================================================
--  ③ 产物层（依赖边只存在于同一 req 内）
-- ============================================================================

CREATE TABLE IF NOT EXISTS dh_artifact (
    id            TEXT PRIMARY KEY,
    req_id        TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    kind          VARCHAR(32) NOT NULL,
    -- req_spec|api_contract|data_contract|ui_spec|impl_plan|be_impl|fe_impl|test_case|test_report|acceptance
    stage         VARCHAR(32) NOT NULL,
    title         TEXT NOT NULL,
    status        VARCHAR(32) NOT NULL DEFAULT 'draft',
    -- draft|in_progress|reviewing|approved|rejected|merged|stale
    owner_role    VARCHAR(32) NOT NULL,
    owner_actor   TEXT,
    version       VARCHAR(32) NOT NULL DEFAULT 'v0.1',
    content_hash  TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_artifact_req ON dh_artifact(req_id, stage, kind);
CREATE INDEX IF NOT EXISTS idx_dh_artifact_owner ON dh_artifact(owner_role, status);

CREATE TABLE IF NOT EXISTS dh_block (
    id           TEXT PRIMARY KEY,
    artifact_id  TEXT NOT NULL REFERENCES dh_artifact(id) ON DELETE CASCADE,
    entry_id     TEXT REFERENCES dh_entry(id) ON DELETE SET NULL,
    anchor       TEXT NOT NULL,
    content_md   TEXT NOT NULL,
    content_hash TEXT NOT NULL DEFAULT '',
    origin       VARCHAR(16) NOT NULL DEFAULT 'ai', -- ai|human|confirmed
    rev          INTEGER NOT NULL DEFAULT 1,
    updated_by   TEXT,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (artifact_id, anchor)
);
CREATE INDEX IF NOT EXISTS idx_dh_block_origin ON dh_block(artifact_id, origin);
CREATE INDEX IF NOT EXISTS idx_dh_block_hash ON dh_block(content_hash);
-- 确保 entry : block 严格 1:1 绑定，防止 v_entry_state 一对多重复行
CREATE UNIQUE INDEX IF NOT EXISTS idx_dh_block_entry_unique ON dh_block(entry_id) WHERE entry_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS dh_artifact_dependency (
    id               TEXT PRIMARY KEY,
    req_id           TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    from_artifact_id TEXT NOT NULL REFERENCES dh_artifact(id) ON DELETE CASCADE,
    to_artifact_id   TEXT NOT NULL REFERENCES dh_artifact(id) ON DELETE CASCADE,
    to_version       VARCHAR(32) NOT NULL,
    to_hash          TEXT NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (from_artifact_id, to_artifact_id)
);
CREATE INDEX IF NOT EXISTS idx_dh_dep_to ON dh_artifact_dependency(to_artifact_id);

CREATE TABLE IF NOT EXISTS dh_context_pack (
    id           TEXT PRIMARY KEY,
    req_id       TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    stage        VARCHAR(32) NOT NULL,
    consumed     JSONB NOT NULL,
    payload      JSONB NOT NULL,
    content_hash TEXT NOT NULL,
    created_by   TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_ctxpack_req ON dh_context_pack(req_id, stage);

CREATE TABLE IF NOT EXISTS dh_handoff (
    id          TEXT PRIMARY KEY,
    req_id      TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    from_stage  VARCHAR(32) NOT NULL,
    to_stage    VARCHAR(32) NOT NULL,
    ctx_pack_id TEXT REFERENCES dh_context_pack(id) ON DELETE SET NULL,
    from_actor  TEXT NOT NULL,
    to_role     VARCHAR(32) NOT NULL,
    accepted_by TEXT,
    accepted_at TIMESTAMPTZ NULL DEFAULT NULL,
    status      VARCHAR(16) NOT NULL DEFAULT 'pending', -- pending|accepted|rejected
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_handoff_req ON dh_handoff(req_id, status);

CREATE TABLE IF NOT EXISTS dh_review (
    id            TEXT PRIMARY KEY,
    artifact_id   TEXT NOT NULL REFERENCES dh_artifact(id) ON DELETE CASCADE,
    reviewer_id   TEXT NOT NULL,
    reviewer_role VARCHAR(32) NOT NULL,
    verdict       VARCHAR(32) NOT NULL, -- approve|request_changes|reject
    summary       TEXT,
    content_hash  TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_review_artifact ON dh_review(artifact_id, created_at DESC);

CREATE TABLE IF NOT EXISTS dh_review_comment (
    id             TEXT PRIMARY KEY,
    review_id      TEXT NOT NULL REFERENCES dh_review(id) ON DELETE CASCADE,
    anchor         TEXT,
    content        TEXT NOT NULL,
    author_id      TEXT NOT NULL,
    resolved       BOOLEAN NOT NULL DEFAULT FALSE,
    code_ref       TEXT,
    ac_ref         TEXT,
    line_text      TEXT,
    context_before TEXT,
    context_after  TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_comment_review ON dh_review_comment(review_id);
CREATE INDEX IF NOT EXISTS idx_dh_comment_code_ref ON dh_review_comment(code_ref);

CREATE TABLE IF NOT EXISTS dh_work_item (
    id            TEXT PRIMARY KEY,
    artifact_id   TEXT NOT NULL REFERENCES dh_artifact(id) ON DELETE CASCADE,
    req_id        TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    slot_anchor   TEXT,
    assignee_id   TEXT NOT NULL,
    assignee_role VARCHAR(32) NOT NULL,
    state         VARCHAR(32) NOT NULL DEFAULT 'pending', -- pending|claimed|in_progress|submitted|reviewed
    gate_spec     TEXT,
    ac_refs       JSONB NOT NULL DEFAULT '[]'::jsonb,
    impl_ref      TEXT,
    branch        TEXT,
    claimed_at    TIMESTAMPTZ NULL DEFAULT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_work_assignee ON dh_work_item(assignee_id, state);
CREATE INDEX IF NOT EXISTS idx_dh_work_req ON dh_work_item(req_id, state);
CREATE INDEX IF NOT EXISTS idx_dh_work_ac_refs_gin ON dh_work_item USING GIN (ac_refs);

CREATE TABLE IF NOT EXISTS dh_work_item_commit (
    id            TEXT PRIMARY KEY,
    work_item_id  TEXT NOT NULL REFERENCES dh_work_item(id) ON DELETE CASCADE,
    req_id        TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    commit_sha    TEXT NOT NULL,
    repo_id       TEXT NOT NULL REFERENCES dh_repo(id) ON DELETE CASCADE,
    branch        TEXT,
    ac_refs       JSONB NOT NULL DEFAULT '[]'::jsonb,
    files_changed JSONB NOT NULL DEFAULT '[]'::jsonb,
    verify_passed BOOLEAN NOT NULL DEFAULT FALSE,
    note          TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (work_item_id, commit_sha)
);
CREATE INDEX IF NOT EXISTS idx_dh_wic_item ON dh_work_item_commit(work_item_id);
CREATE INDEX IF NOT EXISTS idx_dh_wic_req ON dh_work_item_commit(req_id);

CREATE TABLE IF NOT EXISTS dh_impl_task (
    id              TEXT PRIMARY KEY,
    artifact_id     TEXT NOT NULL REFERENCES dh_artifact(id) ON DELETE CASCADE,
    req_id          TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    seq             INTEGER NOT NULL,
    title           TEXT NOT NULL,
    slice_type      VARCHAR(16) NOT NULL DEFAULT 'vertical', -- vertical|horizontal
    ac_refs         JSONB NOT NULL DEFAULT '[]'::jsonb,
    cp_refs         JSONB NOT NULL DEFAULT '[]'::jsonb,
    symbol_refs     JSONB NOT NULL DEFAULT '[]'::jsonb,
    depends_on      JSONB NOT NULL DEFAULT '[]'::jsonb,
    verify_cmd      TEXT NOT NULL,
    freedom         VARCHAR(16) NOT NULL DEFAULT 'constrained', -- free|constrained
    forbidden_paths JSONB NOT NULL DEFAULT '[]'::jsonb,
    state           VARCHAR(16) NOT NULL DEFAULT 'planned', -- planned|claimed|done|verified
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (artifact_id, seq)
);
CREATE INDEX IF NOT EXISTS idx_dh_impl_task_req ON dh_impl_task(req_id, seq);
CREATE INDEX IF NOT EXISTS idx_dh_impl_task_state ON dh_impl_task(req_id, state);
CREATE INDEX IF NOT EXISTS idx_dh_impl_task_cp_refs_gin ON dh_impl_task USING GIN (cp_refs);
CREATE INDEX IF NOT EXISTS idx_dh_impl_task_depends_gin ON dh_impl_task USING GIN (depends_on);

CREATE TABLE IF NOT EXISTS dh_gate_run (
    id           TEXT PRIMARY KEY,
    req_id       TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    stage        VARCHAR(32) NOT NULL,
    passed       BOOLEAN NOT NULL,
    missing      JSONB NOT NULL DEFAULT '[]'::jsonb,
    warnings     JSONB NOT NULL DEFAULT '[]'::jsonb,
    evaluated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_gate_req ON dh_gate_run(req_id, stage, evaluated_at DESC);

CREATE TABLE IF NOT EXISTS dh_presence (
    actor_id    TEXT NOT NULL,
    artifact_id TEXT NOT NULL REFERENCES dh_artifact(id) ON DELETE CASCADE,
    anchor      TEXT,
    last_seen   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (actor_id, artifact_id)
);

CREATE TABLE IF NOT EXISTS dh_event (
    id          TEXT PRIMARY KEY,
    req_id      TEXT REFERENCES dh_req(id) ON DELETE CASCADE,
    artifact_id TEXT REFERENCES dh_artifact(id) ON DELETE CASCADE,
    actor_id    TEXT NOT NULL,
    type        VARCHAR(32) NOT NULL,
    payload     JSONB,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_event_req ON dh_event(req_id, created_at DESC);

CREATE TABLE IF NOT EXISTS dh_audit_log (
    id         TEXT PRIMARY KEY,
    req_id     TEXT REFERENCES dh_req(id) ON DELETE CASCADE,
    actor_id   TEXT NOT NULL,
    actor_role VARCHAR(32) NOT NULL,
    action     VARCHAR(32) NOT NULL,
    target     TEXT,
    detail     JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_audit_req ON dh_audit_log(req_id, created_at DESC);

-- 角色-产物权限矩阵（配合 iam/Casbin，用于领域级 artifact/block 权限细粒度校验）
CREATE TABLE IF NOT EXISTS dh_role_permission (
    role    VARCHAR(32) NOT NULL,
    kind    VARCHAR(32) NOT NULL,
    action  VARCHAR(32) NOT NULL, -- write|review|advance|freeze|admin
    allowed BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (role, kind, action)
);

-- ============================================================================
--  ④ 只追加不变量触发器（7 张审计/签字/快照表在 DB 层物理锁死）
-- ============================================================================

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION devhub_prevent_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION '% is append-only; % is not allowed', TG_TABLE_NAME, TG_OP;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trg_dh_event_append_only ON dh_event;
CREATE TRIGGER trg_dh_event_append_only
    BEFORE UPDATE OR DELETE ON dh_event
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();

DROP TRIGGER IF EXISTS trg_dh_audit_log_append_only ON dh_audit_log;
CREATE TRIGGER trg_dh_audit_log_append_only
    BEFORE UPDATE OR DELETE ON dh_audit_log
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();

DROP TRIGGER IF EXISTS trg_dh_resolution_append_only ON dh_resolution;
CREATE TRIGGER trg_dh_resolution_append_only
    BEFORE UPDATE OR DELETE ON dh_resolution
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();

DROP TRIGGER IF EXISTS trg_dh_entry_receipt_append_only ON dh_entry_receipt;
CREATE TRIGGER trg_dh_entry_receipt_append_only
    BEFORE UPDATE OR DELETE ON dh_entry_receipt
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();

DROP TRIGGER IF EXISTS trg_dh_gate_run_append_only ON dh_gate_run;
CREATE TRIGGER trg_dh_gate_run_append_only
    BEFORE UPDATE OR DELETE ON dh_gate_run
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();

DROP TRIGGER IF EXISTS trg_dh_context_pack_append_only ON dh_context_pack;
CREATE TRIGGER trg_dh_context_pack_append_only
    BEFORE UPDATE OR DELETE ON dh_context_pack
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();

DROP TRIGGER IF EXISTS trg_dh_drift_waiver_append_only ON dh_drift_waiver;
CREATE TRIGGER trg_dh_drift_waiver_append_only
    BEFORE UPDATE OR DELETE ON dh_drift_waiver
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();

-- ============================================================================
--  ⑤ 派生视图（18 个，不落库 · 实时计算）
-- ============================================================================

-- 1. 条目澄清状态（派生 state + awaiting_reply + applied）
CREATE OR REPLACE VIEW v_entry_state AS
WITH latest_decision AS (
    SELECT r.entry_id, r.action, r.base_hash, r.id, r.resolved_at,
           ROW_NUMBER() OVER (PARTITION BY r.entry_id ORDER BY r.resolved_at DESC, r.id DESC) AS rn
    FROM dh_resolution r
    WHERE r.entry_id IS NOT NULL AND r.action IN ('resolved', 'reopened')
),
latest_ack AS (
    SELECT r.entry_id, MAX(r.resolved_at) AS ack_at
    FROM dh_resolution r
    WHERE r.entry_id IS NOT NULL AND r.action IN ('resolved', 'ack_reply')
    GROUP BY r.entry_id
),
latest_question_comment AS (
    SELECT r.entry_id, MAX(r.resolved_at) AS comment_at
    FROM dh_resolution r
    WHERE r.entry_id IS NOT NULL
      AND r.action = 'comment'
      AND r.actor_role NOT IN ('product', 'admin')
    GROUP BY r.entry_id
),
latest_receipt AS (
    SELECT rc.entry_id, rc.resolution_id, rc.action,
           ROW_NUMBER() OVER (PARTITION BY rc.entry_id ORDER BY rc.created_at DESC, rc.id DESC) AS rn
    FROM dh_entry_receipt rc
)
SELECT
    e.id                                            AS entry_id,
    e.req_id,
    e.code,
    e.group_key,
    e.severity,
    CASE
        WHEN ld.id IS NULL THEN 'open'
        WHEN ld.action = 'reopened' THEN 'reopened'
        WHEN ld.base_hash IS NOT NULL
             AND ld.base_hash <> COALESCE(NULLIF(b.content_hash, ''), e.content_hash, '') THEN 'stale'
        ELSE 'clarified'
    END                                             AS state,
    (lqc.comment_at IS NOT NULL
     AND (la.ack_at IS NULL OR lqc.comment_at > la.ack_at)) AS awaiting_reply,
    (ld.id IS NOT NULL
     AND ld.action = 'resolved'
     AND (ld.base_hash IS NULL OR ld.base_hash = COALESCE(NULLIF(b.content_hash, ''), e.content_hash, ''))
     AND lr.resolution_id = ld.id
     AND lr.action = 'applied')                     AS applied,
    ld.id                                           AS latest_resolution_id,
    ld.base_hash                                    AS resolved_against_hash,
    COALESCE(NULLIF(b.content_hash, ''), e.content_hash, '') AS current_hash,
    EXISTS (
        SELECT 1 FROM dh_question q
        WHERE q.entry_id = e.id AND q.answer_status <> 'unanswered'
    )                                               AS has_answer
FROM dh_entry e
LEFT JOIN latest_decision ld          ON ld.entry_id = e.id AND ld.rn = 1
LEFT JOIN latest_ack la               ON la.entry_id = e.id
LEFT JOIN latest_question_comment lqc ON lqc.entry_id = e.id
LEFT JOIN latest_receipt lr           ON lr.entry_id = e.id AND lr.rn = 1
LEFT JOIN dh_block b                  ON b.entry_id = e.id;

-- 2. 块级陈旧（评审后产物哈希变更）
CREATE OR REPLACE VIEW v_stale_block AS
SELECT
    r.artifact_id,
    r.id            AS review_id,
    r.reviewer_id,
    r.reviewer_role,
    r.created_at,
    r.content_hash  AS reviewed_against_hash,
    a.content_hash  AS current_artifact_hash,
    b.anchor,
    b.content_hash  AS current_block_hash
FROM dh_review r
JOIN dh_artifact a ON a.id = r.artifact_id
JOIN dh_block b    ON b.artifact_id = r.artifact_id
WHERE r.content_hash IS NOT NULL
  AND r.content_hash <> ''
  AND r.content_hash <> a.content_hash;

-- 3. 陈旧产物（上游哈希已变）
CREATE OR REPLACE VIEW v_stale_artifact AS
SELECT
    d.req_id,
    d.from_artifact_id,
    d.to_artifact_id,
    d.to_version   AS depended_on_version,
    a.version      AS current_version,
    d.to_hash      AS depended_on_hash,
    a.content_hash AS current_hash
FROM dh_artifact_dependency d
JOIN dh_artifact a ON a.id = d.to_artifact_id
WHERE d.to_hash <> a.content_hash;

-- 4. 每个需求的决策残余量
CREATE OR REPLACE VIEW v_req_residual AS
SELECT
    r.id        AS req_id,
    r.key       AS req_key,
    r.status,
    r.current_stage,
    r.version,
    COUNT(d.id) AS residual_count
FROM dh_req r
LEFT JOIN dh_decision d
       ON d.req_id = r.id
      AND d.observable = TRUE
      AND d.resolved_by = 'unresolved'
GROUP BY r.id;

-- 5. 按角色看待办
CREATE OR REPLACE VIEW v_role_backlog AS
SELECT
    w.assignee_role               AS role,
    w.state,
    COUNT(*)                      AS item_count,
    COUNT(DISTINCT w.artifact_id) AS artifact_count
FROM dh_work_item w
GROUP BY w.assignee_role, w.state;

-- 6. 待我评审（修复为 LEFT JOIN，0 评审记录的 reviewing 产物亦可见）
CREATE OR REPLACE VIEW v_pending_review AS
SELECT
    a.req_id,
    a.kind,
    a.id              AS artifact_id,
    a.title,
    a.owner_role,
    COUNT(r.id)       AS review_count,
    MAX(r.created_at) AS last_review_at
FROM dh_artifact a
LEFT JOIN dh_review r ON r.artifact_id = a.id
WHERE a.status = 'reviewing'
GROUP BY a.id;

-- 7. 最近一次各阶段门禁结果（ROW_NUMBER 消除同秒重复）
CREATE OR REPLACE VIEW v_gate_latest AS
WITH ranked AS (
    SELECT g.*,
           ROW_NUMBER() OVER (PARTITION BY g.req_id, g.stage ORDER BY g.evaluated_at DESC, g.id DESC) AS rn
    FROM dh_gate_run g
)
SELECT req_id, stage, passed, missing, warnings, evaluated_at
FROM ranked
WHERE rn = 1;

-- 8. 我的工位
CREATE OR REPLACE VIEW v_my_workitem AS
SELECT
    w.id            AS work_item_id,
    w.assignee_id,
    w.assignee_role,
    w.state,
    w.req_id,
    r.key           AS req_key,
    r.title         AS req_title,
    w.artifact_id,
    a.kind          AS artifact_kind,
    a.title         AS artifact_title,
    a.stage,
    w.ac_refs,
    w.gate_spec,
    w.branch,
    w.claimed_at,
    w.updated_at,
    (SELECT COUNT(*) FROM dh_work_item_commit c WHERE c.work_item_id = w.id) AS commit_count,
    (SELECT MAX(c.created_at) FROM dh_work_item_commit c WHERE c.work_item_id = w.id) AS last_commit_at
FROM dh_work_item w
JOIN dh_req r      ON r.id = w.req_id
JOIN dh_artifact a ON a.id = w.artifact_id;

-- 9. AC 实现覆盖矩阵
CREATE OR REPLACE VIEW v_ac_impl_coverage AS
SELECT
    w.req_id,
    ac.val                                                       AS ac_ref,
    COUNT(DISTINCT w.id)                                         AS work_item_count,
    COUNT(DISTINCT c.id)                                         AS commit_count,
    MAX(c.commit_sha)                                            AS latest_commit,
    STRING_AGG(DISTINCT c.commit_sha, ',')                       AS commits,
    SUM(CASE WHEN w.state = 'reviewed' THEN 1 ELSE 0 END)        AS reviewed_items,
    CASE
        WHEN COUNT(DISTINCT c.id) = 0 THEN 'not_started'
        WHEN SUM(CASE WHEN w.state = 'reviewed' THEN 1 ELSE 0 END) > 0 THEN 'reviewed'
        WHEN SUM(CASE WHEN w.state IN ('in_progress', 'submitted') THEN 1 ELSE 0 END) > 0 THEN 'in_progress'
        ELSE 'assigned'
    END                                                          AS coverage_state
FROM dh_work_item w
CROSS JOIN LATERAL jsonb_array_elements_text(w.ac_refs) AS ac(val)
LEFT JOIN dh_work_item_commit c ON c.work_item_id = w.id
GROUP BY w.req_id, ac.val;

-- 10. 代码锚定的评审意见
CREATE OR REPLACE VIEW v_code_anchored_review AS
SELECT
    rc.id AS comment_id,
    rc.code_ref,
    rc.ac_ref,
    rc.content,
    rc.author_id,
    rc.resolved,
    rc.line_text,
    rc.context_before,
    rc.context_after,
    rc.created_at,
    r.artifact_id,
    r.reviewer_role,
    a.req_id
FROM dh_review_comment rc
JOIN dh_review r   ON r.id = rc.review_id
JOIN dh_artifact a ON a.id = r.artifact_id
WHERE rc.code_ref IS NOT NULL AND rc.code_ref <> '';

-- 11. 实施文档变更点覆盖检查
CREATE OR REPLACE VIEW v_impl_cp_coverage AS
SELECT
    t.req_id,
    cp.code                         AS cp_id,
    cp.type                         AS cp_type,
    cp.req_text                     AS summary,
    COUNT(t.id)                     AS covering_tasks,
    STRING_AGG(t.id, ',')           AS task_ids
FROM dh_impl_task t
CROSS JOIN LATERAL jsonb_array_elements_text(t.cp_refs) AS ref(val)
JOIN dh_change_point cp ON cp.code = ref.val AND cp.req_id = t.req_id
WHERE cp.type <> 'reuse'
GROUP BY t.req_id, cp.code, cp.type, cp.req_text;

-- 12. 未被任何任务覆盖的非 reuse 变更点（s4_plan 硬门 missing 来源）
CREATE OR REPLACE VIEW v_impl_cp_uncovered AS
SELECT
    cp.req_id,
    cp.code AS cp_id,
    cp.type AS cp_type,
    cp.req_text AS summary,
    cp.cost_if_wrong
FROM dh_change_point cp
WHERE cp.type <> 'reuse'
  AND NOT EXISTS (
      SELECT 1 FROM dh_impl_task t
      WHERE t.req_id = cp.req_id
        AND t.cp_refs ? cp.code
  );

-- 13. 任务验证完备性
CREATE OR REPLACE VIEW v_impl_task_verifiability AS
SELECT
    t.req_id,
    t.id AS task_id,
    t.seq,
    t.title,
    t.state,
    (BTRIM(COALESCE(t.verify_cmd, '')) <> '')     AS has_verify_cmd,
    (jsonb_array_length(t.symbol_refs) > 0)       AS has_symbol_refs,
    (jsonb_array_length(t.ac_refs) > 0)           AS has_ac_refs,
    CASE
        WHEN BTRIM(COALESCE(t.verify_cmd, '')) = '' THEN 'missing_verify'
        WHEN jsonb_array_length(t.symbol_refs) = 0  THEN 'missing_grounding'
        WHEN jsonb_array_length(t.ac_refs) = 0      THEN 'missing_ac'
        ELSE 'ok'
    END AS gap_type
FROM dh_impl_task t;

-- 14. 任务依赖边视图
CREATE OR REPLACE VIEW v_impl_task_deps AS
SELECT
    t.req_id,
    t.id    AS task_id,
    t.seq,
    t.title,
    dep.val AS depends_on_task_id,
    dp.seq  AS depends_on_seq
FROM dh_impl_task t
CROSS JOIN LATERAL jsonb_array_elements_text(t.depends_on) AS dep(val)
LEFT JOIN dh_impl_task dp ON dp.id = dep.val AND dp.req_id = t.req_id;

-- 15. 代码漂移视图（含 file 级豁免标记）
CREATE OR REPLACE VIEW v_code_drift AS
WITH latest_drift AS (
    SELECT cd.*,
           ROW_NUMBER() OVER (PARTITION BY cd.grounding_id ORDER BY cd.probed_at DESC, cd.id DESC) AS rn
    FROM dh_code_drift cd
)
SELECT
    g.req_id,
    g.id         AS grounding_id,
    g.repo_id,
    g.commit_sha AS base_commit,
    r.head_commit,
    d.id         AS code_drift_id,
    d.drift_level,
    d.changed_files,
    d.hit_files,
    d.hit_symbols,
    d.probed_at,
    EXISTS (
        SELECT 1 FROM dh_drift_waiver w WHERE w.code_drift_id = d.id
    ) AS waived,
    CASE
        WHEN d.id IS NULL             THEN 'unprobed'
        WHEN d.drift_level = 'none'   THEN 'clean'
        WHEN d.drift_level = 'symbol' THEN 'symbol'
        ELSE 'file'
    END AS drift_status,
    CASE
        WHEN d.id IS NULL             THEN '接地尚未探测，无法确认是否漂移'
        WHEN d.drift_level = 'none'   THEN '接地与当前代码一致'
        WHEN d.drift_level = 'symbol' THEN '接地球定的符号已变更：' || d.hit_symbols::text
        ELSE '相关文件被改动：' || d.hit_files::text
    END AS drift_reason
FROM dh_grounding g
JOIN dh_repo r         ON r.id = g.repo_id
LEFT JOIN latest_drift d ON d.grounding_id = g.id AND d.rn = 1;

-- 16. 代码漂移告警视图（排除已豁免的 file 级漂移）
CREATE OR REPLACE VIEW v_code_drift_alert AS
SELECT * FROM v_code_drift
WHERE drift_status = 'symbol'
   OR (drift_status = 'file' AND waived = FALSE);

-- 17. 接地符号存在性检查
CREATE OR REPLACE VIEW v_grounding_symbol_check AS
SELECT
    g.req_id,
    g.id AS grounding_id,
    g.commit_sha,
    sym.val AS symbol,
    CASE
        WHEN cf.id IS NULL THEN 'missing'
        WHEN cf.evidence_hash IS NULL OR cf.evidence_hash = '' THEN 'no_evidence'
        ELSE 'ok'
    END AS check_status
FROM dh_grounding g
CROSS JOIN LATERAL jsonb_array_elements_text(g.symbols) AS sym(val)
LEFT JOIN dh_code_fact cf
       ON cf.repo_id    = g.repo_id
      AND cf.commit_sha = g.commit_sha
      AND cf.symbol     = sym.val;

-- 18. 符号级漂移明细
CREATE OR REPLACE VIEW v_symbol_drift_detail AS
SELECT
    g.req_id,
    g.id         AS grounding_id,
    g.commit_sha AS base_commit,
    cf.symbol,
    cf.file_path,
    cf.summary,
    CASE
        WHEN cf.evidence_hash IS NULL OR cf.evidence_hash = '' THEN 'no_base_evidence'
        WHEN hcf.id IS NULL THEN 'removed'
        WHEN hcf.evidence_hash IS NULL OR hcf.evidence_hash = '' THEN 'no_head_evidence'
        WHEN hcf.evidence_hash <> cf.evidence_hash THEN 'changed'
        ELSE 'unchanged'
    END AS symbol_drift,
    cf.evidence_hash  AS base_evidence_hash,
    hcf.evidence_hash AS head_evidence_hash
FROM dh_grounding g
CROSS JOIN LATERAL jsonb_array_elements_text(g.symbols) AS sym(val)
JOIN dh_code_fact cf
  ON cf.repo_id    = g.repo_id
 AND cf.commit_sha = g.commit_sha
 AND cf.symbol     = sym.val
LEFT JOIN dh_repo r ON r.id = g.repo_id
LEFT JOIN dh_code_fact hcf
       ON hcf.repo_id    = g.repo_id
      AND hcf.symbol     = cf.symbol
      AND hcf.commit_sha = r.head_commit
      AND r.head_commit IS NOT NULL;

-- +goose Down
DROP VIEW IF EXISTS v_symbol_drift_detail;
DROP VIEW IF EXISTS v_grounding_symbol_check;
DROP VIEW IF EXISTS v_code_drift_alert;
DROP VIEW IF EXISTS v_code_drift;
DROP VIEW IF EXISTS v_impl_task_deps;
DROP VIEW IF EXISTS v_impl_task_verifiability;
DROP VIEW IF EXISTS v_impl_cp_uncovered;
DROP VIEW IF EXISTS v_impl_cp_coverage;
DROP VIEW IF EXISTS v_code_anchored_review;
DROP VIEW IF EXISTS v_ac_impl_coverage;
DROP VIEW IF EXISTS v_my_workitem;
DROP VIEW IF EXISTS v_gate_latest;
DROP VIEW IF EXISTS v_pending_review;
DROP VIEW IF EXISTS v_role_backlog;
DROP VIEW IF EXISTS v_req_residual;
DROP VIEW IF EXISTS v_stale_artifact;
DROP VIEW IF EXISTS v_stale_block;
DROP VIEW IF EXISTS v_entry_state;

DROP TRIGGER IF EXISTS trg_dh_drift_waiver_append_only ON dh_drift_waiver;
DROP TRIGGER IF EXISTS trg_dh_context_pack_append_only ON dh_context_pack;
DROP TRIGGER IF EXISTS trg_dh_gate_run_append_only ON dh_gate_run;
DROP TRIGGER IF EXISTS trg_dh_entry_receipt_append_only ON dh_entry_receipt;
DROP TRIGGER IF EXISTS trg_dh_resolution_append_only ON dh_resolution;
DROP TRIGGER IF EXISTS trg_dh_audit_log_append_only ON dh_audit_log;
DROP TRIGGER IF EXISTS trg_dh_event_append_only ON dh_event;
DROP FUNCTION IF EXISTS devhub_prevent_mutation();

DROP TABLE IF EXISTS dh_role_permission;
DROP TABLE IF EXISTS dh_audit_log;
DROP TABLE IF EXISTS dh_event;
DROP TABLE IF EXISTS dh_presence;
DROP TABLE IF EXISTS dh_gate_run;
DROP TABLE IF EXISTS dh_impl_task;
DROP TABLE IF EXISTS dh_work_item_commit;
DROP TABLE IF EXISTS dh_work_item;
DROP TABLE IF EXISTS dh_review_comment;
DROP TABLE IF EXISTS dh_review;
DROP TABLE IF EXISTS dh_handoff;
DROP TABLE IF EXISTS dh_context_pack;
DROP TABLE IF EXISTS dh_artifact_dependency;
DROP TABLE IF EXISTS dh_block;
DROP TABLE IF EXISTS dh_artifact;
DROP TABLE IF EXISTS dh_change_request;
DROP TABLE IF EXISTS dh_req_version;
DROP TABLE IF EXISTS dh_decision;
DROP TABLE IF EXISTS dh_assumption;
DROP TABLE IF EXISTS dh_entry_receipt;
DROP TABLE IF EXISTS dh_resolution;
DROP TABLE IF EXISTS dh_question;
DROP TABLE IF EXISTS dh_entry;
DROP TABLE IF EXISTS dh_change_point;
DROP TABLE IF EXISTS dh_drift_waiver;
DROP TABLE IF EXISTS dh_code_drift;
DROP TABLE IF EXISTS dh_grounding;
DROP TABLE IF EXISTS dh_req;
DROP TABLE IF EXISTS dh_source_ref;
DROP TABLE IF EXISTS dh_source_doc;
DROP TABLE IF EXISTS dh_term_candidate;
DROP TABLE IF EXISTS dh_code_fact;
DROP TABLE IF EXISTS dh_repo;
DROP TABLE IF EXISTS dh_workspace;
DROP TABLE IF EXISTS dh_api_token;

ALTER TABLE sys_users DROP COLUMN IF EXISTS actor_kind;
