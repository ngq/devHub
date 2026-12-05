package migrations

import (
	"io/fs"
	"strings"
	"testing"
)

func TestEmbeddedMigrationsContainAllDialectsAndTables(t *testing.T) {
	tables := []string{
		"sys_departments",
		"sys_users",
		"sys_roles",
		"sys_user_roles",
		"sys_menus",
		"sys_buttons",
		"sys_apis",
		"sys_role_menus",
		"sys_role_apis",
		"sys_role_buttons",
		"sys_params",
		"sys_operation_logs",
		"sys_login_logs",
		"sys_error_logs",
		"casbin_rule",
	}

	for _, dialect := range []string{"mysql", "postgres", "sqlite"} {
		entries, err := fs.Glob(FS, dialect+"/*.sql")
		if err != nil {
			t.Fatalf("glob %s migrations: %v", dialect, err)
		}
		if len(entries) == 0 {
			t.Fatalf("expected embedded SQL migration files for %s", dialect)
		}

		raw, err := fs.ReadFile(FS, dialect+"/00001_init_schema.sql")
		if err != nil {
			t.Fatalf("read %s/00001_init_schema.sql: %v", dialect, err)
		}
		sqlText := string(raw)

		upMarker := "-- +goose Up"
		downMarker := "-- +goose Down"
		upIdx := strings.Index(sqlText, upMarker)
		downIdx := strings.Index(sqlText, downMarker)
		if upIdx < 0 || downIdx < 0 || downIdx <= upIdx {
			t.Fatalf("%s/00001_init_schema.sql must contain valid %q and %q sections", dialect, upMarker, downMarker)
		}

		upSQL := sqlText[upIdx:downIdx]
		downSQL := sqlText[downIdx:]

		for _, table := range tables {
			if !strings.Contains(upSQL, table) {
				t.Errorf("%s Up migration missing table %s", dialect, table)
			}
			if !strings.Contains(downSQL, table) {
				t.Errorf("%s Down migration missing table %s", dialect, table)
			}
		}
	}
}

func TestEmbeddedPostgresDevHubMigration(t *testing.T) {
	raw, err := fs.ReadFile(FS, "postgres/00002_devhub_schema.sql")
	if err != nil {
		t.Fatalf("read postgres/00002_devhub_schema.sql: %v", err)
	}
	sqlText := string(raw)
	upIdx := strings.Index(sqlText, "-- +goose Up")
	downIdx := strings.Index(sqlText, "-- +goose Down")
	if upIdx < 0 || downIdx < 0 || downIdx <= upIdx {
		t.Fatalf("postgres/00002_devhub_schema.sql must contain valid Up and Down sections")
	}
	upSQL := sqlText[upIdx:downIdx]
	downSQL := sqlText[downIdx:]

	if !strings.Contains(upSQL, "-- +goose StatementBegin") || !strings.Contains(upSQL, "-- +goose StatementEnd") {
		t.Fatalf("postgres/00002_devhub_schema.sql must wrap PL/pgSQL function in StatementBegin/StatementEnd")
	}

	requiredObjects := []string{
		"dh_api_token", "dh_workspace", "dh_repo", "dh_code_fact", "dh_code_drift", "dh_drift_waiver",
		"dh_req", "dh_grounding", "dh_change_point", "dh_entry", "dh_question", "dh_resolution",
		"dh_entry_receipt", "dh_assumption", "dh_decision", "dh_req_version", "dh_change_request",
		"dh_artifact", "dh_block", "dh_artifact_dependency", "dh_context_pack", "dh_handoff",
		"dh_review", "dh_review_comment", "dh_work_item", "dh_work_item_commit", "dh_impl_task",
		"dh_gate_run", "dh_presence", "dh_event", "dh_audit_log", "dh_role_permission",
		"trg_dh_event_append_only", "trg_dh_audit_log_append_only", "trg_dh_resolution_append_only",
		"trg_dh_entry_receipt_append_only", "trg_dh_gate_run_append_only", "trg_dh_context_pack_append_only",
		"trg_dh_drift_waiver_append_only",
		"v_entry_state", "v_stale_block", "v_stale_artifact", "v_req_residual", "v_role_backlog",
		"v_pending_review", "v_gate_latest", "v_my_workitem", "v_ac_impl_coverage",
		"v_code_anchored_review", "v_impl_cp_coverage", "v_impl_cp_uncovered",
		"v_impl_task_verifiability", "v_impl_task_deps", "v_code_drift", "v_code_drift_alert",
		"v_grounding_symbol_check", "v_symbol_drift_detail",
	}
	for _, obj := range requiredObjects {
		if !strings.Contains(upSQL, obj) {
			t.Errorf("Up migration missing %s", obj)
		}
		if !strings.Contains(downSQL, obj) {
			t.Errorf("Down migration missing %s", obj)
		}
	}
}
