-- +goose Up
CREATE TABLE dh_doc_handoff (
    req_id TEXT NOT NULL,
    version TEXT NOT NULL,
    doc_id TEXT NOT NULL REFERENCES dh_document(id),
    doc_rev INTEGER NOT NULL,
    source_rev INTEGER NOT NULL,
    title TEXT NOT NULL,
    pack_id TEXT NOT NULL UNIQUE REFERENCES dh_context_pack(id),
    PRIMARY KEY (req_id, version),
    FOREIGN KEY (req_id, version) REFERENCES dh_req_version(req_id, version)
);

CREATE TABLE dh_doc_test_run (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    req_id TEXT NOT NULL REFERENCES dh_req(id),
    version TEXT NOT NULL,
    source_rev INTEGER NOT NULL,
    ac_id TEXT NOT NULL REFERENCES dh_block(id),
    ac_rev INTEGER NOT NULL,
    test_id TEXT NOT NULL REFERENCES dh_block(id),
    test_rev INTEGER NOT NULL,
    rule_id TEXT REFERENCES dh_block(id),
    rule_rev INTEGER,
    task_id TEXT REFERENCES dh_impl_task(id),
    result TEXT NOT NULL CHECK (result IN ('passed', 'failed', 'blocked')),
    evidence TEXT NOT NULL,
    actor_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX dh_doc_test_by_req ON dh_doc_test_run(req_id, version, id DESC);

CREATE TRIGGER trg_dh_doc_handoff_append_only BEFORE UPDATE OR DELETE ON dh_doc_handoff
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();
CREATE TRIGGER trg_dh_req_version_append_only BEFORE UPDATE OR DELETE ON dh_req_version
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();
CREATE TRIGGER trg_dh_doc_test_run_append_only BEFORE UPDATE OR DELETE ON dh_doc_test_run
    FOR EACH ROW EXECUTE FUNCTION devhub_prevent_mutation();

-- A legacy workbench/MCP write must not bypass the frozen document's CR flow.
-- +goose StatementBegin
CREATE FUNCTION dh_doc_revision_open(r dh_req) RETURNS BOOLEAN LANGUAGE sql STABLE AS $$
    SELECT r.current_stage IN ('s1_clarify', 's2_freeze') AND (
        r.version_major = 0 OR EXISTS (
            SELECT FROM dh_req_version v JOIN dh_change_request c ON c.req_id = v.req_id
            WHERE v.req_id = r.id AND v.version = r.version AND c.status = 'accepted'
              AND c.resolved_at >= v.created_at
        )
    )
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION dh_guard_doc_spec() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    spec_open BOOLEAN;
BEGIN
    SELECT dh_doc_revision_open(r) INTO spec_open
    FROM dh_artifact a JOIN dh_req r ON r.id = a.req_id
    WHERE a.id = CASE WHEN TG_OP = 'DELETE' THEN OLD.artifact_id ELSE NEW.artifact_id END
      AND a.kind = 'req_spec' AND EXISTS (SELECT FROM dh_document d WHERE d.req_id = r.id)
    FOR SHARE OF r NOWAIT;
    IF spec_open IS FALSE THEN
        RAISE EXCEPTION '需求已冻结，请先接受变更请求后再修订规格';
    END IF;
    IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
    IF spec_open AND TG_OP = 'UPDATE' AND OLD.anchor = 'raw_prd'
       AND OLD.content_md IS DISTINCT FROM NEW.content_md AND NEW.rev <= OLD.rev THEN
        RAISE EXCEPTION '需求原文有并发修改，请先刷新版本';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER trg_guard_doc_spec BEFORE INSERT OR UPDATE OR DELETE ON dh_block
    FOR EACH ROW EXECUTE FUNCTION dh_guard_doc_spec();

-- +goose Down
DROP TRIGGER trg_guard_doc_spec ON dh_block;
DROP FUNCTION dh_guard_doc_spec();
DROP FUNCTION dh_doc_revision_open(dh_req);
DROP TRIGGER trg_dh_req_version_append_only ON dh_req_version;
DROP TABLE dh_doc_test_run;
DROP TABLE dh_doc_handoff;
