package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/ngq/admin-platform/internal/middleware"
	"github.com/ngq/admin-platform/internal/module/artifact"
	"github.com/ngq/admin-platform/internal/module/clarify"
	"github.com/ngq/admin-platform/internal/module/workspace"
	gorp "github.com/ngq/gorp"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type toolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Engine 实现 MCP Streamable HTTP JSON-RPC 2.0 协议分发与 11 个一期高内聚工具。
type Engine struct {
	wsSvc  *workspace.Service
	clSvc  *clarify.Service
	artSvc *artifact.Service
}

func NewEngine(wsSvc *workspace.Service, clSvc *clarify.Service, artSvc *artifact.Service) *Engine {
	return &Engine{wsSvc: wsSvc, clSvc: clSvc, artSvc: artSvc}
}

func (e *Engine) ServeHTTP(c gorp.Context) {
	var req rpcRequest
	if err := c.Bind(&req); err != nil {
		c.JSON(http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "invalid JSON-RPC payload"},
		})
		return
	}
	id, _ := middleware.GetPATIdentity(c)
	resp := e.HandleRPC(c.Context(), id, req)
	if req.ID == nil && strings.HasPrefix(req.Method, "notifications/") {
		c.JSON(http.StatusAccepted, map[string]any{"ok": true})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (e *Engine) HandleRPC(ctx context.Context, identity *middleware.PATIdentity, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2025-03-26",
				"serverInfo": map[string]any{
					"name":    "devhub",
					"version": "2.0.0",
				},
				"capabilities": map[string]any{
					"tools": map[string]any{"listChanged": false},
				},
				"instructions": "DevHub 大需求研发协同平台 MCP 服务。读/查询与澄清批量写入高内聚；所有写操作均受角色权限、AI 工位边界、confirmed 不可变与乐观锁保护。",
			},
		}

	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}

	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": phase1Tools(),
			},
		}

	case "tools/call":
		var params toolCallParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid tools/call params"},
			}
		}
		res, toolErr := e.dispatchTool(ctx, identity, params.Name, params.Arguments)
		if toolErr != nil {
			errJSON, _ := json.Marshal(map[string]any{
				"code":      "TOOL_ERROR",
				"message":   toolErr.Error(),
				"retryable": false,
			})
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"isError": true,
					"content": []map[string]any{{"type": "text", "text": string(errJSON)}},
				},
			}
		}
		outJSON, _ := json.MarshalIndent(res, "", "  ")
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{{"type": "text", "text": string(outJSON)}},
			},
		}

	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)},
		}
	}
}

func (e *Engine) dispatchTool(ctx context.Context, id *middleware.PATIdentity, name string, rawArgs json.RawMessage) (any, error) {
	if id == nil {
		return nil, fmt.Errorf("missing authenticated PAT identity")
	}
	actorID := fmt.Sprintf("%s:%s", id.ActorKind, id.Username)
	actorRole := "ai"
	if len(id.Roles) > 0 {
		actorRole = id.Roles[0]
	}

	switch name {
	case "repo_list":
		if !id.EffectiveScopes.Read {
			return nil, fmt.Errorf("permission denied: read scope required")
		}
		var args struct {
			WorkspaceID string `json:"workspace_id"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		return e.wsSvc.ListRepos(ctx, args.WorkspaceID)

	case "code_read":
		if !id.EffectiveScopes.Read {
			return nil, fmt.Errorf("permission denied: read scope required")
		}
		var args struct {
			RepoID   string `json:"repo_id"`
			Commit   string `json:"commit"`
			Path     string `json:"path"`
			MaxBytes int    `json:"max_bytes"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return e.wsSvc.CodeRead(ctx, args.RepoID, args.Commit, args.Path, args.MaxBytes)

	case "code_symbol":
		if !id.EffectiveScopes.Write {
			return nil, fmt.Errorf("permission denied: write scope required")
		}
		var args struct {
			RepoID     string `json:"repo_id"`
			Commit     string `json:"commit"`
			FilePath   string `json:"file_path"`
			Symbol     string `json:"symbol"`
			Summary    string `json:"summary"`
			Constraint string `json:"constraint"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return e.wsSvc.CodeSymbol(ctx, args.RepoID, args.Commit, args.FilePath, args.Symbol, args.Summary, args.Constraint)

	case "drift_check":
		var args struct {
			ReqID       string `json:"req_id"`
			Action      string `json:"action"` // check|waive
			CodeDriftID string `json:"code_drift_id"`
			Reason      string `json:"reason"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		if args.Action == "waive" {
			if !id.EffectiveScopes.Advance {
				return nil, fmt.Errorf("permission denied: advance scope required to waive file drift")
			}
			return e.wsSvc.WaiveFileDrift(ctx, args.CodeDriftID, actorID, args.Reason)
		}
		if !id.EffectiveScopes.Write {
			return nil, fmt.Errorf("permission denied: write scope required")
		}
		return e.wsSvc.DriftCheck(ctx, args.ReqID)

	case "req_inspect":
		if !id.EffectiveScopes.Read {
			return nil, fmt.Errorf("permission denied: read scope required")
		}
		var args struct {
			ReqID string   `json:"req_id"`
			Views []string `json:"views"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		if len(args.Views) == 0 {
			args.Views = []string{"overview", "entries", "drift"}
		}
		out := map[string]any{"req_id": args.ReqID}
		for _, v := range args.Views {
			switch v {
			case "overview":
				req, err := e.clSvc.GetReq(ctx, args.ReqID)
				if err == nil {
					out["overview"] = req
				}
			case "entries":
				if items, err := e.clSvc.ListEntryStates(ctx, args.ReqID, "", "", ""); err == nil {
					out["entries"] = items
				}
			case "change_points":
				if items, err := e.clSvc.ListChangePoints(ctx, args.ReqID); err == nil {
					out["change_points"] = items
				}
			case "assumptions":
				if items, err := e.clSvc.ListAssumptions(ctx, args.ReqID); err == nil {
					out["assumptions"] = items
				}
			case "decisions":
				if items, err := e.clSvc.ListDecisions(ctx, args.ReqID); err == nil {
					out["decisions"] = items
				}
			case "drift":
				if items, err := e.wsSvc.DriftStatus(ctx, args.ReqID); err == nil {
					out["drift"] = items
				}
			case "impl_tasks", "cp_coverage":
				if tasks, uncovered, err := e.artSvc.ListImplTasksWithCoverage(ctx, args.ReqID); err == nil {
					out["impl_tasks"] = tasks
					out["uncovered_change_points"] = uncovered
				}
			case "ac_coverage":
				if cov, err := e.artSvc.ListACCoverage(ctx, args.ReqID); err == nil {
					out["ac_coverage"] = cov
				}
			case "code_reviews":
				if revs, err := e.artSvc.ListCodeAnchoredReviews(ctx, args.ReqID); err == nil {
					out["code_reviews"] = revs
				}
			}
		}
		return out, nil

	case "artifact_read":
		if !id.EffectiveScopes.Read {
			return nil, fmt.Errorf("permission denied: read scope required")
		}
		var args struct {
			ReqID      string   `json:"req_id"`
			ArtifactID string   `json:"artifact_id"`
			Kind       string   `json:"kind"`
			Anchors    []string `json:"anchors"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		if args.ArtifactID != "" {
			art, blocks, err := e.artSvc.GetArtifactWithBlocks(ctx, args.ArtifactID, args.Anchors)
			if err != nil {
				return nil, err
			}
			return map[string]any{"artifact": art, "blocks": blocks}, nil
		}
		return e.artSvc.ListArtifacts(ctx, args.ReqID, args.Kind)

	case "clarify_upsert":
		if !id.EffectiveScopes.Write {
			return nil, fmt.Errorf("permission denied: write scope required")
		}
		var in clarify.BatchUpsertInput
		if err := json.Unmarshal(rawArgs, &in); err != nil {
			return nil, err
		}
		return e.clSvc.BatchUpsert(ctx, in)

	case "resolve_add":
		var in clarify.ResolveInput
		if err := json.Unmarshal(rawArgs, &in); err != nil {
			return nil, err
		}
		if in.Action == "comment" {
			if !id.EffectiveScopes.Comment {
				return nil, fmt.Errorf("permission denied: comment scope required")
			}
		} else if !id.EffectiveScopes.Write {
			return nil, fmt.Errorf("permission denied: write scope required")
		}
		in.ActorID = actorID
		in.ActorRole = actorRole
		return e.clSvc.ResolveAdd(ctx, in)

	case "block_apply":
		if !id.EffectiveScopes.Write {
			return nil, fmt.Errorf("permission denied: write scope required")
		}
		var args struct {
			ArtifactID string                `json:"artifact_id"`
			Patches    []artifact.BlockPatch `json:"patches"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		blocks, hash, err := e.artSvc.ApplyBlocks(ctx, args.ArtifactID, args.Patches, actorID, actorRole, id.ActorKind)
		if err != nil {
			return nil, err
		}
		return map[string]any{"blocks": blocks, "artifact_hash": hash}, nil

	case "gate_check":
		if !id.EffectiveScopes.Read {
			return nil, fmt.Errorf("permission denied: read scope required")
		}
		var args struct {
			ReqID string `json:"req_id"`
			Stage string `json:"stage"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return e.artSvc.EvaluateGate(ctx, args.ReqID, args.Stage)

	case "ctx_pack_get":
		if !id.EffectiveScopes.Read {
			return nil, fmt.Errorf("permission denied: read scope required")
		}
		var args struct {
			ReqID   string   `json:"req_id"`
			Stage   string   `json:"stage"`
			Include []string `json:"include"`
			Exclude []string `json:"exclude"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return e.artSvc.MaterializeContextPack(ctx, args.ReqID, args.Stage, actorID, args.Include, args.Exclude)

	case "dep_manage":
		if !id.EffectiveScopes.Write {
			return nil, fmt.Errorf("permission denied: write scope required")
		}
		var args struct {
			FromArtifactID string `json:"from_artifact_id"`
			ToArtifactID   string `json:"to_artifact_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return e.artSvc.ManageDependency(ctx, args.FromArtifactID, args.ToArtifactID)

	case "impl_task_upsert":
		if !id.EffectiveScopes.Write {
			return nil, fmt.Errorf("permission denied: write scope required")
		}
		var args struct {
			ReqID      string              `json:"req_id"`
			ArtifactID string              `json:"artifact_id"`
			Tasks      []artifact.ImplTask `json:"tasks"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return e.artSvc.UpsertImplTasks(ctx, args.ReqID, args.ArtifactID, args.Tasks)

	case "work_item_action":
		if !id.EffectiveScopes.Write {
			return nil, fmt.Errorf("permission denied: write scope required")
		}
		var in artifact.WorkItemActionInput
		if err := json.Unmarshal(rawArgs, &in); err != nil {
			return nil, err
		}
		return e.artSvc.WorkItemAction(ctx, in, actorID, actorRole)

	case "review_submit":
		if !id.EffectiveScopes.Review {
			return nil, fmt.Errorf("permission denied: review scope required (AI is forbidden)")
		}
		var args struct {
			ArtifactID string                   `json:"artifact_id"`
			Verdict    string                   `json:"verdict"`
			Summary    string                   `json:"summary"`
			Comments   []artifact.ReviewComment `json:"comments"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return e.artSvc.SubmitReview(ctx, args.ArtifactID, actorID, actorRole, id.ActorKind, args.Verdict, args.Summary, args.Comments)

	case "stage_advance":
		if !id.EffectiveScopes.Advance {
			return nil, fmt.Errorf("permission denied: advance scope required (AI is forbidden)")
		}
		var args struct {
			ReqID     string `json:"req_id"`
			Stage     string `json:"stage"`
			Changelog string `json:"changelog"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return e.artSvc.AdvanceStage(ctx, args.ReqID, args.Stage, actorID, id.ActorKind, args.Changelog)

	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}

func phase1Tools() []toolDefinition {
	obj := func(props map[string]any, req ...string) map[string]any {
		m := map[string]any{"type": "object", "properties": props}
		if len(req) > 0 {
			m["required"] = req
		}
		return m
	}
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	return []toolDefinition{
		{Name: "repo_list", Description: "列出工作区仓库、HEAD 缓存与探测模式", InputSchema: obj(map[string]any{"workspace_id": str("可选工作区 ID")})},
		{Name: "code_read", Description: "走白名单只读沙箱读取指定 commit 下的源码文件", InputSchema: obj(map[string]any{"repo_id": str("仓库 ID"), "commit": str("commit sha 或 HEAD"), "path": str("相对路径"), "max_bytes": map[string]any{"type": "integer"}}, "repo_id", "path")},
		{Name: "code_symbol", Description: "提取指定 commit 的代码符号证据哈希并缓存至 dh_code_fact", InputSchema: obj(map[string]any{"repo_id": str("仓库 ID"), "commit": str("commit sha"), "file_path": str("相对路径"), "symbol": str("符号名（如 AllowedStatuses 或 ExportQuery.Status）"), "summary": str("行为摘要"), "constraint": str("隐含限制")}, "repo_id", "file_path", "symbol")},
		{Name: "drift_check", Description: "执行两级代码漂移探测（file+symbol）或对 file 级漂移提交豁免", InputSchema: obj(map[string]any{"req_id": str("需求 ID"), "action": str("check|waive"), "code_drift_id": str("waive 时必填"), "reason": str("waive 理由")})},
		{Name: "req_inspect", Description: "统一查询需求状态视图（overview/entries/change_points/assumptions/decisions/drift）", InputSchema: obj(map[string]any{"req_id": str("需求 ID"), "views": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}, "req_id")},
		{Name: "artifact_read", Description: "读取产物列表或按 anchors 选择性读取产物块", InputSchema: obj(map[string]any{"req_id": str("需求 ID"), "artifact_id": str("产物 ID"), "kind": str("产物类型"), "anchors": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}})},
		{Name: "clarify_upsert", Description: "批量写入接地、差距表、分组分级条目、问题、假设与决策台账（逐项返回结果）", InputSchema: obj(map[string]any{"req_id": str("需求 ID")}, "req_id")},
		{Name: "resolve_add", Description: "提交三段式澄清结论、追问评论、已答复或已合入基线回执（resolved|reopened|ack_reply|comment|applied）", InputSchema: obj(map[string]any{"entry_id": str("条目 ID"), "action": str("操作类型"), "conclusion": str("结论或评论正文"), "base_rev": map[string]any{"type": "integer"}, "base_hash": str("条目内容哈希"), "resolution_id": str("applied 回执绑定最新澄清 ID")}, "entry_id")},
		{Name: "block_apply", Description: "块级写入产物（受 origin 不可变与 expect_rev 乐观锁保护）", InputSchema: obj(map[string]any{"artifact_id": str("产物 ID"), "patches": map[string]any{"type": "array"}}, "artifact_id", "patches")},
		{Name: "ctx_pack_get", Description: "物化并获取裁剪后的不可变上下文包快照（仅消费 confirmed 块）", InputSchema: obj(map[string]any{"req_id": str("需求 ID"), "stage": str("阶段名"), "include": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "exclude": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}, "req_id", "stage")},
		{Name: "dep_manage", Description: "登记同需求上游依赖或执行基线修订 rebase（强制同 req_id）", InputSchema: obj(map[string]any{"from_artifact_id": str("下游产物 ID"), "to_artifact_id": str("上游产物 ID")}, "from_artifact_id", "to_artifact_id")},
		{Name: "impl_task_upsert", Description: "批量写入实施计划垂直切片任务并自动执行 Kahn 环检测", InputSchema: obj(map[string]any{"req_id": str("需求 ID"), "artifact_id": str("可选 impl_plan ID"), "tasks": map[string]any{"type": "array"}}, "req_id", "tasks")},
		{Name: "work_item_action", Description: "统一工位动作：create / claim（领工位）/ link_commit（关联 commit 并自动物化实现回执）/ submit（提审）", InputSchema: obj(map[string]any{"action": str("create|claim|link_commit|submit"), "work_item_id": str("工位 ID"), "req_id": str("需求 ID"), "artifact_id": str("产物 ID"), "repo_id": str("仓库 ID"), "commit_sha": str("提交哈希"), "ac_refs": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "verify_passed": map[string]any{"type": "boolean"}, "note": str("说明")}, "action")},
		{Name: "review_submit", Description: "提交 block 级评审并联动 origin 流转（AI 账号硬禁止）", InputSchema: obj(map[string]any{"artifact_id": str("产物 ID"), "verdict": str("approve|request_changes|reject"), "summary": str("评审摘要"), "comments": map[string]any{"type": "array"}}, "artifact_id", "verdict")},
		{Name: "gate_check", Description: "执行阶段门禁并返回 {passed, missing[], warnings[]}", InputSchema: obj(map[string]any{"req_id": str("需求 ID"), "stage": str("阶段名如 s1_clarify/s2_freeze/s3_design/s4_plan")}, "req_id", "stage")},
		{Name: "stage_advance", Description: "门禁驱动推进需求阶段或冻结基线（AI 账号禁止调用）", InputSchema: obj(map[string]any{"req_id": str("需求 ID"), "stage": str("目标阶段"), "changelog": str("冻结变更说明")}, "req_id", "stage")},
	}
}
