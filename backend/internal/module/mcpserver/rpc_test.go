package mcpserver

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/ngq/admin-platform/internal/middleware"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/module/artifact"
	"github.com/ngq/admin-platform/internal/module/clarify"
	"github.com/ngq/admin-platform/internal/module/workspace"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"github.com/ngq/admin-platform/internal/pkg/pat"
	"gorm.io/gorm"
)

func TestReqSyncGuards(t *testing.T) {
	dsn := os.Getenv("DEVHUB_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires isolated migrated PostgreSQL")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx := db.Begin()
	defer tx.Rollback()
	data := datainfra.NewData(tx)
	eng := NewEngine(data, nil, clarify.NewService(clarify.NewStore(data)), artifact.NewService(artifact.NewStore(data)))
	ctx := context.Background()
	ws := model.Workspace{ID: uuid.NewString(), Name: uuid.NewString()}
	if err := tx.Create(&ws).Error; err != nil {
		t.Fatal(err)
	}
	req, err := eng.clSvc.CreateReq(ctx, ws.ID, "SYNC-"+uuid.NewString(), "退款")
	if err != nil {
		t.Fatal(err)
	}
	actor := &middleware.PATIdentity{Username: "owner", ActorKind: "human", Roles: []string{"super-admin"}, EffectiveScopes: pat.Effective{Read: true, Write: true}}
	preview := `{"req_id":"` + req.Key + `","prd_md":"原文"}`
	write := `{"req_id":"` + req.ID + `","prd_md":"原文","expect_rev":0}`
	out, failed := callToolJSON(t, eng, actor, "req_sync", preview)
	if failed || out["state"] != "preview" || out["req_id"] != req.ID {
		t.Fatalf("unexpected preview: %v", out)
	}
	var count int64
	if err := data.DB(ctx).Model(&model.Artifact{}).Where("req_id=?", req.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("preflight created an artifact: %v", err)
	}
	out, failed = callToolJSON(t, eng, actor, "req_sync", write)
	if failed || out["state"] != "synced" {
		t.Fatalf("sync: %v", out)
	}
	out, failed = callToolJSON(t, eng, actor, "req_sync", write)
	if failed || out["state"] != "unchanged" {
		t.Fatalf("duplicate sync: %v", out)
	}
	stale := strings.Replace(write, "原文", "新版", 1)
	if _, failed = callToolJSON(t, eng, actor, "req_sync", stale); !failed {
		t.Fatal("accepted stale revision")
	}
	change := strings.Replace(stale, ":0", ":1", 1)
	actor.ActorKind = "ai"
	if _, failed = callToolJSON(t, eng, actor, "req_sync", change); !failed {
		t.Fatal("AI overwrote human content")
	}
	actor.ActorKind = "human"
	actor.EffectiveScopes.Write = false
	if _, failed = callToolJSON(t, eng, actor, "req_sync", change); !failed {
		t.Fatal("read-only token wrote content")
	}
	actor.EffectiveScopes.Write = true
	if err = data.DB(ctx).Model(req).Update("current_stage", model.StageDesign).Error; err != nil {
		t.Fatal(err)
	}
	if _, failed = callToolJSON(t, eng, actor, "req_sync", change); !failed {
		t.Fatal("changed frozen PRD")
	}
	var block model.Block
	if err = data.DB(ctx).Where("anchor='raw_prd' AND artifact_id IN (SELECT id FROM dh_artifact WHERE req_id=?)", req.ID).First(&block).Error; err != nil || block.Rev != 1 || block.ContentMD != "原文" {
		t.Fatalf("unexpected persisted version: %+v %v", block, err)
	}
}

func TestMCP_InitializeListAndAIGuard(t *testing.T) {
	eng := NewEngine(nil, nil, nil, nil)
	ctx := context.Background()

	aiID := &middleware.PATIdentity{
		TokenID:         "pat_1",
		UserID:          99,
		Username:        "ai-coder",
		ActorKind:       "ai",
		Roles:           []string{"ai"},
		EffectiveScopes: pat.Intersect([]pat.Scope{pat.ScopeRead, pat.ScopeWrite, pat.ScopeAdvance}, []string{"ai"}, "ai"),
	}

	// 1. initialize
	initResp := eng.HandleRPC(ctx, aiID, rpcRequest{JSONRPC: "2.0", ID: 1, Method: "initialize"})
	if initResp.Error != nil {
		t.Fatalf("initialize error: %+v", initResp.Error)
	}

	// 2. tools/list 应暴露业务工具及完整 schema。
	listResp := eng.HandleRPC(ctx, aiID, rpcRequest{JSONRPC: "2.0", ID: 2, Method: "tools/list"})
	if listResp.Error != nil {
		t.Fatalf("tools/list error: %+v", listResp.Error)
	}
	resMap := listResp.Result.(map[string]any)
	tools := resMap["tools"].([]toolDefinition)

	toolMap := make(map[string]toolDefinition, len(tools))
	for _, tl := range tools {
		toolMap[tl.Name] = tl
	}

	// clarify_upsert schema (including idempotency_key)
	clarifyTool, ok := toolMap["clarify_upsert"]
	if !ok {
		t.Fatal("clarify_upsert tool missing from tools/list")
	}
	props := clarifyTool.InputSchema["properties"].(map[string]any)
	for _, field := range []string{"req_id", "idempotency_key", "groundings", "change_points", "entries", "questions", "assumptions", "decisions"} {
		if _, ok := props[field]; !ok {
			t.Fatalf("clarify_upsert schema missing top-level property %q", field)
		}
	}

	// resolve_add schema includes dismissed action & evidence
	resolveTool, ok := toolMap["resolve_add"]
	if !ok {
		t.Fatal("resolve_add tool missing from tools/list")
	}
	resolveProps := resolveTool.InputSchema["properties"].(map[string]any)
	actionEnum := resolveProps["action"].(map[string]any)["enum"].([]string)
	hasDismissed := false
	for _, v := range actionEnum {
		if v == "dismissed" {
			hasDismissed = true
			break
		}
	}
	if !hasDismissed {
		t.Fatalf("resolve_add action enum missing 'dismissed': %v", actionEnum)
	}
	if _, ok := resolveProps["evidence"]; !ok {
		t.Fatal("resolve_add schema missing 'evidence' property")
	}

	// reaudit_preview / reaudit_save / reaudit_merge schemas
	if _, ok := toolMap["reaudit_preview"]; !ok {
		t.Fatal("reaudit_preview tool missing from tools/list")
	}
	reauditSave, ok := toolMap["reaudit_save"]
	if !ok {
		t.Fatal("reaudit_save tool missing from tools/list")
	}
	rsProps := reauditSave.InputSchema["properties"].(map[string]any)
	for _, f := range []string{"req_id", "idempotency_key", "trigger_reasons", "prd_hash", "skill_version", "code_commit", "unchecked_sources", "candidates"} {
		if _, ok := rsProps[f]; !ok {
			t.Fatalf("reaudit_save schema missing property %q", f)
		}
	}
	reauditMerge, ok := toolMap["reaudit_merge"]
	if !ok {
		t.Fatal("reaudit_merge tool missing from tools/list")
	}
	rmProps := reauditMerge.InputSchema["properties"].(map[string]any)
	for _, f := range []string{"batch_id", "candidate_ids", "idempotency_key"} {
		if _, ok := rmProps[f]; !ok {
			t.Fatalf("reaudit_merge schema missing property %q", f)
		}
	}

	// impl_task_upsert schema alignment (all 13 fields)
	implTool, ok := toolMap["impl_task_upsert"]
	if !ok {
		t.Fatal("impl_task_upsert tool missing from tools/list")
	}
	implProps := implTool.InputSchema["properties"].(map[string]any)
	tasksProp := implProps["tasks"].(map[string]any)
	taskItemProps := tasksProp["items"].(map[string]any)["properties"].(map[string]any)
	for _, field := range []string{
		"code", "seq", "title", "slice_type", "owner_role", "description",
		"ac_refs", "cp_refs", "symbol_refs", "depends_on", "verify_cmd", "freedom", "forbidden_paths",
	} {
		if _, ok := taskItemProps[field]; !ok {
			t.Fatalf("impl_task_upsert tasks[] schema missing property %q", field)
		}
	}

	// verification_upsert schema
	verUpsert, ok := toolMap["verification_upsert"]
	if !ok {
		t.Fatal("verification_upsert tool missing from tools/list")
	}
	verItemProps := verUpsert.InputSchema["properties"].(map[string]any)["items"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	for _, field := range []string{
		"id", "code", "cp_id", "fact_needed", "required_material",
		"owner_role", "due_stage", "impact", "status", "result", "evidence",
	} {
		if _, ok := verItemProps[field]; !ok {
			t.Fatalf("verification_upsert items[] schema missing property %q", field)
		}
	}

	// verification_resolve schema
	verResolve, ok := toolMap["verification_resolve"]
	if !ok {
		t.Fatal("verification_resolve tool missing from tools/list")
	}
	vrProps := verResolve.InputSchema["properties"].(map[string]any)
	for _, field := range []string{"item_id", "action", "result", "evidence", "group_key", "severity", "title", "body_md"} {
		if _, ok := vrProps[field]; !ok {
			t.Fatalf("verification_resolve schema missing property %q", field)
		}
	}

	// source_coverage_upsert schema
	scUpsert, ok := toolMap["source_coverage_upsert"]
	if !ok {
		t.Fatal("source_coverage_upsert tool missing from tools/list")
	}
	scItemProps := scUpsert.InputSchema["properties"].(map[string]any)["items"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	for _, field := range []string{"source_key", "source_kind", "status", "cp_refs", "note"} {
		if _, ok := scItemProps[field]; !ok {
			t.Fatalf("source_coverage_upsert items[] schema missing property %q", field)
		}
	}

	// req_create schema includes risk_level
	reqCreate, ok := toolMap["req_create"]
	if !ok {
		t.Fatal("req_create tool missing from tools/list")
	}
	if _, ok := reqCreate.InputSchema["properties"].(map[string]any)["risk_level"]; !ok {
		t.Fatal("req_create schema missing risk_level property")
	}

	// req_inspect schema advertises reaudit, verifications & source_coverage views
	reqInspect, ok := toolMap["req_inspect"]
	if !ok {
		t.Fatal("req_inspect tool missing from tools/list")
	}
	viewsDesc := reqInspect.InputSchema["properties"].(map[string]any)["views"].(map[string]any)["description"].(string)
	if !strings.Contains(viewsDesc, "verifications") || !strings.Contains(viewsDesc, "source_coverage") || !strings.Contains(viewsDesc, "reaudit") {
		t.Fatalf("req_inspect views description missing new views, got: %s", viewsDesc)
	}

	// 3. AI 调用 stage_advance、review_submit 与 reaudit_merge 均必须被硬拦截
	for _, forbidden := range []string{"stage_advance", "review_submit", "reaudit_merge"} {
		rawParams, _ := json.Marshal(toolCallParams{
			Name:      forbidden,
			Arguments: json.RawMessage(`{"req_id":"req_1","artifact_id":"art_1","stage":"s2_freeze","verdict":"approve","batch_id":"rb_1","candidate_ids":["rc_1"]}`),
		})
		resp := eng.HandleRPC(ctx, aiID, rpcRequest{JSONRPC: "2.0", ID: 3, Method: "tools/call", Params: rawParams})
		m := resp.Result.(map[string]any)
		if isErr, _ := m["isError"].(bool); !isErr {
			t.Fatalf("expected AI %s call to be rejected with isError=true, got %+v", forbidden, m)
		}
		if forbidden == "reaudit_merge" {
			text := m["content"].([]map[string]any)[0]["text"].(string)
			if !strings.Contains(text, "AI 角色禁止直接合并复审候选") {
				t.Fatalf("expected clear AI-forbidden message for reaudit_merge, got: %s", text)
			}
		}
	}
}

func TestMCP_ClarifyUpsertRejectsUnknownFields(t *testing.T) {
	eng := NewEngine(nil, nil, nil, nil)
	ctx := context.Background()
	humanID := &middleware.PATIdentity{
		TokenID:         "pat_2",
		UserID:          1,
		Username:        "admin",
		ActorKind:       "human",
		Roles:           []string{"super-admin"},
		EffectiveScopes: pat.Intersect([]pat.Scope{pat.ScopeRead, pat.ScopeWrite}, []string{"super-admin"}, "human"),
	}

	cases := []struct {
		name         string
		payload      string
		expectSubstr string
	}{
		{
			name:         "unknown group_name on entry",
			payload:      `{"req_id":"REQ-002","entries":[{"code":"C-01","group_name":"核查","title":"标题","body_md":"正文"}]}`,
			expectSubstr: "group_key",
		},
		{
			name:         "unknown statement on assumption",
			payload:      `{"req_id":"REQ-002","assumptions":[{"statement":"默认放行","trigger_cond":"有冲突","cost_if_wrong":"high"}]}`,
			expectSubstr: "decision",
		},
		{
			name:         "unknown category on entry",
			payload:      `{"req_id":"REQ-002","entries":[{"code":"C-02","category":"gap","title":"标题","body_md":"正文"}]}`,
			expectSubstr: "kind",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rawParams, _ := json.Marshal(toolCallParams{
				Name:      "clarify_upsert",
				Arguments: json.RawMessage(tc.payload),
			})
			resp := eng.HandleRPC(ctx, humanID, rpcRequest{JSONRPC: "2.0", ID: 10, Method: "tools/call", Params: rawParams})
			m := resp.Result.(map[string]any)
			if isErr, _ := m["isError"].(bool); !isErr {
				t.Fatalf("expected unknown field to fail with isError=true, got %+v", m)
			}
			content := m["content"].([]map[string]any)
			text := content[0]["text"].(string)
			if !strings.Contains(text, tc.expectSubstr) {
				t.Fatalf("expected error hint containing %q, got %s", tc.expectSubstr, text)
			}
		})
	}
}

func TestMCP_NewAndAlignedToolsRejectUnknownFields(t *testing.T) {
	eng := NewEngine(nil, nil, nil, nil)
	ctx := context.Background()
	humanID := &middleware.PATIdentity{
		TokenID:         "pat_2",
		UserID:          1,
		Username:        "admin",
		ActorKind:       "human",
		Roles:           []string{"super-admin"},
		EffectiveScopes: pat.Intersect([]pat.Scope{pat.ScopeRead, pat.ScopeWrite}, []string{"super-admin"}, "human"),
	}

	cases := []struct {
		name         string
		tool         string
		payload      string
		expectSubstr string
	}{
		{
			name:         "impl_task_upsert unknown role field",
			tool:         "impl_task_upsert",
			payload:      `{"req_id":"REQ-001","tasks":[{"code":"t_01","title":"任务","role":"dev"}]}`,
			expectSubstr: "owner_role",
		},
		{
			name:         "impl_task_upsert unknown desc field",
			tool:         "impl_task_upsert",
			payload:      `{"req_id":"REQ-001","tasks":[{"code":"t_01","title":"任务","desc":"说明"}]}`,
			expectSubstr: "description",
		},
		{
			name:         "verification_upsert unknown fact field",
			tool:         "verification_upsert",
			payload:      `{"req_id":"REQ-001","items":[{"fact":"查数据库索引"}]}`,
			expectSubstr: "fact_needed",
		},
		{
			name:         "verification_resolve unknown verification_id field",
			tool:         "verification_resolve",
			payload:      `{"verification_id":"ver_1","action":"verified"}`,
			expectSubstr: "item_id",
		},
		{
			name:         "source_coverage_upsert unknown source_id field",
			tool:         "source_coverage_upsert",
			payload:      `{"req_id":"REQ-001","items":[{"source_id":"PRD§1","status":"linked"}]}`,
			expectSubstr: "source_key",
		},
		{
			name:         "req_create unknown risk field",
			tool:         "req_create",
			payload:      `{"key":"REQ-099","title":"测试","risk":"strict"}`,
			expectSubstr: "risk_level",
		},
		{
			name:         "req_create invalid risk_level enum",
			tool:         "req_create",
			payload:      `{"key":"REQ-099","title":"测试","risk_level":"ultra"}`,
			expectSubstr: "risk_level",
		},
		{
			name:         "reaudit_preview unknown field",
			tool:         "reaudit_preview",
			payload:      `{"req_id":"REQ-001","extra":"x"}`,
			expectSubstr: "extra",
		},
		{
			name:         "reaudit_save unknown field",
			tool:         "reaudit_save",
			payload:      `{"req_id":"REQ-001","candidates":[],"unknown_flag":true}`,
			expectSubstr: "unknown_flag",
		},
		{
			name:         "reaudit_merge unknown candidate_id field",
			tool:         "reaudit_merge",
			payload:      `{"batch_id":"rb_1","candidate_id":"rc_1"}`,
			expectSubstr: "candidate_ids",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rawParams, _ := json.Marshal(toolCallParams{
				Name:      tc.tool,
				Arguments: json.RawMessage(tc.payload),
			})
			resp := eng.HandleRPC(ctx, humanID, rpcRequest{JSONRPC: "2.0", ID: 20, Method: "tools/call", Params: rawParams})
			m := resp.Result.(map[string]any)
			if isErr, _ := m["isError"].(bool); !isErr {
				t.Fatalf("expected %s to reject invalid payload with isError=true, got %+v", tc.tool, m)
			}
			text := m["content"].([]map[string]any)[0]["text"].(string)
			if !strings.Contains(text, tc.expectSubstr) {
				t.Fatalf("expected error containing %q, got %s", tc.expectSubstr, text)
			}
		})
	}
}

func TestMCP_PermissionDeniedMessageIncludesScopeAndTokensHint(t *testing.T) {
	eng := NewEngine(nil, nil, nil, nil)
	ctx := context.Background()
	roID := &middleware.PATIdentity{
		TokenID:         "pat_3",
		UserID:          2,
		Username:        "viewer1",
		ActorKind:       "human",
		Roles:           []string{"viewer"},
		EffectiveScopes: pat.Intersect([]pat.Scope{pat.ScopeRead}, []string{"viewer"}, "human"),
	}
	writeTools := []struct {
		name string
		args string
	}{
		{"clarify_upsert", `{"req_id":"REQ-002"}`},
		{"verification_upsert", `{"req_id":"REQ-002","items":[{"fact_needed":"检查配置"}]}`},
		{"verification_resolve", `{"item_id":"ver_1","action":"verified"}`},
		{"source_coverage_upsert", `{"req_id":"REQ-002","items":[{"source_key":"PRD§1","status":"linked"}]}`},
		{"impl_task_upsert", `{"req_id":"REQ-002","tasks":[{"title":"t1"}]}`},
		{"req_create", `{"key":"REQ-009","title":"test"}`},
		{"reaudit_save", `{"req_id":"REQ-002","candidates":[]}`},
		{"reaudit_merge", `{"batch_id":"rb_1","candidate_ids":["rc_1"]}`},
	}
	for _, wt := range writeTools {
		t.Run(wt.name, func(t *testing.T) {
			rawParams, _ := json.Marshal(toolCallParams{
				Name:      wt.name,
				Arguments: json.RawMessage(wt.args),
			})
			resp := eng.HandleRPC(ctx, roID, rpcRequest{JSONRPC: "2.0", ID: 11, Method: "tools/call", Params: rawParams})
			m := resp.Result.(map[string]any)
			if isErr, _ := m["isError"].(bool); !isErr {
				t.Fatalf("expected write call %s with read-only PAT to fail", wt.name)
			}
			text := m["content"].([]map[string]any)[0]["text"].(string)
			if !strings.Contains(text, "write scope required") || !strings.Contains(text, "/tokens") {
				t.Fatalf("expected clear scope & /tokens hint for %s, got: %s", wt.name, text)
			}
		})
	}
}

func setupTestEngine(t *testing.T) (*Engine, *datainfra.Data) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	ddl := []string{
		`CREATE TABLE dh_workspace (id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE, created_at DATETIME)`,
		`CREATE TABLE dh_req (
			id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, key TEXT NOT NULL, title TEXT NOT NULL,
			status TEXT NOT NULL, current_stage TEXT NOT NULL, version TEXT NOT NULL,
			version_major INTEGER NOT NULL, version_minor INTEGER NOT NULL,
			target_repo_id TEXT NOT NULL DEFAULT '', target_branch TEXT NOT NULL DEFAULT '',
			risk_level TEXT NOT NULL DEFAULT 'standard', archived_at DATETIME, created_at DATETIME, updated_at DATETIME
		)`,
		`CREATE TABLE dh_repo (
			id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, name TEXT NOT NULL, local_path TEXT NOT NULL DEFAULT '',
			remote_url TEXT NOT NULL DEFAULT '', auth_token TEXT NOT NULL DEFAULT '', default_branch TEXT NOT NULL DEFAULT 'main',
			head_commit TEXT NOT NULL DEFAULT '', head_branch TEXT NOT NULL DEFAULT '', probe_mode TEXT NOT NULL DEFAULT 'server',
			sync_status TEXT NOT NULL DEFAULT 'idle', sync_error TEXT NOT NULL DEFAULT '', last_synced_at DATETIME,
			last_probed_at DATETIME, created_at DATETIME
		)`,
		`CREATE TABLE dh_grounding (
			id TEXT PRIMARY KEY, req_id TEXT NOT NULL, repo_id TEXT NOT NULL, commit_sha TEXT NOT NULL,
			read_files TEXT NOT NULL DEFAULT '[]', symbols TEXT NOT NULL DEFAULT '[]', created_at DATETIME,
			UNIQUE(req_id, repo_id, commit_sha)
		)`,
		`CREATE TABLE dh_code_drift (
			id TEXT PRIMARY KEY, grounding_id TEXT NOT NULL, req_id TEXT NOT NULL, repo_id TEXT NOT NULL,
			base_commit TEXT NOT NULL, head_commit TEXT NOT NULL, drift_level TEXT NOT NULL,
			changed_files TEXT NOT NULL DEFAULT '[]', hit_files TEXT NOT NULL DEFAULT '[]',
			hit_symbols TEXT NOT NULL DEFAULT '[]', probed_at DATETIME
		)`,
		`CREATE TABLE dh_drift_waiver (
			id TEXT PRIMARY KEY, code_drift_id TEXT NOT NULL, req_id TEXT NOT NULL,
			actor_id TEXT NOT NULL, reason TEXT NOT NULL, created_at DATETIME
		)`,
		`CREATE VIEW v_code_drift AS
		WITH latest_drift AS (
			SELECT cd.*, ROW_NUMBER() OVER (PARTITION BY cd.grounding_id ORDER BY cd.probed_at DESC, cd.id DESC) AS rn
			FROM dh_code_drift cd
		)
		SELECT
			g.req_id, g.id AS grounding_id, g.repo_id, g.commit_sha AS base_commit, r.head_commit,
			d.id AS code_drift_id, d.drift_level, d.changed_files, d.hit_files, d.hit_symbols, d.probed_at,
			EXISTS (SELECT 1 FROM dh_drift_waiver w WHERE w.code_drift_id = d.id) AS waived,
			CASE
				WHEN d.id IS NULL THEN 'unprobed'
				WHEN d.drift_level = 'none' THEN 'clean'
				WHEN d.drift_level = 'symbol' THEN 'symbol'
				ELSE 'file'
			END AS drift_status,
			CASE
				WHEN d.id IS NULL THEN '接地尚未探测'
				WHEN d.drift_level = 'none' THEN '一致'
				WHEN d.drift_level = 'symbol' THEN '符号已变更'
				ELSE '文件已变更'
			END AS drift_reason
		FROM dh_grounding g
		JOIN dh_repo r ON r.id = g.repo_id
		LEFT JOIN latest_drift d ON d.grounding_id = g.id AND d.rn = 1`,
		`CREATE TABLE dh_entry (
			id TEXT PRIMARY KEY, req_id TEXT NOT NULL, code TEXT NOT NULL, group_key TEXT NOT NULL,
			severity TEXT NOT NULL, title TEXT NOT NULL, kind TEXT NOT NULL, body_md TEXT NOT NULL,
			content_hash TEXT NOT NULL, sort_order INTEGER NOT NULL DEFAULT 0, rev INTEGER NOT NULL DEFAULT 1,
			updated_at DATETIME
		)`,
		`CREATE TABLE dh_artifact (
			id TEXT PRIMARY KEY, req_id TEXT NOT NULL, kind TEXT NOT NULL, stage TEXT NOT NULL,
			title TEXT NOT NULL, status TEXT NOT NULL, owner_role TEXT NOT NULL, owner_actor TEXT,
			version TEXT NOT NULL, content_hash TEXT NOT NULL, created_at DATETIME, updated_at DATETIME
		)`,
		`CREATE TABLE dh_block (
			id TEXT PRIMARY KEY, artifact_id TEXT NOT NULL, anchor TEXT NOT NULL,
			content_md TEXT NOT NULL, content_hash TEXT NOT NULL, origin TEXT NOT NULL,
			entry_id TEXT, rev INTEGER NOT NULL DEFAULT 1, updated_by TEXT, updated_at DATETIME,
			UNIQUE(artifact_id, anchor)
		)`,
		`CREATE TABLE dh_change_point (
			id TEXT PRIMARY KEY, req_id TEXT NOT NULL, code TEXT NOT NULL DEFAULT '',
			entry_id TEXT, type TEXT NOT NULL DEFAULT 'add',
			req_text TEXT NOT NULL DEFAULT '', current_ TEXT NOT NULL DEFAULT '',
			target TEXT NOT NULL DEFAULT '', symbol_refs TEXT NOT NULL DEFAULT '[]',
			gap TEXT NOT NULL DEFAULT '', affects TEXT NOT NULL DEFAULT '[]',
			cost_if_wrong TEXT NOT NULL DEFAULT '', created_at DATETIME
		)`,
		`CREATE VIEW v_req_residual AS SELECT id AS req_id, 0 AS residual_count FROM dh_req`,
		`CREATE TABLE dh_impl_task (
			id TEXT PRIMARY KEY, artifact_id TEXT NOT NULL, req_id TEXT NOT NULL,
			code TEXT NOT NULL DEFAULT '', seq INTEGER NOT NULL, title TEXT NOT NULL,
			slice_type TEXT NOT NULL, owner_role TEXT NOT NULL DEFAULT '', description TEXT NOT NULL DEFAULT '',
			ac_refs TEXT, cp_refs TEXT, symbol_refs TEXT, depends_on TEXT,
			verify_cmd TEXT NOT NULL, freedom TEXT NOT NULL, forbidden_paths TEXT,
			state TEXT NOT NULL, created_at DATETIME,
			UNIQUE(artifact_id, seq)
		)`,
		`CREATE TABLE dh_verification_item (
			id TEXT PRIMARY KEY, req_id TEXT NOT NULL, code TEXT NOT NULL, cp_id TEXT NOT NULL DEFAULT '',
			fact_needed TEXT NOT NULL, required_material TEXT NOT NULL DEFAULT '',
			owner_role TEXT NOT NULL DEFAULT 'dev', due_stage TEXT NOT NULL DEFAULT 's2_freeze',
			impact TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'open',
			result TEXT NOT NULL DEFAULT '', evidence TEXT NOT NULL DEFAULT '',
			linked_entry_id TEXT NOT NULL DEFAULT '', verified_by TEXT NOT NULL DEFAULT '',
			verified_at DATETIME, created_at DATETIME, updated_at DATETIME,
			UNIQUE(req_id, code)
		)`,
		`CREATE TABLE dh_source_coverage (
			id TEXT PRIMARY KEY, req_id TEXT NOT NULL, source_key TEXT NOT NULL,
			source_kind TEXT NOT NULL DEFAULT 'section', status TEXT NOT NULL DEFAULT 'unchecked',
			cp_refs TEXT NOT NULL DEFAULT '[]', note TEXT NOT NULL DEFAULT '', updated_at DATETIME,
			UNIQUE(req_id, source_key)
		)`,
		`CREATE TABLE dh_question (
			id TEXT PRIMARY KEY, req_id TEXT NOT NULL, entry_id TEXT, code TEXT NOT NULL,
			round INTEGER NOT NULL DEFAULT 1, text TEXT NOT NULL, options TEXT NOT NULL DEFAULT '[]',
			recommended TEXT NOT NULL DEFAULT '', affects TEXT NOT NULL DEFAULT '[]',
			reason TEXT NOT NULL DEFAULT '', cost_if_wrong TEXT NOT NULL DEFAULT 'medium',
			blocking BOOLEAN NOT NULL DEFAULT 0, depends_on TEXT NOT NULL DEFAULT '[]',
			answer_status TEXT NOT NULL DEFAULT 'unanswered', answer TEXT NOT NULL DEFAULT '',
			answer_note TEXT NOT NULL DEFAULT '', answered_by TEXT NOT NULL DEFAULT '',
			answered_at DATETIME, created_at DATETIME
		)`,
		`CREATE TABLE dh_resolution (
			id TEXT PRIMARY KEY, req_id TEXT NOT NULL, entry_id TEXT, question_id TEXT,
			conclusion TEXT NOT NULL, evidence TEXT NOT NULL DEFAULT '',
			source_refs TEXT NOT NULL DEFAULT '[]', resolved_by TEXT NOT NULL,
			actor_role TEXT NOT NULL DEFAULT 'product', base_rev INTEGER, base_hash TEXT,
			supersedes TEXT, action TEXT NOT NULL DEFAULT 'resolved', resolved_at DATETIME
		)`,
		`CREATE TABLE dh_entry_receipt (
			id TEXT PRIMARY KEY, req_id TEXT NOT NULL, entry_id TEXT NOT NULL,
			resolution_id TEXT NOT NULL, action TEXT NOT NULL DEFAULT 'applied',
			actor_id TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', created_at DATETIME
		)`,
		`CREATE TABLE dh_assumption (
			id TEXT PRIMARY KEY, req_id TEXT NOT NULL, entry_id TEXT,
			decision TEXT NOT NULL, source_refs TEXT NOT NULL DEFAULT '[]',
			trigger_cond TEXT NOT NULL DEFAULT '', cost_if_wrong TEXT NOT NULL DEFAULT 'medium',
			affects TEXT NOT NULL DEFAULT '[]', origin TEXT NOT NULL DEFAULT 'ai',
			status TEXT NOT NULL DEFAULT 'open', created_at DATETIME
		)`,
		`CREATE TABLE dh_decision (
			id TEXT PRIMARY KEY, req_id TEXT NOT NULL, entry_id TEXT,
			code TEXT NOT NULL, statement TEXT NOT NULL, observable BOOLEAN NOT NULL DEFAULT 1,
			resolved_by TEXT NOT NULL DEFAULT 'unresolved', affects TEXT NOT NULL DEFAULT '[]',
			trigger_cond TEXT NOT NULL DEFAULT '', cost_if_wrong TEXT NOT NULL DEFAULT 'medium',
			created_at DATETIME
		)`,
		`CREATE VIEW v_entry_state AS
		WITH latest_decision AS (
			SELECT r.entry_id, r.action, r.base_hash, r.id, r.resolved_at,
			       ROW_NUMBER() OVER (PARTITION BY r.entry_id ORDER BY r.resolved_at DESC, r.id DESC) AS rn
			FROM dh_resolution r
			WHERE r.entry_id IS NOT NULL AND r.action IN ('resolved', 'reopened', 'dismissed')
		),
		latest_ack AS (
			SELECT r.entry_id, MAX(r.resolved_at) AS ack_at
			FROM dh_resolution r
			WHERE r.entry_id IS NOT NULL AND r.action IN ('resolved', 'ack_reply', 'dismissed')
			GROUP BY r.entry_id
		),
		latest_question_comment AS (
			SELECT r.entry_id, MAX(r.resolved_at) AS comment_at
			FROM dh_resolution r
			WHERE r.entry_id IS NOT NULL AND r.action = 'comment' AND r.actor_role NOT IN ('product', 'admin')
			GROUP BY r.entry_id
		),
		latest_receipt AS (
			SELECT rc.entry_id, rc.resolution_id, rc.action,
			       ROW_NUMBER() OVER (PARTITION BY rc.entry_id ORDER BY rc.created_at DESC, rc.id DESC) AS rn
			FROM dh_entry_receipt rc
		)
		SELECT
			e.id AS entry_id, e.req_id, e.code, e.group_key, e.severity,
			CASE
				WHEN ld.id IS NULL THEN 'open'
				WHEN ld.action = 'dismissed' THEN 'dismissed'
				WHEN ld.action = 'reopened' THEN 'reopened'
				WHEN ld.base_hash IS NOT NULL
				     AND ld.base_hash <> COALESCE(NULLIF(b.content_hash, ''), e.content_hash, '') THEN 'stale'
				ELSE 'clarified'
			END AS state,
			(COALESCE(ld.action, '') <> 'dismissed'
			 AND lqc.comment_at IS NOT NULL
			 AND (la.ack_at IS NULL OR lqc.comment_at > la.ack_at)) AS awaiting_reply,
			(ld.id IS NOT NULL
			 AND ld.action = 'resolved'
			 AND (ld.base_hash IS NULL OR ld.base_hash = COALESCE(NULLIF(b.content_hash, ''), e.content_hash, ''))
			 AND lr.resolution_id = ld.id
			 AND lr.action = 'applied') AS applied,
			ld.id AS latest_resolution_id,
			ld.base_hash AS resolved_against_hash,
			COALESCE(NULLIF(b.content_hash, ''), e.content_hash, '') AS current_hash,
			EXISTS (SELECT 1 FROM dh_question q WHERE q.entry_id = e.id AND q.answer_status <> 'unanswered') AS has_answer
		FROM dh_entry e
		LEFT JOIN latest_decision ld ON ld.entry_id = e.id AND ld.rn = 1
		LEFT JOIN latest_ack la ON la.entry_id = e.id
		LEFT JOIN latest_question_comment lqc ON lqc.entry_id = e.id
		LEFT JOIN latest_receipt lr ON lr.entry_id = e.id AND lr.rn = 1
		LEFT JOIN dh_block b ON b.entry_id = e.id`,
		`CREATE TABLE dh_review_batch (
			id TEXT PRIMARY KEY, req_id TEXT NOT NULL, req_version TEXT NOT NULL DEFAULT '',
			trigger_reasons TEXT NOT NULL DEFAULT '[]', prd_hash TEXT NOT NULL DEFAULT '',
			skill_version TEXT NOT NULL DEFAULT '', code_commit TEXT NOT NULL DEFAULT '',
			idempotency_key TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'draft',
			summary TEXT NOT NULL DEFAULT '{}', unchecked_sources TEXT NOT NULL DEFAULT '[]',
			created_by TEXT NOT NULL DEFAULT '', actor_kind TEXT NOT NULL DEFAULT 'human',
			reviewed_at DATETIME, merged_at DATETIME, merged_by TEXT NOT NULL DEFAULT '',
			created_at DATETIME, updated_at DATETIME
		)`,
		`CREATE TABLE dh_review_candidate (
			id TEXT PRIMARY KEY, batch_id TEXT NOT NULL, req_id TEXT NOT NULL,
			target_type TEXT NOT NULL, action TEXT NOT NULL,
			target_id TEXT NOT NULL DEFAULT '', target_code TEXT NOT NULL DEFAULT '',
			expect_rev INTEGER NOT NULL DEFAULT 0, title TEXT NOT NULL DEFAULT '',
			evidence TEXT NOT NULL DEFAULT '', reason TEXT NOT NULL DEFAULT '',
			before_snapshot TEXT NOT NULL DEFAULT '{}', after_payload TEXT NOT NULL DEFAULT '{}',
			owner_role TEXT NOT NULL DEFAULT 'product', due_stage TEXT NOT NULL DEFAULT 's2_freeze',
			impact_summary TEXT NOT NULL DEFAULT '', merge_status TEXT NOT NULL DEFAULT 'pending',
			merged_target_id TEXT NOT NULL DEFAULT '', merge_message TEXT NOT NULL DEFAULT '',
			created_at DATETIME, updated_at DATETIME
		)`,
		`CREATE TABLE dh_idempotency_receipt (
			req_id TEXT NOT NULL, scope TEXT NOT NULL, idempotency_key TEXT NOT NULL,
			response_json TEXT NOT NULL DEFAULT '{}', created_by TEXT NOT NULL DEFAULT '',
			created_at DATETIME, PRIMARY KEY (req_id, scope, idempotency_key)
		)`,
	}
	for _, stmt := range ddl {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("exec ddl: %v\nSQL: %s", err, stmt)
		}
	}
	data := datainfra.NewData(db)
	wsSvc := workspace.NewService(workspace.NewStore(data))
	clSvc := clarify.NewService(clarify.NewStore(data))
	artSvc := artifact.NewService(artifact.NewStore(data))
	return NewEngine(data, wsSvc, clSvc, artSvc), data
}

func callToolJSON(t *testing.T, eng *Engine, id *middleware.PATIdentity, name, rawArgs string) (map[string]any, bool) {
	t.Helper()
	rawParams, _ := json.Marshal(toolCallParams{
		Name:      name,
		Arguments: json.RawMessage(rawArgs),
	})
	resp := eng.HandleRPC(context.Background(), id, rpcRequest{JSONRPC: "2.0", ID: 1, Method: "tools/call", Params: rawParams})
	if resp.Error != nil {
		t.Fatalf("rpc error on %s: %+v", name, resp.Error)
	}
	m := resp.Result.(map[string]any)
	isErr, _ := m["isError"].(bool)
	text := m["content"].([]map[string]any)[0]["text"].(string)
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		// Some tools return a JSON array (e.g. impl_task_upsert)
		return map[string]any{"_raw": text}, isErr
	}
	return out, isErr
}

func TestMCP_EndToEnd_ReadinessToolsAndImplTaskAlignment(t *testing.T) {
	eng, data := setupTestEngine(t)
	ctx := context.Background()
	humanID := &middleware.PATIdentity{
		TokenID:         "pat_e2e",
		UserID:          1,
		Username:        "lead-dev",
		ActorKind:       "human",
		Roles:           []string{"super-admin"},
		EffectiveScopes: pat.Intersect([]pat.Scope{pat.ScopeRead, pat.ScopeWrite}, []string{"super-admin"}, "human"),
	}

	ws, err := eng.wsSvc.CreateWorkspace(ctx, "DefaultWS")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}

	// 1. req_create with risk_level=strict + default standard
	createStrict, isErr := callToolJSON(t, eng, humanID, "req_create", `{
		"workspace_id": "`+ws.ID+`",
		"key": "REQ-101",
		"title": "结算风控升级",
		"risk_level": "strict"
	}`)
	if isErr {
		t.Fatalf("req_create strict failed: %+v", createStrict)
	}
	strictReq := createStrict["req"].(map[string]any)
	if strictReq["risk_level"] != "strict" {
		t.Fatalf("expected risk_level=strict, got %v", strictReq["risk_level"])
	}

	createDefault, isErr := callToolJSON(t, eng, humanID, "req_create", `{
		"key": "REQ-102",
		"title": "常规导出优化"
	}`)
	if isErr {
		t.Fatalf("req_create default failed: %+v", createDefault)
	}
	if createDefault["req"].(map[string]any)["risk_level"] != "standard" {
		t.Fatalf("expected default risk_level=standard, got %v", createDefault["req"].(map[string]any)["risk_level"])
	}

	// 2. verification_upsert using REQ-101 key resolution + auto V1/V2/V6 codes
	verOut, isErr := callToolJSON(t, eng, humanID, "verification_upsert", `{
		"req_id": "REQ-101",
		"items": [
			{"fact_needed": "核实历史订单表是否存在空 tenant_id", "owner_role": "dev", "due_stage": "s2_freeze", "impact": "决定是否需要回填脚本"},
			{"code": "V5", "fact_needed": "核实上游风控接口 QPS 上限", "owner_role": "ops", "due_stage": "s3_design"}
		]
	}`)
	if isErr {
		t.Fatalf("verification_upsert failed: %+v", verOut)
	}
	if int(verOut["ok_count"].(float64)) != 2 || int(verOut["failed_count"].(float64)) != 0 {
		t.Fatalf("unexpected verification_upsert counts: %+v", verOut)
	}
	verItems := verOut["items"].([]any)
	v1 := verItems[0].(map[string]any)
	v5 := verItems[1].(map[string]any)
	if v1["code"] != "V1" || v5["code"] != "V5" {
		t.Fatalf("expected codes V1 and V5, got %v and %v", v1["code"], v5["code"])
	}

	// Auto-generate next code after V5 -> V6
	verOut2, isErr := callToolJSON(t, eng, humanID, "verification_upsert", `{
		"req_id": "REQ-101",
		"items": [{"fact_needed": "核实老客户端是否校验新字段"}]
	}`)
	if isErr {
		t.Fatalf("second verification_upsert failed: %+v", verOut2)
	}
	v6 := verOut2["items"].([]any)[0].(map[string]any)
	if v6["code"] != "V6" {
		t.Fatalf("expected auto-generated code V6, got %v", v6["code"])
	}

	// 3. verification_resolve: verified + escalate + double-escalate guard
	resVerified, isErr := callToolJSON(t, eng, humanID, "verification_resolve", `{
		"item_id": "`+v1["id"].(string)+`",
		"action": "verified",
		"result": "全量扫描 0 条空 tenant_id",
		"evidence": "SELECT COUNT(*) FROM orders WHERE tenant_id = '' => 0"
	}`)
	if isErr {
		t.Fatalf("verification_resolve verified failed: %+v", resVerified)
	}
	if resVerified["verification"].(map[string]any)["status"] != "verified" {
		t.Fatalf("expected status=verified, got %+v", resVerified)
	}

	resEscalate, isErr := callToolJSON(t, eng, humanID, "verification_resolve", `{
		"item_id": "`+v5["id"].(string)+`",
		"action": "escalate",
		"result": "上游 QPS 上限仅 50，无法支持实时同步",
		"group_key": "风控限流",
		"severity": "blocking"
	}`)
	if isErr {
		t.Fatalf("verification_resolve escalate failed: %+v", resEscalate)
	}
	escVer := resEscalate["verification"].(map[string]any)
	escEntry := resEscalate["entry"].(map[string]any)
	if escVer["status"] != "escalated" || escVer["linked_entry_id"] != escEntry["id"] {
		t.Fatalf("expected escalated item linked to created entry, got %+v", resEscalate)
	}
	if escEntry["code"] != "VE1" || escEntry["group_key"] != "风控限流" || escEntry["severity"] != "blocking" {
		t.Fatalf("unexpected escalated entry: %+v", escEntry)
	}

	// Double escalate must be rejected
	_, isErr = callToolJSON(t, eng, humanID, "verification_resolve", `{
		"item_id": "`+v5["id"].(string)+`",
		"action": "escalate"
	}`)
	if !isErr {
		t.Fatal("expected double escalate to fail with isError=true")
	}

	// 4. source_coverage_upsert using REQ-101 key resolution
	scOut, isErr := callToolJSON(t, eng, humanID, "source_coverage_upsert", `{
		"req_id": "REQ-101",
		"items": [
			{"source_key": "PRD§2.1", "source_kind": "section", "status": "linked", "cp_refs": ["CP-01"], "note": "已映射"},
			{"source_key": "attachment:rates.xlsx", "source_kind": "attachment", "status": "unreadable", "note": "文件加密无法解析"}
		]
	}`)
	if isErr {
		t.Fatalf("source_coverage_upsert failed: %+v", scOut)
	}
	if int(scOut["ok_count"].(float64)) != 2 || int(scOut["failed_count"].(float64)) != 0 {
		t.Fatalf("unexpected source_coverage_upsert counts: %+v", scOut)
	}

	// Idempotent upsert updates status on existing source_key
	scOut2, isErr := callToolJSON(t, eng, humanID, "source_coverage_upsert", `{
		"req_id": "REQ-101",
		"items": [
			{"source_key": "attachment:rates.xlsx", "source_kind": "attachment", "status": "linked", "cp_refs": ["CP-02"], "note": "已解密并核对"}
		]
	}`)
	if isErr || int(scOut2["ok_count"].(float64)) != 1 {
		t.Fatalf("source_coverage_upsert update failed: %+v", scOut2)
	}

	// 5. req_inspect with overview + verifications + source_coverage
	inspOut, isErr := callToolJSON(t, eng, humanID, "req_inspect", `{
		"req_id": "REQ-101",
		"views": ["overview", "verifications", "source_coverage"]
	}`)
	if isErr {
		t.Fatalf("req_inspect failed: %+v", inspOut)
	}
	overview := inspOut["overview"].(map[string]any)
	if overview["risk_level"] != "strict" {
		t.Fatalf("expected overview.risk_level=strict, got %v", overview["risk_level"])
	}
	if len(inspOut["verifications"].([]any)) != 3 {
		t.Fatalf("expected 3 verification items in req_inspect, got %d", len(inspOut["verifications"].([]any)))
	}
	if len(inspOut["source_coverage"].([]any)) != 2 {
		t.Fatalf("expected 2 source_coverage items in req_inspect, got %d", len(inspOut["source_coverage"].([]any)))
	}

	// 6. impl_task_upsert with all 13 fields persisted cleanly (with valid CP-01 & ac.1 refs)
	if err := data.DB(ctx).Exec(`
		INSERT INTO dh_change_point (id, req_id, code, type, req_text, current_, target, gap)
		VALUES ('cp_01', ?, 'CP-01', 'add', '风控限流中间件', '无', '令牌桶限流', '新增中间件与单测')
	`, strictReq["id"]).Error; err != nil {
		t.Fatalf("seed dh_change_point: %v", err)
	}
	if err := data.DB(ctx).Exec(`
		INSERT INTO dh_artifact (id, req_id, kind, stage, title, status, owner_role, version, content_hash)
		VALUES ('art_req_spec_101', ?, 'req_spec', 's1_clarify', '需求基线', 'draft', 'product', 'v0.1', 'hash1')
	`, strictReq["id"]).Error; err != nil {
		t.Fatalf("seed dh_artifact req_spec: %v", err)
	}
	if err := data.DB(ctx).Exec(`
		INSERT INTO dh_block (id, artifact_id, anchor, content_md, content_hash, origin, rev)
		VALUES ('blk_ac_1', 'art_req_spec_101', 'ac.1', '超过 50 QPS 返回 429', 'hash_ac1', 'confirmed', 1)
	`).Error; err != nil {
		t.Fatalf("seed dh_block ac.1: %v", err)
	}

	// Invalid cp_ref must be rejected by strict artifact ref validation
	_, isErr = callToolJSON(t, eng, humanID, "impl_task_upsert", `{
		"req_id": "REQ-101",
		"tasks": [{
			"code": "t_bad",
			"seq": 99,
			"title": "无效引用切片",
			"cp_refs": ["CP-999"]
		}]
	}`)
	if !isErr {
		t.Fatal("expected impl_task_upsert with invalid cp_ref to fail with isError=true")
	}

	taskRaw, isErr := callToolJSON(t, eng, humanID, "impl_task_upsert", `{
		"req_id": "REQ-101",
		"tasks": [{
			"code": "t_01",
			"seq": 1,
			"title": "风控限流中间件与单测",
			"slice_type": "vertical",
			"owner_role": "dev",
			"description": "实现令牌桶限流并补齐边界测试",
			"ac_refs": ["ac.1"],
			"cp_refs": ["CP-01"],
			"symbol_refs": ["internal/middleware/ratelimit.go:Allow"],
			"depends_on": [],
			"verify_cmd": "go test ./internal/middleware/...",
			"freedom": "constrained",
			"forbidden_paths": ["internal/model/"]
		}]
	}`)
	if isErr {
		t.Fatalf("impl_task_upsert failed: %+v", taskRaw)
	}
	var taskList []map[string]any
	if err := json.Unmarshal([]byte(taskRaw["_raw"].(string)), &taskList); err != nil {
		t.Fatalf("unmarshal impl_task_upsert response: %v", err)
	}
	if len(taskList) != 1 || taskList[0]["code"] != "t_01" || taskList[0]["owner_role"] != "dev" || taskList[0]["description"] != "实现令牌桶限流并补齐边界测试" {
		t.Fatalf("unexpected impl_task_upsert response: %+v", taskList)
	}
	var dbRow struct {
		Code        string
		OwnerRole   string
		Description string
	}
	if err := data.DB(ctx).Table("dh_impl_task").Select("code, owner_role, description").Where("id = ?", taskList[0]["id"]).Scan(&dbRow).Error; err != nil {
		t.Fatalf("query dh_impl_task: %v", err)
	}
	if dbRow.Code != "t_01" || dbRow.OwnerRole != "dev" || dbRow.Description != "实现令牌桶限流并补齐边界测试" {
		t.Fatalf("expected extended impl_task columns persisted in DB, got %+v", dbRow)
	}

	// Idempotent update on same (artifact_id, seq) without passing id updates extended columns too
	taskRaw2, isErr := callToolJSON(t, eng, humanID, "impl_task_upsert", `{
		"req_id": "REQ-101",
		"tasks": [{
			"code": "t_01_v2",
			"seq": 1,
			"title": "风控限流中间件与单测 v2",
			"owner_role": "qa",
			"description": "补充压测与回归验证"
		}]
	}`)
	if isErr {
		t.Fatalf("second impl_task_upsert failed: %+v", taskRaw2)
	}
	if err := data.DB(ctx).Table("dh_impl_task").Select("code, owner_role, description").Where("req_id = ? AND seq = 1", strictReq["id"]).Scan(&dbRow).Error; err != nil {
		t.Fatalf("re-query dh_impl_task: %v", err)
	}
	if dbRow.Code != "t_01_v2" || dbRow.OwnerRole != "qa" || dbRow.Description != "补充压测与回归验证" {
		t.Fatalf("expected extended impl_task columns updated on conflict, got %+v", dbRow)
	}

	// Verify model.VerificationItem count in DB directly
	var verCount int64
	data.DB(ctx).Model(&model.VerificationItem{}).Where("req_id = ?", strictReq["id"]).Count(&verCount)
	if verCount != 3 {
		t.Fatalf("expected 3 verification rows in DB, got %d", verCount)
	}
}

func TestMCP_ReauditLifecycle_Dismissed_And_Idempotency(t *testing.T) {
	eng, data := setupTestEngine(t)
	ctx := context.Background()

	humanID := &middleware.PATIdentity{
		TokenID:         "pat_human",
		UserID:          1,
		Username:        "pm-alice",
		ActorKind:       "human",
		Roles:           []string{"product"},
		EffectiveScopes: pat.Intersect([]pat.Scope{pat.ScopeRead, pat.ScopeWrite, pat.ScopeComment}, []string{"product"}, "human"),
	}
	aiID := &middleware.PATIdentity{
		TokenID:         "pat_ai",
		UserID:          99,
		Username:        "ai-reviewer",
		ActorKind:       "ai",
		Roles:           []string{"ai"},
		EffectiveScopes: pat.Intersect([]pat.Scope{pat.ScopeRead, pat.ScopeWrite, pat.ScopeComment}, []string{"ai"}, "ai"),
	}
	roleOnlyAI := &middleware.PATIdentity{
		TokenID:         "pat_ai_role",
		UserID:          100,
		Username:        "bot-role",
		ActorKind:       "human",
		Roles:           []string{"ai"},
		EffectiveScopes: pat.Intersect([]pat.Scope{pat.ScopeRead, pat.ScopeWrite}, []string{"ai"}, "human"),
	}

	ws, err := eng.wsSvc.CreateWorkspace(ctx, "ReauditWS")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}

	// 1. Create req & seed req_spec + #raw_prd block
	created, isErr := callToolJSON(t, eng, humanID, "req_create", `{
		"workspace_id": "`+ws.ID+`",
		"key": "REQ-201",
		"title": "订单退款与对账重构"
	}`)
	if isErr {
		t.Fatalf("req_create failed: %+v", created)
	}
	reqID := created["req"].(map[string]any)["id"].(string)
	artID := "art_req_spec_201"
	if err := data.DB(ctx).Exec(`
		INSERT INTO dh_artifact (id, req_id, kind, stage, title, status, owner_role, version, content_hash, created_at, updated_at)
		VALUES (?, ?, 'req_spec', 's1_clarify', '需求基线规格', 'draft', 'product', 'v0.1', 'hash_init', ?, ?)
	`, artID, reqID, time.Now().UTC(), time.Now().UTC()).Error; err != nil {
		t.Fatalf("seed req_spec artifact: %v", err)
	}
	if err := data.DB(ctx).Exec(`
		INSERT INTO dh_block (id, artifact_id, anchor, content_md, content_hash, origin, rev, updated_at)
		VALUES ('blk_raw_prd_201', ?, 'raw_prd', '# 订单退款\n\n退款需在 7 天内发起。', 'hash_raw_1', 'human', 1, ?)
	`, artID, time.Now().UTC()).Error; err != nil {
		t.Fatalf("seed raw_prd block: %v", err)
	}

	// 2. clarify_upsert with idempotency_key (first write + replay)
	upsertPayload := `{
		"req_id": "REQ-201",
		"idempotency_key": "clarify:REQ-201:batch1",
		"entries": [
			{"code": "R1", "group_key": "退款规则", "severity": "high", "kind": "gap", "title": "超期退款审批口子", "body_md": "**建议**：超期需财务审批\n\n**现状**：原文未定义超期处理"},
			{"code": "R2", "group_key": "退款规则", "severity": "medium", "kind": "edge_case", "title": "部分退款运费退还", "body_md": "**建议**：部分退款不退运费\n\n**现状**：未说明运费"}
		]
	}`
	up1, isErr := callToolJSON(t, eng, aiID, "clarify_upsert", upsertPayload)
	if isErr || int(up1["ok_count"].(float64)) != 2 {
		t.Fatalf("first clarify_upsert failed: %+v", up1)
	}
	entry1ID := up1["results"].([]any)[0].(map[string]any)["id"].(string)
	entry2ID := up1["results"].([]any)[1].(map[string]any)["id"].(string)

	up2, isErr := callToolJSON(t, eng, aiID, "clarify_upsert", upsertPayload)
	if isErr {
		t.Fatalf("replay clarify_upsert failed: %+v", up2)
	}
	if replay, _ := up2["idempotent_replay"].(bool); !replay {
		t.Fatalf("expected idempotent_replay=true on second clarify_upsert, got: %+v", up2)
	}
	var entryCount int64
	data.DB(ctx).Model(&model.Entry{}).Where("req_id = ?", reqID).Count(&entryCount)
	if entryCount != 2 {
		t.Fatalf("expected exactly 2 entries after idempotent replay, got %d", entryCount)
	}

	// 3. resolve_add with action="dismissed" requires rationale, updates state & surfaces in req_inspect
	_, isErr = callToolJSON(t, eng, humanID, "resolve_add", `{
		"entry_id": "`+entry2ID+`",
		"action": "dismissed"
	}`)
	if !isErr {
		t.Fatal("expected resolve_add(dismissed) without conclusion/evidence to fail")
	}

	dismissResp, isErr := callToolJSON(t, eng, humanID, "resolve_add", `{
		"entry_id": "`+entry2ID+`",
		"action": "dismissed",
		"conclusion": "PRD 附录已明确虚拟商品无运费，不适用",
		"evidence": "PRD§附录A:12"
	}`)
	if isErr || dismissResp["action"] != "dismissed" {
		t.Fatalf("resolve_add(dismissed) failed: %+v", dismissResp)
	}

	inspOut, isErr := callToolJSON(t, eng, aiID, "req_inspect", `{
		"req_id": "REQ-201",
		"views": ["overview", "entries", "reaudit"]
	}`)
	if isErr {
		t.Fatalf("req_inspect failed: %+v", inspOut)
	}
	ov := inspOut["overview"].(map[string]any)
	if ov["reaudit_hint"] != "尚未核实" {
		t.Fatalf("expected overview.reaudit_hint='尚未核实', got %v", ov["reaudit_hint"])
	}
	entries := inspOut["entries"].([]any)
	foundDismissed := false
	for _, raw := range entries {
		em := raw.(map[string]any)
		if em["entry_id"] == entry2ID {
			foundDismissed = true
			if em["state"] != "dismissed" {
				t.Fatalf("expected entry2 state='dismissed', got %v", em["state"])
			}
			if !strings.Contains(em["dismissed_reason"].(string), "虚拟商品无运费") {
				t.Fatalf("expected dismissed_reason populated, got %+v", em)
			}
		}
	}
	if !foundDismissed {
		t.Fatal("dismissed entry missing from req_inspect entries view")
	}
	groups := inspOut["groups"].(map[string]any)
	refundGrp := groups["退款规则"].(map[string]any)
	if int(refundGrp["dismissed"].(float64)) != 1 || int(refundGrp["open"].(float64)) != 1 {
		t.Fatalf("unexpected group counts with dismissed entry: %+v", refundGrp)
	}
	if inspOut["reaudit"] == nil {
		t.Fatal("expected req_inspect reaudit view to be populated")
	}

	// Reopen restores dismissed entry
	reopenResp, isErr := callToolJSON(t, eng, humanID, "resolve_add", `{
		"entry_id": "`+entry2ID+`",
		"action": "reopened",
		"conclusion": "实物商品同样接入本退款流程，需恢复确认"
	}`)
	if isErr || reopenResp["action"] != "reopened" {
		t.Fatalf("resolve_add(reopened) failed: %+v", reopenResp)
	}

	// 4. reaudit_preview before any batch (allowed for AI)
	prev1, isErr := callToolJSON(t, eng, aiID, "reaudit_preview", `{"req_id": "REQ-201"}`)
	if isErr {
		t.Fatalf("reaudit_preview failed: %+v", prev1)
	}
	if prev1["recommended_hint"] != "尚未核实" {
		t.Fatalf("expected recommended_hint='尚未核实', got %v", prev1["recommended_hint"])
	}
	baseline := prev1["baseline"].(map[string]any)
	if baseline["skill_version"] != "2026.12-v3" || baseline["prd_hash"] == "" {
		t.Fatalf("unexpected baseline: %+v", baseline)
	}

	// 5. reaudit_save by AI across all 6 target_types + idempotency replay
	savePayload := `{
		"req_id": "REQ-201",
		"idempotency_key": "reaudit:REQ-201:v1",
		"unchecked_sources": ["attachment:legacy_fee.pdf"],
		"candidates": [
			{
				"target_type": "entry",
				"action": "revise",
				"target_id": "` + entry1ID + `",
				"target_code": "R1",
				"expect_rev": 1,
				"title": "补充超期退款自动驳回规则",
				"evidence": "PRD§2.1:4",
				"reason": "原文明确超过 7 天自动驳回，补充边界",
				"after_payload": {"title": "超期退款自动驳回与特批口子", "body_md": "**建议**：超过 7 天自动驳回，特批走工单", "severity": "high"}
			},
			{
				"target_type": "entry",
				"action": "dismiss",
				"target_id": "` + entry2ID + `",
				"target_code": "R2",
				"expect_rev": 3,
				"title": "撤回运费退还疑问",
				"evidence": "PRD§3.2:15",
				"reason": "新版已明确运费按原路退还规则处理"
			},
			{
				"target_type": "entry",
				"action": "add",
				"target_code": "R3",
				"title": "退款并发幂等口径",
				"evidence": "PRD§4.1:22",
				"reason": "新增并发重试边界待确认",
				"after_payload": {"code": "R3", "group_key": "退款规则", "severity": "blocking", "kind": "edge_case", "title": "退款重复提交拦截口径", "body_md": "**建议**：同订单退款中禁止重复发起"}
			},
			{
				"target_type": "verification",
				"action": "add",
				"title": "核实历史退款表是否已有幂等键索引",
				"owner_role": "dev",
				"due_stage": "s2_freeze",
				"after_payload": {"fact_needed": "核实 refund_orders 表唯一索引", "owner_role": "dev", "due_stage": "s2_freeze"}
			},
			{
				"target_type": "source_coverage",
				"action": "add",
				"target_code": "attachment:legacy_fee.pdf",
				"title": "历史费率附件不可读",
				"after_payload": {"source_key": "attachment:legacy_fee.pdf", "source_kind": "attachment", "status": "unreadable", "note": "扫描件加密"}
			},
			{
				"target_type": "change_point",
				"action": "add",
				"target_code": "CP-01",
				"title": "新增退款幂等校验",
				"after_payload": {"code": "CP-01", "type": "add", "req_text": "退款接口支持幂等键防重", "cost_if_wrong": "high"}
			},
			{
				"target_type": "acceptance",
				"action": "add",
				"target_code": "ac.1",
				"title": "7天内退款成功",
				"after_payload": {"anchor": "ac.1", "content_md": "订单签收 7 天内发起退款可正常提交并生成退款单。"}
			},
			{
				"target_type": "assumption",
				"action": "add",
				"title": "默认按订单支付币种原路退回",
				"after_payload": {"decision": "退款默认按原支付币种原路退回", "trigger_cond": "支持跨境多币种结算时", "cost_if_wrong": "medium"}
			}
		]
	}`
	save1, isErr := callToolJSON(t, eng, aiID, "reaudit_save", savePayload)
	if isErr {
		t.Fatalf("reaudit_save failed: %+v", save1)
	}
	if replay, _ := save1["idempotent_replay"].(bool); replay {
		t.Fatalf("expected idempotent_replay=false on first save")
	}
	batchID := save1["batch"].(map[string]any)["id"].(string)
	savedCands := save1["candidates"].([]any)
	if len(savedCands) != 8 {
		t.Fatalf("expected 8 saved candidates, got %d", len(savedCands))
	}
	// Verify before_snapshot was auto-populated for entry revise candidate
	firstBefore := savedCands[0].(map[string]any)["before_snapshot"].(map[string]any)
	if firstBefore["code"] != "R1" {
		t.Fatalf("expected auto-populated before_snapshot for R1, got %+v", firstBefore)
	}

	// Idempotent replay
	save2, isErr := callToolJSON(t, eng, aiID, "reaudit_save", savePayload)
	if isErr {
		t.Fatalf("reaudit_save replay failed: %+v", save2)
	}
	if replay, _ := save2["idempotent_replay"].(bool); !replay {
		t.Fatalf("expected idempotent_replay=true on replay")
	}
	if save2["batch"].(map[string]any)["id"] != batchID {
		t.Fatalf("expected same batch id on replay: got %v want %s", save2["batch"].(map[string]any)["id"], batchID)
	}

	// After save with same PRD/skill/no drift -> recommended_hint becomes ""
	prev2, isErr := callToolJSON(t, eng, aiID, "reaudit_preview", `{"req_id": "REQ-201"}`)
	if isErr {
		t.Fatalf("reaudit_preview after save failed: %+v", prev2)
	}
	if prev2["recommended_hint"] != "" {
		t.Fatalf("expected empty recommended_hint right after reaudit_save, got %v (reasons=%v)", prev2["recommended_hint"], prev2["trigger_reasons"])
	}

	// 6. reaudit_merge: AI actor AND role="ai" MUST both be hard forbidden
	candIDs := make([]string, 0, len(savedCands))
	for _, rc := range savedCands {
		candIDs = append(candIDs, rc.(map[string]any)["id"].(string))
	}
	candIDsJSON, _ := json.Marshal(candIDs)
	mergePayload := `{"batch_id": "` + batchID + `", "candidate_ids": ` + string(candIDsJSON) + `, "idempotency_key": "merge:REQ-201:1"}`

	for _, aiActor := range []*middleware.PATIdentity{aiID, roleOnlyAI} {
		errOut, gotErr := callToolJSON(t, eng, aiActor, "reaudit_merge", mergePayload)
		if !gotErr {
			t.Fatalf("expected AI actor (%s/%v) reaudit_merge to fail", aiActor.ActorKind, aiActor.Roles)
		}
		if !strings.Contains(errOut["message"].(string), "AI 角色禁止直接合并复审候选") {
			t.Fatalf("unexpected AI forbidden error message: %+v", errOut)
		}
	}

	// 7. Human merges all 8 candidates across all 6 target types
	mergeOut, isErr := callToolJSON(t, eng, humanID, "reaudit_merge", mergePayload)
	if isErr {
		t.Fatalf("human reaudit_merge failed: %+v", mergeOut)
	}
	mergeResults := mergeOut["results"].([]any)
	if len(mergeResults) != 8 {
		t.Fatalf("expected 8 merge results, got %d", len(mergeResults))
	}
	for i, rr := range mergeResults {
		rm := rr.(map[string]any)
		if rm["status"] != "merged" {
			t.Fatalf("expected candidate[%d] status='merged', got %+v", i, rm)
		}
	}
	if mergeOut["batch"].(map[string]any)["status"] != "merged" {
		t.Fatalf("expected batch status='merged', got %v", mergeOut["batch"].(map[string]any)["status"])
	}

	// Verify idempotent replay of reaudit_merge
	mergeReplay, isErr := callToolJSON(t, eng, humanID, "reaudit_merge", mergePayload)
	if isErr {
		t.Fatalf("reaudit_merge replay failed: %+v", mergeReplay)
	}
	if replay, _ := mergeReplay["idempotent_replay"].(bool); !replay {
		t.Fatalf("expected idempotent_replay=true on merge replay, got %+v", mergeReplay)
	}

	// Verify DB side effects across all 6 target types
	var r1 model.Entry
	data.DB(ctx).Where("id = ?", entry1ID).First(&r1)
	if r1.Rev != 2 || !strings.Contains(r1.Title, "自动驳回") {
		t.Fatalf("expected R1 revised to rev=2, got %+v", r1)
	}
	var cnt int64
	data.DB(ctx).Model(&model.Entry{}).Where("req_id = ? AND code = 'R3'", reqID).Count(&cnt)
	if cnt != 1 {
		t.Fatalf("expected R3 entry created, got count=%d", cnt)
	}
	data.DB(ctx).Model(&model.VerificationItem{}).Where("req_id = ?", reqID).Count(&cnt)
	if cnt != 1 {
		t.Fatalf("expected 1 verification created, got %d", cnt)
	}
	data.DB(ctx).Model(&model.SourceCoverage{}).Where("req_id = ?", reqID).Count(&cnt)
	if cnt != 1 {
		t.Fatalf("expected 1 source_coverage created, got %d", cnt)
	}
	data.DB(ctx).Table("dh_change_point").Where("req_id = ? AND code = 'CP-01'", reqID).Count(&cnt)
	if cnt != 1 {
		t.Fatalf("expected CP-01 created, got %d", cnt)
	}
	data.DB(ctx).Model(&model.Block{}).Where("artifact_id = ? AND anchor = 'ac.1'", artID).Count(&cnt)
	if cnt != 1 {
		t.Fatalf("expected ac.1 block created, got %d", cnt)
	}
	data.DB(ctx).Table("dh_assumption").Where("req_id = ?", reqID).Count(&cnt)
	if cnt != 1 {
		t.Fatalf("expected 1 assumption created, got %d", cnt)
	}

	// 8. Trigger detection: PRD change + grounded code drift -> "建议复审"
	if err := data.DB(ctx).Model(&model.Block{}).Where("artifact_id = ? AND anchor = 'raw_prd'", artID).
		Update("content_md", "# 订单退款 v2\n\n退款需在 15 天内发起。").Error; err != nil {
		t.Fatalf("update raw_prd: %v", err)
	}
	data.DB(ctx).Exec(`INSERT INTO dh_repo (id, workspace_id, name, head_commit) VALUES ('repo_1', ?, 'orders', 'ccc222')`, ws.ID)
	data.DB(ctx).Exec(`INSERT INTO dh_grounding (id, req_id, repo_id, commit_sha, read_files, symbols, created_at) VALUES ('grd_1', ?, 'repo_1', 'aaa111', '["refund.go"]', '["Refund"]', ?)`, reqID, time.Now().UTC())
	data.DB(ctx).Exec(`INSERT INTO dh_code_drift (id, grounding_id, req_id, repo_id, base_commit, head_commit, drift_level, hit_files, hit_symbols, probed_at) VALUES ('cd_1', 'grd_1', ?, 'repo_1', 'aaa111', 'ccc222', 'symbol', '["refund.go"]', '["Refund"]', ?)`, reqID, time.Now().UTC())

	prev3, isErr := callToolJSON(t, eng, aiID, "reaudit_preview", `{"req_id": "REQ-201"}`)
	if isErr {
		t.Fatalf("reaudit_preview after drift failed: %+v", prev3)
	}
	if prev3["recommended_hint"] != "建议复审" {
		t.Fatalf("expected recommended_hint='建议复审', got %v", prev3["recommended_hint"])
	}
	reasons := prev3["trigger_reasons"].([]any)
	reasonSet := map[string]bool{}
	for _, r := range reasons {
		reasonSet[r.(string)] = true
	}
	if !reasonSet["prd_changed"] || !reasonSet["code_drift"] {
		t.Fatalf("expected prd_changed and code_drift in trigger_reasons, got %v", reasons)
	}

	// 9. Conflict checks on reaudit_merge: expect_rev mismatch + post-preview resolution + frozen protection
	saveConflict, isErr := callToolJSON(t, eng, aiID, "reaudit_save", `{
		"req_id": "REQ-201",
		"candidates": [
			{
				"target_type": "entry",
				"action": "revise",
				"target_id": "`+entry1ID+`",
				"target_code": "R1",
				"expect_rev": 99,
				"title": "旧版本修订冲突",
				"after_payload": {"title": "不应被写入"}
			},
			{
				"target_type": "entry",
				"action": "review_needed",
				"target_id": "`+entry1ID+`",
				"target_code": "R1",
				"title": "复审后新答复冲突",
				"reason": "需复核"
			}
		]
	}`)
	if isErr {
		t.Fatalf("reaudit_save for conflict test failed: %+v", saveConflict)
	}
	conflictBatchID := saveConflict["batch"].(map[string]any)["id"].(string)
	c1ID := saveConflict["candidates"].([]any)[0].(map[string]any)["id"].(string)
	c2ID := saveConflict["candidates"].([]any)[1].(map[string]any)["id"].(string)

	// Insert a post-preview resolution strictly after batch.ReviewedAt
	futureTime := time.Now().UTC().Add(2 * time.Second)
	data.DB(ctx).Exec(`INSERT INTO dh_resolution (id, req_id, entry_id, conclusion, resolved_by, actor_role, action, resolved_at) VALUES ('res_newer', ?, ?, '产品刚刚补充结论', 'human:pm', 'product', 'resolved', ?)`, reqID, entry1ID, futureTime)

	conflictMerge, isErr := callToolJSON(t, eng, humanID, "reaudit_merge", `{
		"batch_id": "`+conflictBatchID+`",
		"candidate_ids": ["`+c1ID+`", "`+c2ID+`"]
	}`)
	if isErr {
		t.Fatalf("conflict merge RPC error: %+v", conflictMerge)
	}
	cResults := conflictMerge["results"].([]any)
	if cResults[0].(map[string]any)["status"] != "conflict" || !strings.Contains(cResults[0].(map[string]any)["message"].(string), "版本已变更") {
		t.Fatalf("expected expect_rev conflict on c1, got %+v", cResults[0])
	}
	if cResults[1].(map[string]any)["status"] != "conflict" || !strings.Contains(cResults[1].(map[string]any)["message"].(string), "复审预览后收到新答复") {
		t.Fatalf("expected post-preview resolution conflict on c2, got %+v", cResults[1])
	}

	// Frozen requirement protection on entry revise/dismiss
	data.DB(ctx).Model(&model.Req{}).Where("id = ?", reqID).Updates(map[string]any{"current_stage": model.StageDesign, "status": "frozen"})
	saveFrozen, isErr := callToolJSON(t, eng, aiID, "reaudit_save", `{
		"req_id": "REQ-201",
		"candidates": [
			{
				"target_type": "entry",
				"action": "dismiss",
				"target_id": "`+entry1ID+`",
				"title": "冻结后尝试撤回",
				"reason": "不应覆盖冻结需求"
			}
		]
	}`)
	if isErr {
		t.Fatalf("reaudit_save frozen test failed: %+v", saveFrozen)
	}
	frozenBatchID := saveFrozen["batch"].(map[string]any)["id"].(string)
	frozenCandID := saveFrozen["candidates"].([]any)[0].(map[string]any)["id"].(string)

	frozenMerge, isErr := callToolJSON(t, eng, humanID, "reaudit_merge", `{
		"batch_id": "`+frozenBatchID+`",
		"candidate_ids": ["`+frozenCandID+`"]
	}`)
	if isErr {
		t.Fatalf("frozen merge RPC error: %+v", frozenMerge)
	}
	fRes := frozenMerge["results"].([]any)[0].(map[string]any)
	if fRes["status"] != "conflict" || !strings.Contains(fRes["message"].(string), "需求已冻结") {
		t.Fatalf("expected frozen conflict, got %+v", fRes)
	}
}
