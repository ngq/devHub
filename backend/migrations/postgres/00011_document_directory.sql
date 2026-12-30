-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX dh_document_title_trgm ON dh_document USING gin (lower(title) gin_trgm_ops);
CREATE INDEX dh_document_markdown_trgm ON dh_document USING gin (lower(markdown) gin_trgm_ops);
CREATE INDEX dh_document_updated ON dh_document (workspace_id, trashed, updated_at DESC, id);
CREATE INDEX dh_document_children ON dh_document (workspace_id, parent_id, updated_at DESC, id) WHERE NOT trashed;
CREATE INDEX dh_doc_member_user ON dh_doc_member (user_id, doc_id);
CREATE INDEX dh_doc_recent ON dh_doc_preference (user_id, visited_at DESC, doc_id) WHERE visited_at IS NOT NULL;
CREATE INDEX dh_doc_favorites ON dh_doc_preference (user_id, doc_id) WHERE favorite;

-- +goose Down
DROP INDEX dh_doc_favorites, dh_doc_recent, dh_doc_member_user, dh_document_children,
    dh_document_updated, dh_document_markdown_trgm, dh_document_title_trgm;
-- pg_trgm may also be used by unrelated indexes in the same database.
