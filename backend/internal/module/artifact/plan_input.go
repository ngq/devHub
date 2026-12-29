package artifact

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ngq/admin-platform/internal/model"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	"gorm.io/gorm"
)

// PlanConfirmedBlock 表示已确认（origin = 'confirmed'）的规格或设计块快照。
type PlanConfirmedBlock struct {
	ArtifactID   string `gorm:"column:artifact_id" json:"artifact_id"`
	ArtifactKind string `gorm:"column:artifact_kind" json:"artifact_kind"`
	Stage        string `gorm:"column:stage" json:"stage"`
	Anchor       string `gorm:"column:anchor" json:"anchor"`
	ContentMD    string `gorm:"column:content_md" json:"content_md"`
	Origin       string `gorm:"column:origin" json:"origin"`
	Rev          int    `gorm:"column:rev" json:"rev"`
}

// PlanUnresolvedEntry 表示尚未闭环（open/stale/reopened）的澄清条目。
type PlanUnresolvedEntry struct {
	ID            string `gorm:"column:id" json:"id"`
	Code          string `gorm:"column:code" json:"code"`
	GroupKey      string `gorm:"column:group_key" json:"group_key"`
	Severity      string `gorm:"column:severity" json:"severity"`
	Title         string `gorm:"column:title" json:"title"`
	State         string `gorm:"column:state" json:"state"`
	AwaitingReply bool   `gorm:"column:awaiting_reply" json:"awaiting_reply"`
	Applied       bool   `gorm:"column:applied" json:"applied"`
}

// PlanEntrySummary 表示已撤回（dismissed）澄清条目及其撤回理由摘要，供规划与 AI 上下文知晓已刻意撤回项。
type PlanEntrySummary struct {
	ID              string `gorm:"column:id" json:"id"`
	Code            string `gorm:"column:code" json:"code"`
	GroupKey        string `gorm:"column:group_key" json:"group_key"`
	Severity        string `gorm:"column:severity" json:"severity"`
	Title           string `gorm:"column:title" json:"title"`
	State           string `gorm:"column:state" json:"state"`
	DismissedReason string `gorm:"column:dismissed_reason" json:"dismissed_reason,omitempty"`
	Evidence        string `gorm:"column:evidence" json:"evidence,omitempty"`
	DismissedBy     string `gorm:"column:dismissed_by" json:"dismissed_by,omitempty"`
}

// PlanVerificationItem 表示尚未完成的待核实事项（open/stale）。
type PlanVerificationItem struct {
	ID               string `gorm:"column:id" json:"id"`
	Code             string `gorm:"column:code" json:"code"`
	CPID             string `gorm:"column:cp_id" json:"cp_id,omitempty"`
	FactNeeded       string `gorm:"column:fact_needed" json:"fact_needed"`
	RequiredMaterial string `gorm:"column:required_material" json:"required_material,omitempty"`
	OwnerRole        string `gorm:"column:owner_role" json:"owner_role"`
	DueStage         string `gorm:"column:due_stage" json:"due_stage"`
	Impact           string `gorm:"column:impact" json:"impact,omitempty"`
	Status           string `gorm:"column:status" json:"status"`
}

// PlanChangePoint 表示结构化代码差距项快照。
type PlanChangePoint struct {
	ID          string `gorm:"column:id" json:"id"`
	Code        string `gorm:"column:code" json:"code"`
	EntryID     string `gorm:"column:entry_id" json:"entry_id,omitempty"`
	Type        string `gorm:"column:type" json:"type"`
	ReqText     string `gorm:"column:req_text" json:"req_text,omitempty"`
	Current     string `gorm:"column:current_" json:"current"`
	Target      string `gorm:"column:target" json:"target"`
	Gap         string `gorm:"column:gap" json:"gap"`
	CostIfWrong string `gorm:"column:cost_if_wrong" json:"cost_if_wrong,omitempty"`
}

// PlanInput 为 Web AI 规划与 MCP 上下文包共用的统一计划输入快照。
type PlanInput struct {
	ReqID             string                 `json:"req_id"`
	ReqKey            string                 `json:"req_key,omitempty"`
	ReqTitle          string                 `json:"req_title,omitempty"`
	RiskLevel         string                 `json:"risk_level"`
	CurrentStage      string                 `json:"current_stage"`
	ConfirmedBlocks   []PlanConfirmedBlock   `json:"confirmed_blocks"`
	UnresolvedEntries []PlanUnresolvedEntry  `json:"unresolved_entries"`
	DismissedEntries  []PlanEntrySummary     `json:"dismissed_entries,omitempty"`
	OpenVerifications []PlanVerificationItem `json:"open_verifications"`
	ChangePoints      []PlanChangePoint      `json:"change_points"`
	ACAnchors         []string               `json:"ac_anchors"`
	Tasks             []ImplTask             `json:"tasks"`
}

// SourceCoverageSummary 为来源段落/附件覆盖统计摘要。
type SourceCoverageSummary struct {
	Total      int `json:"total"`
	Linked     int `json:"linked"`
	Background int `json:"background"`
	Duplicate  int `json:"duplicate"`
	Excluded   int `json:"excluded"`
	Unreadable int `json:"unreadable"`
	Unchecked  int `json:"unchecked"`
}

// TraceabilityEntry 表示追踪矩阵中关联的澄清条目摘要。
type TraceabilityEntry struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	Title string `json:"title"`
	State string `json:"state"`
}

// TraceabilityVerification 表示追踪矩阵中关联的待核实事项摘要。
type TraceabilityVerification struct {
	ID         string `json:"id"`
	Code       string `json:"code"`
	FactNeeded string `json:"fact_needed"`
	Status     string `json:"status"`
	DueStage   string `json:"due_stage"`
}

// TraceabilityTask 表示追踪矩阵中关联的实施任务摘要。
type TraceabilityTask struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	Seq   int    `json:"seq"`
	Title string `json:"title"`
	State string `json:"state"`
}

// TraceabilityRow 表示单个变更点的全链路追踪行。
type TraceabilityRow struct {
	CPID                string                     `json:"cp_id"`
	CPCode              string                     `json:"cp_code"`
	CPType              string                     `json:"cp_type"`
	ReqText             string                     `json:"req_text"`
	LinkedEntries       []TraceabilityEntry        `json:"linked_entries"`
	LinkedVerifications []TraceabilityVerification `json:"linked_verifications"`
	ACRefs              []string                   `json:"ac_refs"`
	Tasks               []TraceabilityTask         `json:"tasks"`
	Status              string                     `json:"status"` // ready|blocked|pending_verification|reuse
	Blocker             string                     `json:"blocker,omitempty"`
}

// ReadinessResult 为 GET /devhub/reqs/:id/readiness 的统一响应结构。
type ReadinessResult struct {
	ReqID                 string                `json:"req_id"`
	RiskLevel             string                `json:"risk_level"`
	CurrentStage          string                `json:"current_stage"`
	Gate                  *GateResult           `json:"gate"`
	SourceCoverageSummary SourceCoverageSummary `json:"source_coverage_summary"`
	TraceabilityRows      []TraceabilityRow     `json:"traceability_rows"`
}

func normalizeRiskLevel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case model.RiskLight:
		return model.RiskLight
	case model.RiskStrict:
		return model.RiskStrict
	default:
		return model.RiskStandard
	}
}

func stageOrder(stage string) int {
	switch strings.TrimSpace(stage) {
	case model.StageClarify:
		return 1
	case model.StageFreeze:
		return 2
	case model.StageDesign:
		return 3
	case model.StagePlan:
		return 4
	case model.StageImplBE:
		return 5
	case model.StageImplFE:
		return 6
	case model.StageTest:
		return 7
	case model.StageAccept:
		return 8
	default:
		return 99
	}
}

func parseStringSliceJSON(raw json.RawMessage) ([]string, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return []string{}, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, err
	}
	if out == nil {
		return []string{}, nil
	}
	return out, nil
}

// BuildPlanInput 构建统一计划输入快照：仅包含 req_spec 与 design 的 confirmed 块，
// 并显式输出未决澄清条目、待核实事项、变更点、AC 锚点与已有实施任务。
func (s *Service) BuildPlanInput(ctx context.Context, reqID string) (*PlanInput, error) {
	reqID = strings.TrimSpace(reqID)
	if reqID == "" {
		return nil, pkgerr.BadRequest("req_id 不能为空")
	}

	db := s.store.DB(ctx)

	var reqObj model.Req
	if err := db.Where("id = ?", reqID).First(&reqObj).Error; err != nil {
		if stderrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkgerr.NotFound("需求不存在")
		}
		return nil, pkgerr.InternalError(fmt.Sprintf("查询需求信息失败: %v", err))
	}

	out := &PlanInput{
		ReqID:             reqObj.ID,
		ReqKey:            reqObj.Key,
		ReqTitle:          reqObj.Title,
		RiskLevel:         normalizeRiskLevel(reqObj.RiskLevel),
		CurrentStage:      reqObj.CurrentStage,
		ConfirmedBlocks:   make([]PlanConfirmedBlock, 0),
		UnresolvedEntries: make([]PlanUnresolvedEntry, 0),
		OpenVerifications: make([]PlanVerificationItem, 0),
		ChangePoints:      make([]PlanChangePoint, 0),
		ACAnchors:         make([]string, 0),
		Tasks:             make([]ImplTask, 0),
	}

	// 1. 仅读取 req_spec 与 design（api_contract/data_contract/ui_spec 或 stage=s3_design）下 origin='confirmed' 的块
	var confirmed []PlanConfirmedBlock
	if err := db.Raw(`
		SELECT
			b.artifact_id   AS artifact_id,
			a.kind          AS artifact_kind,
			a.stage         AS stage,
			b.anchor        AS anchor,
			b.content_md    AS content_md,
			b.origin        AS origin,
			b.rev           AS rev
		FROM dh_block b
		JOIN dh_artifact a ON a.id = b.artifact_id
		WHERE a.req_id = ?
		  AND (a.kind IN ('req_spec', 'api_contract', 'data_contract', 'ui_spec') OR a.stage = ?)
		  AND b.origin = ?
		ORDER BY
			CASE WHEN a.kind = 'req_spec' THEN 0 ELSE 1 END ASC,
			a.kind ASC,
			b.anchor ASC
	`, reqID, model.StageDesign, model.OriginConfirmed).Scan(&confirmed).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询已确认规格块失败: %v", err))
	}
	if confirmed != nil {
		out.ConfirmedBlocks = confirmed
	}

	// 2. 读取未决澄清条目（严格仅含 open/stale/reopened，绝不包含 dismissed）
	var unresolved []PlanUnresolvedEntry
	if err := db.Raw(`
		SELECT
			e.id             AS id,
			e.code           AS code,
			e.group_key      AS group_key,
			e.severity       AS severity,
			e.title          AS title,
			ves.state        AS state,
			ves.awaiting_reply AS awaiting_reply,
			ves.applied      AS applied
		FROM v_entry_state ves
		JOIN dh_entry e ON e.id = ves.entry_id
		WHERE ves.req_id = ?
		  AND ves.state IN ('open', 'stale', 'reopened')
		ORDER BY e.sort_order ASC, e.code ASC
	`, reqID).Scan(&unresolved).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询未决澄清条目失败: %v", err))
	}
	if unresolved != nil {
		out.UnresolvedEntries = unresolved
	}

	// 2b. 读取已撤回澄清条目及其最新撤回依据（dh_resolution.action = 'dismissed'）
	var dismissed []PlanEntrySummary
	if err := db.Raw(`
		WITH latest_dismiss AS (
			SELECT
				r.entry_id,
				r.conclusion,
				COALESCE(r.evidence, '') AS evidence,
				r.resolved_by,
				ROW_NUMBER() OVER (PARTITION BY r.entry_id ORDER BY r.resolved_at DESC, r.id DESC) AS rn
			FROM dh_resolution r
			WHERE r.req_id = ?
			  AND r.entry_id IS NOT NULL
			  AND r.action = 'dismissed'
		)
		SELECT
			e.id                         AS id,
			e.code                       AS code,
			e.group_key                  AS group_key,
			e.severity                   AS severity,
			e.title                      AS title,
			ves.state                    AS state,
			COALESCE(ld.conclusion, '')  AS dismissed_reason,
			COALESCE(ld.evidence, '')    AS evidence,
			COALESCE(ld.resolved_by, '') AS dismissed_by
		FROM v_entry_state ves
		JOIN dh_entry e ON e.id = ves.entry_id
		LEFT JOIN latest_dismiss ld ON ld.entry_id = ves.entry_id AND ld.rn = 1
		WHERE ves.req_id = ?
		  AND ves.state = 'dismissed'
		ORDER BY e.sort_order ASC, e.code ASC
	`, reqID, reqID).Scan(&dismissed).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询已撤回澄清条目失败: %v", err))
	}
	if len(dismissed) > 0 {
		out.DismissedEntries = dismissed
	}

	// 3. 读取待核实事项（open/stale）
	var verifications []PlanVerificationItem
	if err := db.Raw(`
		SELECT
			id,
			code,
			COALESCE(cp_id, '')             AS cp_id,
			fact_needed,
			COALESCE(required_material, '') AS required_material,
			owner_role,
			due_stage,
			COALESCE(impact, '')            AS impact,
			status
		FROM dh_verification_item
		WHERE req_id = ?
		  AND status IN (?, ?)
		ORDER BY created_at ASC, code ASC
	`, reqID, model.VerifyOpen, model.VerifyStale).Scan(&verifications).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询待核实事项失败: %v", err))
	}
	if verifications != nil {
		out.OpenVerifications = verifications
	}

	// 4. 读取结构化变更点（含 current / target / gap / type）
	var cps []PlanChangePoint
	if err := db.Raw(`
		SELECT
			id,
			code,
			COALESCE(entry_id, '')      AS entry_id,
			type,
			COALESCE(req_text, '')      AS req_text,
			COALESCE(current_, '')      AS current_,
			COALESCE(target, '')        AS target,
			COALESCE(gap, '')           AS gap,
			COALESCE(cost_if_wrong, '') AS cost_if_wrong
		FROM dh_change_point
		WHERE req_id = ?
		ORDER BY code ASC, created_at ASC
	`, reqID).Scan(&cps).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询变更点失败: %v", err))
	}
	if cps != nil {
		out.ChangePoints = cps
	}

	// 5. 读取 req_spec 中以 ac. 开头的锚点列表
	var acAnchors []string
	if err := db.Raw(`
		SELECT DISTINCT b.anchor
		FROM dh_block b
		JOIN dh_artifact a ON a.id = b.artifact_id
		WHERE a.req_id = ?
		  AND a.kind = 'req_spec'
		  AND b.anchor LIKE 'ac.%'
		ORDER BY b.anchor ASC
	`, reqID).Scan(&acAnchors).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询 AC 锚点失败: %v", err))
	}
	if acAnchors != nil {
		out.ACAnchors = acAnchors
	}

	// 6. 读取已有实施任务
	tasks, err := s.store.ListImplTasks(ctx, reqID)
	if err != nil {
		return nil, err
	}
	if tasks != nil {
		out.Tasks = tasks
	}

	return out, nil
}

// GetReadiness 聚合需求门禁结果、来源覆盖摘要与变更点全链路追踪矩阵。
func (s *Service) GetReadiness(ctx context.Context, reqID, stage string) (*ReadinessResult, error) {
	reqID = strings.TrimSpace(reqID)
	if reqID == "" {
		return nil, pkgerr.BadRequest("req_id 不能为空")
	}

	db := s.store.DB(ctx)
	var reqObj model.Req
	if err := db.Where("id = ?", reqID).First(&reqObj).Error; err != nil {
		if stderrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkgerr.NotFound("需求不存在")
		}
		return nil, pkgerr.InternalError(fmt.Sprintf("查询需求信息失败: %v", err))
	}

	riskLevel := normalizeRiskLevel(reqObj.RiskLevel)
	evalStage := strings.TrimSpace(stage)
	if evalStage == "" {
		evalStage = reqObj.CurrentStage
	}
	if evalStage == "" {
		evalStage = model.StageClarify
	}

	// 评估门禁（只读模式，避免每次刷新页面重复写入 dh_gate_run）
	gateRes, err := s.evaluateGate(ctx, reqID, evalStage, false)
	if err != nil {
		return nil, err
	}

	// 来源覆盖摘要
	covSummary := SourceCoverageSummary{}
	var coverages []model.SourceCoverage
	if err := db.Where("req_id = ?", reqID).Order("source_key ASC").Find(&coverages).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询来源覆盖失败: %v", err))
	}
	covSummary.Total = len(coverages)
	for _, sc := range coverages {
		switch sc.Status {
		case model.CoverageLinked:
			covSummary.Linked++
		case model.CoverageBackground:
			covSummary.Background++
		case model.CoverageDuplicate:
			covSummary.Duplicate++
		case model.CoverageExcluded:
			covSummary.Excluded++
		case model.CoverageUnreadable:
			covSummary.Unreadable++
		default:
			covSummary.Unchecked++
		}
	}

	// 变更点
	var cps []PlanChangePoint
	if err := db.Raw(`
		SELECT
			id,
			code,
			COALESCE(entry_id, '')      AS entry_id,
			type,
			COALESCE(req_text, '')      AS req_text,
			COALESCE(current_, '')      AS current_,
			COALESCE(target, '')        AS target,
			COALESCE(gap, '')           AS gap,
			COALESCE(cost_if_wrong, '') AS cost_if_wrong
		FROM dh_change_point
		WHERE req_id = ?
		ORDER BY code ASC, created_at ASC
	`, reqID).Scan(&cps).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询变更点失败: %v", err))
	}

	// 条目与状态
	type entryFullRow struct {
		ID            string `gorm:"column:id"`
		Code          string `gorm:"column:code"`
		Title         string `gorm:"column:title"`
		BodyMD        string `gorm:"column:body_md"`
		State         string `gorm:"column:state"`
		AwaitingReply bool   `gorm:"column:awaiting_reply"`
	}
	var allEntries []entryFullRow
	if err := db.Raw(`
		SELECT
			e.id               AS id,
			e.code             AS code,
			e.title            AS title,
			e.body_md          AS body_md,
			ves.state          AS state,
			ves.awaiting_reply AS awaiting_reply
		FROM v_entry_state ves
		JOIN dh_entry e ON e.id = ves.entry_id
		WHERE ves.req_id = ?
		ORDER BY e.sort_order ASC, e.code ASC
	`, reqID).Scan(&allEntries).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询澄清条目状态失败: %v", err))
	}

	// 待核实事项
	var allVerifications []model.VerificationItem
	if err := db.Where("req_id = ?", reqID).Order("created_at ASC, code ASC").Find(&allVerifications).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询待核实事项失败: %v", err))
	}

	// 实施任务
	allTasks, err := s.store.ListImplTasks(ctx, reqID)
	if err != nil {
		return nil, err
	}

	type parsedTask struct {
		task   ImplTask
		cpRefs map[string]bool
		acRefs []string
	}
	pTasks := make([]parsedTask, 0, len(allTasks))
	for _, t := range allTasks {
		cpList, _ := parseStringSliceJSON(t.CPRefs)
		acList, _ := parseStringSliceJSON(t.ACRefs)
		cpSet := make(map[string]bool, len(cpList))
		for _, ref := range cpList {
			if ref = strings.TrimSpace(ref); ref != "" {
				cpSet[ref] = true
			}
		}
		pTasks = append(pTasks, parsedTask{
			task:   t,
			cpRefs: cpSet,
			acRefs: acList,
		})
	}

	rows := make([]TraceabilityRow, 0, len(cps))
	for _, cp := range cps {
		cpID := strings.TrimSpace(cp.ID)
		cpCode := strings.TrimSpace(cp.Code)
		cpType := strings.ToLower(strings.TrimSpace(cp.Type))

		// 1. 关联澄清条目
		linkedEntries := make([]TraceabilityEntry, 0)
		linkedEntryIDs := make(map[string]bool)
		var entryBlocker string
		for _, e := range allEntries {
			matched := (cp.EntryID != "" && e.ID == cp.EntryID) ||
				(cpCode != "" && (strings.Contains(e.Title, cpCode) || strings.Contains(e.BodyMD, cpCode)))
			if !matched || linkedEntryIDs[e.ID] {
				continue
			}
			linkedEntryIDs[e.ID] = true
			linkedEntries = append(linkedEntries, TraceabilityEntry{
				ID:    e.ID,
				Code:  e.Code,
				Title: e.Title,
				State: e.State,
			})
			if entryBlocker == "" && e.State != "dismissed" {
				if e.State == "open" || e.State == "stale" || e.State == "reopened" {
					entryBlocker = fmt.Sprintf("关联澄清条目 %s 尚未闭环（%s）", e.Code, e.State)
				} else if e.AwaitingReply {
					entryBlocker = fmt.Sprintf("关联澄清条目 %s 存在未回复追问", e.Code)
				}
			}
		}

		// 2. 关联待核实事项
		linkedVers := make([]TraceabilityVerification, 0)
		seenVer := make(map[string]bool)
		var openVerBlocker string
		for _, vi := range allVerifications {
			matched := (vi.CPID != "" && (vi.CPID == cpID || (cpCode != "" && vi.CPID == cpCode))) ||
				(vi.LinkedEntryID != "" && linkedEntryIDs[vi.LinkedEntryID])
			if !matched || seenVer[vi.ID] {
				continue
			}
			seenVer[vi.ID] = true
			linkedVers = append(linkedVers, TraceabilityVerification{
				ID:         vi.ID,
				Code:       vi.Code,
				FactNeeded: vi.FactNeeded,
				Status:     vi.Status,
				DueStage:   vi.DueStage,
			})
			if openVerBlocker == "" && (vi.Status == model.VerifyOpen || vi.Status == model.VerifyStale) {
				openVerBlocker = fmt.Sprintf("待核实事项 %s 未完成：%s", vi.Code, vi.FactNeeded)
			}
		}

		// 3. 关联实施任务 & AC 引用汇总
		matchedTasks := make([]TraceabilityTask, 0)
		acSet := make(map[string]bool)
		acRefs := make([]string, 0)
		for _, pt := range pTasks {
			if !pt.cpRefs[cpID] && (cpCode == "" || !pt.cpRefs[cpCode]) {
				continue
			}
			matchedTasks = append(matchedTasks, TraceabilityTask{
				ID:    pt.task.ID,
				Code:  pt.task.Code,
				Seq:   pt.task.Seq,
				Title: pt.task.Title,
				State: pt.task.State,
			})
			for _, ac := range pt.acRefs {
				ac = strings.TrimSpace(ac)
				if ac != "" && !acSet[ac] {
					acSet[ac] = true
					acRefs = append(acRefs, ac)
				}
			}
		}
		slices.Sort(acRefs)

		// 4. 计算行状态与阻塞原因
		rowStatus := "ready"
		blocker := ""
		if cpType == "reuse" {
			rowStatus = "reuse"
		} else if cpType == "conflict" && len(linkedEntries) == 0 {
			rowStatus = "blocked"
			blocker = "冲突变更点尚未关联澄清条目"
		} else if entryBlocker != "" {
			rowStatus = "blocked"
			blocker = entryBlocker
		} else if openVerBlocker != "" {
			if riskLevel == model.RiskStrict {
				rowStatus = "blocked"
			} else {
				rowStatus = "pending_verification"
			}
			blocker = openVerBlocker
		} else if len(matchedTasks) == 0 && stageOrder(evalStage) >= stageOrder(model.StagePlan) {
			rowStatus = "blocked"
			blocker = "尚未被任何实施任务覆盖"
		}

		rows = append(rows, TraceabilityRow{
			CPID:                cpID,
			CPCode:              cpCode,
			CPType:              cp.Type,
			ReqText:             cp.ReqText,
			LinkedEntries:       linkedEntries,
			LinkedVerifications: linkedVers,
			ACRefs:              acRefs,
			Tasks:               matchedTasks,
			Status:              rowStatus,
			Blocker:             blocker,
		})
	}

	return &ReadinessResult{
		ReqID:                 reqObj.ID,
		RiskLevel:             riskLevel,
		CurrentStage:          reqObj.CurrentStage,
		Gate:                  gateRes,
		SourceCoverageSummary: covSummary,
		TraceabilityRows:      rows,
	}, nil
}
