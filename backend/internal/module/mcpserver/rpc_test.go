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

	// 2. tools/list 应返回 11 个一期高内聚工具
	listResp := eng.HandleRPC(ctx, aiID, rpcRequest{JSONRPC: "2.0", ID: 2, Method: "tools/list"})
	if listResp.Error != nil {
		t.Fatalf("tools/list error: %+v", listResp.Error)
	}
	resMap := listResp.Result.(map[string]any)
	tools := resMap["tools"].([]toolDefinition)
	if len(tools) != 11 {
		t.Fatalf("expected 11 phase-1 tools, got %d", len(tools))
	}

	// 3. AI 调用 stage_advance 必须被硬拦截
	rawParams, _ := json.Marshal(toolCallParams{
		Name:      "stage_advance",
		Arguments: json.RawMessage(`{"req_id":"req_1","stage":"s2_freeze"}`),
	})
	advResp := eng.HandleRPC(ctx, aiID, rpcRequest{JSONRPC: "2.0", ID: 3, Method: "tools/call", Params: rawParams})
	advMap := advResp.Result.(map[string]any)
	if isErr, _ := advMap["isError"].(bool); !isErr {
		t.Fatalf("expected AI stage_advance call to be rejected with isError=true, got %+v", advMap)
	}
}
