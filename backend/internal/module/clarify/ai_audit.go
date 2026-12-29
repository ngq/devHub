package clarify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/gitprobe"
)

// UpdateReqTarget 绑定需求的代码接地目标仓库与基准分支（如 dev / release/v2.0）。
func (s *Store) UpdateReqTarget(ctx context.Context, reqID, repoID, branch string) (*model.Req, error) {
	res := s.data.DB(ctx).Model(&model.Req{}).Where("id = ? AND archived_at IS NULL", reqID).Updates(map[string]any{
		"target_repo_id": strings.TrimSpace(repoID),
		"target_branch":  strings.TrimSpace(branch),
		"updated_at":     time.Now().UTC(),
	})
	if res.Error != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("更新需求目标分支失败: %v", res.Error))
	}
	if res.RowsAffected == 0 {
		return nil, pkgerr.NotFound("需求不存在或已归档")
	}
	return s.GetReq(ctx, reqID)
}

func (s *Store) getRawPRD(ctx context.Context, reqID string) (string, error) {
	var row struct {
		ContentMD string `gorm:"column:content_md"`
	}
	err := s.data.DB(ctx).Raw(`
		SELECT b.content_md
		FROM dh_block b
		JOIN dh_artifact a ON a.id = b.artifact_id
		WHERE a.req_id = ? AND a.kind = 'req_spec'
		ORDER BY CASE WHEN b.anchor = 'raw_prd' THEN 0 ELSE 1 END, b.updated_at DESC
		LIMIT 1
	`, reqID).Scan(&row).Error
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(row.ContentMD), nil
}

func (s *Store) getLLMConfig(ctx context.Context) (*model.LLMConfig, error) {
	var cfg model.LLMConfig
	if err := s.data.DB(ctx).Where("id = ?", "default").First(&cfg).Error; err != nil {
		return nil, pkgerr.BadRequest("尚未配置大模型（请先在「PAT & MCP / 模型配置」中配置 OpenAI 兼容 API Key）")
	}
	if !cfg.Enabled || strings.TrimSpace(cfg.APIKey) == "" {
		return nil, pkgerr.BadRequest("大模型未启用或未填写 API Key，请先完成配置")
	}
	return &cfg, nil
}

func (s *Store) getRepoByID(ctx context.Context, repoID string) (*model.Repo, error) {
	var repo model.Repo
	if err := s.data.DB(ctx).Where("id = ?", repoID).First(&repo).Error; err != nil {
		return nil, pkgerr.NotFound("目标代码仓库不存在")
	}
	return &repo, nil
}

func (s *Service) UpdateReqTarget(ctx context.Context, reqID, repoID, branch string) (*model.Req, error) {
	return s.store.UpdateReqTarget(ctx, reqID, repoID, branch)
}

// AIAuditInput 方式 B：Web 端一键触发大模型读 PRD + 读指定分支源码生成澄清条目。
type AIAuditInput struct {
	ReqID    string `json:"req_id"`
	RepoID   string `json:"repo_id"`
	Branch   string `json:"branch"`
	MaxTurns int    `json:"max_turns"`
}

// AIAuditResult 返回 AI 审阅落库统计与工具调用记录。
type AIAuditResult struct {
	OK                  bool     `json:"ok"`
	Model               string   `json:"model"`
	RepoName            string   `json:"repo_name,omitempty"`
	Branch              string   `json:"branch,omitempty"`
	ToolCalls           []string `json:"tool_calls"`
	CreatedEntries      int      `json:"created_entries"`
	CreatedAssumptions  int      `json:"created_assumptions"`
	CreatedChangePoints int      `json:"created_change_points"`
	Summary             string   `json:"summary"`
}

type chatMessage struct {
	Role       string         `json:"role"`
	Content    any            `json:"content,omitempty"`
	ToolCalls  []chatToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
	Name       string         `json:"name,omitempty"`
}

type chatToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type aiAuditPayload struct {
	Summary      string `json:"summary"`
	Entries      []struct {
		Code     string `json:"code"`
		GroupKey string `json:"group_key"`
		Severity string `json:"severity"`
		Title    string `json:"title"`
		Kind     string `json:"kind"`
		BodyMD   string `json:"body_md"`
	} `json:"entries"`
	Assumptions []struct {
		Decision    string `json:"decision"`
		TriggerCond string `json:"trigger_cond"`
		CostIfWrong string `json:"cost_if_wrong"`
	} `json:"assumptions"`
	ChangePoints []struct {
		Code        string `json:"code"`
		Type        string `json:"type"`
		ReqText     string `json:"req_text"`
		Current     string `json:"current"`
		Target      string `json:"target"`
		Gap         string `json:"gap"`
		CostIfWrong string `json:"cost_if_wrong"`
	} `json:"change_points"`
}

// AuditProgressEvent 描述方式 B SSE 实时进度事件帧。
type AuditProgressEvent struct {
	Stage   string         `json:"stage"` // init|llm_turn|tool_call|tool_done|saving|done|error
	Message string         `json:"message"`
	Turn    int            `json:"turn,omitempty"`
	Tool    string         `json:"tool,omitempty"`
	Detail  string         `json:"detail,omitempty"`
	Result  *AIAuditResult `json:"result,omitempty"`
}

// RunAIAudit 同步执行方式 B（内部复用流式实现）。
func (s *Service) RunAIAudit(ctx context.Context, in AIAuditInput) (*AIAuditResult, error) {
	return s.RunAIAuditStream(ctx, in, nil)
}

// RunAIAuditStream 执行方式 B：基于 PRD 与服务端只读 Git 分支源码，通过 OpenAI 兼容 Tool Calling 生成澄清项并实时回调进度。
func (s *Service) RunAIAuditStream(ctx context.Context, in AIAuditInput, onEvent func(AuditProgressEvent)) (*AIAuditResult, error) {
	emit := func(ev AuditProgressEvent) {
		if onEvent != nil {
			onEvent(ev)
		}
	}

	emit(AuditProgressEvent{Stage: "init", Message: "正在加载需求 PRD 与大模型配置…"})
	reqObj, err := s.store.GetReq(ctx, in.ReqID)
	if err != nil {
		return nil, err
	}
	cfg, err := s.store.getLLMConfig(ctx)
	if err != nil {
		return nil, err
	}
	prd, err := s.store.getRawPRD(ctx, in.ReqID)
	if err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("读取需求文档失败: %v", err))
	}
	if prd == "" {
		return nil, pkgerr.BadRequest("当前需求还没有编写 PRD 正文，请先在「需求文档 (PRD)」中保存需求内容")
	}

	repoID := strings.TrimSpace(in.RepoID)
	if repoID == "" {
		repoID = reqObj.TargetRepoID
	}
	branch := strings.TrimSpace(in.Branch)
	if branch == "" {
		branch = reqObj.TargetBranch
	}

	var repo *model.Repo
	if repoID != "" {
		repo, err = s.store.getRepoByID(ctx, repoID)
		if err != nil {
			return nil, err
		}
		if branch == "" {
			branch = repo.DefaultBranch
		}
		if branch == "" {
			branch = "HEAD"
		}
		_, _ = s.store.UpdateReqTarget(ctx, in.ReqID, repo.ID, branch)
		emit(AuditProgressEvent{
			Stage:   "init",
			Message: fmt.Sprintf("已锁定只读代码基准：%s @ %s（模型：%s）", repo.Name, branch, cfg.Model),
		})
	} else {
		emit(AuditProgressEvent{
			Stage:   "init",
			Message: fmt.Sprintf("未绑定代码库，将基于 PRD 原文执行四维审阅（模型：%s）", cfg.Model),
		})
	}

	maxTurns := in.MaxTurns
	if maxTurns <= 0 || maxTurns > 8 {
		maxTurns = 5
	}

	systemPrompt := `你是 DevHub 中大型需求研发协同平台的资深需求审阅与架构师助手。
你的任务是基于用户提供的 PRD 文档，并在挂载了代码仓库时主动调用只读工具核对指定分支的真实源码，严格按以下原则输出需要人工拍板的澄清疑点：
1. 按业务模块分组（group_key，如 auth / order / billing / general）；
2. 严重度分级（severity）：blocking | high | medium | low；
3. 使用产品经理能看懂的业务语言三段式（现状与冲突 / 业务影响 / 候选方案），绝不堆砌代码黑话；
4. 候选方案请用「方案 A：...」「方案 B：...」格式书写，便于前端生成一键采纳按钮；
5. 代码里能直接查到确定事实的不要问产品，而是记入 change_points；隐含业务前提记入 assumptions。

当你完成源码核查后，请仅输出一个合法的 JSON 对象（不要用 markdown 代码块包裹），结构如下：
{
  "summary": "本次审阅总结",
  "entries": [
    {"code":"Q-001","group_key":"order","severity":"blocking","title":"标题","kind":"question","body_md":"**现状与冲突**：...\n\n**业务影响**：...\n\n- 方案 A：...\n- 方案 B：..."}
  ],
  "assumptions": [
    {"decision":"假设内容","trigger_cond":"何时触发","cost_if_wrong":"high"}
  ],
  "change_points": [
    {"code":"CP-001","type":"modify","req_text":"需求描述","current":"现有代码行为","target":"目标行为","gap":"差距说明","cost_if_wrong":"high"}
  ]
}`

	userMsg := fmt.Sprintf("需求编号：%s\n需求标题：%s\n", reqObj.Key, reqObj.Title)
	if repo != nil {
		userMsg += fmt.Sprintf("关联只读仓库：%s（基准分支：%s）。请先调用 list_files / read_file / search_code 核查关键实现，再输出最终 JSON。\n\n", repo.Name, branch)
	} else {
		userMsg += "（当前未绑定代码仓库，请基于 PRD 文档本身进行四维审阅并直接输出最终 JSON。）\n\n"
	}
	if existingEntries, listErr := s.store.ListEntryStates(ctx, in.ReqID, "", "", ""); listErr == nil && len(existingEntries) > 0 {
		var activeLines, dismissedLines []string
		for _, e := range existingEntries {
			if e.State == "dismissed" {
				reason := strings.TrimSpace(e.DismissedReason)
				if reason == "" {
					reason = "人工已撤回"
				}
				dismissedLines = append(dismissedLines, fmt.Sprintf("- [%s] %s（已撤回原因：%s）", e.Code, e.Title, reason))
			} else {
				activeLines = append(activeLines, fmt.Sprintf("- [%s] (%s/%s) %s", e.Code, e.State, e.Severity, e.Title))
			}
		}
		if len(activeLines) > 0 {
			userMsg += "=== 已有澄清条目（请勿重复创建同义条目） ===\n" + strings.Join(activeLines, "\n") + "\n\n"
		}
		if len(dismissedLines) > 0 {
			userMsg += "=== 已撤回条目及撤回依据（禁止重复提问已撤回的问题） ===\n" + strings.Join(dismissedLines, "\n") + "\n\n"
		}
	}
	userMsg += "=== PRD 原文 ===\n" + prd

	messages := []chatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userMsg},
	}

	var tools []any
	if repo != nil {
		tools = buildReadOnlyGitTools()
	}

	var toolLogs []string
	var finalText string

	for turn := 0; turn < maxTurns; turn++ {
		emit(AuditProgressEvent{
			Stage:   "llm_turn",
			Turn:    turn + 1,
			Message: fmt.Sprintf("第 %d 轮推理：大模型正在分析需求与上下文…", turn+1),
		})
		respMsg, err := callOpenAICompat(ctx, cfg, messages, tools)
		if err != nil {
			return nil, pkgerr.BadRequest(fmt.Sprintf("调用大模型失败: %v", err))
		}
		messages = append(messages, *respMsg)

		if len(respMsg.ToolCalls) == 0 || repo == nil {
			if s, ok := respMsg.Content.(string); ok {
				finalText = s
			}
			break
		}

		for _, tc := range respMsg.ToolCalls {
			emit(AuditProgressEvent{
				Stage:   "tool_call",
				Turn:    turn + 1,
				Tool:    tc.Function.Name,
				Detail:  truncateStr(tc.Function.Arguments, 120),
				Message: formatToolProgress(tc.Function.Name, tc.Function.Arguments),
			})
			toolOut := execReadOnlyGitTool(ctx, repo.LocalPath, branch, tc.Function.Name, tc.Function.Arguments)
			toolLogs = append(toolLogs, fmt.Sprintf("%s(%s)", tc.Function.Name, truncateStr(tc.Function.Arguments, 80)))
			emit(AuditProgressEvent{
				Stage:   "tool_done",
				Turn:    turn + 1,
				Tool:    tc.Function.Name,
				Message: fmt.Sprintf("探针 %s 返回 %d 字符", tc.Function.Name, len(toolOut)),
			})
			messages = append(messages, chatMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
				Content:    toolOut,
			})
		}

		// 最后一轮强制收敛输出 JSON
		if turn == maxTurns-2 {
			tools = nil
			messages = append(messages, chatMessage{
				Role:    "user",
				Content: "请立即基于以上信息输出最终 JSON 结果，不要再调用工具。",
			})
		}
	}

	emit(AuditProgressEvent{Stage: "saving", Message: "正在解析审阅结果并写入澄清工作台…"})

	parsed, err := parseAIAuditJSON(finalText)
	if err != nil {
		return nil, pkgerr.BadRequest(fmt.Sprintf("解析大模型审阅结果失败: %v（原始返回片段: %s）", err, truncateStr(finalText, 220)))
	}

	batchIn := BatchUpsertInput{ReqID: in.ReqID}
	for i, e := range parsed.Entries {
		code := strings.TrimSpace(e.Code)
		if code == "" {
			code = fmt.Sprintf("Q-%03d", i+1)
		}
		sev := strings.ToLower(strings.TrimSpace(e.Severity))
		if sev != "blocking" && sev != "high" && sev != "medium" && sev != "low" {
			sev = "high"
		}
		group := strings.TrimSpace(e.GroupKey)
		if group == "" {
			group = "general"
		}
		batchIn.Entries = append(batchIn.Entries, model.Entry{
			Code:      code,
			GroupKey:  group,
			Severity:  sev,
			Title:     strings.TrimSpace(e.Title),
			Kind:      "question",
			BodyMD:    strings.TrimSpace(e.BodyMD),
			SortOrder: i + 1,
		})
	}
	for _, a := range parsed.Assumptions {
		if strings.TrimSpace(a.Decision) == "" {
			continue
		}
		cost := strings.ToLower(strings.TrimSpace(a.CostIfWrong))
		if cost != "high" && cost != "medium" && cost != "low" {
			cost = "medium"
		}
		batchIn.Assumptions = append(batchIn.Assumptions, Assumption{
			Decision:    strings.TrimSpace(a.Decision),
			TriggerCond: strings.TrimSpace(a.TriggerCond),
			CostIfWrong: cost,
			Origin:      "ai",
			Status:      "open",
		})
	}
	for i, cp := range parsed.ChangePoints {
		if strings.TrimSpace(cp.ReqText) == "" && strings.TrimSpace(cp.Gap) == "" {
			continue
		}
		cpType := strings.ToLower(strings.TrimSpace(cp.Type))
		if cpType != "reuse" && cpType != "modify" && cpType != "conflict" && cpType != "add" {
			cpType = "modify"
		}
		cost := strings.ToLower(strings.TrimSpace(cp.CostIfWrong))
		if cost != "high" && cost != "medium" && cost != "low" {
			cost = "medium"
		}
		code := strings.TrimSpace(cp.Code)
		if code == "" {
			code = fmt.Sprintf("CP-%03d", i+1)
		}
		batchIn.ChangePoints = append(batchIn.ChangePoints, ChangePoint{
			Code:        code,
			Type:        cpType,
			ReqText:     strings.TrimSpace(cp.ReqText),
			Current:     strings.TrimSpace(cp.Current),
			Target:      strings.TrimSpace(cp.Target),
			Gap:         strings.TrimSpace(cp.Gap),
			CostIfWrong: cost,
		})
	}

	if len(batchIn.Entries) > 0 || len(batchIn.Assumptions) > 0 || len(batchIn.ChangePoints) > 0 {
		if _, err := s.BatchUpsert(ctx, batchIn); err != nil {
			return nil, err
		}
	}

	res := &AIAuditResult{
		OK:                  true,
		Model:               cfg.Model,
		Branch:              branch,
		ToolCalls:           toolLogs,
		CreatedEntries:      len(batchIn.Entries),
		CreatedAssumptions:  len(batchIn.Assumptions),
		CreatedChangePoints: len(batchIn.ChangePoints),
		Summary:             parsed.Summary,
	}
	if repo != nil {
		res.RepoName = repo.Name
	}
	return res, nil
}

func buildReadOnlyGitTools() []any {
	return []any{
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "list_files",
				"description": "列出目标分支的代码文件目录列表（只读）",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"prefix": map[string]any{"type": "string", "description": "可选子目录前缀，如 internal/module"},
					},
				},
			},
		},
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "read_file",
				"description": "读取目标分支指定文件的源码内容（只读，最多返回前 6000 字符）",
				"parameters": map[string]any{
					"type":     "object",
					"required": []string{"path"},
					"properties": map[string]any{
						"path": map[string]any{"type": "string", "description": "相对仓库根的文件路径"},
					},
				},
			},
		},
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "search_code",
				"description": "在目标分支源码中按关键词 grep 检索匹配行（只读）",
				"parameters": map[string]any{
					"type":     "object",
					"required": []string{"query"},
					"properties": map[string]any{
						"query": map[string]any{"type": "string", "description": "检索关键词或符号名"},
					},
				},
			},
		},
	}
}

func execReadOnlyGitTool(ctx context.Context, repoPath, branch, name, rawArgs string) string {
	var args map[string]any
	_ = json.Unmarshal([]byte(rawArgs), &args)
	prober := gitprobe.NewProber(repoPath)

	switch name {
	case "list_files":
		prefix, _ := args["prefix"].(string)
		files, err := gitprobe.ListTreeFiles(ctx, repoPath, branch, prefix, 150)
		if err != nil {
			return fmt.Sprintf("ERROR: %v", err)
		}
		return strings.Join(files, "\n")
	case "read_file":
		path, _ := args["path"].(string)
		data, err := prober.ReadFile(ctx, branch, path)
		if err != nil {
			return fmt.Sprintf("ERROR: %v", err)
		}
		return truncateStr(string(data), 6000)
	case "search_code":
		query, _ := args["query"].(string)
		matches, err := prober.Grep(ctx, branch, query, "")
		if err != nil {
			return fmt.Sprintf("ERROR: %v", err)
		}
		if len(matches) == 0 {
			return "NO_MATCHES"
		}
		if len(matches) > 50 {
			matches = matches[:50]
		}
		return truncateStr(strings.Join(matches, "\n"), 5000)
	default:
		return "ERROR: unknown tool"
	}
}

func callOpenAICompat(ctx context.Context, cfg *model.LLMConfig, messages []chatMessage, tools []any) (*chatMessage, error) {
	reqBody := map[string]any{
		"model":       cfg.Model,
		"messages":    messages,
		"temperature": 0.2,
	}
	if len(tools) > 0 {
		reqBody["tools"] = tools
		reqBody["tool_choice"] = "auto"
	}
	raw, _ := json.Marshal(reqBody)
	endpoint := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateStr(string(body), 300))
	}
	var out struct {
		Choices []struct {
			Message chatMessage `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	if len(out.Choices) == 0 {
		return nil, fmt.Errorf("大模型未返回有效 choices")
	}
	return &out.Choices[0].Message, nil
}

func parseAIAuditJSON(raw string) (*aiAuditPayload, error) {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, "{"); idx >= 0 {
		s = s[idx:]
	}
	if idx := strings.LastIndex(s, "}"); idx >= 0 {
		s = s[:idx+1]
	}
	var p aiAuditPayload
	if err := json.Unmarshal([]byte(s), &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "...(truncated)"
}

func formatToolProgress(name, rawArgs string) string {
	var args map[string]any
	_ = json.Unmarshal([]byte(rawArgs), &args)
	switch name {
	case "list_files":
		prefix, _ := args["prefix"].(string)
		if prefix != "" {
			return fmt.Sprintf("正在浏览源码目录：%s", prefix)
		}
		return "正在扫描仓库文件目录树…"
	case "read_file":
		path, _ := args["path"].(string)
		return fmt.Sprintf("正在读取源码文件：%s", path)
	case "search_code":
		query, _ := args["query"].(string)
		return fmt.Sprintf("正在源码中检索关键词：%s", query)
	default:
		return fmt.Sprintf("正在调用探针：%s", name)
	}
}
