package mcpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ngq/admin-platform/internal/middleware"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/module/artifact"
	"github.com/ngq/admin-platform/internal/module/clarify"
	"github.com/ngq/admin-platform/internal/module/workspace"
	"github.com/ngq/admin-platform/internal/pkg/contenthash"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"github.com/ngq/admin-platform/internal/pkg/pat"
	gorp "github.com/ngq/gorp"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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

const currentSkillVersion = "2026.12-v3"

// Engine 实现 MCP Streamable HTTP JSON-RPC 2.0 协议分发与 24 个高内聚工具。
type Engine struct {
	data   *datainfra.Data
	wsSvc  *workspace.Service
	clSvc  *clarify.Service
	artSvc *artifact.Service
}

func NewEngine(data *datainfra.Data, wsSvc *workspace.Service, clSvc *clarify.Service, artSvc *artifact.Service) *Engine {
	return &Engine{data: data, wsSvc: wsSvc, clSvc: clSvc, artSvc: artSvc}
}

func newMCPID(prefix string) string {
	return prefix + "_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
}

// resolveReqID 支持传入规范 req_id（如 req_xxx）或需求编号 key（如 REQ-002），统一归一化为数据库主 ID。
func (e *Engine) resolveReqID(ctx context.Context, raw string) string {
	id := strings.TrimSpace(raw)
	if id == "" {
		return id
	}
	if e.clSvc != nil {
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
	}
	if e.data != nil {
		var r model.Req
		if err := e.data.DB(ctx).Where("id = ? AND archived_at IS NULL", id).First(&r).Error; err == nil {
			return r.ID
		}
		if err := e.data.DB(ctx).Where("LOWER(key) = LOWER(?) AND archived_at IS NULL", id).First(&r).Error; err == nil {
			return r.ID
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
	if strings.Contains(msg, `"role"`) {
		hints = append(hints, `请使用 "owner_role" 而非 "role"`)
	}
	if strings.Contains(msg, `"desc"`) {
		hints = append(hints, `impl_task_upsert 请使用 "description" 而非 "desc"`)
	}
	if strings.Contains(msg, `"fact"`) {
		hints = append(hints, `verification_upsert 请使用 "fact_needed" 而非 "fact"`)
	}
	if strings.Contains(msg, `"verification_id"`) {
		hints = append(hints, `verification_resolve 请使用 "item_id" 而非 "verification_id"`)
	}
	if strings.Contains(msg, `"source_id"`) {
		hints = append(hints, `source_coverage_upsert 请使用 "source_key" 而非 "source_id"`)
	}
	if strings.Contains(msg, `"risk"`) {
		hints = append(hints, `req_create 请使用 "risk_level"（light|standard|strict）而非 "risk"`)
	}
	if strings.Contains(msg, `"candidate_id"`) {
		hints = append(hints, `reaudit_merge 请使用 "candidate_ids" 字符串数组而非 "candidate_id"`)
	}
	if len(hints) > 0 {
		return fmt.Errorf("invalid payload (%s); 提示: %s", msg, strings.Join(hints, "; "))
	}
	return fmt.Errorf("invalid payload: %s", msg)
}

func normalizeRiskLevel(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return model.RiskStandard, nil
	}
	switch v {
	case model.RiskLight, model.RiskStandard, model.RiskStrict:
		return v, nil
	default:
		return "", fmt.Errorf("invalid risk_level %q: must be light | standard | strict", raw)
	}
}

func validateJSONStringArray(field string, raw json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return json.RawMessage(`[]`), nil
	}
	var arr []string
	if err := json.Unmarshal(trimmed, &arr); err != nil {
		return nil, fmt.Errorf("field %q must be a JSON string array: %v", field, err)
	}
	normalized, _ := json.Marshal(arr)
	return normalized, nil
}

func nextPrefixedCode(prefix string, existing map[string]bool) string {
	upperPrefix := strings.ToUpper(prefix)
	maxNum := 0
	for code := range existing {
		up := strings.ToUpper(strings.TrimSpace(code))
		if !strings.HasPrefix(up, upperPrefix) {
			continue
		}
		suffix := strings.TrimPrefix(up, upperPrefix)
		if n, err := strconv.Atoi(suffix); err == nil && n > maxNum {
			maxNum = n
		}
	}
	n := maxNum + 1
	for {
		candidate := fmt.Sprintf("%s%d", upperPrefix, n)
		if !existing[candidate] && !existing[strings.ToLower(candidate)] {
			return candidate
		}
		n++
	}
}

func truncateRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "…"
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
			RiskLevel   string `json:"risk_level"`
		}
		if err := decodeStrictJSON(rawArgs, &args); err != nil {
			return nil, err
		}
		riskLevel, err := normalizeRiskLevel(args.RiskLevel)
		if err != nil {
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
		if e.clSvc == nil {
			return nil, fmt.Errorf("clarify service not initialized")
		}
		reqObj, err := e.clSvc.CreateReq(ctx, wsID, args.Key, args.Title)
		if err != nil {
			return nil, err
		}
		reqObj.RiskLevel = riskLevel
		if e.data != nil {
			if err := e.data.DB(ctx).Model(&model.Req{}).
				Where("id = ?", reqObj.ID).
				Update("risk_level", riskLevel).Error; err != nil {
				return nil, fmt.Errorf("更新需求风险档位失败: %w", err)
			}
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
				var req *model.Req
				var err error
				if e.clSvc != nil {
					req, err = e.clSvc.GetReq(ctx, resolvedID)
				} else if e.data != nil {
					var r model.Req
					err = e.data.DB(ctx).Where("id = ? AND archived_at IS NULL", resolvedID).First(&r).Error
					if err == nil {
						req = &r
					}
				} else {
					err = fmt.Errorf("clarify service not initialized")
				}
				if err == nil && req != nil {
					if strings.TrimSpace(req.RiskLevel) == "" {
						req.RiskLevel = model.RiskStandard
					}
					ov := mcpReqOverview{Req: *req}
					if e.data != nil {
						if prev, perr := e.buildReauditPreview(ctx, resolvedID); perr == nil && prev != nil {
							ov.ReauditHint = prev.RecommendedHint
							ov.ReauditReasons = prev.TriggerReasons
						}
					}
					out["overview"] = ov
				} else {
					out["not_found"] = fmt.Sprintf("req %q not found; see available_reqs for valid req_id values", args.ReqID)
					if e.clSvc != nil {
						if reqs, lerr := e.clSvc.ListReqs(ctx, ""); lerr == nil {
							out["available_reqs"] = reqs
						}
					}
				}
			case "entries":
				if items, err := e.clSvc.ListEntryStates(ctx, resolvedID, "", "", ""); err == nil {
					dismissedMeta := e.loadDismissedReasons(ctx, items)
					enriched := make([]mcpEntryStateRow, 0, len(items))
					groups := make(map[string]map[string]int)
					for _, it := range items {
						row := mcpEntryStateRow{EntryStateRow: it}
						if it.State == "dismissed" {
							if meta, ok := dismissedMeta[it.EntryID]; ok {
								row.DismissedReason = meta.Reason
								row.DismissedEvidence = meta.Evidence
							}
						}
						enriched = append(enriched, row)

						gk := strings.TrimSpace(it.GroupKey)
						if gk == "" {
							gk = "general"
						}
						st, ok := groups[gk]
						if !ok {
							st = map[string]int{"total": 0, "open": 0, "clarified": 0, "stale": 0, "dismissed": 0}
							groups[gk] = st
						}
						st["total"]++
						switch it.State {
						case "clarified":
							st["clarified"]++
						case "stale", "reopened":
							st["stale"]++
						case "dismissed":
							st["dismissed"]++
						default:
							st["open"]++
						}
					}
					out["entries"] = enriched
					out["groups"] = groups
				}
			case "reaudit":
				if e.data != nil {
					if prev, err := e.buildReauditPreview(ctx, resolvedID); err == nil {
						out["reaudit"] = prev
					}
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
				if e.wsSvc != nil {
					if items, err := e.wsSvc.DriftStatus(ctx, resolvedID); err == nil {
						out["drift"] = items
					}
				}
			case "verifications":
				if e.data != nil {
					var items []model.VerificationItem
					if err := e.data.DB(ctx).
						Where("req_id = ?", resolvedID).
						Order("created_at ASC, code ASC").
						Find(&items).Error; err == nil {
						if items == nil {
							items = []model.VerificationItem{}
						}
						out["verifications"] = items
					}
				}
			case "source_coverage":
				if e.data != nil {
					var items []model.SourceCoverage
					if err := e.data.DB(ctx).
						Where("req_id = ?", resolvedID).
						Order("source_key ASC").
						Find(&items).Error; err == nil {
						if items == nil {
							items = []model.SourceCoverage{}
						}
						out["source_coverage"] = items
					}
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
		var args mcpClarifyUpsertArgs
		if err := decodeStrictJSON(rawArgs, &args); err != nil {
			return nil, err
		}
		resolvedReqID := e.resolveReqID(ctx, args.ReqID)
		idempKey := strings.TrimSpace(args.IdempotencyKey)
		if idempKey != "" && e.data != nil {
			if cached, found := e.loadIdempotencyReceipt(ctx, resolvedReqID, "clarify_upsert", idempKey); found {
				return cached, nil
			}
		}
		in := clarify.BatchUpsertInput{
			ReqID:        resolvedReqID,
			Groundings:   args.Groundings,
			ChangePoints: args.ChangePoints,
			Entries:      args.Entries,
			Questions:    args.Questions,
			Assumptions:  args.Assumptions,
			Decisions:    args.Decisions,
		}
		res, err := e.clSvc.BatchUpsert(ctx, in)
		if err != nil {
			return nil, err
		}
		if idempKey != "" && e.data != nil {
			e.saveIdempotencyReceipt(ctx, resolvedReqID, "clarify_upsert", idempKey, res, actorID)
		}
		return res, nil

	case "resolve_add":
		var in clarify.ResolveInput
		if err := json.Unmarshal(rawArgs, &in); err != nil {
			return nil, err
		}
		action := strings.ToLower(strings.TrimSpace(in.Action))
		if action == "comment" {
			if !id.EffectiveScopes.Comment {
				return nil, scopeDeniedErr("comment", id.EffectiveScopes, "")
			}
		} else if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		in.ActorID = actorID
		in.ActorRole = actorRole
		if action == "dismissed" {
			return e.handleResolveDismissed(ctx, in)
		}
		return e.clSvc.ResolveAdd(ctx, in)

	case "reaudit_preview":
		if !id.EffectiveScopes.Read {
			return nil, scopeDeniedErr("read", id.EffectiveScopes, "")
		}
		return e.handleReauditPreview(ctx, rawArgs)

	case "reaudit_save":
		if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		return e.handleReauditSave(ctx, rawArgs, actorID, id.ActorKind)

	case "reaudit_merge":
		if isAIActor(id, actorRole) {
			return nil, fmt.Errorf("AI 角色禁止直接合并复审候选，请由产品/负责人在 DevHub Web 端「复审差异」勾选确认合并")
		}
		if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		return e.handleReauditMerge(ctx, rawArgs, actorID, actorRole)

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
		return e.handleImplTaskUpsert(ctx, rawArgs)

	case "verification_upsert":
		if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		return e.handleVerificationUpsert(ctx, rawArgs, actorID)

	case "verification_resolve":
		if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		return e.handleVerificationResolve(ctx, rawArgs, actorID)

	case "source_coverage_upsert":
		if !id.EffectiveScopes.Write {
			return nil, scopeDeniedErr("write", id.EffectiveScopes, "")
		}
		return e.handleSourceCoverageUpsert(ctx, rawArgs)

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
		"req_id":          str("需求 ID 或需求编号（如 req_xxx 或 REQ-002）"),
		"idempotency_key": str("可选幂等键（同需求相同 idempotency_key 重复调用将直接返回首次写入回执，防止重试重复建单）"),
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
		{Name: "req_create", Description: "在工作区新建需求（支持 risk_level 门禁档位，可选同时写入初始 PRD 原文至 req_spec #raw_prd 块）", InputSchema: obj(map[string]any{
			"workspace_id": str("可选工作区 ID（省略时自动使用首个工作区）"),
			"key":          str("需求编号（如 REQ-003）"),
			"title":        str("需求标题"),
			"prd_md":       str("可选初始 PRD Markdown 正文"),
			"risk_level":   strEnum("可选需求风险档位（默认 standard）", model.RiskLight, model.RiskStandard, model.RiskStrict),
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
		{Name: "req_inspect", Description: "统一查询需求状态视图（支持传 req_id 或编号如 REQ-002；overview 含 risk_level 与 reaudit_hint；entries 含 dismissed 条目及撤回理由；支持 reaudit/verifications/source_coverage 等视图与 groups 分组统计）", InputSchema: obj(map[string]any{"req_id": str("需求 ID 或编号如 REQ-002"), "views": strArr("视图列表：overview/entries/reaudit/change_points/assumptions/decisions/drift/verifications/source_coverage/impl_tasks/cp_coverage/ac_coverage/code_reviews")}, "req_id")},
		{Name: "artifact_read", Description: "读取产物列表或按 anchors 选择性读取产物块", InputSchema: obj(map[string]any{"req_id": str("需求 ID 或编号"), "artifact_id": str("产物 ID"), "kind": str("产物类型如 req_spec"), "anchors": strArr("可选块锚点列表如 raw_prd")})},
		{Name: "clarify_upsert", Description: "批量写入接地、差距表、分组分级条目、问题、假设与决策台账（严格校验字段名与必填项，支持 idempotency_key 幂等回执，禁止未知字段静默忽略）", InputSchema: clarifyUpsertSchema},
		{Name: "resolve_add", Description: "提交三段式澄清结论、追问评论、已答复、撤回留痕或已合入基线回执（resolved|reopened|ack_reply|comment|applied|dismissed）", InputSchema: obj(map[string]any{"entry_id": str("条目 ID"), "action": strEnum("操作类型", "resolved", "reopened", "ack_reply", "comment", "applied", "dismissed"), "conclusion": str("结论、评论或撤回理由正文（dismissed 时 conclusion 或 evidence 至少填一项）"), "evidence": str("可选取证依据或撤回依据"), "base_rev": integer("基线版本号"), "base_hash": str("条目内容哈希"), "resolution_id": str("applied 回执绑定最新澄清 ID")}, "entry_id")},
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
		{Name: "verification_upsert", Description: "批量创建或更新待核实事项（dh_verification_item，独立于产品业务问答；支持 REQ-xxx 编号，省略 code 时自动生成 V1/V2…，严格拒绝未知字段）", InputSchema: obj(map[string]any{
			"req_id": str("需求 ID 或编号（如 req_xxx 或 REQ-002）"),
			"items": arrOf("待核实事项列表", obj(map[string]any{
				"id":                str("可选主键 ID（省略时按 req_id + code 幂等更新）"),
				"code":              str("可选编号如 V1（省略时按需求自动顺序生成 V1、V2…）"),
				"cp_id":             str("可选关联的差距项 ID 或编号（如 CP-01）"),
				"fact_needed":       str("需要核实的事实描述（必填）"),
				"required_material": str("需要查证的资料、环境或数据口径说明"),
				"owner_role":        strEnum("核实责任角色（默认 dev）", "dev", "product", "qa", "ops"),
				"due_stage":         strEnum("截止门禁阶段（默认 s2_freeze）", model.StageClarify, model.StageFreeze, model.StageDesign, model.StagePlan),
				"impact":            str("未核实或与预期不符时的影响范围"),
				"status":            strEnum("状态（默认 open）", model.VerifyOpen, model.VerifyVerified, model.VerifyEscalated, model.VerifyNotApplicable, model.VerifyStale),
				"result":            str("核实结论"),
				"evidence":          str("取证依据（命令输出、SQL/日志结果或代码路径）"),
			}, "fact_needed")),
		}, "req_id", "items")},
		{Name: "verification_resolve", Description: "核实闭环或将待核实事项升级为产品澄清条目（action=verified|not_applicable|stale|open|escalate；严格拒绝未知字段）", InputSchema: obj(map[string]any{
			"item_id":   str("待核实事项 ID（必填）"),
			"action":    strEnum("处理动作（必填）", model.VerifyVerified, model.VerifyNotApplicable, model.VerifyStale, model.VerifyOpen, "escalate"),
			"result":    str("核实结论（action=verified 时建议必填）"),
			"evidence":  str("取证依据"),
			"group_key": str("action=escalate 时可选：新建澄清条目的业务模块分组键（2-6 字中文模块名）"),
			"severity":  strEnum("action=escalate 时可选：新建澄清条目的严重度（默认 high）", "blocking", "high", "medium", "low"),
			"title":     str("action=escalate 时可选：新建澄清条目标题（省略时由 fact_needed 自动生成）"),
			"body_md":   str("action=escalate 时可选：新建澄清条目 Markdown 正文（省略时自动汇总核实背景与结论）"),
		}, "item_id", "action")},
		{Name: "source_coverage_upsert", Description: "批量登记需求来源段落、表格、图示与附件的覆盖状态（dh_source_coverage，支持 REQ-xxx 编号，严格拒绝未知字段）", InputSchema: obj(map[string]any{
			"req_id": str("需求 ID 或编号（如 req_xxx 或 REQ-002）"),
			"items": arrOf("来源覆盖登记列表", obj(map[string]any{
				"source_key":  str("来源唯一标识（如 PRD§3.2 或 attachment:fee_table.xlsx，必填）"),
				"source_kind": strEnum("来源类型（默认 section）", "section", "attachment", "diagram", "table"),
				"status":      strEnum("覆盖状态（必填）", model.CoverageLinked, model.CoverageBackground, model.CoverageDuplicate, model.CoverageExcluded, model.CoverageUnreadable, model.CoverageUnchecked),
				"cp_refs":     strArr("关联的差距项编号列表（如 [\"CP-01\"]）"),
				"note":        str("补充说明（如不可读原因、背景材料或排除理由）"),
			}, "source_key", "status")),
		}, "req_id", "items")},
		{Name: "impl_task_upsert", Description: "批量写入实施计划垂直切片任务并自动执行 Kahn 环检测（严格拒绝未知字段）", InputSchema: obj(map[string]any{
			"req_id":      str("需求 ID 或编号"),
			"artifact_id": str("可选 impl_plan ID"),
			"tasks": arrOf("垂直切片任务数组", obj(map[string]any{
				"id":              str("可选任务 ID"),
				"code":            str("切片编号如 t_01"),
				"seq":             integer("执行序号（省略时按数组顺序从 1 自动编号）"),
				"title":           str("切片标题（必填）"),
				"slice_type":      strEnum("切片类型（默认 vertical）", "vertical", "horizontal"),
				"owner_role":      str("归属角色如 dev/frontend/qa"),
				"description":     str("切片实现说明"),
				"ac_refs":         strArr("覆盖的 AC 编号列表"),
				"cp_refs":         strArr("覆盖的差距项编号或 ID 列表"),
				"symbol_refs":     strArr("关联代码符号坐标列表"),
				"depends_on":      strArr("前置切片编号或 ID 列表"),
				"verify_cmd":      str("验证命令或人工验收步骤"),
				"freedom":         strEnum("实现自由度约束（默认 constrained）", "free", "constrained"),
				"forbidden_paths": strArr("禁止修改的路径列表"),
				"state":           strEnum("可选任务状态（默认 planned）", "planned", "claimed", "done", "verified"),
			}, "title")),
		}, "req_id", "tasks")},
		{Name: "work_item_action", Description: "统一工位动作：create / claim（领工位）/ link_commit（关联 commit 并自动物化实现回执）/ submit（提审）", InputSchema: obj(map[string]any{"action": strEnum("动作", "create", "claim", "link_commit", "submit"), "work_item_id": str("工位 ID"), "req_id": str("需求 ID 或编号"), "artifact_id": str("产物 ID"), "repo_id": str("仓库 ID"), "commit_sha": str("提交哈希"), "ac_refs": strArr("AC 编号列表"), "verify_passed": boolean("验证命令是否通过"), "note": str("说明")}, "action")},
		{Name: "review_submit", Description: "提交 block 级评审并联动 origin 流转（AI 账号硬禁止）", InputSchema: obj(map[string]any{"artifact_id": str("产物 ID"), "verdict": strEnum("结论", "approve", "request_changes", "reject"), "summary": str("评审摘要"), "comments": arrOf("块级评审意见", obj(map[string]any{"anchor": str("块锚点"), "comment": str("意见正文")}))}, "artifact_id", "verdict")},
		{Name: "reaudit_preview", Description: "只读检测单需求复审基线（prd_hash/skill_version/code_commit）、已接地代码漂移与触发原因，返回最新复审批次、建议提示与现有资产计数（支持 REQ-xxx）", InputSchema: obj(map[string]any{
			"req_id": str("需求 ID 或编号（如 req_xxx 或 REQ-002）"),
		}, "req_id")},
		{Name: "reaudit_save", Description: "保存增量复审批次与多成果差异候选（dh_review_batch + dh_review_candidate，AI 与人工均可用；支持 (req_id, idempotency_key) 幂等重放；严格拒绝未知字段）", InputSchema: obj(map[string]any{
			"req_id":            str("需求 ID 或编号（如 req_xxx 或 REQ-002）"),
			"idempotency_key":   str("可选幂等键（同需求相同键重复调用直接返回已存批次，idempotent_replay=true）"),
			"trigger_reasons":   strArr("可选触发原因列表（如 prd_changed/skill_upgraded/code_drift/no_baseline；省略时自动计算）"),
			"prd_hash":          str("可选 PRD 基线哈希（省略时自动计算）"),
			"skill_version":     str("可选规则版本号（省略时默认 2026.12-v3）"),
			"code_commit":       str("可选代码基线 commit（省略时自动取接地或绑定仓库 HEAD）"),
			"unchecked_sources": strArr("不可读或未核查来源列表（禁止因未读来源而推荐 dismiss）"),
			"candidates": arrOf("多成果统一复审差异候选列表", obj(map[string]any{
				"target_type":     strEnum("目标成果类型（必填）", model.CandidateTargetEntry, model.CandidateTargetVerification, model.CandidateTargetSourceCoverage, model.CandidateTargetChangePoint, model.CandidateTargetAcceptance, model.CandidateTargetAssumption),
				"action":          strEnum("互斥复审动作（必填）", model.CandidateActionKeep, model.CandidateActionRevise, model.CandidateActionDismiss, model.CandidateActionReviewNeeded, model.CandidateActionAdd),
				"target_id":       str("可选已有目标主键 ID（add 时留空）"),
				"target_code":     str("可选已有或拟分配目标编号/锚点（如 C-01 / V1 / CP-01 / ac.1）"),
				"expect_rev":      integer("可选期望乐观锁版本号（entry/acceptance 修订或撤回时建议填写）"),
				"title":           str("候选摘要标题（必填）"),
				"evidence":        str("一手依据（原文行号、源码路径或已确认结论）"),
				"reason":          str("动作判定理由"),
				"before_snapshot": map[string]any{"type": "object", "description": "可选原记录快照 JSON（省略时服务端自动从 DB 填充）"},
				"after_payload":   map[string]any{"type": "object", "description": "拟新增或修订的目标结构化负载 JSON"},
				"owner_role":      str("归属角色（默认 product）"),
				"due_stage":       str("截止阶段（默认 s2_freeze）"),
				"impact_summary":  str("影响范围摘要"),
			}, "target_type", "action", "title")),
		}, "req_id", "candidates")},
		{Name: "reaudit_merge", Description: "勾选合并复审批次中的候选条目（AI 角色硬禁止，仅允许人工确认合并；内置冻结保护、expect_rev 乐观锁、复审后新答复冲突检测与幂等回执）", InputSchema: obj(map[string]any{
			"batch_id":        str("复审批次 ID（必填）"),
			"candidate_ids":   strArr("勾选要合并的候选条目 ID 列表（必填且非空）"),
			"idempotency_key": str("可选幂等键（写入 dh_idempotency_receipt 防重复合并）"),
		}, "batch_id", "candidate_ids")},
		{Name: "gate_check", Description: "执行阶段门禁并返回 {passed, missing[], warnings[]}", InputSchema: obj(map[string]any{"req_id": str("需求 ID 或编号"), "stage": str("阶段名如 s1_clarify/s2_freeze/s3_design/s4_plan")}, "req_id", "stage")},
		{Name: "stage_advance", Description: "门禁驱动推进需求阶段或冻结基线（AI 账号禁止调用）", InputSchema: obj(map[string]any{"req_id": str("需求 ID 或编号"), "stage": str("目标阶段"), "changelog": str("冻结变更说明")}, "req_id", "stage")},
	}
}

type implTaskUpsertItem struct {
	ID             string          `json:"id,omitempty"`
	Code           string          `json:"code,omitempty"`
	Seq            int             `json:"seq,omitempty"`
	Title          string          `json:"title"`
	SliceType      string          `json:"slice_type,omitempty"`
	OwnerRole      string          `json:"owner_role,omitempty"`
	Description    string          `json:"description,omitempty"`
	ACRefs         json.RawMessage `json:"ac_refs,omitempty"`
	CPRefs         json.RawMessage `json:"cp_refs,omitempty"`
	SymbolRefs     json.RawMessage `json:"symbol_refs,omitempty"`
	DependsOn      json.RawMessage `json:"depends_on,omitempty"`
	VerifyCmd      string          `json:"verify_cmd,omitempty"`
	Freedom        string          `json:"freedom,omitempty"`
	ForbiddenPaths json.RawMessage `json:"forbidden_paths,omitempty"`
	State          string          `json:"state,omitempty"`
}

type implTaskOut struct {
	ID             string          `json:"id"`
	ArtifactID     string          `json:"artifact_id"`
	ReqID          string          `json:"req_id"`
	Code           string          `json:"code,omitempty"`
	Seq            int             `json:"seq"`
	Title          string          `json:"title"`
	SliceType      string          `json:"slice_type"`
	OwnerRole      string          `json:"owner_role,omitempty"`
	Description    string          `json:"description,omitempty"`
	ACRefs         json.RawMessage `json:"ac_refs"`
	CPRefs         json.RawMessage `json:"cp_refs"`
	SymbolRefs     json.RawMessage `json:"symbol_refs"`
	DependsOn      json.RawMessage `json:"depends_on"`
	VerifyCmd      string          `json:"verify_cmd"`
	Freedom        string          `json:"freedom"`
	ForbiddenPaths json.RawMessage `json:"forbidden_paths"`
	State          string          `json:"state"`
	CreatedAt      time.Time       `json:"created_at"`
}

func (e *Engine) handleImplTaskUpsert(ctx context.Context, rawArgs json.RawMessage) (any, error) {
	var args struct {
		ReqID      string               `json:"req_id"`
		ArtifactID string               `json:"artifact_id,omitempty"`
		Tasks      []implTaskUpsertItem `json:"tasks"`
	}
	if err := decodeStrictJSON(rawArgs, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.ReqID) == "" {
		return nil, fmt.Errorf("req_id 不能为空")
	}
	if len(args.Tasks) == 0 {
		return nil, fmt.Errorf("tasks 不能为空")
	}
	artTasks := make([]artifact.ImplTask, 0, len(args.Tasks))
	for i, t := range args.Tasks {
		title := strings.TrimSpace(t.Title)
		if title == "" {
			return nil, fmt.Errorf("tasks[%d].title 不能为空", i)
		}
		sliceType := strings.ToLower(strings.TrimSpace(t.SliceType))
		if sliceType != "" && sliceType != "vertical" && sliceType != "horizontal" {
			return nil, fmt.Errorf("tasks[%d].slice_type 必须为 vertical | horizontal（当前为 %q）", i, t.SliceType)
		}
		freedom := strings.ToLower(strings.TrimSpace(t.Freedom))
		if freedom != "" && freedom != "free" && freedom != "constrained" {
			return nil, fmt.Errorf("tasks[%d].freedom 必须为 free | constrained（当前为 %q）", i, t.Freedom)
		}
		state := strings.ToLower(strings.TrimSpace(t.State))
		if state != "" && state != "planned" && state != "claimed" && state != "done" && state != "verified" {
			return nil, fmt.Errorf("tasks[%d].state 必须为 planned | claimed | done | verified（当前为 %q）", i, t.State)
		}
		acRefs, err := validateJSONStringArray("ac_refs", t.ACRefs)
		if err != nil {
			return nil, fmt.Errorf("tasks[%d]: %w", i, err)
		}
		cpRefs, err := validateJSONStringArray("cp_refs", t.CPRefs)
		if err != nil {
			return nil, fmt.Errorf("tasks[%d]: %w", i, err)
		}
		symbolRefs, err := validateJSONStringArray("symbol_refs", t.SymbolRefs)
		if err != nil {
			return nil, fmt.Errorf("tasks[%d]: %w", i, err)
		}
		dependsOn, err := validateJSONStringArray("depends_on", t.DependsOn)
		if err != nil {
			return nil, fmt.Errorf("tasks[%d]: %w", i, err)
		}
		forbiddenPaths, err := validateJSONStringArray("forbidden_paths", t.ForbiddenPaths)
		if err != nil {
			return nil, fmt.Errorf("tasks[%d]: %w", i, err)
		}
		seq := t.Seq
		if seq <= 0 {
			seq = i + 1
		}
		artTasks = append(artTasks, artifact.ImplTask{
			ID:             strings.TrimSpace(t.ID),
			Code:           strings.TrimSpace(t.Code),
			Seq:            seq,
			Title:          title,
			SliceType:      sliceType,
			OwnerRole:      strings.TrimSpace(t.OwnerRole),
			Description:    strings.TrimSpace(t.Description),
			ACRefs:         acRefs,
			CPRefs:         cpRefs,
			SymbolRefs:     symbolRefs,
			DependsOn:      dependsOn,
			VerifyCmd:      strings.TrimSpace(t.VerifyCmd),
			Freedom:        freedom,
			ForbiddenPaths: forbiddenPaths,
			State:          state,
		})
	}
	if e.artSvc == nil {
		return nil, fmt.Errorf("artifact service not initialized")
	}
	resolvedReqID := e.resolveReqID(ctx, args.ReqID)
	saved, err := e.artSvc.UpsertImplTasks(ctx, resolvedReqID, strings.TrimSpace(args.ArtifactID), artTasks)
	if err != nil {
		return nil, err
	}
	out := make([]implTaskOut, 0, len(saved))
	for _, st := range saved {
		out = append(out, implTaskOut{
			ID:             st.ID,
			ArtifactID:     st.ArtifactID,
			ReqID:          st.ReqID,
			Code:           st.Code,
			Seq:            st.Seq,
			Title:          st.Title,
			SliceType:      st.SliceType,
			OwnerRole:      st.OwnerRole,
			Description:    st.Description,
			ACRefs:         st.ACRefs,
			CPRefs:         st.CPRefs,
			SymbolRefs:     st.SymbolRefs,
			DependsOn:      st.DependsOn,
			VerifyCmd:      st.VerifyCmd,
			Freedom:        st.Freedom,
			ForbiddenPaths: st.ForbiddenPaths,
			State:          st.State,
			CreatedAt:      st.CreatedAt,
		})
	}
	return out, nil
}

type mcpBatchItemResult struct {
	Target    string `json:"target"`
	OK        bool   `json:"ok"`
	ID        string `json:"id,omitempty"`
	Code      string `json:"code,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`
	Message   string `json:"message,omitempty"`
}

func (e *Engine) handleVerificationUpsert(ctx context.Context, rawArgs json.RawMessage, actorID string) (any, error) {
	var args struct {
		ReqID string `json:"req_id"`
		Items []struct {
			ID               string `json:"id,omitempty"`
			Code             string `json:"code,omitempty"`
			CPID             string `json:"cp_id,omitempty"`
			FactNeeded       string `json:"fact_needed"`
			RequiredMaterial string `json:"required_material,omitempty"`
			OwnerRole        string `json:"owner_role,omitempty"`
			DueStage         string `json:"due_stage,omitempty"`
			Impact           string `json:"impact,omitempty"`
			Status           string `json:"status,omitempty"`
			Result           string `json:"result,omitempty"`
			Evidence         string `json:"evidence,omitempty"`
		} `json:"items"`
	}
	if err := decodeStrictJSON(rawArgs, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.ReqID) == "" {
		return nil, fmt.Errorf("req_id 不能为空")
	}
	if len(args.Items) == 0 {
		return nil, fmt.Errorf("items 不能为空")
	}
	if e.data == nil {
		return nil, fmt.Errorf("database not initialized")
	}
	reqID := e.resolveReqID(ctx, args.ReqID)
	db := e.data.DB(ctx)
	var reqObj model.Req
	if err := db.Where("id = ? AND archived_at IS NULL", reqID).First(&reqObj).Error; err != nil {
		return nil, fmt.Errorf("需求 %q 不存在", args.ReqID)
	}

	var existingCodes []string
	if err := db.Model(&model.VerificationItem{}).Where("req_id = ?", reqID).Pluck("code", &existingCodes).Error; err != nil {
		return nil, fmt.Errorf("查询已有待核实编号失败: %w", err)
	}
	usedCodes := make(map[string]bool, len(existingCodes)+len(args.Items))
	for _, c := range existingCodes {
		usedCodes[strings.TrimSpace(c)] = true
	}

	okCount := 0
	failedCount := 0
	results := make([]mcpBatchItemResult, 0, len(args.Items))
	savedItems := make([]model.VerificationItem, 0, len(args.Items))
	now := time.Now().UTC()

	for i, it := range args.Items {
		itemID := strings.TrimSpace(it.ID)
		code := strings.TrimSpace(it.Code)
		factNeeded := strings.TrimSpace(it.FactNeeded)
		target := fmt.Sprintf("verification[%d]", i)
		if code != "" {
			target = "verification:" + code
		} else if itemID != "" {
			target = "verification:" + itemID
		}

		if factNeeded == "" {
			failedCount++
			results = append(results, mcpBatchItemResult{Target: target, OK: false, ErrorCode: "INVALID_ARGUMENT", Message: "fact_needed 不能为空"})
			continue
		}
		ownerRole := strings.ToLower(strings.TrimSpace(it.OwnerRole))
		if ownerRole == "" {
			ownerRole = "dev"
		}
		switch ownerRole {
		case "dev", "product", "qa", "ops":
		default:
			failedCount++
			results = append(results, mcpBatchItemResult{Target: target, OK: false, ErrorCode: "INVALID_ARGUMENT", Message: fmt.Sprintf("owner_role 必须为 dev|product|qa|ops（当前为 %q）", it.OwnerRole)})
			continue
		}
		dueStage := strings.ToLower(strings.TrimSpace(it.DueStage))
		if dueStage == "" {
			dueStage = model.StageFreeze
		}
		switch dueStage {
		case model.StageClarify, model.StageFreeze, model.StageDesign, model.StagePlan:
		default:
			failedCount++
			results = append(results, mcpBatchItemResult{Target: target, OK: false, ErrorCode: "INVALID_ARGUMENT", Message: fmt.Sprintf("due_stage 必须为 s1_clarify|s2_freeze|s3_design|s4_plan（当前为 %q）", it.DueStage)})
			continue
		}
		status := strings.ToLower(strings.TrimSpace(it.Status))
		if status == "" {
			status = model.VerifyOpen
		}
		switch status {
		case model.VerifyOpen, model.VerifyVerified, model.VerifyEscalated, model.VerifyNotApplicable, model.VerifyStale:
		default:
			failedCount++
			results = append(results, mcpBatchItemResult{Target: target, OK: false, ErrorCode: "INVALID_ARGUMENT", Message: fmt.Sprintf("status 必须为 open|verified|escalated|not_applicable|stale（当前为 %q）", it.Status)})
			continue
		}

		var existing model.VerificationItem
		found := false
		if itemID != "" {
			if err := db.Where("id = ? AND req_id = ?", itemID, reqID).First(&existing).Error; err == nil {
				found = true
			}
		} else if code != "" {
			if err := db.Where("req_id = ? AND code = ?", reqID, code).First(&existing).Error; err == nil {
				found = true
			}
		}

		if found {
			if code != "" {
				existing.Code = code
			}
			existing.CPID = strings.TrimSpace(it.CPID)
			existing.FactNeeded = factNeeded
			existing.RequiredMaterial = strings.TrimSpace(it.RequiredMaterial)
			existing.OwnerRole = ownerRole
			existing.DueStage = dueStage
			existing.Impact = strings.TrimSpace(it.Impact)
			existing.Status = status
			existing.Result = strings.TrimSpace(it.Result)
			existing.Evidence = strings.TrimSpace(it.Evidence)
			if status == model.VerifyVerified && existing.VerifiedAt == nil {
				existing.VerifiedBy = actorID
				t := now
				existing.VerifiedAt = &t
			}
			existing.UpdatedAt = now
			if err := db.Save(&existing).Error; err != nil {
				failedCount++
				results = append(results, mcpBatchItemResult{Target: "verification:" + existing.Code, OK: false, ErrorCode: "UPSERT_FAILED", Message: err.Error()})
				continue
			}
			usedCodes[existing.Code] = true
			okCount++
			savedItems = append(savedItems, existing)
			results = append(results, mcpBatchItemResult{Target: "verification:" + existing.Code, OK: true, ID: existing.ID, Code: existing.Code})
			continue
		}

		if code == "" {
			code = nextPrefixedCode("V", usedCodes)
		}
		rec := model.VerificationItem{
			ID:               itemID,
			ReqID:            reqID,
			Code:             code,
			CPID:             strings.TrimSpace(it.CPID),
			FactNeeded:       factNeeded,
			RequiredMaterial: strings.TrimSpace(it.RequiredMaterial),
			OwnerRole:        ownerRole,
			DueStage:         dueStage,
			Impact:           strings.TrimSpace(it.Impact),
			Status:           status,
			Result:           strings.TrimSpace(it.Result),
			Evidence:         strings.TrimSpace(it.Evidence),
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		if rec.ID == "" {
			rec.ID = newMCPID("ver")
		}
		if status == model.VerifyVerified {
			rec.VerifiedBy = actorID
			t := now
			rec.VerifiedAt = &t
		}
		if err := db.Create(&rec).Error; err != nil {
			failedCount++
			results = append(results, mcpBatchItemResult{Target: "verification:" + rec.Code, OK: false, ErrorCode: "UPSERT_FAILED", Message: err.Error()})
			continue
		}
		usedCodes[rec.Code] = true
		okCount++
		savedItems = append(savedItems, rec)
		results = append(results, mcpBatchItemResult{Target: "verification:" + rec.Code, OK: true, ID: rec.ID, Code: rec.Code})
	}

	return map[string]any{
		"req_id":       reqID,
		"ok_count":     okCount,
		"failed_count": failedCount,
		"results":      results,
		"items":        savedItems,
	}, nil
}

func (e *Engine) handleVerificationResolve(ctx context.Context, rawArgs json.RawMessage, actorID string) (any, error) {
	var args struct {
		ItemID   string `json:"item_id"`
		Action   string `json:"action"`
		Result   string `json:"result,omitempty"`
		Evidence string `json:"evidence,omitempty"`
		GroupKey string `json:"group_key,omitempty"`
		Severity string `json:"severity,omitempty"`
		Title    string `json:"title,omitempty"`
		BodyMD   string `json:"body_md,omitempty"`
	}
	if err := decodeStrictJSON(rawArgs, &args); err != nil {
		return nil, err
	}
	itemID := strings.TrimSpace(args.ItemID)
	if itemID == "" {
		return nil, fmt.Errorf("item_id 不能为空")
	}
	action := strings.ToLower(strings.TrimSpace(args.Action))
	switch action {
	case model.VerifyVerified, model.VerifyNotApplicable, model.VerifyStale, model.VerifyOpen, "escalate":
	default:
		return nil, fmt.Errorf("invalid action %q: must be verified | not_applicable | stale | open | escalate", args.Action)
	}
	if e.data == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	db := e.data.DB(ctx)
	now := time.Now().UTC()

	if action == "escalate" {
		severity := strings.ToLower(strings.TrimSpace(args.Severity))
		if severity == "" {
			severity = "high"
		}
		switch severity {
		case "blocking", "high", "medium", "low":
		default:
			return nil, fmt.Errorf("invalid severity %q: must be blocking | high | medium | low", args.Severity)
		}

		var updatedItem model.VerificationItem
		var createdEntry model.Entry
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("id = ?", itemID).First(&updatedItem).Error; err != nil {
				return fmt.Errorf("待核实事项 %q 不存在", itemID)
			}
			if updatedItem.Status == model.VerifyEscalated {
				return fmt.Errorf("待核实事项 %s 已升级为产品澄清条目（entry_id=%s），禁止重复升级", updatedItem.Code, updatedItem.LinkedEntryID)
			}

			var entryCodes []string
			if err := tx.Model(&model.Entry{}).Where("req_id = ?", updatedItem.ReqID).Pluck("code", &entryCodes).Error; err != nil {
				return err
			}
			used := make(map[string]bool, len(entryCodes))
			for _, c := range entryCodes {
				used[strings.TrimSpace(c)] = true
			}
			entryCode := nextPrefixedCode("VE", used)

			groupKey := strings.TrimSpace(args.GroupKey)
			if groupKey == "" {
				groupKey = "核实转待决"
			}
			title := strings.TrimSpace(args.Title)
			if title == "" {
				title = truncateRunes(updatedItem.FactNeeded, 48)
			}
			resText := strings.TrimSpace(args.Result)
			if resText == "" {
				resText = updatedItem.Result
			}
			evText := strings.TrimSpace(args.Evidence)
			if evText == "" {
				evText = updatedItem.Evidence
			}
			bodyMD := strings.TrimSpace(args.BodyMD)
			if bodyMD == "" {
				var sb strings.Builder
				fmt.Fprintf(&sb, "**来源待核实事项**：`%s`\n\n**待核实事实**：%s", updatedItem.Code, updatedItem.FactNeeded)
				if updatedItem.Impact != "" {
					fmt.Fprintf(&sb, "\n\n**影响范围**：%s", updatedItem.Impact)
				}
				if resText != "" {
					fmt.Fprintf(&sb, "\n\n**核实发现**：%s", resText)
				}
				if evText != "" {
					fmt.Fprintf(&sb, "\n\n**取证依据**：%s", evText)
				}
				sb.WriteString("\n\n**待产品确认**：请基于上述核实事实明确业务预期规则。")
				bodyMD = sb.String()
			}

			createdEntry = model.Entry{
				ID:          newMCPID("ent"),
				ReqID:       updatedItem.ReqID,
				Code:        entryCode,
				GroupKey:    groupKey,
				Severity:    severity,
				Title:       title,
				Kind:        "requirement",
				BodyMD:      bodyMD,
				ContentHash: contenthash.DigestMarkdown(title + "\n" + severity + "\n" + bodyMD),
				SortOrder:   0,
				Rev:         1,
				UpdatedAt:   now,
			}
			if err := tx.Create(&createdEntry).Error; err != nil {
				return fmt.Errorf("创建澄清条目失败: %w", err)
			}

			updatedItem.Status = model.VerifyEscalated
			updatedItem.LinkedEntryID = createdEntry.ID
			if strings.TrimSpace(args.Result) != "" {
				updatedItem.Result = strings.TrimSpace(args.Result)
			}
			if strings.TrimSpace(args.Evidence) != "" {
				updatedItem.Evidence = strings.TrimSpace(args.Evidence)
			}
			updatedItem.VerifiedBy = actorID
			t := now
			updatedItem.VerifiedAt = &t
			updatedItem.UpdatedAt = now
			if err := tx.Save(&updatedItem).Error; err != nil {
				return fmt.Errorf("更新待核实事项失败: %w", err)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"verification": updatedItem,
			"entry":        createdEntry,
		}, nil
	}

	var item model.VerificationItem
	if err := db.Where("id = ?", itemID).First(&item).Error; err != nil {
		return nil, fmt.Errorf("待核实事项 %q 不存在", itemID)
	}
	item.Status = action
	if strings.TrimSpace(args.Result) != "" {
		item.Result = strings.TrimSpace(args.Result)
	}
	if strings.TrimSpace(args.Evidence) != "" {
		item.Evidence = strings.TrimSpace(args.Evidence)
	}
	item.VerifiedBy = actorID
	if action == model.VerifyOpen {
		item.VerifiedAt = nil
	} else {
		t := now
		item.VerifiedAt = &t
	}
	item.UpdatedAt = now
	if err := db.Save(&item).Error; err != nil {
		return nil, fmt.Errorf("更新待核实事项失败: %w", err)
	}
	return map[string]any{"verification": item}, nil
}

func (e *Engine) handleSourceCoverageUpsert(ctx context.Context, rawArgs json.RawMessage) (any, error) {
	var args struct {
		ReqID string `json:"req_id"`
		Items []struct {
			SourceKey  string   `json:"source_key"`
			SourceKind string   `json:"source_kind,omitempty"`
			Status     string   `json:"status"`
			CPRefs     []string `json:"cp_refs,omitempty"`
			Note       string   `json:"note,omitempty"`
		} `json:"items"`
	}
	if err := decodeStrictJSON(rawArgs, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.ReqID) == "" {
		return nil, fmt.Errorf("req_id 不能为空")
	}
	if len(args.Items) == 0 {
		return nil, fmt.Errorf("items 不能为空")
	}
	if e.data == nil {
		return nil, fmt.Errorf("database not initialized")
	}
	reqID := e.resolveReqID(ctx, args.ReqID)
	db := e.data.DB(ctx)
	var reqObj model.Req
	if err := db.Where("id = ? AND archived_at IS NULL", reqID).First(&reqObj).Error; err != nil {
		return nil, fmt.Errorf("需求 %q 不存在", args.ReqID)
	}

	okCount := 0
	failedCount := 0
	results := make([]mcpBatchItemResult, 0, len(args.Items))
	savedItems := make([]model.SourceCoverage, 0, len(args.Items))
	now := time.Now().UTC()

	for i, it := range args.Items {
		sourceKey := strings.TrimSpace(it.SourceKey)
		target := fmt.Sprintf("source_coverage[%d]", i)
		if sourceKey != "" {
			target = "source_coverage:" + sourceKey
		}
		if sourceKey == "" {
			failedCount++
			results = append(results, mcpBatchItemResult{Target: target, OK: false, ErrorCode: "INVALID_ARGUMENT", Message: "source_key 不能为空"})
			continue
		}
		sourceKind := strings.ToLower(strings.TrimSpace(it.SourceKind))
		if sourceKind == "" {
			sourceKind = "section"
		}
		switch sourceKind {
		case "section", "attachment", "diagram", "table":
		default:
			failedCount++
			results = append(results, mcpBatchItemResult{Target: target, OK: false, ErrorCode: "INVALID_ARGUMENT", Message: fmt.Sprintf("source_kind 必须为 section|attachment|diagram|table（当前为 %q）", it.SourceKind)})
			continue
		}
		status := strings.ToLower(strings.TrimSpace(it.Status))
		switch status {
		case model.CoverageLinked, model.CoverageBackground, model.CoverageDuplicate, model.CoverageExcluded, model.CoverageUnreadable, model.CoverageUnchecked:
		default:
			failedCount++
			results = append(results, mcpBatchItemResult{Target: target, OK: false, ErrorCode: "INVALID_ARGUMENT", Message: fmt.Sprintf("status 必须为 linked|background|duplicate|excluded|unreadable|unchecked（当前为 %q）", it.Status)})
			continue
		}
		refs := it.CPRefs
		if refs == nil {
			refs = []string{}
		}
		cpRefsJSON, _ := json.Marshal(refs)

		var existing model.SourceCoverage
		err := db.Where("req_id = ? AND source_key = ?", reqID, sourceKey).First(&existing).Error
		if err == nil {
			existing.SourceKind = sourceKind
			existing.Status = status
			existing.CPRefs = cpRefsJSON
			existing.Note = strings.TrimSpace(it.Note)
			existing.UpdatedAt = now
			if saveErr := db.Save(&existing).Error; saveErr != nil {
				failedCount++
				results = append(results, mcpBatchItemResult{Target: target, OK: false, ErrorCode: "UPSERT_FAILED", Message: saveErr.Error()})
				continue
			}
			okCount++
			savedItems = append(savedItems, existing)
			results = append(results, mcpBatchItemResult{Target: target, OK: true, ID: existing.ID})
			continue
		}

		rec := model.SourceCoverage{
			ID:         newMCPID("sc"),
			ReqID:      reqID,
			SourceKey:  sourceKey,
			SourceKind: sourceKind,
			Status:     status,
			CPRefs:     cpRefsJSON,
			Note:       strings.TrimSpace(it.Note),
			UpdatedAt:  now,
		}
		if createErr := db.Create(&rec).Error; createErr != nil {
			failedCount++
			results = append(results, mcpBatchItemResult{Target: target, OK: false, ErrorCode: "UPSERT_FAILED", Message: createErr.Error()})
			continue
		}
		okCount++
		savedItems = append(savedItems, rec)
		results = append(results, mcpBatchItemResult{Target: target, OK: true, ID: rec.ID})
	}

	return map[string]any{
		"req_id":       reqID,
		"ok_count":     okCount,
		"failed_count": failedCount,
		"results":      results,
		"items":        savedItems,
	}, nil
}

type mcpClarifyUpsertArgs struct {
	ReqID          string                `json:"req_id"`
	IdempotencyKey string                `json:"idempotency_key,omitempty"`
	Groundings     []clarify.Grounding   `json:"groundings,omitempty"`
	ChangePoints   []clarify.ChangePoint `json:"change_points,omitempty"`
	Entries        []model.Entry         `json:"entries,omitempty"`
	Questions      []clarify.Question    `json:"questions,omitempty"`
	Assumptions    []clarify.Assumption  `json:"assumptions,omitempty"`
	Decisions      []clarify.Decision    `json:"decisions,omitempty"`
}

type mcpReqOverview struct {
	model.Req
	ReauditHint    string   `json:"reaudit_hint"`
	ReauditReasons []string `json:"reaudit_reasons,omitempty"`
}

type mcpEntryStateRow struct {
	clarify.EntryStateRow
	DismissedReason   string `json:"dismissed_reason,omitempty"`
	DismissedEvidence string `json:"dismissed_evidence,omitempty"`
}

type dismissedReasonMeta struct {
	Reason   string
	Evidence string
}

type reauditBaseline struct {
	PRDHash      string `json:"prd_hash"`
	SkillVersion string `json:"skill_version"`
	CodeCommit   string `json:"code_commit"`
}

type reauditPreviewResp struct {
	ReqID           string              `json:"req_id"`
	ReqVersion      string              `json:"req_version"`
	CurrentStage    string              `json:"current_stage"`
	Frozen          bool                `json:"frozen"`
	Baseline        reauditBaseline     `json:"baseline"`
	LatestBatch     *model.ReviewBatch  `json:"latest_batch"`
	TriggerReasons  []string            `json:"trigger_reasons"`
	RecommendedHint string              `json:"recommended_hint"`
	ExistingCounts  map[string]int64    `json:"existing_counts"`
	Batches         []model.ReviewBatch `json:"batches"`
}

type reauditSaveCandidateInput struct {
	TargetType     string          `json:"target_type"`
	Action         string          `json:"action"`
	TargetID       string          `json:"target_id,omitempty"`
	TargetCode     string          `json:"target_code,omitempty"`
	ExpectRev      int             `json:"expect_rev,omitempty"`
	Title          string          `json:"title"`
	Evidence       string          `json:"evidence,omitempty"`
	Reason         string          `json:"reason,omitempty"`
	BeforeSnapshot json.RawMessage `json:"before_snapshot,omitempty"`
	AfterPayload   json.RawMessage `json:"after_payload,omitempty"`
	OwnerRole      string          `json:"owner_role,omitempty"`
	DueStage       string          `json:"due_stage,omitempty"`
	ImpactSummary  string          `json:"impact_summary,omitempty"`
}

type reauditSaveArgs struct {
	ReqID            string                      `json:"req_id"`
	IdempotencyKey   string                      `json:"idempotency_key,omitempty"`
	TriggerReasons   []string                    `json:"trigger_reasons,omitempty"`
	PRDHash          string                      `json:"prd_hash,omitempty"`
	SkillVersion     string                      `json:"skill_version,omitempty"`
	CodeCommit       string                      `json:"code_commit,omitempty"`
	UncheckedSources []string                    `json:"unchecked_sources,omitempty"`
	Candidates       []reauditSaveCandidateInput `json:"candidates"`
}

type reauditMergeItemResult struct {
	CandidateID string `json:"candidate_id"`
	TargetType  string `json:"target_type"`
	Action      string `json:"action"`
	Status      string `json:"status"`
	TargetID    string `json:"target_id,omitempty"`
	Message     string `json:"message,omitempty"`
}

func isAIActor(id *middleware.PATIdentity, actorRole string) bool {
	if id == nil {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(id.ActorKind), "ai") {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(actorRole), "ai") {
		return true
	}
	for _, r := range id.Roles {
		if strings.EqualFold(strings.TrimSpace(r), "ai") {
			return true
		}
	}
	return false
}

func defaultMCPActorRole(r string) string {
	if strings.TrimSpace(r) == "" {
		return "product"
	}
	return strings.TrimSpace(r)
}

func normalizeJSONObject(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return json.RawMessage(`{}`), nil
	}
	var obj map[string]any
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return nil, fmt.Errorf("must be a valid JSON object: %w", err)
	}
	b, _ := json.Marshal(obj)
	return b, nil
}

func (e *Engine) loadIdempotencyReceipt(ctx context.Context, reqID, scope, key string) (any, bool) {
	if e.data == nil || strings.TrimSpace(reqID) == "" || strings.TrimSpace(key) == "" {
		return nil, false
	}
	var rec model.IdempotencyReceipt
	err := e.data.DB(ctx).
		Where("req_id = ? AND scope = ? AND idempotency_key = ?", reqID, scope, key).
		First(&rec).Error
	if err != nil {
		return nil, false
	}
	var out map[string]any
	if err := json.Unmarshal(rec.ResponseJSON, &out); err == nil {
		out["idempotent_replay"] = true
		return out, true
	}
	var generic any
	if err := json.Unmarshal(rec.ResponseJSON, &generic); err == nil {
		return generic, true
	}
	return nil, false
}

func (e *Engine) saveIdempotencyReceipt(ctx context.Context, reqID, scope, key string, resp any, actorID string) {
	if e.data == nil || strings.TrimSpace(reqID) == "" || strings.TrimSpace(key) == "" {
		return
	}
	b, err := json.Marshal(resp)
	if err != nil {
		return
	}
	rec := model.IdempotencyReceipt{
		ReqID:          reqID,
		Scope:          scope,
		IdempotencyKey: key,
		ResponseJSON:   b,
		CreatedBy:      actorID,
		CreatedAt:      time.Now().UTC(),
	}
	_ = e.data.DB(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rec).Error
}

func (e *Engine) loadDismissedReasons(ctx context.Context, items []clarify.EntryStateRow) map[string]dismissedReasonMeta {
	out := make(map[string]dismissedReasonMeta)
	if e.data == nil || len(items) == 0 {
		return out
	}
	dismissedIDs := make([]string, 0)
	for _, it := range items {
		if it.State == "dismissed" {
			dismissedIDs = append(dismissedIDs, it.EntryID)
		}
	}
	if len(dismissedIDs) == 0 {
		return out
	}
	var rows []clarify.Resolution
	if err := e.data.DB(ctx).
		Where("entry_id IN ? AND action = 'dismissed'", dismissedIDs).
		Order("resolved_at DESC, id DESC").
		Find(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		if r.EntryID == nil {
			continue
		}
		if _, exists := out[*r.EntryID]; exists {
			continue
		}
		reason := strings.TrimSpace(r.Conclusion)
		if reason == "" {
			reason = strings.TrimSpace(r.Evidence)
		}
		out[*r.EntryID] = dismissedReasonMeta{
			Reason:   reason,
			Evidence: strings.TrimSpace(r.Evidence),
		}
	}
	return out
}

func (e *Engine) handleResolveDismissed(ctx context.Context, in clarify.ResolveInput) (any, error) {
	entryID := strings.TrimSpace(in.EntryID)
	if entryID == "" {
		return nil, fmt.Errorf("entry_id 不能为空")
	}
	conclusion := strings.TrimSpace(in.Conclusion)
	evidence := strings.TrimSpace(in.Evidence)
	if conclusion == "" && evidence == "" {
		return nil, fmt.Errorf("撤回条目（dismissed）必须提供撤回理由（conclusion 或 evidence）")
	}
	if conclusion == "" {
		conclusion = evidence
	}
	if e.data == nil {
		return nil, fmt.Errorf("database not initialized")
	}
	db := e.data.DB(ctx)

	var entry model.Entry
	if err := db.Where("id = ?", entryID).First(&entry).Error; err != nil {
		return nil, fmt.Errorf("澄清条目 %q 不存在", entryID)
	}
	curHash := entry.ContentHash
	var blk model.Block
	if err := db.Where("entry_id = ?", entryID).First(&blk).Error; err == nil && strings.TrimSpace(blk.ContentHash) != "" {
		curHash = blk.ContentHash
	}
	if in.BaseRev != nil && *in.BaseRev != entry.Rev {
		return nil, fmt.Errorf("stale_clarification: 期间已有更新（当前版本 rev=%d，你的基线 rev=%d），请核对最新版后重试", entry.Rev, *in.BaseRev)
	}
	if strings.TrimSpace(in.BaseHash) != "" && strings.TrimSpace(in.BaseHash) != curHash {
		return nil, fmt.Errorf("stale_item: 被撤回条目原文已变动，请基于最新原文重新确认")
	}

	var latestRes clarify.Resolution
	var supersedes *string
	if err := db.Where("entry_id = ? AND action IN ('resolved','reopened','dismissed')", entryID).
		Order("resolved_at DESC, id DESC").
		First(&latestRes).Error; err == nil && latestRes.ID != "" {
		supersedes = &latestRes.ID
	}

	srcRefs := in.SourceRefs
	if len(bytes.TrimSpace(srcRefs)) == 0 {
		srcRefs = json.RawMessage(`[]`)
	}
	now := time.Now().UTC()
	baseRev := entry.Rev
	res := &clarify.Resolution{
		ID:         newMCPID("res"),
		ReqID:      entry.ReqID,
		EntryID:    &entryID,
		QuestionID: in.QuestionID,
		Conclusion: conclusion,
		Evidence:   evidence,
		SourceRefs: srcRefs,
		ResolvedBy: in.ActorID,
		ActorRole:  defaultMCPActorRole(in.ActorRole),
		BaseRev:    &baseRev,
		BaseHash:   curHash,
		Supersedes: supersedes,
		Action:     "dismissed",
		ResolvedAt: now,
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(res).Error; err != nil {
			return err
		}
		return tx.Model(&model.Entry{}).
			Where("id = ?", entryID).
			Updates(map[string]any{
				"rev":        gorm.Expr("rev + 1"),
				"updated_at": now,
			}).Error
	})
	if err != nil {
		return nil, fmt.Errorf("写入撤回记录失败: %w", err)
	}
	return res, nil
}

func isReqFrozen(ctx context.Context, db *gorm.DB, req *model.Req) bool {
	if req == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(req.Status)) {
	case "frozen", "accepted":
		return true
	}
	switch strings.ToLower(strings.TrimSpace(req.CurrentStage)) {
	case model.StageDesign, model.StagePlan, model.StageImplBE, model.StageImplFE, model.StageTest, model.StageAccept:
		return true
	}
	if db != nil {
		var art model.Artifact
		if err := db.Where("req_id = ? AND kind = 'req_spec'", req.ID).Order("updated_at DESC").First(&art).Error; err == nil {
			if strings.EqualFold(strings.TrimSpace(art.Status), "frozen") {
				return true
			}
		}
	}
	return false
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (e *Engine) computeReauditBaseline(ctx context.Context, db *gorm.DB, req *model.Req, reviewedCommit string) (reauditBaseline, bool) {
	baseline := reauditBaseline{
		SkillVersion: currentSkillVersion,
	}

	// 1. prd_hash: SHA256 hex of #raw_prd (or all req_spec blocks ordered by anchor)
	var art model.Artifact
	if err := db.Where("req_id = ? AND kind = 'req_spec'", req.ID).Order("updated_at DESC").First(&art).Error; err == nil {
		var blocks []model.Block
		if berr := db.Where("artifact_id = ?", art.ID).Order("anchor ASC").Find(&blocks).Error; berr == nil && len(blocks) > 0 {
			rawFound := false
			for _, b := range blocks {
				if b.Anchor == "raw_prd" && strings.TrimSpace(b.ContentMD) != "" {
					baseline.PRDHash = sha256Hex(contenthash.NormalizeMarkdown(b.ContentMD))
					rawFound = true
					break
				}
			}
			if !rawFound {
				var sb strings.Builder
				for _, b := range blocks {
					sb.WriteString(b.Anchor)
					sb.WriteByte('\n')
					sb.WriteString(contenthash.NormalizeMarkdown(b.ContentMD))
					sb.WriteByte('\n')
				}
				if sb.Len() > 0 {
					baseline.PRDHash = sha256Hex(sb.String())
				}
			}
		}
	}

	// 2. code_commit: latest dh_grounding.commit_sha (fallback to bound dh_repo.head_commit)
	var grdCommit string
	if err := db.Table("dh_grounding").
		Select("commit_sha").
		Where("req_id = ?", req.ID).
		Order("created_at DESC").
		Limit(1).
		Scan(&grdCommit).Error; err == nil && strings.TrimSpace(grdCommit) != "" {
		baseline.CodeCommit = strings.TrimSpace(grdCommit)
	} else if strings.TrimSpace(req.TargetRepoID) != "" {
		var repoHead string
		if rerr := db.Table("dh_repo").
			Select("head_commit").
			Where("id = ?", req.TargetRepoID).
			Limit(1).
			Scan(&repoHead).Error; rerr == nil && strings.TrimSpace(repoHead) != "" {
			baseline.CodeCommit = strings.TrimSpace(repoHead)
		}
	}

	// 3. grounded code drift: only file/symbol drift on grounded files (from v_code_drift)
	hasCodeDrift := false
	type driftRow struct {
		DriftStatus string
		Waived      bool
		HeadCommit  string
	}
	var drifts []driftRow
	if err := db.Raw(`SELECT drift_status, waived, head_commit FROM v_code_drift WHERE req_id = ?`, req.ID).Scan(&drifts).Error; err == nil {
		for _, d := range drifts {
			if reviewedCommit != "" && strings.TrimSpace(d.HeadCommit) != "" && strings.TrimSpace(d.HeadCommit) == reviewedCommit {
				continue
			}
			st := strings.ToLower(strings.TrimSpace(d.DriftStatus))
			if st == model.DriftSymbol || (st == model.DriftFile && !d.Waived) {
				hasCodeDrift = true
				break
			}
		}
	}

	return baseline, hasCodeDrift
}

func (e *Engine) buildReauditPreview(ctx context.Context, reqID string) (*reauditPreviewResp, error) {
	if e.data == nil {
		return nil, fmt.Errorf("database not initialized")
	}
	db := e.data.DB(ctx)
	var reqObj model.Req
	if err := db.Where("id = ? AND archived_at IS NULL", reqID).First(&reqObj).Error; err != nil {
		return nil, fmt.Errorf("需求 %q 不存在", reqID)
	}

	var batches []model.ReviewBatch
	if err := db.Where("req_id = ?", reqObj.ID).Order("reviewed_at DESC, created_at DESC").Find(&batches).Error; err != nil {
		batches = []model.ReviewBatch{}
	}
	if batches == nil {
		batches = []model.ReviewBatch{}
	}
	var latestBatch *model.ReviewBatch
	reviewedCommit := ""
	if len(batches) > 0 {
		b := batches[0]
		latestBatch = &b
		reviewedCommit = strings.TrimSpace(b.CodeCommit)
	}

	baseline, hasCodeDrift := e.computeReauditBaseline(ctx, db, &reqObj, reviewedCommit)
	frozen := isReqFrozen(ctx, db, &reqObj)

	counts := map[string]int64{
		"entries":         0,
		"verifications":   0,
		"source_coverage": 0,
		"change_points":   0,
		"assumptions":     0,
		"acceptance":      0,
	}
	var cnt int64
	if db.Table("dh_entry").Where("req_id = ?", reqObj.ID).Count(&cnt).Error == nil {
		counts["entries"] = cnt
	}
	cnt = 0
	if db.Table("dh_verification_item").Where("req_id = ?", reqObj.ID).Count(&cnt).Error == nil {
		counts["verifications"] = cnt
	}
	cnt = 0
	if db.Table("dh_source_coverage").Where("req_id = ?", reqObj.ID).Count(&cnt).Error == nil {
		counts["source_coverage"] = cnt
	}
	cnt = 0
	if db.Table("dh_change_point").Where("req_id = ?", reqObj.ID).Count(&cnt).Error == nil {
		counts["change_points"] = cnt
	}
	cnt = 0
	if db.Table("dh_assumption").Where("req_id = ?", reqObj.ID).Count(&cnt).Error == nil {
		counts["assumptions"] = cnt
	}
	var specArt model.Artifact
	if db.Where("req_id = ? AND kind = 'req_spec'", reqObj.ID).Order("updated_at DESC").First(&specArt).Error == nil {
		cnt = 0
		if db.Table("dh_block").Where("artifact_id = ? AND anchor LIKE 'ac.%'", specArt.ID).Count(&cnt).Error == nil {
			counts["acceptance"] = cnt
		}
	}

	triggerReasons := make([]string, 0, 4)
	if latestBatch == nil {
		triggerReasons = append(triggerReasons, "no_baseline")
		if hasCodeDrift {
			triggerReasons = append(triggerReasons, "code_drift")
		}
	} else {
		if baseline.PRDHash != "" && baseline.PRDHash != strings.TrimSpace(latestBatch.PRDHash) {
			triggerReasons = append(triggerReasons, "prd_changed")
		}
		if strings.TrimSpace(latestBatch.SkillVersion) != "" && strings.TrimSpace(latestBatch.SkillVersion) != baseline.SkillVersion {
			triggerReasons = append(triggerReasons, "skill_upgraded")
		}
		if hasCodeDrift {
			triggerReasons = append(triggerReasons, "code_drift")
		}
	}

	recommendedHint := ""
	hasSubstantiveTrigger := false
	hasNoBaseline := false
	for _, r := range triggerReasons {
		switch r {
		case "prd_changed", "skill_upgraded", "code_drift":
			hasSubstantiveTrigger = true
		case "no_baseline":
			hasNoBaseline = true
		}
	}
	if hasSubstantiveTrigger {
		recommendedHint = "建议复审"
	} else if hasNoBaseline && (counts["entries"] > 0 || baseline.PRDHash != "") {
		recommendedHint = "尚未核实"
	}

	return &reauditPreviewResp{
		ReqID:           reqObj.ID,
		ReqVersion:      reqObj.Version,
		CurrentStage:    reqObj.CurrentStage,
		Frozen:          frozen,
		Baseline:        baseline,
		LatestBatch:     latestBatch,
		TriggerReasons:  triggerReasons,
		RecommendedHint: recommendedHint,
		ExistingCounts:  counts,
		Batches:         batches,
	}, nil
}

func (e *Engine) handleReauditPreview(ctx context.Context, rawArgs json.RawMessage) (any, error) {
	var args struct {
		ReqID string `json:"req_id"`
	}
	if err := decodeStrictJSON(rawArgs, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.ReqID) == "" {
		return nil, fmt.Errorf("req_id 不能为空")
	}
	resolvedID := e.resolveReqID(ctx, args.ReqID)
	return e.buildReauditPreview(ctx, resolvedID)
}

func isValidCandidateTargetType(t string) bool {
	switch t {
	case model.CandidateTargetEntry,
		model.CandidateTargetVerification,
		model.CandidateTargetSourceCoverage,
		model.CandidateTargetChangePoint,
		model.CandidateTargetAcceptance,
		model.CandidateTargetAssumption:
		return true
	default:
		return false
	}
}

func isValidCandidateAction(a string) bool {
	switch a {
	case model.CandidateActionKeep,
		model.CandidateActionRevise,
		model.CandidateActionDismiss,
		model.CandidateActionReviewNeeded,
		model.CandidateActionAdd:
		return true
	default:
		return false
	}
}

func (e *Engine) populateBeforeSnapshot(db *gorm.DB, reqID string, cand *model.ReviewCandidate) {
	if len(bytes.TrimSpace(cand.BeforeSnapshot)) > 2 && string(bytes.TrimSpace(cand.BeforeSnapshot)) != "{}" {
		return
	}
	var snap any
	switch cand.TargetType {
	case model.CandidateTargetEntry:
		var row model.Entry
		if cand.TargetID != "" && db.Where("id = ? AND req_id = ?", cand.TargetID, reqID).First(&row).Error == nil {
			snap = row
		} else if cand.TargetCode != "" && db.Where("req_id = ? AND code = ?", reqID, cand.TargetCode).First(&row).Error == nil {
			snap = row
			if cand.TargetID == "" {
				cand.TargetID = row.ID
			}
		}
	case model.CandidateTargetVerification:
		var row model.VerificationItem
		if cand.TargetID != "" && db.Where("id = ? AND req_id = ?", cand.TargetID, reqID).First(&row).Error == nil {
			snap = row
		} else if cand.TargetCode != "" && db.Where("req_id = ? AND code = ?", reqID, cand.TargetCode).First(&row).Error == nil {
			snap = row
			if cand.TargetID == "" {
				cand.TargetID = row.ID
			}
		}
	case model.CandidateTargetSourceCoverage:
		var row model.SourceCoverage
		if cand.TargetID != "" && db.Where("id = ? AND req_id = ?", cand.TargetID, reqID).First(&row).Error == nil {
			snap = row
		} else if cand.TargetCode != "" && db.Where("req_id = ? AND source_key = ?", reqID, cand.TargetCode).First(&row).Error == nil {
			snap = row
			if cand.TargetID == "" {
				cand.TargetID = row.ID
			}
		}
	case model.CandidateTargetChangePoint:
		var row clarify.ChangePoint
		if cand.TargetID != "" && db.Where("id = ? AND req_id = ?", cand.TargetID, reqID).First(&row).Error == nil {
			snap = row
		} else if cand.TargetCode != "" && db.Where("req_id = ? AND code = ?", reqID, cand.TargetCode).First(&row).Error == nil {
			snap = row
			if cand.TargetID == "" {
				cand.TargetID = row.ID
			}
		}
	case model.CandidateTargetAcceptance:
		var row model.Block
		if cand.TargetID != "" && db.Where("id = ?", cand.TargetID).First(&row).Error == nil {
			snap = row
		} else if cand.TargetCode != "" {
			var art model.Artifact
			if db.Where("req_id = ? AND kind = 'req_spec'", reqID).Order("updated_at DESC").First(&art).Error == nil {
				if db.Where("artifact_id = ? AND anchor = ?", art.ID, cand.TargetCode).First(&row).Error == nil {
					snap = row
					if cand.TargetID == "" {
						cand.TargetID = row.ID
					}
				}
			}
		}
	case model.CandidateTargetAssumption:
		var row clarify.Assumption
		if cand.TargetID != "" && db.Where("id = ? AND req_id = ?", cand.TargetID, reqID).First(&row).Error == nil {
			snap = row
		}
	}
	if snap != nil {
		if b, err := json.Marshal(snap); err == nil {
			cand.BeforeSnapshot = b
		}
	}
}

func (e *Engine) handleReauditSave(ctx context.Context, rawArgs json.RawMessage, actorID, actorKind string) (any, error) {
	var args reauditSaveArgs
	if err := decodeStrictJSON(rawArgs, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.ReqID) == "" {
		return nil, fmt.Errorf("req_id 不能为空")
	}
	if e.data == nil {
		return nil, fmt.Errorf("database not initialized")
	}
	reqID := e.resolveReqID(ctx, args.ReqID)
	db := e.data.DB(ctx)

	var reqObj model.Req
	if err := db.Where("id = ? AND archived_at IS NULL", reqID).First(&reqObj).Error; err != nil {
		return nil, fmt.Errorf("需求 %q 不存在", args.ReqID)
	}

	idempKey := strings.TrimSpace(args.IdempotencyKey)
	if idempKey != "" {
		var existingBatch model.ReviewBatch
		if err := db.Where("req_id = ? AND idempotency_key = ?", reqObj.ID, idempKey).First(&existingBatch).Error; err == nil {
			var existingCands []model.ReviewCandidate
			_ = db.Where("batch_id = ?", existingBatch.ID).Order("created_at ASC, id ASC").Find(&existingCands).Error
			if existingCands == nil {
				existingCands = []model.ReviewCandidate{}
			}
			var summaryObj map[string]any
			_ = json.Unmarshal(existingBatch.Summary, &summaryObj)
			return map[string]any{
				"batch":             existingBatch,
				"candidates":        existingCands,
				"summary":           summaryObj,
				"idempotent_replay": true,
			}, nil
		}
	}

	preview, _ := e.buildReauditPreview(ctx, reqObj.ID)
	prdHash := strings.TrimSpace(args.PRDHash)
	if prdHash == "" && preview != nil {
		prdHash = preview.Baseline.PRDHash
	}
	skillVersion := strings.TrimSpace(args.SkillVersion)
	if skillVersion == "" {
		skillVersion = currentSkillVersion
	}
	codeCommit := strings.TrimSpace(args.CodeCommit)
	if codeCommit == "" && preview != nil {
		codeCommit = preview.Baseline.CodeCommit
	}
	triggerReasons := args.TriggerReasons
	if len(triggerReasons) == 0 && preview != nil {
		triggerReasons = preview.TriggerReasons
	}
	if triggerReasons == nil {
		triggerReasons = []string{}
	}
	uncheckedSources := args.UncheckedSources
	if uncheckedSources == nil {
		uncheckedSources = []string{}
	}

	now := time.Now().UTC()
	batchID := newMCPID("rb")
	candidates := make([]model.ReviewCandidate, 0, len(args.Candidates))
	keepCnt, reviseCnt, dismissCnt, reviewNeededCnt, addCnt := 0, 0, 0, 0, 0
	newByType := make(map[string]int)

	for i, c := range args.Candidates {
		targetType := strings.ToLower(strings.TrimSpace(c.TargetType))
		if !isValidCandidateTargetType(targetType) {
			return nil, fmt.Errorf("candidates[%d].target_type 无效（%q）：必须为 entry|verification|source_coverage|change_point|acceptance|assumption", i, c.TargetType)
		}
		action := strings.ToLower(strings.TrimSpace(c.Action))
		if !isValidCandidateAction(action) {
			return nil, fmt.Errorf("candidates[%d].action 无效（%q）：必须为 keep|revise|dismiss|review_needed|add", i, c.Action)
		}
		title := strings.TrimSpace(c.Title)
		if title == "" {
			return nil, fmt.Errorf("candidates[%d].title 不能为空", i)
		}
		beforeSnap, err := normalizeJSONObject(c.BeforeSnapshot)
		if err != nil {
			return nil, fmt.Errorf("candidates[%d].before_snapshot %w", i, err)
		}
		afterPayload, err := normalizeJSONObject(c.AfterPayload)
		if err != nil {
			return nil, fmt.Errorf("candidates[%d].after_payload %w", i, err)
		}
		ownerRole := strings.TrimSpace(c.OwnerRole)
		if ownerRole == "" {
			ownerRole = "product"
		}
		dueStage := strings.TrimSpace(c.DueStage)
		if dueStage == "" {
			dueStage = model.StageFreeze
		}

		cand := model.ReviewCandidate{
			ID:             newMCPID("rc"),
			BatchID:        batchID,
			ReqID:          reqObj.ID,
			TargetType:     targetType,
			Action:         action,
			TargetID:       strings.TrimSpace(c.TargetID),
			TargetCode:     strings.TrimSpace(c.TargetCode),
			ExpectRev:      c.ExpectRev,
			Title:          title,
			Evidence:       strings.TrimSpace(c.Evidence),
			Reason:         strings.TrimSpace(c.Reason),
			BeforeSnapshot: beforeSnap,
			AfterPayload:   afterPayload,
			OwnerRole:      ownerRole,
			DueStage:       dueStage,
			ImpactSummary:  strings.TrimSpace(c.ImpactSummary),
			MergeStatus:    model.MergeStatusPending,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		e.populateBeforeSnapshot(db, reqObj.ID, &cand)
		candidates = append(candidates, cand)

		switch action {
		case model.CandidateActionKeep:
			keepCnt++
		case model.CandidateActionRevise:
			reviseCnt++
		case model.CandidateActionDismiss:
			dismissCnt++
		case model.CandidateActionReviewNeeded:
			reviewNeededCnt++
		case model.CandidateActionAdd:
			addCnt++
			newByType[targetType]++
		}
	}

	summaryObj := map[string]any{
		"total":          len(candidates),
		"original_total": keepCnt + reviseCnt + dismissCnt + reviewNeededCnt,
		"keep":           keepCnt,
		"revise":         reviseCnt,
		"dismiss":        dismissCnt,
		"review_needed":  reviewNeededCnt,
		"add":            addCnt,
		"unchecked":      len(uncheckedSources),
		"new_by_type":    newByType,
	}
	triggerJSON, _ := json.Marshal(triggerReasons)
	uncheckedJSON, _ := json.Marshal(uncheckedSources)
	summaryJSON, _ := json.Marshal(summaryObj)

	kind := strings.ToLower(strings.TrimSpace(actorKind))
	if kind != "ai" {
		kind = "human"
	}
	batch := model.ReviewBatch{
		ID:               batchID,
		ReqID:            reqObj.ID,
		ReqVersion:       reqObj.Version,
		TriggerReasons:   triggerJSON,
		PRDHash:          prdHash,
		SkillVersion:     skillVersion,
		CodeCommit:       codeCommit,
		IdempotencyKey:   idempKey,
		Status:           model.BatchStatusDraft,
		Summary:          summaryJSON,
		UncheckedSources: uncheckedJSON,
		CreatedBy:        actorID,
		ActorKind:        kind,
		ReviewedAt:       now,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&batch).Error; err != nil {
			return err
		}
		for i := range candidates {
			if err := tx.Create(&candidates[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("保存复审批次失败: %w", err)
	}

	return map[string]any{
		"batch":             batch,
		"candidates":        candidates,
		"summary":           summaryObj,
		"idempotent_replay": false,
	}, nil
}

func (e *Engine) handleReauditMerge(ctx context.Context, rawArgs json.RawMessage, actorID, actorRole string) (any, error) {
	var args struct {
		BatchID        string   `json:"batch_id"`
		CandidateIDs   []string `json:"candidate_ids"`
		IdempotencyKey string   `json:"idempotency_key,omitempty"`
	}
	if err := decodeStrictJSON(rawArgs, &args); err != nil {
		return nil, err
	}
	batchID := strings.TrimSpace(args.BatchID)
	if batchID == "" {
		return nil, fmt.Errorf("batch_id 不能为空")
	}
	if len(args.CandidateIDs) == 0 {
		return nil, fmt.Errorf("candidate_ids 不能为空")
	}
	if e.data == nil {
		return nil, fmt.Errorf("database not initialized")
	}
	db := e.data.DB(ctx)

	var batch model.ReviewBatch
	if err := db.Where("id = ?", batchID).First(&batch).Error; err != nil {
		return nil, fmt.Errorf("复审批次 %q 不存在", batchID)
	}

	idempKey := strings.TrimSpace(args.IdempotencyKey)
	if idempKey != "" {
		if cached, found := e.loadIdempotencyReceipt(ctx, batch.ReqID, "reaudit_merge", idempKey); found {
			return cached, nil
		}
	}

	var reqObj model.Req
	if err := db.Where("id = ? AND archived_at IS NULL", batch.ReqID).First(&reqObj).Error; err != nil {
		return nil, fmt.Errorf("关联需求 %q 不存在", batch.ReqID)
	}
	frozen := isReqFrozen(ctx, db, &reqObj)

	var allCands []model.ReviewCandidate
	if err := db.Where("batch_id = ?", batch.ID).Order("created_at ASC, id ASC").Find(&allCands).Error; err != nil {
		return nil, fmt.Errorf("读取批次候选列表失败: %w", err)
	}
	candByID := make(map[string]*model.ReviewCandidate, len(allCands))
	for i := range allCands {
		candByID[allCands[i].ID] = &allCands[i]
	}

	now := time.Now().UTC()
	results := make([]reauditMergeItemResult, 0, len(args.CandidateIDs))

	saveCand := func(c *model.ReviewCandidate, status, targetID, msg string) reauditMergeItemResult {
		c.MergeStatus = status
		if targetID != "" {
			c.MergedTargetID = targetID
		}
		c.MergeMessage = msg
		c.UpdatedAt = now
		_ = db.Save(c).Error
		return reauditMergeItemResult{
			CandidateID: c.ID,
			TargetType:  c.TargetType,
			Action:      c.Action,
			Status:      status,
			TargetID:    c.MergedTargetID,
			Message:     msg,
		}
	}

	for _, rawCID := range args.CandidateIDs {
		cid := strings.TrimSpace(rawCID)
		cand, ok := candByID[cid]
		if !ok {
			results = append(results, reauditMergeItemResult{
				CandidateID: cid,
				Status:      model.MergeStatusFailed,
				Message:     fmt.Sprintf("候选条目 %q 不属于批次 %s", cid, batch.ID),
			})
			continue
		}

		// 1. Skip already merged candidate cleanly
		if cand.MergeStatus == model.MergeStatusMerged {
			results = append(results, reauditMergeItemResult{
				CandidateID: cand.ID,
				TargetType:  cand.TargetType,
				Action:      cand.Action,
				Status:      model.MergeStatusSkipped,
				TargetID:    cand.MergedTargetID,
				Message:     "该候选已合并，跳过重复执行",
			})
			continue
		}

		// 2. Frozen requirement protection for business rules / acceptance revise & dismiss
		if frozen &&
			(cand.Action == model.CandidateActionRevise || cand.Action == model.CandidateActionDismiss) &&
			(cand.TargetType == model.CandidateTargetEntry || cand.TargetType == model.CandidateTargetAcceptance) {
			results = append(results, saveCand(cand, model.MergeStatusConflict, cand.TargetID, "需求已冻结，修改业务规则请走变更升版流程"))
			continue
		}

		// 3. expect_rev optimistic lock & post-preview resolution conflict checks
		if cand.TargetType == model.CandidateTargetEntry {
			var targetEntry model.Entry
			hasTarget := false
			if cand.TargetID != "" && db.Where("id = ? AND req_id = ?", cand.TargetID, batch.ReqID).First(&targetEntry).Error == nil {
				hasTarget = true
			} else if cand.TargetCode != "" && db.Where("req_id = ? AND code = ?", batch.ReqID, cand.TargetCode).First(&targetEntry).Error == nil {
				hasTarget = true
			}
			if hasTarget {
				if cand.ExpectRev > 0 && targetEntry.Rev != cand.ExpectRev {
					results = append(results, saveCand(cand, model.MergeStatusConflict, targetEntry.ID,
						fmt.Sprintf("条目版本已变更（期望 rev=%d，当前 rev=%d），请重新复审比对", cand.ExpectRev, targetEntry.Rev)))
					continue
				}
				var newerCount int64
				if err := db.Table("dh_resolution").
					Where("entry_id = ? AND resolved_at > ?", targetEntry.ID, batch.ReviewedAt).
					Count(&newerCount).Error; err == nil && newerCount > 0 {
					results = append(results, saveCand(cand, model.MergeStatusConflict, targetEntry.ID, "复审预览后收到新答复，请重新比对"))
					continue
				}
			}
		} else if cand.TargetType == model.CandidateTargetAcceptance && cand.ExpectRev > 0 && cand.TargetID != "" {
			var targetBlk model.Block
			if db.Where("id = ?", cand.TargetID).First(&targetBlk).Error == nil && targetBlk.Rev != cand.ExpectRev {
				results = append(results, saveCand(cand, model.MergeStatusConflict, targetBlk.ID,
					fmt.Sprintf("验收标准块版本已变更（期望 rev=%d，当前 rev=%d），请重新复审比对", cand.ExpectRev, targetBlk.Rev)))
				continue
			}
		}

		// 4. Keep is an explicit no-op confirmation
		if cand.Action == model.CandidateActionKeep {
			results = append(results, saveCand(cand, model.MergeStatusMerged, cand.TargetID, "保持现状无需变更"))
			continue
		}

		// 5. Dispatch merge by target_type
		status, targetID, msg := e.applyReauditCandidate(ctx, db, &reqObj, cand, actorID, actorRole, now)
		results = append(results, saveCand(cand, status, targetID, msg))
	}

	// Update batch status
	pendingActionable := 0
	mergedAny := false
	hasConflictOrFail := false
	for _, c := range allCands {
		if c.MergeStatus == model.MergeStatusMerged {
			mergedAny = true
		}
		if c.MergeStatus == model.MergeStatusConflict || c.MergeStatus == model.MergeStatusFailed {
			hasConflictOrFail = true
		}
		if c.MergeStatus == model.MergeStatusPending && c.Action != model.CandidateActionKeep {
			pendingActionable++
		}
	}
	if pendingActionable == 0 && !hasConflictOrFail && mergedAny {
		batch.Status = model.BatchStatusMerged
	} else if mergedAny {
		batch.Status = model.BatchStatusPartial
	}
	tNow := now
	batch.MergedAt = &tNow
	batch.MergedBy = actorID
	batch.UpdatedAt = now
	_ = db.Save(&batch).Error

	resp := map[string]any{
		"batch":      batch,
		"candidates": allCands,
		"results":    results,
	}
	if idempKey != "" {
		e.saveIdempotencyReceipt(ctx, batch.ReqID, "reaudit_merge", idempKey, resp, actorID)
	}
	return resp, nil
}

func (e *Engine) applyReauditCandidate(
	ctx context.Context,
	db *gorm.DB,
	reqObj *model.Req,
	cand *model.ReviewCandidate,
	actorID, actorRole string,
	now time.Time,
) (status, targetID, msg string) {
	switch cand.TargetType {
	case model.CandidateTargetEntry:
		var p struct {
			Code       string `json:"code"`
			GroupKey   string `json:"group_key"`
			Severity   string `json:"severity"`
			Kind       string `json:"kind"`
			Title      string `json:"title"`
			BodyMD     string `json:"body_md"`
			SortOrder  int    `json:"sort_order"`
			Conclusion string `json:"conclusion"`
			Evidence   string `json:"evidence"`
		}
		_ = json.Unmarshal(cand.AfterPayload, &p)

		findEntry := func() (*model.Entry, error) {
			var ent model.Entry
			if cand.TargetID != "" && db.Where("id = ? AND req_id = ?", cand.TargetID, reqObj.ID).First(&ent).Error == nil {
				return &ent, nil
			}
			code := strings.TrimSpace(cand.TargetCode)
			if code == "" {
				code = strings.TrimSpace(p.Code)
			}
			if code != "" && db.Where("req_id = ? AND code = ?", reqObj.ID, code).First(&ent).Error == nil {
				return &ent, nil
			}
			return nil, fmt.Errorf("未找到目标澄清条目（target_id=%s, target_code=%s）", cand.TargetID, cand.TargetCode)
		}

		switch cand.Action {
		case model.CandidateActionAdd:
			code := strings.TrimSpace(p.Code)
			if code == "" {
				code = strings.TrimSpace(cand.TargetCode)
			}
			if code == "" {
				var codes []string
				_ = db.Model(&model.Entry{}).Where("req_id = ?", reqObj.ID).Pluck("code", &codes).Error
				used := make(map[string]bool, len(codes))
				for _, c := range codes {
					used[strings.TrimSpace(c)] = true
				}
				code = nextPrefixedCode("R", used)
			}
			title := strings.TrimSpace(p.Title)
			if title == "" {
				title = cand.Title
			}
			bodyMD := strings.TrimSpace(p.BodyMD)
			if bodyMD == "" {
				bodyMD = strings.TrimSpace(cand.Reason)
				if bodyMD == "" {
					bodyMD = cand.Title
				}
			}
			groupKey := strings.TrimSpace(p.GroupKey)
			if groupKey == "" {
				groupKey = "复审新增"
			}
			severity := strings.ToLower(strings.TrimSpace(p.Severity))
			if severity == "" {
				severity = "medium"
			}
			kind := strings.ToLower(strings.TrimSpace(p.Kind))
			if kind == "" {
				kind = "requirement"
			}
			ent := model.Entry{
				ID:          newMCPID("ent"),
				ReqID:       reqObj.ID,
				Code:        code,
				GroupKey:    groupKey,
				Severity:    severity,
				Title:       title,
				Kind:        kind,
				BodyMD:      bodyMD,
				ContentHash: contenthash.DigestMarkdown(title + "\n" + severity + "\n" + bodyMD),
				SortOrder:   p.SortOrder,
				Rev:         1,
				UpdatedAt:   now,
			}
			if err := db.Create(&ent).Error; err != nil {
				return model.MergeStatusFailed, "", fmt.Sprintf("新增澄清条目失败: %v", err)
			}
			return model.MergeStatusMerged, ent.ID, fmt.Sprintf("已新增澄清条目 %s", ent.Code)

		case model.CandidateActionRevise:
			ent, err := findEntry()
			if err != nil {
				return model.MergeStatusFailed, "", err.Error()
			}
			if strings.TrimSpace(p.Title) != "" {
				ent.Title = strings.TrimSpace(p.Title)
			} else if strings.TrimSpace(cand.Title) != "" {
				ent.Title = strings.TrimSpace(cand.Title)
			}
			if strings.TrimSpace(p.BodyMD) != "" {
				ent.BodyMD = strings.TrimSpace(p.BodyMD)
			}
			if strings.TrimSpace(p.Severity) != "" {
				ent.Severity = strings.ToLower(strings.TrimSpace(p.Severity))
			}
			if strings.TrimSpace(p.GroupKey) != "" {
				ent.GroupKey = strings.TrimSpace(p.GroupKey)
			}
			if strings.TrimSpace(p.Kind) != "" {
				ent.Kind = strings.ToLower(strings.TrimSpace(p.Kind))
			}
			ent.Rev++
			ent.ContentHash = contenthash.DigestMarkdown(ent.Title + "\n" + ent.Severity + "\n" + ent.BodyMD)
			ent.UpdatedAt = now
			if err := db.Save(ent).Error; err != nil {
				return model.MergeStatusFailed, ent.ID, fmt.Sprintf("修订澄清条目失败: %v", err)
			}
			return model.MergeStatusMerged, ent.ID, fmt.Sprintf("已修订澄清条目 %s（rev=%d）", ent.Code, ent.Rev)

		case model.CandidateActionDismiss:
			ent, err := findEntry()
			if err != nil {
				return model.MergeStatusFailed, "", err.Error()
			}
			conclusion := strings.TrimSpace(p.Conclusion)
			if conclusion == "" {
				conclusion = strings.TrimSpace(cand.Reason)
			}
			if conclusion == "" {
				conclusion = "复审确认撤回"
			}
			evidence := strings.TrimSpace(p.Evidence)
			if evidence == "" {
				evidence = strings.TrimSpace(cand.Evidence)
			}
			_, err = e.handleResolveDismissed(ctx, clarify.ResolveInput{
				ReqID:      reqObj.ID,
				EntryID:    ent.ID,
				Action:     "dismissed",
				Conclusion: conclusion,
				Evidence:   evidence,
				ActorID:    actorID,
				ActorRole:  actorRole,
			})
			if err != nil {
				return model.MergeStatusFailed, ent.ID, fmt.Sprintf("撤回澄清条目失败: %v", err)
			}
			return model.MergeStatusMerged, ent.ID, fmt.Sprintf("已撤回澄清条目 %s（dismissed）", ent.Code)

		case model.CandidateActionReviewNeeded:
			ent, err := findEntry()
			if err != nil {
				return model.MergeStatusFailed, "", err.Error()
			}
			note := strings.TrimSpace(cand.Reason)
			if note == "" {
				note = cand.Title
			}
			entryID := ent.ID
			res := clarify.Resolution{
				ID:         newMCPID("res"),
				ReqID:      reqObj.ID,
				EntryID:    &entryID,
				Conclusion: "[复审需复核] " + note,
				Evidence:   strings.TrimSpace(cand.Evidence),
				SourceRefs: json.RawMessage(`[]`),
				ResolvedBy: actorID,
				ActorRole:  defaultMCPActorRole(actorRole),
				Action:     "comment",
				ResolvedAt: now,
			}
			if err := db.Create(&res).Error; err != nil {
				return model.MergeStatusFailed, ent.ID, fmt.Sprintf("写入复核提示评论失败: %v", err)
			}
			return model.MergeStatusMerged, ent.ID, fmt.Sprintf("已向条目 %s 写入需复核提示（保留原结论）", ent.Code)
		}

	case model.CandidateTargetVerification:
		var p struct {
			Code             string `json:"code"`
			CPID             string `json:"cp_id"`
			FactNeeded       string `json:"fact_needed"`
			RequiredMaterial string `json:"required_material"`
			OwnerRole        string `json:"owner_role"`
			DueStage         string `json:"due_stage"`
			Impact           string `json:"impact"`
			Status           string `json:"status"`
			Result           string `json:"result"`
			Evidence         string `json:"evidence"`
		}
		_ = json.Unmarshal(cand.AfterPayload, &p)

		findVer := func() (*model.VerificationItem, bool) {
			var vi model.VerificationItem
			if cand.TargetID != "" && db.Where("id = ? AND req_id = ?", cand.TargetID, reqObj.ID).First(&vi).Error == nil {
				return &vi, true
			}
			code := strings.TrimSpace(cand.TargetCode)
			if code == "" {
				code = strings.TrimSpace(p.Code)
			}
			if code != "" && db.Where("req_id = ? AND code = ?", reqObj.ID, code).First(&vi).Error == nil {
				return &vi, true
			}
			return nil, false
		}

		switch cand.Action {
		case model.CandidateActionAdd, model.CandidateActionRevise:
			fact := strings.TrimSpace(p.FactNeeded)
			if fact == "" {
				fact = cand.Title
			}
			ownerRole := strings.TrimSpace(p.OwnerRole)
			if ownerRole == "" {
				ownerRole = cand.OwnerRole
			}
			if ownerRole == "" {
				ownerRole = "dev"
			}
			dueStage := strings.TrimSpace(p.DueStage)
			if dueStage == "" {
				dueStage = cand.DueStage
			}
			if dueStage == "" {
				dueStage = model.StageFreeze
			}
			if existing, ok := findVer(); ok && cand.Action == model.CandidateActionRevise {
				existing.FactNeeded = fact
				if strings.TrimSpace(p.CPID) != "" {
					existing.CPID = strings.TrimSpace(p.CPID)
				}
				if strings.TrimSpace(p.RequiredMaterial) != "" {
					existing.RequiredMaterial = strings.TrimSpace(p.RequiredMaterial)
				}
				existing.OwnerRole = ownerRole
				existing.DueStage = dueStage
				if strings.TrimSpace(p.Impact) != "" {
					existing.Impact = strings.TrimSpace(p.Impact)
				} else if cand.ImpactSummary != "" {
					existing.Impact = cand.ImpactSummary
				}
				if strings.TrimSpace(p.Status) != "" {
					existing.Status = strings.ToLower(strings.TrimSpace(p.Status))
				}
				if strings.TrimSpace(p.Result) != "" {
					existing.Result = strings.TrimSpace(p.Result)
				}
				if strings.TrimSpace(p.Evidence) != "" {
					existing.Evidence = strings.TrimSpace(p.Evidence)
				}
				existing.UpdatedAt = now
				if err := db.Save(existing).Error; err != nil {
					return model.MergeStatusFailed, existing.ID, fmt.Sprintf("更新待核实事项失败: %v", err)
				}
				return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已更新待核实事项 %s", existing.Code)
			}

			code := strings.TrimSpace(p.Code)
			if code == "" {
				code = strings.TrimSpace(cand.TargetCode)
			}
			if code == "" {
				var codes []string
				_ = db.Model(&model.VerificationItem{}).Where("req_id = ?", reqObj.ID).Pluck("code", &codes).Error
				used := make(map[string]bool, len(codes))
				for _, c := range codes {
					used[strings.TrimSpace(c)] = true
				}
				code = nextPrefixedCode("V", used)
			}
			st := strings.ToLower(strings.TrimSpace(p.Status))
			if st == "" {
				st = model.VerifyOpen
			}
			impact := strings.TrimSpace(p.Impact)
			if impact == "" {
				impact = cand.ImpactSummary
			}
			vi := model.VerificationItem{
				ID:               newMCPID("ver"),
				ReqID:            reqObj.ID,
				Code:             code,
				CPID:             strings.TrimSpace(p.CPID),
				FactNeeded:       fact,
				RequiredMaterial: strings.TrimSpace(p.RequiredMaterial),
				OwnerRole:        ownerRole,
				DueStage:         dueStage,
				Impact:           impact,
				Status:           st,
				Result:           strings.TrimSpace(p.Result),
				Evidence:         strings.TrimSpace(p.Evidence),
				CreatedAt:        now,
				UpdatedAt:        now,
			}
			if err := db.Create(&vi).Error; err != nil {
				return model.MergeStatusFailed, "", fmt.Sprintf("新增待核实事项失败: %v", err)
			}
			return model.MergeStatusMerged, vi.ID, fmt.Sprintf("已新增待核实事项 %s", vi.Code)

		case model.CandidateActionDismiss:
			existing, ok := findVer()
			if !ok {
				return model.MergeStatusFailed, "", "未找到目标待核实事项"
			}
			existing.Status = model.VerifyNotApplicable
			if cand.Reason != "" {
				existing.Result = cand.Reason
			}
			if cand.Evidence != "" {
				existing.Evidence = cand.Evidence
			}
			existing.VerifiedBy = actorID
			t := now
			existing.VerifiedAt = &t
			existing.UpdatedAt = now
			if err := db.Save(existing).Error; err != nil {
				return model.MergeStatusFailed, existing.ID, fmt.Sprintf("关闭待核实事项失败: %v", err)
			}
			return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已将待核实事项 %s 标记为 not_applicable", existing.Code)

		case model.CandidateActionReviewNeeded:
			existing, ok := findVer()
			if !ok {
				return model.MergeStatusFailed, "", "未找到目标待核实事项"
			}
			existing.Status = model.VerifyStale
			if cand.Reason != "" && existing.Result == "" {
				existing.Result = "[复审需复核] " + cand.Reason
			}
			existing.UpdatedAt = now
			if err := db.Save(existing).Error; err != nil {
				return model.MergeStatusFailed, existing.ID, fmt.Sprintf("标记待核实事项需复核失败: %v", err)
			}
			return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已将待核实事项 %s 标记为 stale 需复核", existing.Code)
		}

	case model.CandidateTargetSourceCoverage:
		var p struct {
			SourceKey  string   `json:"source_key"`
			SourceKind string   `json:"source_kind"`
			Status     string   `json:"status"`
			CPRefs     []string `json:"cp_refs"`
			Note       string   `json:"note"`
		}
		_ = json.Unmarshal(cand.AfterPayload, &p)
		sourceKey := strings.TrimSpace(p.SourceKey)
		if sourceKey == "" {
			sourceKey = strings.TrimSpace(cand.TargetCode)
		}
		if sourceKey == "" {
			sourceKey = cand.Title
		}
		sourceKind := strings.ToLower(strings.TrimSpace(p.SourceKind))
		if sourceKind == "" {
			sourceKind = "section"
		}
		st := strings.ToLower(strings.TrimSpace(p.Status))
		switch cand.Action {
		case model.CandidateActionDismiss:
			if st == "" {
				st = model.CoverageExcluded
			}
		case model.CandidateActionReviewNeeded:
			if st == "" {
				st = model.CoverageUnchecked
			}
		default:
			if st == "" {
				st = model.CoverageLinked
			}
		}
		refs := p.CPRefs
		if refs == nil {
			refs = []string{}
		}
		cpRefsJSON, _ := json.Marshal(refs)
		note := strings.TrimSpace(p.Note)
		if note == "" {
			note = cand.Reason
		}

		var existing model.SourceCoverage
		found := false
		if cand.TargetID != "" && db.Where("id = ? AND req_id = ?", cand.TargetID, reqObj.ID).First(&existing).Error == nil {
			found = true
		} else if db.Where("req_id = ? AND source_key = ?", reqObj.ID, sourceKey).First(&existing).Error == nil {
			found = true
		}
		if found {
			existing.SourceKind = sourceKind
			existing.Status = st
			existing.CPRefs = cpRefsJSON
			existing.Note = note
			existing.UpdatedAt = now
			if err := db.Save(&existing).Error; err != nil {
				return model.MergeStatusFailed, existing.ID, fmt.Sprintf("更新来源覆盖失败: %v", err)
			}
			return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已更新来源覆盖 %s（%s）", existing.SourceKey, existing.Status)
		}
		rec := model.SourceCoverage{
			ID:         newMCPID("sc"),
			ReqID:      reqObj.ID,
			SourceKey:  sourceKey,
			SourceKind: sourceKind,
			Status:     st,
			CPRefs:     cpRefsJSON,
			Note:       note,
			UpdatedAt:  now,
		}
		if err := db.Create(&rec).Error; err != nil {
			return model.MergeStatusFailed, "", fmt.Sprintf("新增来源覆盖失败: %v", err)
		}
		return model.MergeStatusMerged, rec.ID, fmt.Sprintf("已登记来源覆盖 %s（%s）", rec.SourceKey, rec.Status)

	case model.CandidateTargetChangePoint:
		var p struct {
			Code        string   `json:"code"`
			EntryID     *string  `json:"entry_id"`
			Type        string   `json:"type"`
			ReqText     string   `json:"req_text"`
			Current     string   `json:"current"`
			Target      string   `json:"target"`
			SymbolRefs  []string `json:"symbol_refs"`
			Gap         string   `json:"gap"`
			Affects     []string `json:"affects"`
			CostIfWrong string   `json:"cost_if_wrong"`
		}
		_ = json.Unmarshal(cand.AfterPayload, &p)
		code := strings.TrimSpace(p.Code)
		if code == "" {
			code = strings.TrimSpace(cand.TargetCode)
		}
		var existing clarify.ChangePoint
		found := false
		if cand.TargetID != "" && db.Where("id = ? AND req_id = ?", cand.TargetID, reqObj.ID).First(&existing).Error == nil {
			found = true
		} else if code != "" && db.Where("req_id = ? AND code = ?", reqObj.ID, code).First(&existing).Error == nil {
			found = true
		}
		if cand.Action == model.CandidateActionDismiss {
			if !found {
				return model.MergeStatusFailed, "", "未找到目标变更点"
			}
			existing.Gap = "[已撤回] " + strings.TrimSpace(cand.Reason)
			if err := db.Save(&existing).Error; err != nil {
				return model.MergeStatusFailed, existing.ID, fmt.Sprintf("标记变更点撤回失败: %v", err)
			}
			return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已标记变更点 %s 撤回说明", existing.Code)
		}
		cpType := strings.ToLower(strings.TrimSpace(p.Type))
		if cpType == "" {
			cpType = "modify"
		}
		reqText := strings.TrimSpace(p.ReqText)
		if reqText == "" {
			reqText = cand.Title
		}
		gap := strings.TrimSpace(p.Gap)
		if gap == "" {
			gap = cand.Reason
		}
		cost := strings.ToLower(strings.TrimSpace(p.CostIfWrong))
		if cost == "" {
			cost = "medium"
		}
		symRefs := p.SymbolRefs
		if symRefs == nil {
			symRefs = []string{}
		}
		affects := p.Affects
		if affects == nil {
			affects = []string{}
		}
		symJSON, _ := json.Marshal(symRefs)
		affJSON, _ := json.Marshal(affects)

		if found {
			if p.EntryID != nil {
				existing.EntryID = p.EntryID
			}
			if strings.TrimSpace(p.Type) != "" {
				existing.Type = cpType
			}
			if strings.TrimSpace(p.ReqText) != "" {
				existing.ReqText = reqText
			}
			if strings.TrimSpace(p.Current) != "" {
				existing.Current = strings.TrimSpace(p.Current)
			}
			if strings.TrimSpace(p.Target) != "" {
				existing.Target = strings.TrimSpace(p.Target)
			}
			if gap != "" {
				existing.Gap = gap
			}
			if len(p.SymbolRefs) > 0 {
				existing.SymbolRefs = symJSON
			}
			if len(p.Affects) > 0 {
				existing.Affects = affJSON
			}
			if strings.TrimSpace(p.CostIfWrong) != "" {
				existing.CostIfWrong = cost
			}
			if err := db.Save(&existing).Error; err != nil {
				return model.MergeStatusFailed, existing.ID, fmt.Sprintf("更新变更点失败: %v", err)
			}
			return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已更新变更点 %s", existing.Code)
		}
		if code == "" {
			var codes []string
			_ = db.Model(&clarify.ChangePoint{}).Where("req_id = ?", reqObj.ID).Pluck("code", &codes).Error
			used := make(map[string]bool, len(codes))
			for _, c := range codes {
				used[strings.TrimSpace(c)] = true
			}
			code = nextPrefixedCode("CP-", used)
		}
		rec := clarify.ChangePoint{
			ID:          newMCPID("cp"),
			ReqID:       reqObj.ID,
			EntryID:     p.EntryID,
			Code:        code,
			Type:        cpType,
			ReqText:     reqText,
			Current:     strings.TrimSpace(p.Current),
			Target:      strings.TrimSpace(p.Target),
			SymbolRefs:  symJSON,
			Gap:         gap,
			Affects:     affJSON,
			CostIfWrong: cost,
			CreatedAt:   now,
		}
		if err := db.Create(&rec).Error; err != nil {
			return model.MergeStatusFailed, "", fmt.Sprintf("新增变更点失败: %v", err)
		}
		return model.MergeStatusMerged, rec.ID, fmt.Sprintf("已新增变更点 %s", rec.Code)

	case model.CandidateTargetAcceptance:
		var p struct {
			Anchor    string `json:"anchor"`
			ContentMD string `json:"content_md"`
		}
		_ = json.Unmarshal(cand.AfterPayload, &p)

		var art model.Artifact
		if err := db.Where("req_id = ? AND kind = 'req_spec'", reqObj.ID).Order("updated_at DESC").First(&art).Error; err != nil {
			art = model.Artifact{
				ID:          newMCPID("art"),
				ReqID:       reqObj.ID,
				Kind:        "req_spec",
				Stage:       reqObj.CurrentStage,
				Title:       "需求基线规格 (req_spec)",
				Status:      "draft",
				OwnerRole:   "product",
				Version:     reqObj.Version,
				ContentHash: "",
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			if cerr := db.Create(&art).Error; cerr != nil {
				return model.MergeStatusFailed, "", fmt.Sprintf("初始化 req_spec 产物失败: %v", cerr)
			}
		}

		anchor := strings.TrimSpace(p.Anchor)
		if anchor == "" {
			anchor = strings.TrimSpace(cand.TargetCode)
		}
		if anchor == "" {
			anchor = "ac." + strings.ReplaceAll(newMCPID("item"), "_", "")
		} else if !strings.HasPrefix(anchor, "ac.") {
			anchor = "ac." + anchor
		}

		var existing model.Block
		found := false
		if cand.TargetID != "" && db.Where("id = ?", cand.TargetID).First(&existing).Error == nil {
			found = true
		} else if db.Where("artifact_id = ? AND anchor = ?", art.ID, anchor).First(&existing).Error == nil {
			found = true
		}

		if found && existing.Origin == model.OriginConfirmed &&
			(cand.Action == model.CandidateActionRevise || cand.Action == model.CandidateActionDismiss) {
			return model.MergeStatusConflict, existing.ID, "验收标准块已确认（confirmed），禁止静默覆盖，请手动评审修订"
		}

		contentMD := strings.TrimSpace(p.ContentMD)
		if contentMD == "" {
			contentMD = cand.Title
			if cand.Reason != "" {
				contentMD += "\n\n" + cand.Reason
			}
		}
		if cand.Action == model.CandidateActionReviewNeeded {
			tid := ""
			if found {
				tid = existing.ID
			}
			return model.MergeStatusMerged, tid, fmt.Sprintf("已标记验收标准 %s 需人工复核（未覆盖正文）", anchor)
		}
		if cand.Action == model.CandidateActionDismiss {
			if !found {
				return model.MergeStatusFailed, "", fmt.Sprintf("未找到验收标准块 %s", anchor)
			}
			existing.ContentMD = "~~" + strings.TrimSpace(existing.ContentMD) + "~~\n\n> [复审撤回] " + strings.TrimSpace(cand.Reason)
			existing.ContentHash = contenthash.DigestMarkdown(existing.ContentMD)
			existing.Origin = model.OriginHuman
			existing.Rev++
			existing.UpdatedBy = actorID
			existing.UpdatedAt = now
			if err := db.Save(&existing).Error; err != nil {
				return model.MergeStatusFailed, existing.ID, fmt.Sprintf("撤回验收标准块失败: %v", err)
			}
			e.refreshArtifactHash(db, art.ID, now)
			return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已标记撤回验收标准块 %s", existing.Anchor)
		}

		if found {
			existing.ContentMD = contentMD
			existing.ContentHash = contenthash.DigestMarkdown(contentMD)
			existing.Origin = model.OriginHuman
			existing.Rev++
			existing.UpdatedBy = actorID
			existing.UpdatedAt = now
			if err := db.Save(&existing).Error; err != nil {
				return model.MergeStatusFailed, existing.ID, fmt.Sprintf("更新验收标准块失败: %v", err)
			}
			e.refreshArtifactHash(db, art.ID, now)
			return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已更新验收标准块 %s（rev=%d）", existing.Anchor, existing.Rev)
		}

		blk := model.Block{
			ID:          newMCPID("blk"),
			ArtifactID:  art.ID,
			Anchor:      anchor,
			ContentMD:   contentMD,
			ContentHash: contenthash.DigestMarkdown(contentMD),
			Origin:      model.OriginHuman,
			Rev:         1,
			UpdatedBy:   actorID,
			UpdatedAt:   now,
		}
		if err := db.Create(&blk).Error; err != nil {
			return model.MergeStatusFailed, "", fmt.Sprintf("新增验收标准块失败: %v", err)
		}
		e.refreshArtifactHash(db, art.ID, now)
		return model.MergeStatusMerged, blk.ID, fmt.Sprintf("已新增验收标准块 %s", blk.Anchor)

	case model.CandidateTargetAssumption:
		var p struct {
			Decision    string   `json:"decision"`
			SourceRefs  []string `json:"source_refs"`
			TriggerCond string   `json:"trigger_cond"`
			CostIfWrong string   `json:"cost_if_wrong"`
			Affects     []string `json:"affects"`
			Origin      string   `json:"origin"`
			Status      string   `json:"status"`
		}
		_ = json.Unmarshal(cand.AfterPayload, &p)

		var existing clarify.Assumption
		found := false
		if cand.TargetID != "" && db.Where("id = ? AND req_id = ?", cand.TargetID, reqObj.ID).First(&existing).Error == nil {
			found = true
		}

		if cand.Action == model.CandidateActionDismiss {
			if !found {
				return model.MergeStatusFailed, "", "未找到目标风险假设"
			}
			existing.Status = "rejected"
			if err := db.Save(&existing).Error; err != nil {
				return model.MergeStatusFailed, existing.ID, fmt.Sprintf("更新风险假设状态失败: %v", err)
			}
			return model.MergeStatusMerged, existing.ID, "已将风险假设标记为 rejected"
		}
		if cand.Action == model.CandidateActionReviewNeeded {
			if !found {
				return model.MergeStatusFailed, "", "未找到目标风险假设"
			}
			existing.Status = "open"
			if err := db.Save(&existing).Error; err != nil {
				return model.MergeStatusFailed, existing.ID, fmt.Sprintf("更新风险假设状态失败: %v", err)
			}
			return model.MergeStatusMerged, existing.ID, "已将风险假设重新打开待复核（open）"
		}

		decision := strings.TrimSpace(p.Decision)
		if decision == "" {
			decision = cand.Title
		}
		triggerCond := strings.TrimSpace(p.TriggerCond)
		if triggerCond == "" {
			triggerCond = cand.Reason
		}
		cost := strings.ToLower(strings.TrimSpace(p.CostIfWrong))
		if cost == "" {
			cost = "medium"
		}
		srcRefs := p.SourceRefs
		if srcRefs == nil {
			srcRefs = []string{}
		}
		affects := p.Affects
		if affects == nil {
			affects = []string{}
		}
		srcJSON, _ := json.Marshal(srcRefs)
		affJSON, _ := json.Marshal(affects)

		if found {
			existing.Decision = decision
			if triggerCond != "" {
				existing.TriggerCond = triggerCond
			}
			if strings.TrimSpace(p.CostIfWrong) != "" {
				existing.CostIfWrong = cost
			}
			if len(p.SourceRefs) > 0 {
				existing.SourceRefs = srcJSON
			}
			if len(p.Affects) > 0 {
				existing.Affects = affJSON
			}
			if strings.TrimSpace(p.Status) != "" {
				existing.Status = strings.ToLower(strings.TrimSpace(p.Status))
			}
			if err := db.Save(&existing).Error; err != nil {
				return model.MergeStatusFailed, existing.ID, fmt.Sprintf("更新风险假设失败: %v", err)
			}
			return model.MergeStatusMerged, existing.ID, "已更新风险假设"
		}

		origin := strings.ToLower(strings.TrimSpace(p.Origin))
		if origin == "" {
			origin = "human"
		}
		st := strings.ToLower(strings.TrimSpace(p.Status))
		if st == "" {
			st = "open"
		}
		rec := clarify.Assumption{
			ID:          newMCPID("asm"),
			ReqID:       reqObj.ID,
			Decision:    decision,
			SourceRefs:  srcJSON,
			TriggerCond: triggerCond,
			CostIfWrong: cost,
			Affects:     affJSON,
			Origin:      origin,
			Status:      st,
			CreatedAt:   now,
		}
		if err := db.Create(&rec).Error; err != nil {
			return model.MergeStatusFailed, "", fmt.Sprintf("新增风险假设失败: %v", err)
		}
		return model.MergeStatusMerged, rec.ID, "已新增风险假设"
	}

	return model.MergeStatusFailed, "", fmt.Sprintf("不支持的合并组合: target_type=%s, action=%s", cand.TargetType, cand.Action)
}

func (e *Engine) refreshArtifactHash(db *gorm.DB, artifactID string, now time.Time) {
	var blocks []model.Block
	if err := db.Where("artifact_id = ?", artifactID).Find(&blocks).Error; err != nil {
		return
	}
	hashes := make(map[string]string, len(blocks))
	for _, b := range blocks {
		hashes[b.Anchor] = b.ContentHash
	}
	_ = db.Model(&model.Artifact{}).Where("id = ?", artifactID).Updates(map[string]any{
		"content_hash": contenthash.DigestArtifact(hashes),
		"updated_at":   now,
	}).Error
}
