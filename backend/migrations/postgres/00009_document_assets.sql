-- +goose Up
-- The old bytea payloads remain readable without forcing an operator to
-- configure a bucket or migrate the bytes out of PostgreSQL during rollout.
CREATE TABLE dh_doc_asset (
    driver TEXT NOT NULL CHECK (driver IN ('postgres', 'local', 'oss')),
    digest TEXT NOT NULL CHECK (digest ~ '^[0-9a-f]{64}$'),
    object_key TEXT,
    content_type TEXT NOT NULL,
    size BIGINT NOT NULL,
    content BYTEA,
    PRIMARY KEY (driver, digest),
    UNIQUE (driver, object_key),
    CHECK (CASE WHEN driver = 'postgres' THEN
        content IS NOT NULL AND object_key IS NULL AND size = octet_length(content)
    ELSE content IS NULL AND object_key IS NOT NULL AND size > 0 END)
);
INSERT INTO dh_doc_asset (driver,digest,content_type,size,content)
    SELECT 'postgres', encode(sha256(content),'hex'), 'application/octet-stream', octet_length(content), content
    FROM dh_doc_file ON CONFLICT DO NOTHING;
ALTER TABLE dh_doc_file ADD COLUMN driver TEXT, ADD COLUMN digest TEXT;
UPDATE dh_doc_file SET driver = 'postgres', digest = encode(sha256(content),'hex');
ALTER TABLE dh_doc_file ALTER COLUMN driver SET NOT NULL, ALTER COLUMN digest SET NOT NULL,
    ADD FOREIGN KEY (driver,digest) REFERENCES dh_doc_asset(driver,digest), DROP COLUMN content;

-- Keep the original, opaque file ID and name. Each copy has its own grant;
-- a grant is not a pointer to the source's live membership or trash state.
CREATE TABLE dh_doc_file_grant (
    doc_id TEXT NOT NULL REFERENCES dh_document(id),
    file_id TEXT NOT NULL REFERENCES dh_doc_file(id),
    PRIMARY KEY (doc_id,file_id)
);
INSERT INTO dh_doc_file_grant(doc_id,file_id) SELECT doc_id,id FROM dh_doc_file;
CREATE TRIGGER trg_dh_doc_asset_append_only BEFORE UPDATE OR DELETE ON dh_doc_asset
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();
CREATE TRIGGER trg_dh_doc_file_append_only BEFORE UPDATE OR DELETE ON dh_doc_file
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();
CREATE TRIGGER trg_dh_doc_file_grant_append_only BEFORE UPDATE OR DELETE ON dh_doc_file_grant
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT FROM dh_doc_asset WHERE driver <> 'postgres') OR EXISTS (
        SELECT FROM dh_doc_file_grant g JOIN dh_doc_file f ON g.file_id = f.id WHERE g.doc_id <> f.doc_id
    ) THEN
        RAISE EXCEPTION 'Cannot downgrade without first exporting external files and copied grants';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE dh_doc_file_grant;
DROP TRIGGER trg_dh_doc_file_append_only ON dh_doc_file;
ALTER TABLE dh_doc_file ADD COLUMN content BYTEA;
UPDATE dh_doc_file f SET content = a.content FROM dh_doc_asset a WHERE f.driver = a.driver AND f.digest = a.digest;
ALTER TABLE dh_doc_file ALTER COLUMN content SET NOT NULL, DROP COLUMN driver, DROP COLUMN digest;
DROP TABLE dh_doc_asset;
