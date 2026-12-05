package mcpserver

import (
	"context"
	"encoding/json"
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

	// 2. tools/list 应返回 15 个高内聚工具（迭代 1+2）
	listResp := eng.HandleRPC(ctx, aiID, rpcRequest{JSONRPC: "2.0", ID: 2, Method: "tools/list"})
	if listResp.Error != nil {
		t.Fatalf("tools/list error: %+v", listResp.Error)
	}
	resMap := listResp.Result.(map[string]any)
	tools := resMap["tools"].([]toolDefinition)
	if len(tools) != 15 {
		t.Fatalf("expected 15 tools (phase 1+2), got %d", len(tools))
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
