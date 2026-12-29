package artifact

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/contenthash"
	"github.com/ngq/admin-platform/internal/pkg/errors"
)

// CreateArtifact 创建通用产物（api_contract / data_contract / ui_spec / impl_plan 等）。
func (s *Service) CreateArtifact(ctx context.Context, reqID, kind, stage, title, ownerRole, ownerActor string) (*model.Artifact, error) {
	if strings.TrimSpace(reqID) == "" || strings.TrimSpace(kind) == "" || strings.TrimSpace(title) == "" {
		return nil, errors.BadRequest("req_id、kind、title 不能为空")
	}
	if stage == "" {
		stage = defaultStageForKind(kind)
	}
	if ownerRole == "" {
		ownerRole = defaultRoleForKind(kind)
	}
	return s.store.CreateArtifact(ctx, &model.Artifact{
		ReqID:      reqID,
		Kind:       kind,
		Stage:      stage,
		Title:      title,
		Status:     "draft",
		OwnerRole:  ownerRole,
		OwnerActor: ownerActor,
		Version:    "v0.1",
	})
}

func defaultStageForKind(kind string) string {
	switch kind {
	case "req_spec":
		return model.StageClarify
	case "api_contract", "data_contract", "ui_spec":
		return model.StageDesign
	case "impl_plan":
		return model.StagePlan
	case "be_impl":
		return model.StageImplBE
	case "fe_impl":
		return model.StageImplFE
	case "test_case", "test_report":
		return model.StageTest
	case "acceptance":
		return model.StageAccept
	default:
		return model.StageDesign
	}
}

func defaultRoleForKind(kind string) string {
	switch kind {
	case "req_spec", "acceptance":
		return "product"
	case "ui_spec", "fe_impl":
		return "frontend"
	case "test_case", "test_report":
		return "qa"
	default:
		return "dev"
	}
}

// ManageDependency 登记同需求上游依赖或执行 rebase（强制不变量：两端 artifact 必须同 req_id）。
func (s *Service) ManageDependency(ctx context.Context, fromArtifactID, toArtifactID string) (*ArtifactDependency, error) {
	if fromArtifactID == "" || toArtifactID == "" {
		return nil, errors.BadRequest("from_artifact_id 与 to_artifact_id 不能为空")
	}
	if fromArtifactID == toArtifactID {
		return nil, errors.BadRequest("产物不能依赖自身")
	}
	fromArt, err := s.store.GetArtifact(ctx, fromArtifactID)
	if err != nil {
		return nil, err
	}
	toArt, err := s.store.GetArtifact(ctx, toArtifactID)
	if err != nil {
		return nil, err
	}
	// 硬不变量：需求独立，严禁跨需求依赖边
	if fromArt.ReqID != toArt.ReqID {
		return nil, errors.Forbidden("违反需求独立性硬约束：严禁在不同需求之间建立产物依赖边")
	}
	return s.store.UpsertDependency(ctx, &ArtifactDependency{
		ReqID:          fromArt.ReqID,
		FromArtifactID: fromArt.ID,
		ToArtifactID:   toArt.ID,
		ToVersion:      toArt.Version,
		ToHash:         toArt.ContentHash,
	})
}

func (s *Service) ListDependencies(ctx context.Context, artifactID string) ([]ArtifactDependency, []StaleArtifactRow, error) {
	deps, err := s.store.ListDependenciesByArtifact(ctx, artifactID)
	if err != nil {
		return nil, nil, err
	}
	stale, err := s.store.ListStaleArtifacts(ctx, "", artifactID)
	if err != nil {
		return nil, nil, err
	}
	return deps, stale, nil
}

// MaterializeContextPack 基于统一 PlanInput 物化裁剪后的不可变上下文包快照（仅消费 confirmed 块，显式暴露未决/待核实标记）。
func (s *Service) MaterializeContextPack(ctx context.Context, reqID, stage, actorID string, include, exclude []string) (*ContextPack, error) {
	if strings.TrimSpace(reqID) == "" || strings.TrimSpace(stage) == "" {
		return nil, errors.BadRequest("req_id 与 stage 不能为空")
	}
	planInput, err := s.BuildPlanInput(ctx, reqID)
	if err != nil {
		return nil, err
	}
	arts, err := s.store.ListArtifacts(ctx, reqID, "")
	if err != nil {
		return nil, err
	}
	wantSection := func(sec string) bool {
		if len(exclude) > 0 && slices.Contains(exclude, sec) {
			return false
		}
		if len(include) > 0 {
			return slices.Contains(include, sec)
		}
		return true
	}

	consumed := make([]map[string]any, 0, len(arts))
	payload := map[string]any{
		"req_id":        reqID,
		"stage":         stage,
		"risk_level":    planInput.RiskLevel,
		"current_stage": planInput.CurrentStage,
	}

	artifactsMap := make(map[string]any)
	for _, a := range arts {
		blocks, blkErr := s.store.ListBlocks(ctx, a.ID, nil)
		if blkErr != nil {
			return nil, blkErr
		}
		confirmedBlocks := make([]model.Block, 0, len(blocks))
		for _, b := range blocks {
			if b.Origin == model.OriginConfirmed {
				confirmedBlocks = append(confirmedBlocks, b)
			}
		}
		consumed = append(consumed, map[string]any{
			"artifact_id": a.ID,
			"kind":        a.Kind,
			"version":     a.Version,
			"hash":        a.ContentHash,
		})
		if wantSection(a.Kind) || wantSection(a.Kind+".blocks") {
			artifactsMap[a.Kind] = map[string]any{
				"artifact_id": a.ID,
				"version":     a.Version,
				"blocks":      confirmedBlocks,
			}
		}
	}
	payload["artifacts"] = artifactsMap

	if wantSection("confirmed_blocks") {
		payload["confirmed_blocks"] = planInput.ConfirmedBlocks
	}
	if wantSection("unresolved_entries") {
		payload["unresolved_entries"] = planInput.UnresolvedEntries
	}
	if wantSection("open_verifications") {
		payload["open_verifications"] = planInput.OpenVerifications
	}
	if wantSection("change_points") {
		payload["change_points"] = planInput.ChangePoints
	}
	if wantSection("ac_anchors") {
		payload["ac_anchors"] = planInput.ACAnchors
	}
	if wantSection("impl_plan.tasks") || wantSection("tasks") {
		payload["tasks"] = planInput.Tasks
	}

	hash, err := contenthash.DigestCanonicalJSON(payload)
	if err != nil {
		return nil, errors.InternalError("计算上下文包哈希失败")
	}
	consumedJSON, _ := json.Marshal(consumed)
	payloadJSON, _ := json.Marshal(payload)

	return s.store.AppendContextPack(ctx, &ContextPack{
		ReqID:       reqID,
		Stage:       stage,
		Consumed:    consumedJSON,
		Payload:     payloadJSON,
		ContentHash: hash,
		CreatedBy:   actorID,
	})
}

// SubmitReview 提交 block 级评审（硬禁止 AI 评审；同角色评审自己不可 reject）。
func (s *Service) SubmitReview(ctx context.Context, artifactID, reviewerID, reviewerRole, actorKind, verdict, summary string, comments []ReviewComment) (*Review, error) {
	if strings.EqualFold(actorKind, "ai") || strings.EqualFold(reviewerRole, "ai") {
		return nil, errors.Forbidden("AI 角色禁止执行评审")
	}
	switch verdict {
	case "approve", "request_changes", "reject":
	default:
		return nil, errors.BadRequest("verdict 必须为 approve | request_changes | reject")
	}
	art, err := s.store.GetArtifact(ctx, artifactID)
	if err != nil {
		return nil, err
	}
	if verdict == "reject" && art.OwnerActor != "" && art.OwnerActor == reviewerID {
		return nil, errors.BadRequest("不可 reject 自己主责的产物（可改用 request_changes 留痕）")
	}
	return s.store.SubmitReviewTx(ctx, art, &Review{
		ArtifactID:   art.ID,
		ReviewerID:   reviewerID,
		ReviewerRole: reviewerRole,
		Verdict:      verdict,
		Summary:      strings.TrimSpace(summary),
	}, comments)
}

func (s *Service) ListReviews(ctx context.Context, artifactID string) ([]Review, []ReviewComment, error) {
	return s.store.ListReviews(ctx, artifactID)
}

// UpsertImplTasks 批量写入实施计划任务，在落库前执行严格 cp_refs / ac_refs 归属校验与 Kahn 拓扑环检测。
func (s *Service) UpsertImplTasks(ctx context.Context, reqID, artifactID string, tasks []ImplTask) ([]ImplTask, error) {
	reqID = strings.TrimSpace(reqID)
	if reqID == "" {
		return nil, errors.BadRequest("req_id 不能为空")
	}

	// 严格校验所有 cp_refs 与 ac_refs 均归属于当前 req_id 且真实存在
	if err := s.validateImplTaskRefs(ctx, reqID, tasks); err != nil {
		return nil, err
	}

	if artifactID == "" {
		arts, err := s.store.ListArtifacts(ctx, reqID, "impl_plan")
		if err != nil {
			return nil, err
		}
		if len(arts) > 0 {
			artifactID = arts[0].ID
		} else {
			created, err := s.CreateArtifact(ctx, reqID, "impl_plan", model.StagePlan, "实施计划 (impl_plan)", "dev", "")
			if err != nil {
				return nil, err
			}
			artifactID = created.ID
		}
	}

	existing, err := s.store.ListImplTasks(ctx, reqID)
	if err != nil {
		return nil, err
	}
	merged := mergeTasksForCycleCheck(existing, tasks)
	if hasCycle, cycleNodes := DetectTaskCycle(merged); hasCycle {
		return nil, errors.BadRequest(fmt.Sprintf("实施任务依赖存在循环环路: %s", strings.Join(cycleNodes, " -> ")))
	}

	saved := make([]ImplTask, 0, len(tasks))
	for i := range tasks {
		t := tasks[i]
		t.ReqID = reqID
		t.ArtifactID = artifactID
		if t.Seq <= 0 {
			t.Seq = i + 1
		}
		res, err := s.store.UpsertImplTask(ctx, &t)
		if err != nil {
			return nil, err
		}
		saved = append(saved, *res)
	}
	return saved, nil
}

func (s *Service) validateImplTaskRefs(ctx context.Context, reqID string, tasks []ImplTask) error {
	needCPCheck := false
	needACCheck := false

	type parsedRefs struct {
		cpRefs []string
		acRefs []string
	}
	parsed := make([]parsedRefs, len(tasks))
	for i, t := range tasks {
		seq := t.Seq
		if seq <= 0 {
			seq = i + 1
		}
		cps, err := parseStringSliceJSON(t.CPRefs)
		if err != nil {
			return errors.BadRequest(fmt.Sprintf("任务 #%d (%s) 的 cp_refs 不是合法字符串数组: %v", seq, t.Title, err))
		}
		acs, err := parseStringSliceJSON(t.ACRefs)
		if err != nil {
			return errors.BadRequest(fmt.Sprintf("任务 #%d (%s) 的 ac_refs 不是合法字符串数组: %v", seq, t.Title, err))
		}
		if len(cps) > 0 {
			needCPCheck = true
		}
		if len(acs) > 0 {
			needACCheck = true
		}
		parsed[i] = parsedRefs{cpRefs: cps, acRefs: acs}
	}

	db := s.store.DB(ctx)

	var validCPs map[string]bool
	if needCPCheck {
		type cpKey struct {
			ID   string `gorm:"column:id"`
			Code string `gorm:"column:code"`
		}
		var rows []cpKey
		if err := db.Table("dh_change_point").Select("id, code").Where("req_id = ?", reqID).Find(&rows).Error; err != nil {
			return errors.InternalError(fmt.Sprintf("校验 cp_refs 失败: %v", err))
		}
		validCPs = make(map[string]bool, len(rows)*2)
		for _, r := range rows {
			if id := strings.TrimSpace(r.ID); id != "" {
				validCPs[id] = true
			}
			if code := strings.TrimSpace(r.Code); code != "" {
				validCPs[code] = true
			}
		}
	}

	var validACs map[string]bool
	if needACCheck {
		var anchors []string
		if err := db.Raw(`
			SELECT b.anchor
			FROM dh_block b
			JOIN dh_artifact a ON a.id = b.artifact_id
			WHERE a.req_id = ? AND a.kind = 'req_spec' AND b.anchor LIKE 'ac.%'
		`, reqID).Scan(&anchors).Error; err != nil {
			return errors.InternalError(fmt.Sprintf("校验 ac_refs 失败: %v", err))
		}
		validACs = make(map[string]bool, len(anchors))
		for _, anc := range anchors {
			if anc = strings.TrimSpace(anc); anc != "" {
				validACs[anc] = true
			}
		}
	}

	for i, t := range tasks {
		seq := t.Seq
		if seq <= 0 {
			seq = i + 1
		}
		for _, ref := range parsed[i].cpRefs {
			refTrim := strings.TrimSpace(ref)
			if refTrim == "" || !validCPs[refTrim] {
				return errors.BadRequest(fmt.Sprintf("任务 #%d (%s) 引用了无效或跨需求的 cp_ref %q（须匹配当前需求 dh_change_point 的 id 或 code）", seq, t.Title, ref))
			}
		}
		for _, ref := range parsed[i].acRefs {
			refTrim := strings.TrimSpace(ref)
			if refTrim == "" || !validACs[refTrim] {
				return errors.BadRequest(fmt.Sprintf("任务 #%d (%s) 引用了无效或跨需求的 ac_ref %q（须匹配当前需求 req_spec 的 ac.* 块 anchor）", seq, t.Title, ref))
			}
		}
	}
	return nil
}

func (s *Service) ListImplTasksWithCoverage(ctx context.Context, reqID string) ([]ImplTask, []UncoveredCPRow, error) {
	tasks, err := s.store.ListImplTasks(ctx, reqID)
	if err != nil {
		return nil, nil, err
	}
	uncovered, err := s.store.ListUncoveredCPs(ctx, reqID)
	if err != nil {
		return nil, nil, err
	}
	return tasks, uncovered, nil
}

func (s *Service) CreateChangeRequest(ctx context.Context, reqID, originReq, reason, baselineRef string) (*ChangeRequest, error) {
	if strings.TrimSpace(reqID) == "" || strings.TrimSpace(reason) == "" {
		return nil, errors.BadRequest("req_id 与 reason 不能为空")
	}
	return s.store.CreateChangeRequest(ctx, &ChangeRequest{
		ReqID:       reqID,
		OriginReq:   strings.TrimSpace(originReq),
		Reason:      strings.TrimSpace(reason),
		BaselineRef: strings.TrimSpace(baselineRef),
	})
}

func (s *Service) ListChangeRequests(ctx context.Context, reqID string) ([]ChangeRequest, error) {
	return s.store.ListChangeRequests(ctx, reqID)
}

func (s *Service) AcceptChangeRequest(ctx context.Context, crID, actorID, actorKind string) (*ChangeRequest, error) {
	if strings.EqualFold(actorKind, "ai") {
		return nil, errors.Forbidden("AI 角色禁止接受变更请求并重开冻结基线")
	}
	return s.store.AcceptChangeRequestTx(ctx, crID, actorID)
}

func mergeTasksForCycleCheck(existing, incoming []ImplTask) []ImplTask {
	byID := make(map[string]ImplTask, len(existing)+len(incoming))
	for _, t := range existing {
		if t.ID != "" {
			byID[t.ID] = t
		}
	}
	for _, t := range incoming {
		id := t.ID
		if id == "" {
			id = fmt.Sprintf("seq:%d", t.Seq)
		}
		t.ID = id
		byID[id] = t
	}
	out := make([]ImplTask, 0, len(byID))
	for _, t := range byID {
		out = append(out, t)
	}
	return out
}

// DetectTaskCycle 使用 Kahn 算法检测实施任务依赖图是否有环。
func DetectTaskCycle(tasks []ImplTask) (bool, []string) {
	inDegree := make(map[string]int, len(tasks))
	adj := make(map[string][]string, len(tasks))
	for _, t := range tasks {
		if _, ok := inDegree[t.ID]; !ok {
			inDegree[t.ID] = 0
		}
	}
	for _, t := range tasks {
		var deps []string
		_ = json.Unmarshal(t.DependsOn, &deps)
		for _, depID := range deps {
			depID = strings.TrimSpace(depID)
			if depID == "" {
				continue
			}
			if _, ok := inDegree[depID]; !ok {
				continue
			}
			adj[depID] = append(adj[depID], t.ID)
			inDegree[t.ID]++
		}
	}

	queue := make([]string, 0, len(tasks))
	for id, deg := range inDegree {
		if deg == 0 {
			queue = append(queue, id)
		}
	}
	visited := 0
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		visited++
		for _, nxt := range adj[cur] {
			inDegree[nxt]--
			if inDegree[nxt] == 0 {
				queue = append(queue, nxt)
			}
		}
	}
	if visited == len(inDegree) {
		return false, nil
	}
	var cyclic []string
	for id, deg := range inDegree {
		if deg > 0 {
			cyclic = append(cyclic, id)
		}
	}
	slices.Sort(cyclic)
	return true, cyclic
}
