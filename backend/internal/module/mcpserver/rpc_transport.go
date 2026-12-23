package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/ngq/admin-platform/internal/middleware"
	"github.com/ngq/admin-platform/internal/module/artifact"
	"github.com/ngq/admin-platform/internal/module/clarify"
	"github.com/ngq/admin-platform/internal/module/workspace"
	"github.com/ngq/admin-platform/internal/pkg/pat"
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

// Engine 实现 MCP Streamable HTTP JSON-RPC 2.0 协议分发与 18 个高内聚工具。
type Engine struct {
	wsSvc  *workspace.Service
	clSvc  *clarify.Service
	artSvc *artifact.Service
}

func NewEngine(wsSvc *workspace.Service, clSvc *clarify.Service, artSvc *artifact.Service) *Engine {
	return &Engine{wsSvc: wsSvc, clSvc: clSvc, artSvc: artSvc}
}

// resolveReqID 支持传入规范 req_id（如 req_xxx）或需求编号 key（如 REQ-002），统一归一化为数据库主 ID。
func (e *Engine) resolveReqID(ctx context.Context, raw string) string {
	id := strings.TrimSpace(raw)
	if id == "" || e.clSvc == nil {
		return id
	}
	if req, err := e.clSvc.GetReq(ctx, id); err == nil && req != nil {
		return req.ID
	}
	if reqs, err := e.clSvc.ListReqs(ctx, ""); err == nil {
		for _, r := range reqs {
			if strings.EqualFold(r.Key, id) {
				return r.ID
			}
		}
	}
	return id
}

func scopeDeniedErr(need string, eff pat.Effective, extra string) error {
	have := make([]string, 0, 5)
	if eff.Read {
		have = append(have, "read")
	}
	if eff.Comment {
		have = append(have, "comment")
	}
	if eff.Write {
		have = append(have, "write")
	}
	if eff.Review {
		have = append(have, "review")
	}
	if eff.Advance {
		have = append(have, "advance")
	}
	haveStr := "none"
	if len(have) > 0 {
		haveStr = strings.Join(have, ",")
	}
	if extra != "" {
		return fmt.Errorf("permission denied: %s scope required (%s; current effective scopes: [%s]; check PAT & role at /tokens)", need, extra, haveStr)
	}
	return fmt.Errorf("permission denied: %s scope required (current effective scopes: [%s]; check PAT scopes & account role at /tokens)", need, haveStr)
}

func decodeStrictJSON(raw json.RawMessage, dst any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return fmt.Errorf("arguments cannot be empty")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return formatUnknownFieldHint(err)
	}
	return nil
}

func formatUnknownFieldHint(err error) error {
	msg := err.Error()
	hints := []string{}
	if strings.Contains(msg, `"group_name"`) {
		hints = append(hints, `entries 请使用 "group_key" 而非 "group_name"`)
	}
	if strings.Contains(msg, `"statement"`) {
		hints = append(hints, `assumptions 请使用 "decision" 而非 "statement"（仅 decisions 使用 "statement"）`)
	}
	if strings.Contains(msg, `"category"`) {
		hints = append(hints, `entries 请使用 "kind"（或 "group_key"）而非 "category"`)
	}
	if strings.Contains(msg, `"body"`) {
		hints = append(hints, `entries 请使用 "body_md" 而非 "body"`)
	}
	if len(hints) > 0 {
		return fmt.Errorf("invalid clarify_upsert payload (%s); 提示: %s", msg, strings.Join(hints, "; "))
	}
	return fmt.Errorf("invalid payload: %s", msg)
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
					"version": "2.1.0",
				},
				"capabilities": map[string]any{
					"tools": map[string]any{"listChanged": false},
				},
				"instructions": "DevHub 大需求研发协同平台 MCP 服务。读/查询与澄清批量写入高内聚；所有写操作均受角色权限、AI 工位边界、confirmed 不可变与乐观锁保护；clarify_upsert 严格校验字段名与必填项，禁止静默丢字段。",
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
	case "req_list":
		if !id.EffectiveScopes.Read {
			return nil, scopeDeniedErr("read", id.EffectiveScopes, "")
		}
		var args struct {
			WorkspaceID string `json:"workspace_id"`
			Query       string `json:"query"`
			Stage       string `json:"stage"`
		}
		if len(bytes.TrimSpace(rawArgs)) > 0 {
			_ = json.Unmarshal(rawArgs, &args)
		}
		reqs, err := e.clSvc.ListReqs(ctx, args.WorkspaceID)
		if err != nil {
			return nil, err
		}
		q := strings.ToLower(strings.TrimSpace(args.Query))
		stage := strings.ToLower(strings.TrimSpace(args.Stage))
		filtered := make([]clarify.ReqSummaryRow, 0, len(reqs))
		for _, r := range reqs {
			if stage != "" && !strings.EqualFold(r.CurrentStage, stage) {
				continue
			}
			if q != "" &&
				!strings.Contains(strings.ToLower(r.Key), q) &&
				!strings.Contains(strings.ToLower(r.Title), q) &&
				!strings.Contains(strings.ToLower(r.ID), q) {
				continue
			}
			filtered = append(filtered, r)
		}
		return map[string]any{"total": len(filtered), "items": filtered}, nil

	case "req_create":
		if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		var args struct {
			WorkspaceID string `json:"workspace_id"`
			Key         string `json:"key"`
			Title       string `json:"title"`
			PrdMD       string `json:"prd_md"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		wsID := strings.TrimSpace(args.WorkspaceID)
		if wsID == "" && e.wsSvc != nil {
			wsList, err := e.wsSvc.ListWorkspaces(ctx)
			if err != nil || len(wsList) == 0 {
				return nil, fmt.Errorf("未找到可用工作区，请先在 Web 端创建工作区或传入 workspace_id")
			}
			wsID = wsList[0].ID
		}
		reqObj, err := e.clSvc.CreateReq(ctx, wsID, args.Key, args.Title)
		if err != nil {
			return nil, err
		}
		resp := map[string]any{"req": reqObj}
		if strings.TrimSpace(args.PrdMD) != "" && e.artSvc != nil {
			art, artErr := e.artSvc.EnsureReqSpec(ctx, reqObj.ID)
			if artErr == nil && art != nil {
				blocks, hash, applyErr := e.artSvc.ApplyBlocks(ctx, art.ID, []artifact.BlockPatch{{
					Anchor:    "raw_prd",
					ContentMD: args.PrdMD,
					ExpectRev: 0,
				}}, actorID, actorRole, id.ActorKind)
				if applyErr == nil {
					resp["artifact_id"] = art.ID
					resp["artifact_hash"] = hash
					resp["blocks"] = blocks
				}
			}
		}
		return resp, nil

	case "repo_list":
		if !id.EffectiveScopes.Read {
			return nil, scopeDeniedErr("read", id.EffectiveScopes, "")
		}
		var args struct {
			WorkspaceID string `json:"workspace_id"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		return e.wsSvc.ListRepos(ctx, args.WorkspaceID)

	case "code_read":
		if !id.EffectiveScopes.Read {
			return nil, scopeDeniedErr("read", id.EffectiveScopes, "")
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
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		var args struct {
			WorkspaceID  string `json:"workspace_id"`
			RepoID       string `json:"repo_id"`
			RepoName     string `json:"repo_name"`
			Commit       string `json:"commit"`
			FilePath     string `json:"file_path"`
			LineStart    int    `json:"line_start"`
			LineEnd      int    `json:"line_end"`
			Kind         string `json:"kind"`
			Symbol       string `json:"symbol"`
			SnippetHash  string `json:"snippet_hash"`
			EvidenceHash string `json:"evidence_hash"`
			Summary      string `json:"summary"`
			Constraint   string `json:"constraint"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		// 若客户端携带本地代码坐标/哈希（方式 3：本地 IDE 读源码直报），直接写入 dh_code_fact
		if strings.TrimSpace(args.SnippetHash) != "" ||
			strings.TrimSpace(args.EvidenceHash) != "" ||
			args.LineStart > 0 ||
			strings.EqualFold(strings.TrimSpace(args.RepoID), "local") ||
			strings.TrimSpace(args.RepoName) != "" {
			return e.wsSvc.ReportClientCodeSymbol(ctx, workspace.ClientCodeSymbolInput{
				WorkspaceID:  args.WorkspaceID,
				RepoID:       args.RepoID,
				RepoName:     args.RepoName,
				Commit:       args.Commit,
				FilePath:     args.FilePath,
				LineStart:    args.LineStart,
				LineEnd:      args.LineEnd,
				Kind:         args.Kind,
				Symbol:       args.Symbol,
				SnippetHash:  args.SnippetHash,
				EvidenceHash: args.EvidenceHash,
				Summary:      args.Summary,
				Constraint:   args.Constraint,
			})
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
				return nil, scopeDeniedErr("advance", id.EffectiveScopes, "waive file drift")
			}
			return e.wsSvc.WaiveFileDrift(ctx, args.CodeDriftID, actorID, args.Reason)
		}
		if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		return e.wsSvc.DriftCheck(ctx, e.resolveReqID(ctx, args.ReqID))

	case "req_inspect":
		if !id.EffectiveScopes.Read {
			return nil, scopeDeniedErr("read", id.EffectiveScopes, "")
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
		resolvedID := e.resolveReqID(ctx, args.ReqID)
		out := map[string]any{"req_id": resolvedID}
		if resolvedID == "" {
			if reqs, err := e.clSvc.ListReqs(ctx, ""); err == nil {
				out["available_reqs"] = reqs
			}
			return out, nil
		}
		for _, v := range args.Views {
			switch v {
			case "overview":
				req, err := e.clSvc.GetReq(ctx, resolvedID)
				if err == nil {
					out["overview"] = req
				} else {
					out["not_found"] = fmt.Sprintf("req %q not found; see available_reqs for valid req_id values", args.ReqID)
					if reqs, lerr := e.clSvc.ListReqs(ctx, ""); lerr == nil {
						out["available_reqs"] = reqs
					}
				}
			case "entries":
				if items, err := e.clSvc.ListEntryStates(ctx, resolvedID, "", "", ""); err == nil {
					out["entries"] = items
					groups := make(map[string]map[string]int)
					for _, it := range items {
						gk := strings.TrimSpace(it.GroupKey)
						if gk == "" {
							gk = "general"
						}
						st, ok := groups[gk]
						if !ok {
							st = map[string]int{"total": 0, "open": 0, "clarified": 0, "stale": 0}
							groups[gk] = st
						}
						st["total"]++
						switch it.State {
						case "clarified":
							st["clarified"]++
						case "stale", "reopened":
							st["stale"]++
						default:
							st["open"]++
						}
					}
					out["groups"] = groups
				}
			case "change_points":
				if items, err := e.clSvc.ListChangePoints(ctx, resolvedID); err == nil {
					out["change_points"] = items
				}
			case "assumptions":
				if items, err := e.clSvc.ListAssumptions(ctx, resolvedID); err == nil {
					out["assumptions"] = items
				}
			case "decisions":
				if items, err := e.clSvc.ListDecisions(ctx, resolvedID); err == nil {
					out["decisions"] = items
				}
			case "drift":
				if items, err := e.wsSvc.DriftStatus(ctx, resolvedID); err == nil {
					out["drift"] = items
				}
			case "impl_tasks", "cp_coverage":
				if tasks, uncovered, err := e.artSvc.ListImplTasksWithCoverage(ctx, resolvedID); err == nil {
					out["impl_tasks"] = tasks
					out["uncovered_change_points"] = uncovered
				}
			case "ac_coverage":
				if cov, err := e.artSvc.ListACCoverage(ctx, resolvedID); err == nil {
					out["ac_coverage"] = cov
				}
			case "code_reviews":
				if revs, err := e.artSvc.ListCodeAnchoredReviews(ctx, resolvedID); err == nil {
					out["code_reviews"] = revs
				}
			}
		}
		return out, nil

	case "artifact_read":
		if !id.EffectiveScopes.Read {
			return nil, scopeDeniedErr("read", id.EffectiveScopes, "")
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
		return e.artSvc.ListArtifacts(ctx, e.resolveReqID(ctx, args.ReqID), args.Kind)

	case "clarify_upsert":
		if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		var in clarify.BatchUpsertInput
		if err := decodeStrictJSON(rawArgs, &in); err != nil {
			return nil, err
		}
		in.ReqID = e.resolveReqID(ctx, in.ReqID)
		return e.clSvc.BatchUpsert(ctx, in)

	case "resolve_add":
		var in clarify.ResolveInput
		if err := json.Unmarshal(rawArgs, &in); err != nil {
			return nil, err
		}
		if in.Action == "comment" {
			if !id.EffectiveScopes.Comment {
				return nil, scopeDeniedErr("comment", id.EffectiveScopes, "")
			}
		} else if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		in.ActorID = actorID
		in.ActorRole = actorRole
		return e.clSvc.ResolveAdd(ctx, in)

	case "block_apply":
		if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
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
			return nil, scopeDeniedErr("read", id.EffectiveScopes, "")
		}
		var args struct {
			ReqID string `json:"req_id"`
			Stage string `json:"stage"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return e.artSvc.EvaluateGate(ctx, e.resolveReqID(ctx, args.ReqID), args.Stage)

	case "ctx_pack_get":
		if !id.EffectiveScopes.Read {
			return nil, scopeDeniedErr("read", id.EffectiveScopes, "")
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
		return e.artSvc.MaterializeContextPack(ctx, e.resolveReqID(ctx, args.ReqID), args.Stage, actorID, args.Include, args.Exclude)

	case "dep_manage":
		if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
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
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		var args struct {
			ReqID      string              `json:"req_id"`
			ArtifactID string              `json:"artifact_id"`
			Tasks      []artifact.ImplTask `json:"tasks"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return e.artSvc.UpsertImplTasks(ctx, e.resolveReqID(ctx, args.ReqID), args.ArtifactID, args.Tasks)

	case "work_item_action":
		if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		var in artifact.WorkItemActionInput
		if err := json.Unmarshal(rawArgs, &in); err != nil {
			return nil, err
		}
		in.ReqID = e.resolveReqID(ctx, in.ReqID)
		return e.artSvc.WorkItemAction(ctx, in, actorID, actorRole)

	case "review_submit":
		if !id.EffectiveScopes.Review {
			return nil, scopeDeniedErr("review", id.EffectiveScopes, "AI is forbidden")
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
			return nil, scopeDeniedErr("advance", id.EffectiveScopes, "AI is forbidden")
		}
		var args struct {
			ReqID     string `json:"req_id"`
			Stage     string `json:"stage"`
			Changelog string `json:"changelog"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, err
		}
		return e.artSvc.AdvanceStage(ctx, e.resolveReqID(ctx, args.ReqID), args.Stage, actorID, id.ActorKind, args.Changelog)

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
	strEnum := func(desc string, values ...string) map[string]any {
		return map[string]any{"type": "string", "description": desc, "enum": values}
	}
	strArr := func(desc string) map[string]any {
		return map[string]any{"type": "array", "description": desc, "items": map[string]any{"type": "string"}}
	}
	arrOf := func(desc string, itemSchema map[string]any) map[string]any {
		return map[string]any{"type": "array", "description": desc, "items": itemSchema}
	}
	integer := func(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }
	boolean := func(desc string) map[string]any { return map[string]any{"type": "boolean", "description": desc} }

	clarifyUpsertSchema := obj(map[string]any{
		"req_id": str("需求 ID 或需求编号（如 req_xxx 或 REQ-002）"),
		"groundings": arrOf("代码接地清单（读过的源码文件与符号）", obj(map[string]any{
			"id":         str("可选主键 ID"),
			"repo_id":    str("仓库 ID（可用 repo_list 或 code_symbol 返回的 repo_id）"),
			"commit_sha": str("本地或服务端 Git commit SHA"),
			"read_files": strArr("已真实读取的源码相对路径列表"),
			"symbols":    strArr("已登记的符号名列表"),
		}, "repo_id", "commit_sha")),
		"change_points": arrOf("差距表（reuse|modify|conflict|add 四分类）", obj(map[string]any{
			"id":            str("可选主键 ID（省略时按 req_id + code 幂等更新）"),
			"entry_id":      str("可选关联的澄清条目 ID（conflict 建议绑定或由条目正文引用 code）"),
			"code":          str("差距编号（如 CP-01）"),
			"type":          strEnum("差距四分类（必填）", "reuse", "modify", "conflict", "add"),
			"req_text":      str("需求原文摘录或目标要求"),
			"current":       str("现有系统实现现状"),
			"target":        str("目标预期行为"),
			"symbol_refs":   strArr("关联的代码符号坐标"),
			"gap":           str("差距或冲突描述"),
			"affects":       strArr("受影响模块/角色"),
			"cost_if_wrong": strEnum("误判返工成本", "high", "medium", "low"),
		}, "code", "type", "req_text")),
		"entries": arrOf("澄清条目列表（注意：分组字段名为 group_key，类型为 kind，正文为 body_md）", obj(map[string]any{
			"id":         str("可选主键 ID（省略时按 req_id + code 幂等更新）"),
			"code":       str("条目编号（如 C-01）"),
			"group_key":  str("业务模块分组键（不是 group_name！须从当前待审 PRD 章节与项目源码模块动态提炼 2-6 字中文模块名，保持与 req_inspect 返回的 groups 一致）"),
			"severity":   strEnum("严重度", "blocking", "high", "medium", "low"),
			"kind":       strEnum("条目类别（不是 category！）", "requirement", "conflict", "gap", "edge_case", "security", "compat", "question"),
			"title":      str("简短业务标题（面向产品经理）"),
			"body_md":    str("三段式 Markdown 正文（现状/影响/待确认，使用真实换行符）"),
			"sort_order": integer("排序权重（越小越靠前）"),
		}, "code", "title", "body_md")),
		"questions": arrOf("结构化追问列表", obj(map[string]any{
			"id":            str("可选主键 ID"),
			"entry_id":      str("可选关联的条目 ID"),
			"code":          str("问题编号（如 Q-01）"),
			"round":         integer("轮次，默认 1"),
			"text":          str("问题正文"),
			"options":       strArr("候选项列表"),
			"recommended":   str("推荐方案"),
			"affects":       strArr("影响范围"),
			"reason":        str("提问原因"),
			"cost_if_wrong": strEnum("误判成本", "high", "medium", "low"),
			"blocking":      boolean("是否阻塞设计/开发"),
			"depends_on":    strArr("前置依赖问题编号"),
		}, "code", "text")),
		"assumptions": arrOf("低优默认假设清单（注意：字段名为 decision，不是 statement！）", obj(map[string]any{
			"id":            str("可选主键 ID"),
			"entry_id":      str("可选关联的条目 ID"),
			"decision":      str("默认采用的方案陈述（不是 statement！）"),
			"source_refs":   strArr("依据来源（文档行号或代码路径）"),
			"trigger_cond":  str("触发反驳条件（s1 门禁必填）"),
			"cost_if_wrong": strEnum("若假设错误时的返工成本（s1 门禁必填）", "high", "medium", "low"),
			"affects":       strArr("受影响范围"),
			"origin":        strEnum("来源", "ai", "human"),
			"status":        strEnum("状态", "open", "accepted", "overridden", "rejected"),
		}, "decision", "trigger_cond", "cost_if_wrong")),
		"decisions": arrOf("可观察决策台账", obj(map[string]any{
			"id":            str("可选主键 ID"),
			"entry_id":      str("可选关联的条目 ID"),
			"code":          str("决策编号（如 D-01）"),
			"statement":     str("决策陈述"),
			"observable":    boolean("是否影响外部可观察行为"),
			"resolved_by":   strEnum("决策状态", "human", "ai_default", "unresolved"),
			"affects":       strArr("影响范围"),
			"trigger_cond":  str("触发变更条件"),
			"cost_if_wrong": strEnum("错误成本", "high", "medium", "low"),
		}, "code", "statement")),
	}, "req_id")

	return []toolDefinition{
		{Name: "req_list", Description: "列出工作区需求摘要（支持按工作区、标题/编号关键字、阶段过滤，快速获取 req_id）", InputSchema: obj(map[string]any{
			"workspace_id": str("可选工作区 ID"),
			"query":        str("可选关键字（匹配 key / title / id）"),
			"stage":        str("可选阶段过滤（如 s1_clarify / s2_freeze）"),
		})},
		{Name: "req_create", Description: "在工作区新建需求，可选同时写入初始 PRD 原文至 req_spec #raw_prd 块", InputSchema: obj(map[string]any{
			"workspace_id": str("可选工作区 ID（省略时自动使用首个工作区）"),
			"key":          str("需求编号（如 REQ-003）"),
			"title":        str("需求标题"),
			"prd_md":       str("可选初始 PRD Markdown 正文"),
		}, "key", "title")},
		{Name: "repo_list", Description: "列出工作区仓库、HEAD 缓存与探测模式", InputSchema: obj(map[string]any{"workspace_id": str("可选工作区 ID")})},
		{Name: "code_read", Description: "走白名单只读沙箱读取指定 commit 下的源码文件", InputSchema: obj(map[string]any{"repo_id": str("仓库 ID"), "commit": str("commit sha 或 HEAD"), "path": str("相对路径"), "max_bytes": integer("最大读取字节数")}, "repo_id", "path")},
		{Name: "code_symbol", Description: "提取指定 commit 的代码符号证据哈希并缓存至 dh_code_fact；若服务端未挂载源码，可传入 line_start/snippet_hash/repo_name 走客户端直报模式", InputSchema: obj(map[string]any{
			"workspace_id":  str("可选工作区 ID（客户端直报自动建 client 仓库时使用）"),
			"repo_id":       str("仓库 ID（客户端直报模式可填已有 repo_id 或 local）"),
			"repo_name":     str("可选仓库名（客户端直报模式自动创建/复用 client 仓库）"),
			"commit":        str("commit sha 或 HEAD（客户端直报时填本地 git rev-parse HEAD）"),
			"file_path":     str("相对路径"),
			"line_start":    integer("可选起始行号（客户端直报模式）"),
			"line_end":      integer("可选结束行号（客户端直报模式）"),
			"kind":          str("可选符号类型如 func/type/const/snippet"),
			"symbol":        str("符号名（如 AllowedStatuses 或 ExportQuery.Status）"),
			"snippet_hash":  str("可选代码片段哈希（客户端直报模式）"),
			"evidence_hash": str("可选证据哈希（与 snippet_hash 等价）"),
			"summary":       str("行为摘要"),
			"constraint":    str("隐含限制"),
		}, "file_path", "symbol")},
		{Name: "drift_check", Description: "执行两级代码漂移探测（file+symbol）或对 file 级漂移提交豁免", InputSchema: obj(map[string]any{"req_id": str("需求 ID 或编号"), "action": strEnum("动作", "check", "waive"), "code_drift_id": str("waive 时必填"), "reason": str("waive 理由")})},
		{Name: "req_inspect", Description: "统一查询需求状态视图（支持传 req_id 或编号如 REQ-002；同时返回 groups 分组统计）", InputSchema: obj(map[string]any{"req_id": str("需求 ID 或编号如 REQ-002"), "views": strArr("视图列表：overview/entries/change_points/assumptions/decisions/drift/impl_tasks/cp_coverage/ac_coverage/code_reviews")}, "req_id")},
		{Name: "artifact_read", Description: "读取产物列表或按 anchors 选择性读取产物块", InputSchema: obj(map[string]any{"req_id": str("需求 ID 或编号"), "artifact_id": str("产物 ID"), "kind": str("产物类型如 req_spec"), "anchors": strArr("可选块锚点列表如 raw_prd")})},
		{Name: "clarify_upsert", Description: "批量写入接地、差距表、分组分级条目、问题、假设与决策台账（严格校验字段名与必填项，禁止未知字段静默忽略）", InputSchema: clarifyUpsertSchema},
		{Name: "resolve_add", Description: "提交三段式澄清结论、追问评论、已答复或已合入基线回执（resolved|reopened|ack_reply|comment|applied）", InputSchema: obj(map[string]any{"entry_id": str("条目 ID"), "action": strEnum("操作类型", "resolved", "reopened", "ack_reply", "comment", "applied"), "conclusion": str("结论或评论正文"), "base_rev": integer("基线版本号"), "base_hash": str("条目内容哈希"), "resolution_id": str("applied 回执绑定最新澄清 ID")}, "entry_id")},
		{Name: "block_apply", Description: "块级写入产物（受 origin 不可变与 expect_rev 乐观锁保护）", InputSchema: obj(map[string]any{
			"artifact_id": str("产物 ID"),
			"patches": arrOf("块补丁列表", obj(map[string]any{
				"anchor":     str("块锚点如 raw_prd / rules.billing / ac.1"),
				"content_md": str("Markdown 正文"),
				"expect_rev": integer("期望版本号（新建传 0）"),
				"origin":     strEnum("可选来源（AI 账号强制写入 ai）", "ai", "human", "confirmed"),
			}, "anchor", "content_md")),
		}, "artifact_id", "patches")},
		{Name: "ctx_pack_get", Description: "物化并获取裁剪后的不可变上下文包快照（仅消费 confirmed 块）", InputSchema: obj(map[string]any{"req_id": str("需求 ID 或编号"), "stage": str("阶段名"), "include": strArr("可选包含项"), "exclude": strArr("可选排除项")}, "req_id", "stage")},
		{Name: "dep_manage", Description: "登记同需求上游依赖或执行基线修订 rebase（强制同 req_id）", InputSchema: obj(map[string]any{"from_artifact_id": str("下游产物 ID"), "to_artifact_id": str("上游产物 ID")}, "from_artifact_id", "to_artifact_id")},
		{Name: "impl_task_upsert", Description: "批量写入实施计划垂直切片任务并自动执行 Kahn 环检测", InputSchema: obj(map[string]any{"req_id": str("需求 ID 或编号"), "artifact_id": str("可选 impl_plan ID"), "tasks": arrOf("垂直切片任务数组", obj(map[string]any{
			"code":        str("切片编号如 t_01"),
			"title":       str("切片标题"),
			"owner_role":  str("归属角色如 dev/frontend/qa"),
			"depends_on":  strArr("前置切片编号"),
			"cp_refs":     strArr("覆盖的差距项编号"),
			"ac_refs":     strArr("覆盖的 AC 编号"),
			"verify_cmd":  str("验证命令"),
			"description": str("切片实现说明"),
		}, "code", "title"))}, "req_id", "tasks")},
		{Name: "work_item_action", Description: "统一工位动作：create / claim（领工位）/ link_commit（关联 commit 并自动物化实现回执）/ submit（提审）", InputSchema: obj(map[string]any{"action": strEnum("动作", "create", "claim", "link_commit", "submit"), "work_item_id": str("工位 ID"), "req_id": str("需求 ID 或编号"), "artifact_id": str("产物 ID"), "repo_id": str("仓库 ID"), "commit_sha": str("提交哈希"), "ac_refs": strArr("AC 编号列表"), "verify_passed": boolean("验证命令是否通过"), "note": str("说明")}, "action")},
		{Name: "review_submit", Description: "提交 block 级评审并联动 origin 流转（AI 账号硬禁止）", InputSchema: obj(map[string]any{"artifact_id": str("产物 ID"), "verdict": strEnum("结论", "approve", "request_changes", "reject"), "summary": str("评审摘要"), "comments": arrOf("块级评审意见", obj(map[string]any{"anchor": str("块锚点"), "comment": str("意见正文")}))}, "artifact_id", "verdict")},
		{Name: "gate_check", Description: "执行阶段门禁并返回 {passed, missing[], warnings[]}", InputSchema: obj(map[string]any{"req_id": str("需求 ID 或编号"), "stage": str("阶段名如 s1_clarify/s2_freeze/s3_design/s4_plan")}, "req_id", "stage")},
		{Name: "stage_advance", Description: "门禁驱动推进需求阶段或冻结基线（AI 账号禁止调用）", InputSchema: obj(map[string]any{"req_id": str("需求 ID 或编号"), "stage": str("目标阶段"), "changelog": str("冻结变更说明")}, "req_id", "stage")},
	}
}
