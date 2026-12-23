package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ngq/admin-platform/internal/middleware"
	"github.com/ngq/admin-platform/internal/pkg/pat"
)

func TestMCP_InitializeListAndAIGuard(t *testing.T) {
	eng := NewEngine(nil, nil, nil)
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

	// 2. tools/list 应返回全部 18 个高内聚工具，且 clarify_upsert 暴露完整嵌套 schema
	listResp := eng.HandleRPC(ctx, aiID, rpcRequest{JSONRPC: "2.0", ID: 2, Method: "tools/list"})
	if listResp.Error != nil {
		t.Fatalf("tools/list error: %+v", listResp.Error)
	}
	resMap := listResp.Result.(map[string]any)
	tools := resMap["tools"].([]toolDefinition)
	if len(tools) != 18 {
		t.Fatalf("expected all 18 MCP tools, got %d", len(tools))
	}

	var clarifyTool *toolDefinition
	for i := range tools {
		if tools[i].Name == "clarify_upsert" {
			clarifyTool = &tools[i]
			break
		}
	}
	if clarifyTool == nil {
		t.Fatal("clarify_upsert tool missing from tools/list")
	}
	props := clarifyTool.InputSchema["properties"].(map[string]any)
	for _, field := range []string{"req_id", "groundings", "change_points", "entries", "questions", "assumptions", "decisions"} {
		if _, ok := props[field]; !ok {
			t.Fatalf("clarify_upsert schema missing top-level property %q", field)
		}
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
	eng := NewEngine(nil, nil, nil)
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

func TestMCP_PermissionDeniedMessageIncludesScopeAndTokensHint(t *testing.T) {
	eng := NewEngine(nil, nil, nil)
	ctx := context.Background()
	roID := &middleware.PATIdentity{
		TokenID:         "pat_3",
		UserID:          2,
		Username:        "viewer1",
		ActorKind:       "human",
		Roles:           []string{"viewer"},
		EffectiveScopes: pat.Intersect([]pat.Scope{pat.ScopeRead}, []string{"viewer"}, "human"),
	}
	rawParams, _ := json.Marshal(toolCallParams{
		Name:      "clarify_upsert",
		Arguments: json.RawMessage(`{"req_id":"REQ-002"}`),
	})
	resp := eng.HandleRPC(ctx, roID, rpcRequest{JSONRPC: "2.0", ID: 11, Method: "tools/call", Params: rawParams})
	m := resp.Result.(map[string]any)
	if isErr, _ := m["isError"].(bool); !isErr {
		t.Fatalf("expected write call with read-only PAT to fail")
	}
	text := m["content"].([]map[string]any)[0]["text"].(string)
	if !strings.Contains(text, "write scope required") || !strings.Contains(text, "/tokens") {
		t.Fatalf("expected clear scope & /tokens hint, got: %s", text)
	}
}
