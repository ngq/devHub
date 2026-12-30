-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION dh_valid_perspective_group(items JSONB, main_id TEXT)
RETURNS BOOLEAN LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE
        WHEN jsonb_typeof(items) <> 'array' THEN false
        WHEN items = '[]'::jsonb THEN main_id IS NULL
        ELSE main_id IS NOT NULL AND items ? main_id AND jsonb_array_length(items) = (
            SELECT count(DISTINCT id)
            FROM jsonb_array_elements_text(items) AS roles(id)
            WHERE id IN ('product', 'designer', 'architect', 'backend', 'frontend', 'qa', 'manager')
        )
    END
$$;
-- +goose StatementEnd

ALTER TABLE dh_user_perspective
    ADD COLUMN selected_perspectives JSONB NOT NULL DEFAULT '[]',
    ADD COLUMN primary_perspective TEXT,
    ADD COLUMN startup_mode TEXT NOT NULL DEFAULT 'last' CHECK (startup_mode IN ('last', 'fixed')),
    ADD COLUMN default_perspectives JSONB NOT NULL DEFAULT '[]',
    ADD COLUMN default_primary TEXT,
    ADD CHECK (dh_valid_perspective_group(selected_perspectives, primary_perspective)),
    ADD CHECK (dh_valid_perspective_group(default_perspectives, default_primary)),
    ADD CHECK (startup_mode = 'fixed' OR default_perspectives = '[]'::jsonb);

-- Favorites were shortcuts, not consent to activate more roles. Keep nonempty
-- lists only for rollback, tied to the lifetime of the owner's preference row.
CREATE TABLE dh_user_perspective_v13_favorites (
    user_id BIGINT PRIMARY KEY REFERENCES dh_user_perspective(user_id) ON DELETE CASCADE,
    favorite_perspectives JSONB NOT NULL
);
INSERT INTO dh_user_perspective_v13_favorites (user_id, favorite_perspectives)
SELECT user_id, favorite_perspectives FROM dh_user_perspective
WHERE favorite_perspectives <> '[]'::jsonb;

UPDATE dh_user_perspective SET
    selected_perspectives = CASE WHEN current_perspective <> 'all' THEN jsonb_build_array(current_perspective) ELSE '[]'::jsonb END,
    primary_perspective = NULLIF(current_perspective, 'all'),
    startup_mode = CASE WHEN default_perspective IS NULL THEN 'last' ELSE 'fixed' END,
    default_perspectives = CASE WHEN default_perspective <> 'all' THEN jsonb_build_array(default_perspective) ELSE '[]'::jsonb END,
    default_primary = NULLIF(default_perspective, 'all')
WHERE current_perspective <> 'all' OR default_perspective IS NOT NULL;

ALTER TABLE dh_user_perspective
    DROP COLUMN current_perspective,
    DROP COLUMN default_perspective,
    DROP COLUMN favorite_perspectives;

-- +goose Down
ALTER TABLE dh_user_perspective
    ADD COLUMN current_perspective TEXT NOT NULL DEFAULT 'all'
        CHECK (current_perspective IN ('all', 'product', 'designer', 'architect', 'backend', 'frontend', 'qa', 'manager')),
    ADD COLUMN default_perspective TEXT
        CHECK (default_perspective IN ('all', 'product', 'designer', 'architect', 'backend', 'frontend', 'qa', 'manager')),
    ADD COLUMN favorite_perspectives JSONB NOT NULL DEFAULT '[]'
        CHECK (jsonb_typeof(favorite_perspectives) = 'array');

UPDATE dh_user_perspective SET
    current_perspective = COALESCE(primary_perspective, 'all'),
    default_perspective = CASE WHEN startup_mode = 'fixed' THEN COALESCE(default_primary, 'all') END
WHERE primary_perspective IS NOT NULL OR startup_mode = 'fixed';
UPDATE dh_user_perspective AS p SET favorite_perspectives = f.favorite_perspectives
FROM dh_user_perspective_v13_favorites AS f WHERE p.user_id = f.user_id;

DROP TABLE dh_user_perspective_v13_favorites;
ALTER TABLE dh_user_perspective
    DROP COLUMN selected_perspectives,
    DROP COLUMN primary_perspective,
    DROP COLUMN startup_mode,
    DROP COLUMN default_perspectives,
    DROP COLUMN default_primary;
DROP FUNCTION dh_valid_perspective_group(JSONB, TEXT);
