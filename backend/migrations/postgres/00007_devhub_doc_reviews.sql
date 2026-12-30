-- +goose Up
-- +goose StatementBegin
CREATE TABLE dh_doc_review (
    id          TEXT PRIMARY KEY,
    doc_id      TEXT NOT NULL REFERENCES dh_document(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('comment', 'suggestion')),
    anchor      JSONB,
    base_rev    INTEGER NOT NULL,
    proposal    TEXT NOT NULL,
    state       TEXT NOT NULL DEFAULT 'open',
    decided_by  TEXT NOT NULL DEFAULT '',
    change_id   BIGSERIAL NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((kind = 'comment' AND state IN ('open', 'resolved') AND proposal = '') OR
           (kind = 'suggestion' AND state IN ('open', 'accepted', 'rejected') AND anchor IS NOT NULL))
);
CREATE INDEX idx_dh_doc_review_changes ON dh_doc_review(doc_id, change_id);

CREATE TABLE dh_doc_review_message (
    id          BIGSERIAL PRIMARY KEY,
    review_id   TEXT NOT NULL REFERENCES dh_doc_review(id) ON DELETE CASCADE,
    actor_id    TEXT NOT NULL,
    body        TEXT NOT NULL,
    mentions    JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(mentions) = 'array'),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_dh_doc_review_messages ON dh_doc_review_message(review_id, id);
CREATE INDEX idx_dh_doc_review_mentions ON dh_doc_review_message USING GIN (mentions jsonb_path_ops);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE dh_doc_review_message;
DROP TABLE dh_doc_review;
-- +goose StatementEnd
