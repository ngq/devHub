-- +goose Up
-- +goose StatementBegin

-- 1. 扩展 dh_req：支持轻量/标准/高风险三档门禁模式（light | standard | strict）
ALTER TABLE dh_req
    ADD COLUMN IF NOT EXISTS risk_level TEXT NOT NULL DEFAULT 'standard';

-- 2. 扩展 dh_impl_task：对齐网页端与 MCP 字段契约（code / owner_role / description）
ALTER TABLE dh_impl_task
    ADD COLUMN IF NOT EXISTS code TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS owner_role TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';

-- 3. 新增 dh_verification_item：独立于产品业务问答的「待核实事项」（取证/查数/查现状）
CREATE TABLE IF NOT EXISTS dh_verification_item (
    id                TEXT PRIMARY KEY,
    req_id            TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    code              TEXT NOT NULL,
    cp_id             TEXT NOT NULL DEFAULT '',
    fact_needed       TEXT NOT NULL,
    required_material TEXT NOT NULL DEFAULT '',
    owner_role        TEXT NOT NULL DEFAULT 'dev',
    due_stage         TEXT NOT NULL DEFAULT 's2_freeze',
    impact            TEXT NOT NULL DEFAULT '',
    status            TEXT NOT NULL DEFAULT 'open',
    result            TEXT NOT NULL DEFAULT '',
    evidence          TEXT NOT NULL DEFAULT '',
    linked_entry_id   TEXT NOT NULL DEFAULT '',
    verified_by       TEXT NOT NULL DEFAULT '',
    verified_at       TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (req_id, code)
);
CREATE INDEX IF NOT EXISTS idx_dh_verification_item_req_status ON dh_verification_item(req_id, status);

-- 4. 新增 dh_source_coverage：来源段落与附件覆盖登记（防止整段漏读或附件不可读误判全覆盖）
CREATE TABLE IF NOT EXISTS dh_source_coverage (
    id          TEXT PRIMARY KEY,
    req_id      TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    source_key  TEXT NOT NULL,
    source_kind TEXT NOT NULL DEFAULT 'section',
    status      TEXT NOT NULL DEFAULT 'unchecked',
    cp_refs     JSONB NOT NULL DEFAULT '[]'::jsonb,
    note        TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (req_id, source_key)
);
CREATE INDEX IF NOT EXISTS idx_dh_source_coverage_req_status ON dh_source_coverage(req_id, status);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS dh_source_coverage;
DROP TABLE IF EXISTS dh_verification_item;
ALTER TABLE dh_impl_task
    DROP COLUMN IF EXISTS description,
    DROP COLUMN IF EXISTS owner_role,
    DROP COLUMN IF EXISTS code;
ALTER TABLE dh_req
    DROP COLUMN IF EXISTS risk_level;
-- +goose StatementEnd
