package artifact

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
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/gitprobe"
)

// SyncWorkItemsResult 返回从实施切片同步到工位看板的统计结果。
type SyncWorkItemsResult struct {
	OK           bool `json:"ok"`
	TotalTasks   int  `json:"total_tasks"`
	CreatedCount int  `json:"created_count"`
	SkippedCount int  `json:"skipped_count"`
}

// SyncImplTasksToWorkItems 将需求的垂直切片计划（dh_impl_task）幂等同步为工位看板卡片（dh_work_item）。
func (s *Service) SyncImplTasksToWorkItems(ctx context.Context, reqID, actorID string) (*SyncWorkItemsResult, error) {
	tasks, err := s.store.ListImplTasks(ctx, reqID)
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, errors.BadRequest("当前需求还没有实施切片，请先新增或用 AI 生成切片计划")
	}

	db := s.store.DB(ctx)
	var reqObj model.Req
	_ = db.Where("id = ?", reqID).First(&reqObj).Error

	var existing []WorkItem
	_ = db.Where("req_id = ?", reqID).Find(&existing).Error
	existingAnchors := map[string]bool{}
	for _, wi := range existing {
		if wi.SlotAnchor != "" {
			existingAnchors[wi.SlotAnchor] = true
		}
	}

	if actorID == "" {
		actorID = "dev"
	}

	created := 0
	skipped := 0
	now := time.Now().UTC()
	for _, t := range tasks {
		anchor := fmt.Sprintf("slice:%s", t.ID)
		if existingAnchors[anchor] {
			skipped++
			continue
		}
		role := strings.TrimSpace(t.OwnerRole)
		if role == "" {
			role = inferRoleFromTask(t.Title, t.VerifyCmd)
		}
		acRefs := t.ACRefs
		if len(acRefs) == 0 {
			acRefs = json.RawMessage(`[]`)
		}
		wi := WorkItem{
			ID:           newID("wi"),
			ArtifactID:   t.ArtifactID,
			ReqID:        reqID,
			SlotAnchor:   anchor,
			AssigneeID:   actorID,
			AssigneeRole: role,
			State:        "pending",
			GateSpec:     fmt.Sprintf("[%02d] %s", t.Seq, t.Title),
			ACRefs:       acRefs,
			Branch:       reqObj.TargetBranch,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if err := db.Create(&wi).Error; err != nil {
			return nil, errors.InternalError(fmt.Sprintf("同步工位失败: %v", err))
		}
		existingAnchors[anchor] = true
		created++
	}

	return &SyncWorkItemsResult{
		OK:           true,
		TotalTasks:   len(tasks),
		CreatedCount: created,
		SkippedCount: skipped,
	}, nil
}

func inferRoleFromTask(title, verifyCmd string) string {
	low := strings.ToLower(title + " " + verifyCmd)
	switch {
	case strings.Contains(low, "前端") || strings.Contains(low, "vue") || strings.Contains(low, "pnpm") || strings.Contains(low, "页面") || strings.Contains(low, "ui"):
		return "fe"
	case strings.Contains(low, "测试") || strings.Contains(low, "e2e") || strings.Contains(low, "qa"):
		return "qa"
	default:
		return "be"
	}
}

// PlanProgressEvent 描述 AI 一键拆切片 SSE 进度帧。
type PlanProgressEvent struct {
	Stage   string        `json:"stage"` // init|llm|saving|done|error
	Message string        `json:"message"`
	Result  *AIPlanResult `json:"result,omitempty"`
}

// AIPlanResult 返回 AI 拆切片落库统计。
type AIPlanResult struct {
	OK           bool   `json:"ok"`
	Model        string `json:"model"`
	CreatedTasks int    `json:"created_tasks"`
	Summary      string `json:"summary"`
}

type aiPlanPayload struct {
	Summary string `json:"summary"`
	Tasks   []struct {
		Code        string   `json:"code"`
		Seq         int      `json:"seq"`
		Title       string   `json:"title"`
		SliceType   string   `json:"slice_type"`
		OwnerRole   string   `json:"owner_role"`
		Description string   `json:"description"`
		ACRefs      []string `json:"ac_refs"`
		CPRefs      []string `json:"cp_refs"`
		DependsOn   []string `json:"depends_on"`
		VerifyCmd   string   `json:"verify_cmd"`
		Freedom     string   `json:"freedom"`
	} `json:"tasks"`
}

// RunAIPlanStream 基于统一 PlanInput（仅消费 confirmed 块，显式传入未决与待核实标记），通过 OpenAI 兼容模型流式生成无环垂直切片计划。
func (s *Service) RunAIPlanStream(ctx context.Context, reqID string, onEvent func(PlanProgressEvent)) (*AIPlanResult, error) {
	emit := func(ev PlanProgressEvent) {
		if onEvent != nil {
			onEvent(ev)
		}
	}

	db := s.store.DB(ctx)
	emit(PlanProgressEvent{Stage: "init", Message: "正在读取已确认规格、未决/待核实标记、变更点与模型配置…"})

	var reqObj model.Req
	if err := db.Where("id = ?", reqID).First(&reqObj).Error; err != nil {
		return nil, errors.NotFound("需求不存在")
	}

	var cfg model.LLMConfig
	if err := db.Where("id = ?", "default").First(&cfg).Error; err != nil || !cfg.Enabled || strings.TrimSpace(cfg.APIKey) == "" {
		return nil, errors.BadRequest("尚未配置或启用大模型，请先前往「PAT & MCP」配置 OpenAI 兼容 API Key")
	}

	planInput, err := s.BuildPlanInput(ctx, reqID)
	if err != nil {
		return nil, err
	}
	if len(planInput.ConfirmedBlocks) == 0 {
		return nil, errors.BadRequest("当前需求尚无已确认（confirmed）的规格或设计块，请先确认需求规格后再生成实施计划")
	}

	var specText strings.Builder
	for _, b := range planInput.ConfirmedBlocks {
		fmt.Fprintf(&specText, "### [%s] #%s (confirmed rev %d)\n%s\n\n", b.ArtifactKind, b.Anchor, b.Rev, b.ContentMD)
	}

	var cpText strings.Builder
	for _, cp := range planInput.ChangePoints {
		fmt.Fprintf(&cpText, "- %s [%s]: req=%s | current=%s | target=%s | gap=%s\n",
			cp.Code, cp.Type, cp.ReqText, cp.Current, cp.Target, cp.Gap)
	}

	var unresolvedText strings.Builder
	for _, ent := range planInput.UnresolvedEntries {
		fmt.Fprintf(&unresolvedText, "- %s [%s/%s]: %s\n", ent.Code, ent.Severity, ent.State, ent.Title)
	}

	var verifyText strings.Builder
	for _, vi := range planInput.OpenVerifications {
		fmt.Fprintf(&verifyText, "- %s [%s, due=%s, owner=%s]: %s\n", vi.Code, vi.Status, vi.DueStage, vi.OwnerRole, vi.FactNeeded)
	}

	// 若需求绑定了代码仓库，附带目标分支顶层目录树辅助切片规划
	var repoFiles string
	if reqObj.TargetRepoID != "" {
		var repo model.Repo
		if err := db.Where("id = ?", reqObj.TargetRepoID).First(&repo).Error; err == nil {
			branch := reqObj.TargetBranch
			if branch == "" {
				branch = repo.DefaultBranch
			}
			if files, fErr := gitprobe.ListTreeFiles(ctx, repo.LocalPath, branch, "", 120); fErr == nil && len(files) > 0 {
				repoFiles = strings.Join(files, "\n")
				emit(PlanProgressEvent{
					Stage:   "init",
					Message: fmt.Sprintf("已加载目标分支 %s @ %s 的 %d 个代码文件路径", repo.Name, branch, len(files)),
				})
			}
		}
	}

	emit(PlanProgressEvent{Stage: "llm", Message: fmt.Sprintf("正在调用 %s 拆解无环垂直切片计划（风险档位：%s）…", cfg.Model, planInput.RiskLevel)})

	verifyRule := `1. 每个切片必须有清晰的标题、角色（owner_role）、简要说明（description）、合理的前置依赖（depends_on 写前置切片的 id 如 t_01，严禁成环）与适配项目实际技术栈的验证步骤或命令（verify_cmd，切勿假设特定语言或硬编码无关测试框架）；`
	if planInput.RiskLevel == model.RiskLight {
		verifyRule = `1. 当前需求为轻量模式（risk_level=light）：每个切片需有清晰的标题、角色（owner_role）、简要说明（description）和无环依赖（depends_on）；允许非代码/人工核验步骤（verify_cmd 可填写人工验收步骤或留空，禁止强行编造无关自动化测试命令）；`
	}

	sysPrompt := fmt.Sprintf(`你是 DevHub 资深技术架构师。请严格基于已确认（confirmed）的规格与设计块、结构化变更点、AC 锚点以及可选的仓库文件列表，拆解出 3~8 个可独立交付与验证的垂直实施切片（impl_task）。
要求：
%s
2. 严禁把「未决澄清条目」或「待核实事项」当作已确认事实；若某切片受未决/待核实项影响，请在 description 中显式注明风险与前置核实要求；
3. cp_refs 只能填写给定变更点列表中的 code（或 id），尽量覆盖所有非 reuse 变更点；ac_refs 只能填写给定 AC 锚点列表中真实存在的 anchor（严禁臆造）；
4. 仅输出一个合法的 JSON 对象（不要用 markdown 代码块包裹）：
{
  "summary": "切片规划摘要",
  "tasks": [
    {"code":"T1","seq":1,"title":"[后端] 实现核心业务逻辑","slice_type":"vertical","owner_role":"be","description":"完成核心接口与单元测试","ac_refs":[],"cp_refs":[],"depends_on":[],"verify_cmd":"执行对应模块测试或接口验收步骤","freedom":"constrained"}
  ]
}`, verifyRule)

	userPrompt := fmt.Sprintf("需求：%s · %s（风险档位：%s，当前阶段：%s）\n\n=== 已确认规格与设计块（confirmed） ===\n%s",
		planInput.ReqKey, planInput.ReqTitle, planInput.RiskLevel, planInput.CurrentStage, specText.String())
	if len(planInput.ACAnchors) > 0 {
		userPrompt += "\n=== 可用 AC 锚点（ac_refs 白名单） ===\n" + strings.Join(planInput.ACAnchors, ", ") + "\n"
	}
	if cpText.Len() > 0 {
		userPrompt += "\n=== 结构化代码变更点（cp_refs 白名单） ===\n" + cpText.String()
	}
	if unresolvedText.Len() > 0 {
		userPrompt += "\n=== 未决澄清条目（不可当成已确认事实，请显式标注风险） ===\n" + unresolvedText.String()
	}
	if verifyText.Len() > 0 {
		userPrompt += "\n=== 待核实事项（尚未核实，请勿臆测结论） ===\n" + verifyText.String()
	}
	if repoFiles != "" {
		userPrompt += "\n=== 目标分支文件列表 ===\n" + repoFiles
	}

	rawResp, err := callPlanLLM(ctx, &cfg, sysPrompt, userPrompt)
	if err != nil {
		return nil, errors.BadRequest(fmt.Sprintf("调用大模型失败: %v", err))
	}

	emit(PlanProgressEvent{Stage: "saving", Message: "正在校验引用归属、无环依赖并保存切片计划…"})

	sJSON := strings.TrimSpace(rawResp)
	if idx := strings.Index(sJSON, "{"); idx >= 0 {
		sJSON = sJSON[idx:]
	}
	if idx := strings.LastIndex(sJSON, "}"); idx >= 0 {
		sJSON = sJSON[:idx+1]
	}
	var parsed aiPlanPayload
	if err := json.Unmarshal([]byte(sJSON), &parsed); err != nil {
		return nil, errors.BadRequest(fmt.Sprintf("解析切片 JSON 失败: %v", err))
	}
	if len(parsed.Tasks) == 0 {
		return nil, errors.BadRequest("大模型未生成任何有效切片任务")
	}

	tasks := make([]ImplTask, 0, len(parsed.Tasks))
	for i, item := range parsed.Tasks {
		seq := item.Seq
		if seq <= 0 {
			seq = i + 1
		}
		acJSON, _ := json.Marshal(nonNilSlice(item.ACRefs))
		cpJSON, _ := json.Marshal(nonNilSlice(item.CPRefs))
		depJSON, _ := json.Marshal(nonNilSlice(item.DependsOn))
		sliceType := item.SliceType
		if sliceType != "vertical" && sliceType != "horizontal" {
			sliceType = "vertical"
		}
		freedom := item.Freedom
		if freedom != "free" && freedom != "constrained" {
			freedom = "constrained"
		}
		code := strings.TrimSpace(item.Code)
		if code == "" {
			code = fmt.Sprintf("T%d", seq)
		}
		tasks = append(tasks, ImplTask{
			ID:          fmt.Sprintf("t_%02d", seq),
			Code:        code,
			Seq:         seq,
			Title:       strings.TrimSpace(item.Title),
			SliceType:   sliceType,
			OwnerRole:   strings.TrimSpace(item.OwnerRole),
			Description: strings.TrimSpace(item.Description),
			ACRefs:      acJSON,
			CPRefs:      cpJSON,
			DependsOn:   depJSON,
			VerifyCmd:   strings.TrimSpace(item.VerifyCmd),
			Freedom:     freedom,
			State:       "planned",
		})
	}

	saved, err := s.UpsertImplTasks(ctx, reqID, "", tasks)
	if err != nil {
		return nil, err
	}

	return &AIPlanResult{
		OK:           true,
		Model:        cfg.Model,
		CreatedTasks: len(saved),
		Summary:      parsed.Summary,
	}, nil
}

func nonNilSlice(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func callPlanLLM(ctx context.Context, cfg *model.LLMConfig, systemPrompt, userPrompt string) (string, error) {
	body := map[string]any{
		"model":       cfg.Model,
		"temperature": 0.2,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
	}
	raw, _ := json.Marshal(body)
	endpoint := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(respBytes))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("大模型未返回内容")
	}
	return out.Choices[0].Message.Content, nil
}
