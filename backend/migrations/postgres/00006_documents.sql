-- +goose Up
CREATE TABLE dh_document (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES dh_workspace(id),
    parent_id TEXT REFERENCES dh_document(id),
    owner_id TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('doc', 'folder', 'template')),
    title TEXT NOT NULL,
    req_id TEXT REFERENCES dh_req(id),
    source_rev INTEGER NOT NULL DEFAULT 0,
    published_rev INTEGER NOT NULL DEFAULT 0,
    rev INTEGER NOT NULL DEFAULT 0,
    markdown TEXT NOT NULL DEFAULT '',
    y_state TEXT NOT NULL DEFAULT '',
    trashed BOOLEAN NOT NULL DEFAULT false,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (id <> parent_id),
    CHECK (req_id IS NULL OR kind = 'doc')
);
CREATE INDEX dh_document_space ON dh_document(workspace_id, parent_id);
CREATE INDEX dh_document_req ON dh_document(req_id) WHERE req_id IS NOT NULL;

CREATE TABLE dh_doc_member (
    doc_id TEXT NOT NULL REFERENCES dh_document(id),
    user_id TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('viewer', 'commenter', 'editor')),
    PRIMARY KEY (doc_id, user_id)
);
CREATE TABLE dh_doc_preference (
    doc_id TEXT NOT NULL REFERENCES dh_document(id),
    user_id TEXT NOT NULL,
    favorite BOOLEAN NOT NULL DEFAULT false,
    visited_at TIMESTAMPTZ,
    PRIMARY KEY (doc_id, user_id)
);
CREATE TABLE dh_doc_presence (
    doc_id TEXT NOT NULL REFERENCES dh_document(id),
    user_id TEXT NOT NULL,
    client TEXT NOT NULL,
    awareness TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (doc_id, user_id, client)
);
CREATE INDEX dh_doc_presence_expiry ON dh_doc_presence(updated_at);
CREATE TABLE dh_doc_version (
    id TEXT PRIMARY KEY,
    doc_id TEXT NOT NULL REFERENCES dh_document(id),
    rev INTEGER NOT NULL,
    name TEXT NOT NULL,
    title TEXT NOT NULL,
    markdown TEXT NOT NULL,
    y_state TEXT NOT NULL,
    actor_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX dh_doc_version_history ON dh_doc_version(doc_id, created_at DESC);
CREATE TRIGGER trg_dh_doc_version_append_only BEFORE UPDATE OR DELETE ON dh_doc_version
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();
CREATE TABLE dh_doc_file (
    id TEXT PRIMARY KEY,
    doc_id TEXT NOT NULL REFERENCES dh_document(id),
    name TEXT NOT NULL,
    content BYTEA NOT NULL
);
CREATE INDEX dh_doc_file_document ON dh_doc_file(doc_id);

-- +goose Down
DROP TABLE dh_doc_file, dh_doc_version, dh_doc_presence, dh_doc_preference, dh_doc_member, dh_document;
