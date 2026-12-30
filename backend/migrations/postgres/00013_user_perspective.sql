-- +goose Up
CREATE TABLE dh_user_perspective (
    user_id BIGINT PRIMARY KEY REFERENCES sys_users(id) ON DELETE CASCADE,
    current_perspective TEXT NOT NULL DEFAULT 'all'
        CHECK (current_perspective IN ('all', 'product', 'designer', 'architect', 'backend', 'frontend', 'qa', 'manager')),
    default_perspective TEXT
        CHECK (default_perspective IN ('all', 'product', 'designer', 'architect', 'backend', 'frontend', 'qa', 'manager')),
    favorite_perspectives JSONB NOT NULL DEFAULT '[]'
        CHECK (jsonb_typeof(favorite_perspectives) = 'array'),
    onboarding_completed BOOLEAN NOT NULL DEFAULT false,
    revision BIGINT NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE dh_user_perspective;
