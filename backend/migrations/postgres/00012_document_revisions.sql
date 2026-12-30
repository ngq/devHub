-- +goose Up
ALTER TABLE dh_document ADD COLUMN epoch INTEGER NOT NULL DEFAULT 0;
ALTER TABLE dh_doc_version ADD COLUMN epoch INTEGER NOT NULL DEFAULT 0;
ALTER TABLE dh_doc_version ADD COLUMN automatic BOOLEAN NOT NULL DEFAULT false;
CREATE INDEX dh_doc_auto_versions ON dh_doc_version(doc_id,rev DESC) WHERE automatic;
-- Only unreferenced periodic checkpoints are disposable. Never infer this from
-- a user-editable name; pre-migration snapshots remain permanent.
DROP TRIGGER trg_dh_doc_version_append_only ON dh_doc_version;
CREATE TRIGGER trg_dh_doc_version_immutable BEFORE UPDATE ON dh_doc_version
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();
CREATE TRIGGER trg_dh_doc_version_retained BEFORE DELETE ON dh_doc_version
    FOR EACH ROW WHEN (NOT OLD.automatic) EXECUTE FUNCTION devhub_prevent_mutation();

CREATE TABLE dh_doc_update (
    doc_id TEXT NOT NULL REFERENCES dh_document(id),
    rev INTEGER NOT NULL,
    fingerprint TEXT NOT NULL,
    delta TEXT NOT NULL,
    patch TEXT NOT NULL,
    PRIMARY KEY (doc_id,rev)
);
-- A frozen handoff refers to a particular snapshot, not the live draft or a
-- snapshot chosen later by a display name. Keep old handoffs append-only.
CREATE TABLE dh_doc_baseline (
    req_id TEXT NOT NULL,
    version TEXT NOT NULL,
    snapshot_id TEXT NOT NULL REFERENCES dh_doc_version(id),
    PRIMARY KEY (req_id,version),
    FOREIGN KEY (req_id,version) REFERENCES dh_doc_handoff(req_id,version)
);
INSERT INTO dh_doc_baseline(req_id,version,snapshot_id)
SELECT h.req_id,h.version,v.id FROM dh_doc_handoff h CROSS JOIN LATERAL (
    SELECT id FROM dh_doc_version WHERE doc_id=h.doc_id AND rev=h.doc_rev
        AND starts_with(name, '冻结 ' || h.version || ' · ')
    ORDER BY created_at,id LIMIT 1
) v;
CREATE TRIGGER trg_dh_doc_baseline_append_only BEFORE UPDATE OR DELETE ON dh_doc_baseline
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();

CREATE TABLE dh_req_asset (
    req_id TEXT NOT NULL REFERENCES dh_req(id) ON DELETE CASCADE,
    rel_path TEXT NOT NULL,
    driver TEXT NOT NULL,
    object_key TEXT NOT NULL,
    size BIGINT NOT NULL,
    content_type TEXT NOT NULL,
    PRIMARY KEY (req_id,rel_path)
);
CREATE TABLE dh_doc_baseline_file (
    snapshot_id TEXT NOT NULL REFERENCES dh_doc_version(id),
    url TEXT NOT NULL,
    driver TEXT NOT NULL,
    object_key TEXT NOT NULL,
    content_type TEXT NOT NULL,
    PRIMARY KEY (snapshot_id,url)
);
CREATE TRIGGER trg_doc_baseline_file_append_only BEFORE UPDATE OR DELETE ON dh_doc_baseline_file
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();

-- +goose Down
DROP TABLE dh_doc_baseline_file, dh_req_asset, dh_doc_baseline, dh_doc_update;
DROP TRIGGER trg_dh_doc_version_retained ON dh_doc_version;
DROP TRIGGER trg_dh_doc_version_immutable ON dh_doc_version;
CREATE TRIGGER trg_dh_doc_version_append_only BEFORE UPDATE OR DELETE ON dh_doc_version
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();
ALTER TABLE dh_doc_version DROP COLUMN epoch, DROP COLUMN automatic;
ALTER TABLE dh_document DROP COLUMN epoch;
