-- +goose Up
-- +goose StatementBegin

-- 1. 扩展 dh_repo：支持只读远程 Git 裸仓库镜像同步（私有库只读 Token 不回传前端）
ALTER TABLE dh_repo
    ADD COLUMN IF NOT EXISTS auth_token TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS sync_status TEXT NOT NULL DEFAULT 'idle',
    ADD COLUMN IF NOT EXISTS sync_error TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS last_synced_at TIMESTAMPTZ;

-- 2. 扩展 dh_req：支持每个需求独立指向目标代码仓库与基准分支（如 dev / release/v2.0）
ALTER TABLE dh_req
    ADD COLUMN IF NOT EXISTS target_repo_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS target_branch TEXT NOT NULL DEFAULT '';

-- 3. 新增 dh_llm_config：支持方式 B（Web 端内置 OpenAI 兼容大模型一键审阅需求与源码）
CREATE TABLE IF NOT EXISTS dh_llm_config (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL DEFAULT 'default',
    base_url   TEXT NOT NULL DEFAULT 'https://api.openai.com/v1',
    api_key    TEXT NOT NULL DEFAULT '',
    model      TEXT NOT NULL DEFAULT 'gpt-4o-mini',
    enabled    BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS dh_llm_config;
ALTER TABLE dh_req
    DROP COLUMN IF EXISTS target_branch,
    DROP COLUMN IF EXISTS target_repo_id;
ALTER TABLE dh_repo
    DROP COLUMN IF EXISTS last_synced_at,
    DROP COLUMN IF EXISTS sync_error,
    DROP COLUMN IF EXISTS sync_status,
    DROP COLUMN IF EXISTS auth_token;
-- +goose StatementEnd
