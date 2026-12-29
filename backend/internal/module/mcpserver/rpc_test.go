package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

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

	// 2. tools/list 应返回全部 21 个高内聚工具，且新工具与对齐工具暴露完整 schema
	listResp := eng.HandleRPC(ctx, aiID, rpcRequest{JSONRPC: "2.0", ID: 2, Method: "tools/list"})
	if listResp.Error != nil {
		t.Fatalf("tools/list error: %+v", listResp.Error)
	}
	resMap := listResp.Result.(map[string]any)
	tools := resMap["tools"].([]toolDefinition)
	if len(tools) != 21 {
		t.Fatalf("expected all 21 MCP tools, got %d", len(tools))
	}

	toolMap := make(map[string]toolDefinition, len(tools))
	for _, tl := range tools {
		toolMap[tl.Name] = tl
	}

	// clarify_upsert schema
	clarifyTool, ok := toolMap["clarify_upsert"]
	if !ok {
		t.Fatal("clarify_upsert tool missing from tools/list")
	}
	props := clarifyTool.InputSchema["properties"].(map[string]any)
	for _, field := range []string{"req_id", "groundings", "change_points", "entries", "questions", "assumptions", "decisions"} {
		if _, ok := props[field]; !ok {
			t.Fatalf("clarify_upsert schema missing top-level property %q", field)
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

	// req_inspect schema advertises verifications & source_coverage views
	reqInspect, ok := toolMap["req_inspect"]
	if !ok {
		t.Fatal("req_inspect tool missing from tools/list")
	}
	viewsDesc := reqInspect.InputSchema["properties"].(map[string]any)["views"].(map[string]any)["description"].(string)
	if !strings.Contains(viewsDesc, "verifications") || !strings.Contains(viewsDesc, "source_coverage") {
		t.Fatalf("req_inspect views description missing new views, got: %s", viewsDesc)
	}

	// 3. AI 调用 stage_advance 与 review_submit 均必须被硬拦截
	for _, forbidden := range []string{"stage_advance", "review_submit"} {
		rawParams, _ := json.Marshal(toolCallParams{
			Name:      forbidden,
			Arguments: json.RawMessage(`{"req_id":"req_1","artifact_id":"art_1","stage":"s2_freeze","verdict":"approve"}`),
		})
		resp := eng.HandleRPC(ctx, aiID, rpcRequest{JSONRPC: "2.0", ID: 3, Method: "tools/call", Params: rawParams})
		m := resp.Result.(map[string]any)
		if isErr, _ := m["isError"].(bool); !isErr {
			t.Fatalf("expected AI %s call to be rejected with isError=true, got %+v", forbidden, m)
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
			risk_level TEXT NOT NULL DEFAULT 'standard', created_at DATETIME, updated_at DATETIME
		)`,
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
			entry_id TEXT NOT NULL DEFAULT '', type TEXT NOT NULL DEFAULT 'add',
			req_text TEXT NOT NULL DEFAULT '', current_ TEXT NOT NULL DEFAULT '',
			target TEXT NOT NULL DEFAULT '', gap TEXT NOT NULL DEFAULT '',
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
