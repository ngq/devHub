-- +goose Up
-- Append decisions rather than overwriting a signed version or losing the
-- history of a removed and later reinstated requirement.
CREATE TABLE dh_doc_test_coverage (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    req_id TEXT NOT NULL REFERENCES dh_req(id),
    version TEXT NOT NULL,
    source_rev INTEGER NOT NULL,
    ac_id TEXT NOT NULL REFERENCES dh_block(id),
    ac_rev INTEGER NOT NULL,
    test_id TEXT NOT NULL REFERENCES dh_block(id),
    test_rev INTEGER NOT NULL,
    required BOOLEAN NOT NULL,
    actor_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    legacy BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX dh_doc_test_coverage_by_pair ON dh_doc_test_coverage(req_id, version, ac_id, test_id, id DESC);
CREATE VIEW v_doc_test_coverage AS
    SELECT DISTINCT ON (req_id, version, ac_id, test_id) *
    FROM dh_doc_test_coverage ORDER BY req_id, version, ac_id, test_id, id DESC;

-- Only an actual recorded pairing is historical evidence of a relationship.
-- Include failed/blocked pairs; neither text mentions nor a Cartesian product
-- constitute approval. Leave the append-only test records untouched.
INSERT INTO dh_doc_test_coverage
    (req_id, version, source_rev, ac_id, ac_rev, test_id, test_rev, required, actor_id, created_at, legacy)
SELECT DISTINCT ON (req_id, version, ac_id, test_id)
    req_id, version, source_rev, ac_id, ac_rev, test_id, test_rev, TRUE, actor_id, created_at, TRUE
FROM dh_doc_test_run ORDER BY req_id, version, ac_id, test_id, id DESC;
ALTER TABLE dh_doc_test_run ADD COLUMN coverage_id BIGINT REFERENCES dh_doc_test_coverage(id);
CREATE TRIGGER trg_dh_doc_test_coverage_append_only BEFORE UPDATE OR DELETE ON dh_doc_test_coverage
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();

-- +goose Down
ALTER TABLE dh_doc_test_run DROP COLUMN coverage_id;
DROP VIEW v_doc_test_coverage;
DROP TABLE dh_doc_test_coverage;
