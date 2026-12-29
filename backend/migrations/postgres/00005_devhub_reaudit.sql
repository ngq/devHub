-- +goose Up
-- +goose StatementBegin

-- 1. dh_req 支持软归档（不破坏 append_only 审计表触发器）
ALTER TABLE dh_req
    ADD COLUMN IF NOT EXISTS archived_at TIMESTAMPTZ NULL DEFAULT NULL;
CREATE INDEX IF NOT EXISTS idx_dh_req_archived_at ON dh_req(archived_at);

-- 2. 升级 v_entry_state：原生支持 dismissed（撤回留痕，退出待处理与阻塞，可通过 reopened 恢复）
CREATE OR REPLACE VIEW v_entry_state AS
WITH latest_decision AS (
    SELECT r.entry_id, r.action, r.base_hash, r.id, r.resolved_at,
           ROW_NUMBER() OVER (PARTITION BY r.entry_id ORDER BY r.resolved_at DESC, r.id DESC) AS rn
    FROM dh_resolution r
    WHERE r.entry_id IS NOT NULL AND r.action IN ('resolved', 'reopened', 'dismissed')
),
latest_ack AS (
    SELECT r.entry_id, MAX(r.resolved_at) AS ack_at
    FROM dh_resolution r
    WHERE r.entry_id IS NOT NULL AND r.action IN ('resolved', 'ack_reply', 'dismissed')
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
        WHEN ld.action = 'dismissed' THEN 'dismissed'
        WHEN ld.action = 'reopened' THEN 'reopened'
        WHEN ld.base_hash IS NOT NULL
             AND ld.base_hash <> COALESCE(NULLIF(b.content_hash, ''), e.content_hash, '') THEN 'stale'
        ELSE 'clarified'
    END                                             AS state,
    (COALESCE(ld.action, '') <> 'dismissed'
     AND lqc.comment_at IS NOT NULL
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

-- 3. 升级 v_req_residual：排除关联已撤回（dismissed）条目的未决决策
CREATE OR REPLACE VIEW v_req_residual AS
SELECT
    r.id        AS req_id,
    r.key       AS req_key,
    r.status,
    r.current_stage,
    r.version,
    COUNT(d.id) FILTER (
        WHERE d.id IS NOT NULL
          AND COALESCE(es.state, '') <> 'dismissed'
    ) AS residual_count
FROM dh_req r
LEFT JOIN dh_decision d
       ON d.req_id = r.id
      AND d.observable = TRUE
      AND d.resolved_by = 'unresolved'
LEFT JOIN v_entry_state es
       ON es.entry_id = d.entry_id
GROUP BY r.id;

-- 4. 新增 dh_review_batch：单需求增量复审批次与轻量基线标识
CREATE TABLE IF NOT EXISTS dh_review_batch (
    id                TEXT PRIMARY KEY,
    req_id            TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    req_version       TEXT NOT NULL DEFAULT '',
    trigger_reasons   JSONB NOT NULL DEFAULT '[]'::jsonb,
    prd_hash          TEXT NOT NULL DEFAULT '',
    skill_version     TEXT NOT NULL DEFAULT '',
    code_commit       TEXT NOT NULL DEFAULT '',
    idempotency_key   TEXT NOT NULL DEFAULT '',
    status            TEXT NOT NULL DEFAULT 'draft', -- draft|partial|merged|archived
    summary           JSONB NOT NULL DEFAULT '{}'::jsonb,
    unchecked_sources JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_by        TEXT NOT NULL DEFAULT '',
    actor_kind        TEXT NOT NULL DEFAULT 'human', -- human|ai
    reviewed_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    merged_at         TIMESTAMPTZ,
    merged_by         TEXT NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_review_batch_req ON dh_review_batch(req_id, reviewed_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_dh_review_batch_idemp
    ON dh_review_batch(req_id, idempotency_key) WHERE idempotency_key <> '';

-- 5. 新增 dh_review_candidate：多成果统一复审差异候选条目
CREATE TABLE IF NOT EXISTS dh_review_candidate (
    id               TEXT PRIMARY KEY,
    batch_id         TEXT NOT NULL REFERENCES dh_review_batch(id) ON DELETE CASCADE,
    req_id           TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    target_type      TEXT NOT NULL, -- entry|verification|source_coverage|change_point|acceptance|assumption
    action           TEXT NOT NULL, -- keep|revise|dismiss|review_needed|add
    target_id        TEXT NOT NULL DEFAULT '',
    target_code      TEXT NOT NULL DEFAULT '',
    expect_rev       INTEGER NOT NULL DEFAULT 0,
    title            TEXT NOT NULL DEFAULT '',
    evidence         TEXT NOT NULL DEFAULT '',
    reason           TEXT NOT NULL DEFAULT '',
    before_snapshot  JSONB NOT NULL DEFAULT '{}'::jsonb,
    after_payload    JSONB NOT NULL DEFAULT '{}'::jsonb,
    owner_role       TEXT NOT NULL DEFAULT 'product',
    due_stage        TEXT NOT NULL DEFAULT 's2_freeze',
    impact_summary   TEXT NOT NULL DEFAULT '',
    merge_status     TEXT NOT NULL DEFAULT 'pending', -- pending|merged|skipped|conflict|failed
    merged_target_id TEXT NOT NULL DEFAULT '',
    merge_message    TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_dh_review_candidate_batch ON dh_review_candidate(batch_id, action, target_type);
CREATE INDEX IF NOT EXISTS idx_dh_review_candidate_req ON dh_review_candidate(req_id, merge_status);

-- 6. 新增 dh_idempotency_receipt：写操作幂等回执（防重试/并发重复建单）
CREATE TABLE IF NOT EXISTS dh_idempotency_receipt (
    req_id          TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    scope           TEXT NOT NULL, -- clarify_upsert|reaudit_merge|reaudit_save
    idempotency_key TEXT NOT NULL,
    response_json   JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (req_id, scope, idempotency_key)
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS dh_idempotency_receipt;
DROP TABLE IF EXISTS dh_review_candidate;
DROP TABLE IF EXISTS dh_review_batch;
DROP INDEX IF EXISTS idx_dh_req_archived_at;
ALTER TABLE dh_req DROP COLUMN IF EXISTS archived_at;
-- +goose StatementEnd
