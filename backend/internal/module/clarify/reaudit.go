package clarify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/contenthash"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CurrentSkillVersion 当前 DevHub 审阅规则基线版本号（升级时自动触发旧批次「建议复审」）。
const CurrentSkillVersion = "2026.12-v3"

// ReqDetail 用于单需求详情接口，在 model.Req 基础上附加轻量复审提示。
type ReqDetail struct {
	*model.Req
	ReauditHint    string   `json:"reaudit_hint,omitempty"`
	ReauditReasons []string `json:"reaudit_reasons,omitempty"`
}

// ReauditBaseline 表示需求当前的轻量基线快照（用于增量复审比对）。
type ReauditBaseline struct {
	PRDHash        string   `json:"prd_hash"`
	SkillVersion   string   `json:"skill_version"`
	CodeCommit     string   `json:"code_commit"`
	CodeDriftFiles []string `json:"code_drift_files"`
}

// ReauditPreview 单需求增量复审只读预览结果。
type ReauditPreview struct {
	ReqID           string              `json:"req_id"`
	ReqVersion      string              `json:"req_version"`
	CurrentStage    string              `json:"current_stage"`
	Frozen          bool                `json:"frozen"`
	Baseline        ReauditBaseline     `json:"baseline"`
	LatestBatch     *model.ReviewBatch  `json:"latest_batch,omitempty"`
	TriggerReasons  []string            `json:"trigger_reasons"`
	RecommendedHint string              `json:"recommended_hint"`
	ExistingCounts  map[string]int64    `json:"existing_counts"`
	Batches         []model.ReviewBatch `json:"batches"`
}

// ReviewBatchStats 批次互斥计数统计（原有条目互斥分类 + 新增按类型统计）。
type ReviewBatchStats struct {
	OriginalTotal int            `json:"original_total"`
	Keep          int            `json:"keep"`
	Revise        int            `json:"revise"`
	Dismiss       int            `json:"dismiss"`
	ReviewNeeded  int            `json:"review_needed"`
	Unchecked     int            `json:"unchecked"`
	NewByType     map[string]int `json:"new_by_type"`
	NewTotal      int            `json:"new_total"`
}

// ReviewBatchDetail 复审批次详情（含候选列表与互斥统计）。
type ReviewBatchDetail struct {
	Batch      model.ReviewBatch       `json:"batch"`
	Candidates []model.ReviewCandidate `json:"candidates"`
	Stats      ReviewBatchStats        `json:"stats"`
}

// SaveReviewCandidateInput 保存单条复审候选的入参。
type SaveReviewCandidateInput struct {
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

// SaveReviewBatchInput 保存单需求复审批次入参（AI 与人工均允许调用，支持幂等键）。
type SaveReviewBatchInput struct {
	IdempotencyKey   string                     `json:"idempotency_key,omitempty"`
	TriggerReasons   []string                   `json:"trigger_reasons,omitempty"`
	PRDHash          string                     `json:"prd_hash,omitempty"`
	SkillVersion     string                     `json:"skill_version,omitempty"`
	CodeCommit       string                     `json:"code_commit,omitempty"`
	UncheckedSources []string                   `json:"unchecked_sources,omitempty"`
	Candidates       []SaveReviewCandidateInput `json:"candidates"`
}

// SaveReviewBatchResult 保存复审批次的返回结果。
type SaveReviewBatchResult struct {
	Batch            model.ReviewBatch       `json:"batch"`
	Candidates       []model.ReviewCandidate `json:"candidates"`
	Stats            ReviewBatchStats        `json:"stats"`
	IdempotentReplay bool                    `json:"idempotent_replay,omitempty"`
}

// MergeCandidateResult 单条候选合并执行结果。
type MergeCandidateResult struct {
	CandidateID string `json:"candidate_id"`
	TargetType  string `json:"target_type"`
	Action      string `json:"action"`
	Status      string `json:"status"` // merged|skipped|conflict|failed
	TargetID    string `json:"target_id,omitempty"`
	Message     string `json:"message,omitempty"`
}

// MergeReviewBatchResult 复审批次人工勾选合并返回结果。
type MergeReviewBatchResult struct {
	Batch            model.ReviewBatch       `json:"batch"`
	Candidates       []model.ReviewCandidate `json:"candidates"`
	Results          []MergeCandidateResult  `json:"results"`
	IdempotentReplay bool                    `json:"idempotent_replay,omitempty"`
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

func ensureJSONObject(raw json.RawMessage) json.RawMessage {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return json.RawMessage(`{}`)
	}
	return raw
}

func isEmptyJSONObject(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed == "" || trimmed == "{}" || trimmed == "null"
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

type specBlockRow struct {
	ReqID     string `gorm:"column:req_id"`
	Anchor    string `gorm:"column:anchor"`
	ContentMD string `gorm:"column:content_md"`
}

func computePRDHashFromBlocks(blocks []specBlockRow) string {
	if len(blocks) == 0 {
		return ""
	}
	for _, b := range blocks {
		if b.Anchor == "raw_prd" && strings.TrimSpace(b.ContentMD) != "" {
			return sha256Hex(contenthash.NormalizeMarkdown(b.ContentMD))
		}
	}
	sorted := make([]specBlockRow, len(blocks))
	copy(sorted, blocks)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Anchor < sorted[j].Anchor
	})
	parts := make([]string, 0, len(sorted))
	for _, b := range sorted {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(b.Anchor)), "ac.") {
			continue
		}
		if strings.TrimSpace(b.ContentMD) == "" {
			continue
		}
		parts = append(parts, b.Anchor+"\n"+contenthash.NormalizeMarkdown(b.ContentMD))
	}
	if len(parts) == 0 {
		return ""
	}
	return sha256Hex(strings.Join(parts, "\n---\n"))
}

type codeDriftRow struct {
	ID          string `gorm:"column:id"`
	ReqID       string `gorm:"column:req_id"`
	GroundingID string `gorm:"column:grounding_id"`
	HeadCommit  string `gorm:"column:head_commit"`
	DriftLevel  string `gorm:"column:drift_level"`
	HitFiles    string `gorm:"column:hit_files"`
	HitSymbols  string `gorm:"column:hit_symbols"`
}

func parseJSONStringArray(raw json.RawMessage) []string {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, s := range arr {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func extractActiveDriftFiles(drifts []codeDriftRow, waivedIDs map[string]struct{}, reviewedCommit string) []string {
	seenGrounding := make(map[string]struct{}, len(drifts))
	fileSet := make(map[string]struct{})
	for _, d := range drifts {
		// drifts 已按 probed_at DESC, id DESC 排序，每个 grounding_id 只取最新探测结果
		if _, done := seenGrounding[d.GroundingID]; done {
			continue
		}
		seenGrounding[d.GroundingID] = struct{}{}

		level := strings.ToLower(strings.TrimSpace(d.DriftLevel))
		if level != model.DriftFile && level != model.DriftSymbol {
			continue
		}
		if level == model.DriftFile {
			if _, waived := waivedIDs[d.ID]; waived {
				continue
			}
		}
		if reviewedCommit != "" && d.HeadCommit != "" && d.HeadCommit == reviewedCommit {
			continue
		}
		hits := parseJSONStringArray(json.RawMessage(d.HitFiles))
		if len(hits) == 0 {
			hits = parseJSONStringArray(json.RawMessage(d.HitSymbols))
		}
		if len(hits) == 0 {
			// drift_level 明确为 file/symbol 但未填明细时，仍用占位标识确保不漏报
			hits = []string{fmt.Sprintf("%s:%s", level, d.GroundingID)}
		}
		for _, f := range hits {
			fileSet[f] = struct{}{}
		}
	}
	out := make([]string, 0, len(fileSet))
	for f := range fileSet {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

func computeTriggerReasonsAndHint(prdHash string, latestBatch *model.ReviewBatch, driftFiles []string, hasEntriesOrPRD bool) ([]string, string) {
	reasons := make([]string, 0, 3)
	hasStrongTrigger := false

	if latestBatch == nil {
		reasons = append(reasons, "no_baseline")
		if len(driftFiles) > 0 {
			reasons = append(reasons, "code_drift")
			hasStrongTrigger = true
		}
	} else {
		if prdHash != "" && prdHash != latestBatch.PRDHash {
			reasons = append(reasons, "prd_changed")
			hasStrongTrigger = true
		}
		if strings.TrimSpace(latestBatch.SkillVersion) != CurrentSkillVersion {
			reasons = append(reasons, "skill_upgraded")
			hasStrongTrigger = true
		}
		if len(driftFiles) > 0 {
			reasons = append(reasons, "code_drift")
			hasStrongTrigger = true
		}
	}

	if hasStrongTrigger {
		return reasons, "建议复审"
	}
	if latestBatch == nil && hasEntriesOrPRD {
		return reasons, "尚未核实"
	}
	return reasons, ""
}

func (s *Store) isReqFrozen(ctx context.Context, reqObj *model.Req) bool {
	if reqObj == nil {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(reqObj.Status), "frozen") {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(reqObj.CurrentStage)) {
	case model.StageDesign, model.StagePlan, model.StageImplBE, model.StageImplFE, model.StageTest, model.StageAccept:
		return true
	}
	var cnt int64
	if err := s.data.DB(ctx).Model(&model.Artifact{}).
		Where("req_id = ? AND kind = ? AND status = ?", reqObj.ID, "req_spec", "frozen").
		Count(&cnt).Error; err == nil && cnt > 0 {
		return true
	}
	return false
}

// enrichReqReauditHints 批量为需求列表附加轻量 reaudit_hint 与 reaudit_reasons（4 条批量查询，零 N+1）。
func (s *Store) enrichReqReauditHints(ctx context.Context, rows []ReqSummaryRow) {
	if len(rows) == 0 {
		return
	}
	reqIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		reqIDs = append(reqIDs, r.ID)
	}
	hints, reasonsMap := s.computeReqReauditHintsBatch(ctx, reqIDs)
	for i := range rows {
		rows[i].ReauditHint = hints[rows[i].ID]
		if rs := reasonsMap[rows[i].ID]; len(rs) > 0 {
			rows[i].ReauditReasons = rs
		}
	}
}

func (s *Store) computeReqReauditHintsBatch(ctx context.Context, reqIDs []string) (map[string]string, map[string][]string) {
	hints := make(map[string]string, len(reqIDs))
	reasonsMap := make(map[string][]string, len(reqIDs))
	if len(reqIDs) == 0 {
		return hints, reasonsMap
	}
	db := s.data.DB(ctx)

	// 1. 批量读取各需求最新复审批次（表缺失时优雅降级）
	latestByReq := make(map[string]*model.ReviewBatch, len(reqIDs))
	var allBatches []model.ReviewBatch
	if err := db.Where("req_id IN ?", reqIDs).
		Order("reviewed_at DESC, created_at DESC, id DESC").
		Find(&allBatches).Error; err == nil {
		for i := range allBatches {
			b := allBatches[i]
			if _, exists := latestByReq[b.ReqID]; !exists {
				cp := b
				latestByReq[b.ReqID] = &cp
			}
		}
	}

	// 2. 批量读取 req_spec 块计算 prd_hash
	blocksByReq := make(map[string][]specBlockRow, len(reqIDs))
	var specBlocks []specBlockRow
	if err := db.Raw(`
		SELECT a.req_id, b.anchor, b.content_md
		FROM dh_block b
		JOIN dh_artifact a ON a.id = b.artifact_id
		WHERE a.req_id IN ? AND a.kind = 'req_spec'
		ORDER BY b.anchor ASC
	`, reqIDs).Scan(&specBlocks).Error; err == nil {
		for _, blk := range specBlocks {
			blocksByReq[blk.ReqID] = append(blocksByReq[blk.ReqID], blk)
		}
	}

	// 3. 批量统计已有澄清条目数
	entryCountByReq := make(map[string]int64, len(reqIDs))
	var entryCounts []struct {
		ReqID string `gorm:"column:req_id"`
		Cnt   int64  `gorm:"column:cnt"`
	}
	if err := db.Raw(`
		SELECT req_id, COUNT(*) AS cnt
		FROM dh_entry
		WHERE req_id IN ?
		GROUP BY req_id
	`, reqIDs).Scan(&entryCounts).Error; err == nil {
		for _, ec := range entryCounts {
			entryCountByReq[ec.ReqID] = ec.Cnt
		}
	}

	// 4. 批量读取代码漂移与豁免记录（仅关注接地文件 file/symbol 漂移）
	driftsByReq := make(map[string][]codeDriftRow, len(reqIDs))
	var drifts []codeDriftRow
	if err := db.Raw(`
		SELECT id, req_id, grounding_id, head_commit, drift_level, hit_files, hit_symbols
		FROM dh_code_drift
		WHERE req_id IN ?
		ORDER BY probed_at DESC, id DESC
	`, reqIDs).Scan(&drifts).Error; err == nil {
		for _, d := range drifts {
			driftsByReq[d.ReqID] = append(driftsByReq[d.ReqID], d)
		}
	}
	waivedIDs := make(map[string]struct{})
	if len(drifts) > 0 {
		var waived []string
		if err := db.Table("dh_drift_waiver").Where("req_id IN ?", reqIDs).Pluck("code_drift_id", &waived).Error; err == nil {
			for _, id := range waived {
				waivedIDs[id] = struct{}{}
			}
		}
	}

	for _, id := range reqIDs {
		prdHash := computePRDHashFromBlocks(blocksByReq[id])
		latest := latestByReq[id]
		reviewedCommit := ""
		if latest != nil {
			reviewedCommit = latest.CodeCommit
		}
		driftFiles := extractActiveDriftFiles(driftsByReq[id], waivedIDs, reviewedCommit)
		hasContent := entryCountByReq[id] > 0 || prdHash != ""
		reasons, hint := computeTriggerReasonsAndHint(prdHash, latest, driftFiles, hasContent)
		if hint != "" {
			hints[id] = hint
		}
		if len(reasons) > 0 {
			reasonsMap[id] = reasons
		}
	}
	return hints, reasonsMap
}

func (s *Store) computeBaselineForReq(ctx context.Context, reqObj *model.Req, latestBatch *model.ReviewBatch) ReauditBaseline {
	db := s.data.DB(ctx)

	var specBlocks []specBlockRow
	_ = db.Raw(`
		SELECT a.req_id, b.anchor, b.content_md
		FROM dh_block b
		JOIN dh_artifact a ON a.id = b.artifact_id
		WHERE a.req_id = ? AND a.kind = 'req_spec'
		ORDER BY b.anchor ASC
	`, reqObj.ID).Scan(&specBlocks).Error
	prdHash := computePRDHashFromBlocks(specBlocks)

	codeCommit := ""
	var grd struct {
		CommitSHA string `gorm:"column:commit_sha"`
	}
	if err := db.Raw(`
		SELECT commit_sha FROM dh_grounding
		WHERE req_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT 1
	`, reqObj.ID).Scan(&grd).Error; err == nil && strings.TrimSpace(grd.CommitSHA) != "" {
		codeCommit = strings.TrimSpace(grd.CommitSHA)
	}
	if codeCommit == "" && strings.TrimSpace(reqObj.TargetRepoID) != "" {
		var repo struct {
			HeadCommit string `gorm:"column:head_commit"`
		}
		if err := db.Raw(`SELECT head_commit FROM dh_repo WHERE id = ? LIMIT 1`, reqObj.TargetRepoID).Scan(&repo).Error; err == nil {
			codeCommit = strings.TrimSpace(repo.HeadCommit)
		}
	}

	var drifts []codeDriftRow
	_ = db.Raw(`
		SELECT id, req_id, grounding_id, head_commit, drift_level, hit_files, hit_symbols
		FROM dh_code_drift
		WHERE req_id = ?
		ORDER BY probed_at DESC, id DESC
	`, reqObj.ID).Scan(&drifts).Error

	waivedIDs := make(map[string]struct{})
	if len(drifts) > 0 {
		var waived []string
		if err := db.Table("dh_drift_waiver").Where("req_id = ?", reqObj.ID).Pluck("code_drift_id", &waived).Error; err == nil {
			for _, id := range waived {
				waivedIDs[id] = struct{}{}
			}
		}
	}
	reviewedCommit := ""
	if latestBatch != nil {
		reviewedCommit = latestBatch.CodeCommit
	}
	driftFiles := extractActiveDriftFiles(drifts, waivedIDs, reviewedCommit)

	return ReauditBaseline{
		PRDHash:        prdHash,
		SkillVersion:   CurrentSkillVersion,
		CodeCommit:     codeCommit,
		CodeDriftFiles: driftFiles,
	}
}

func computeReviewBatchStats(batch model.ReviewBatch, candidates []model.ReviewCandidate) ReviewBatchStats {
	stats := ReviewBatchStats{
		NewByType: make(map[string]int),
	}
	for _, c := range candidates {
		switch c.Action {
		case model.CandidateActionKeep:
			stats.Keep++
		case model.CandidateActionRevise:
			stats.Revise++
		case model.CandidateActionDismiss:
			stats.Dismiss++
		case model.CandidateActionReviewNeeded:
			stats.ReviewNeeded++
		case model.CandidateActionAdd:
			stats.NewByType[c.TargetType]++
			stats.NewTotal++
		}
	}
	stats.Unchecked = len(parseJSONStringArray(batch.UncheckedSources))
	stats.OriginalTotal = stats.Keep + stats.Revise + stats.Dismiss + stats.ReviewNeeded
	return stats
}

// GetReqDetail 获取单需求详情并附加轻量复审提示。
func (s *Service) GetReqDetail(ctx context.Context, reqID string) (*ReqDetail, error) {
	reqObj, err := s.store.GetReq(ctx, reqID)
	if err != nil {
		return nil, err
	}
	hints, reasonsMap := s.store.computeReqReauditHintsBatch(ctx, []string{reqObj.ID})
	return &ReqDetail{
		Req:            reqObj,
		ReauditHint:    hints[reqObj.ID],
		ReauditReasons: reasonsMap[reqObj.ID],
	}, nil
}

// PreviewReaudit 只读计算单需求增量复审基线、漂移情况与推荐提示。
func (s *Service) PreviewReaudit(ctx context.Context, reqID string) (*ReauditPreview, error) {
	reqObj, err := s.store.GetReq(ctx, reqID)
	if err != nil {
		return nil, err
	}
	db := s.store.data.DB(ctx)

	var batches []model.ReviewBatch
	if err := db.Where("req_id = ?", reqObj.ID).
		Order("reviewed_at DESC, created_at DESC, id DESC").
		Find(&batches).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询复审批次失败: %v", err))
	}
	if batches == nil {
		batches = make([]model.ReviewBatch, 0)
	}
	var latestBatch *model.ReviewBatch
	if len(batches) > 0 {
		cp := batches[0]
		latestBatch = &cp
	}

	baseline := s.store.computeBaselineForReq(ctx, reqObj, latestBatch)

	var entryCount, dismissedCount, verCount, covCount, cpCount, acCount, asmCount int64
	_ = db.Model(&model.Entry{}).Where("req_id = ?", reqObj.ID).Count(&entryCount).Error
	_ = db.Raw(`SELECT COUNT(*) FROM v_entry_state WHERE req_id = ? AND state = 'dismissed'`, reqObj.ID).Scan(&dismissedCount).Error
	_ = db.Model(&model.VerificationItem{}).Where("req_id = ?", reqObj.ID).Count(&verCount).Error
	_ = db.Model(&model.SourceCoverage{}).Where("req_id = ?", reqObj.ID).Count(&covCount).Error
	_ = db.Model(&ChangePoint{}).Where("req_id = ?", reqObj.ID).Count(&cpCount).Error
	_ = db.Model(&Assumption{}).Where("req_id = ?", reqObj.ID).Count(&asmCount).Error
	_ = db.Raw(`
		SELECT COUNT(*)
		FROM dh_block b
		JOIN dh_artifact a ON a.id = b.artifact_id
		WHERE a.req_id = ? AND a.kind = 'req_spec' AND b.anchor LIKE 'ac.%'
	`, reqObj.ID).Scan(&acCount).Error

	hasContent := entryCount > 0 || baseline.PRDHash != ""
	triggerReasons, hint := computeTriggerReasonsAndHint(baseline.PRDHash, latestBatch, baseline.CodeDriftFiles, hasContent)

	return &ReauditPreview{
		ReqID:           reqObj.ID,
		ReqVersion:      reqObj.Version,
		CurrentStage:    reqObj.CurrentStage,
		Frozen:          s.store.isReqFrozen(ctx, reqObj),
		Baseline:        baseline,
		LatestBatch:     latestBatch,
		TriggerReasons:  triggerReasons,
		RecommendedHint: hint,
		ExistingCounts: map[string]int64{
			model.CandidateTargetEntry:          entryCount,
			"entry_dismissed":                   dismissedCount,
			model.CandidateTargetVerification:   verCount,
			model.CandidateTargetSourceCoverage: covCount,
			model.CandidateTargetChangePoint:    cpCount,
			model.CandidateTargetAcceptance:     acCount,
			model.CandidateTargetAssumption:     asmCount,
		},
		Batches: batches,
	}, nil
}

// ListReviewBatches 列出单需求的历史复审批次（按 reviewed_at DESC）。
func (s *Service) ListReviewBatches(ctx context.Context, reqID string) ([]model.ReviewBatch, error) {
	if _, err := s.store.GetReq(ctx, reqID); err != nil {
		return nil, err
	}
	var batches []model.ReviewBatch
	if err := s.store.data.DB(ctx).Where("req_id = ?", reqID).
		Order("reviewed_at DESC, created_at DESC, id DESC").
		Find(&batches).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询复审批次列表失败: %v", err))
	}
	if batches == nil {
		batches = make([]model.ReviewBatch, 0)
	}
	return batches, nil
}

// GetReviewBatch 查询复审批次详情、全部候选条目与互斥统计。
func (s *Service) GetReviewBatch(ctx context.Context, batchID string) (*ReviewBatchDetail, error) {
	batchID = strings.TrimSpace(batchID)
	if batchID == "" {
		return nil, pkgerr.BadRequest("batch_id 不能为空")
	}
	db := s.store.data.DB(ctx)
	var batch model.ReviewBatch
	if err := db.Where("id = ?", batchID).First(&batch).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkgerr.NotFound("复审批次不存在")
		}
		return nil, pkgerr.InternalError(fmt.Sprintf("查询复审批次失败: %v", err))
	}
	var candidates []model.ReviewCandidate
	if err := db.Where("batch_id = ?", batch.ID).
		Order("created_at ASC, id ASC").
		Find(&candidates).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询复审候选列表失败: %v", err))
	}
	if candidates == nil {
		candidates = make([]model.ReviewCandidate, 0)
	}
	return &ReviewBatchDetail{
		Batch:      batch,
		Candidates: candidates,
		Stats:      computeReviewBatchStats(batch, candidates),
	}, nil
}

// SaveReviewBatch 持久化增量复审批次与候选条目（人工与 AI 均可调用，按 (req_id, idempotency_key) 幂等）。
func (s *Service) SaveReviewBatch(ctx context.Context, reqID string, in SaveReviewBatchInput, actorID, actorKind string) (*SaveReviewBatchResult, error) {
	reqObj, err := s.store.GetReq(ctx, reqID)
	if err != nil {
		return nil, err
	}
	db := s.store.data.DB(ctx)

	rawInput, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	inputDigest := sha256Hex(string(rawInput))
	replay := func(existing model.ReviewBatch) (*SaveReviewBatchResult, error) {
		var summary struct {
			InputDigest string `json:"input_digest"`
		}
		if err := json.Unmarshal(existing.Summary, &summary); err != nil {
			return nil, err
		}
		if summary.InputDigest != "" && summary.InputDigest != inputDigest {
			return nil, pkgerr.Conflict("幂等键已用于不同的复审内容")
		}
		var cands []model.ReviewCandidate
		if err := db.Where("batch_id = ?", existing.ID).Order("created_at ASC, id ASC").Find(&cands).Error; err != nil {
			return nil, err
		}
		return &SaveReviewBatchResult{Batch: existing, Candidates: cands, Stats: computeReviewBatchStats(existing, cands), IdempotentReplay: true}, nil
	}
	idempKey := strings.TrimSpace(in.IdempotencyKey)
	if idempKey != "" {
		var existing model.ReviewBatch
		if err := db.Where("req_id = ? AND idempotency_key = ?", reqObj.ID, idempKey).First(&existing).Error; err == nil {
			return replay(existing)
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	// 校验所有候选条目
	for i, c := range in.Candidates {
		tt := strings.ToLower(strings.TrimSpace(c.TargetType))
		act := strings.ToLower(strings.TrimSpace(c.Action))
		if !isValidCandidateTargetType(tt) {
			return nil, pkgerr.BadRequest(fmt.Sprintf("candidates[%d].target_type 非法（%q），仅支持 entry|verification|source_coverage|change_point|acceptance|assumption", i, c.TargetType))
		}
		if !isValidCandidateAction(act) {
			return nil, pkgerr.BadRequest(fmt.Sprintf("candidates[%d].action 非法（%q），仅支持 keep|revise|dismiss|review_needed|add", i, c.Action))
		}
	}

	// 自动补齐缺失的基线字段
	var latestBatch *model.ReviewBatch
	var prev model.ReviewBatch
	if err := db.Where("req_id = ?", reqObj.ID).Order("reviewed_at DESC, created_at DESC, id DESC").First(&prev).Error; err == nil {
		latestBatch = &prev
	}
	baseline := s.store.computeBaselineForReq(ctx, reqObj, latestBatch)

	prdHash := strings.TrimSpace(in.PRDHash)
	if prdHash != "" && prdHash != baseline.PRDHash {
		return nil, pkgerr.Conflict("原文已变更，请重新复审")
	}
	if prdHash == "" {
		prdHash = baseline.PRDHash
	}
	skillVersion := strings.TrimSpace(in.SkillVersion)
	if skillVersion == "" {
		skillVersion = CurrentSkillVersion
	}
	codeCommit := strings.TrimSpace(in.CodeCommit)
	if codeCommit == "" {
		codeCommit = baseline.CodeCommit
	}
	triggerReasons := in.TriggerReasons
	if len(triggerReasons) == 0 {
		triggerReasons, _ = computeTriggerReasonsAndHint(prdHash, latestBatch, baseline.CodeDriftFiles, true)
	}
	if triggerReasons == nil {
		triggerReasons = make([]string, 0)
	}
	uncheckedSources := in.UncheckedSources
	if uncheckedSources == nil {
		uncheckedSources = make([]string, 0)
	}

	reasonsRaw, _ := json.Marshal(triggerReasons)
	uncheckedRaw, _ := json.Marshal(uncheckedSources)

	kind := strings.ToLower(strings.TrimSpace(actorKind))
	if kind != "ai" {
		kind = "human"
	}

	now := time.Now().UTC()
	batch := model.ReviewBatch{
		ID:               newID("rbat"),
		ReqID:            reqObj.ID,
		ReqVersion:       reqObj.Version,
		TriggerReasons:   json.RawMessage(reasonsRaw),
		PRDHash:          prdHash,
		SkillVersion:     skillVersion,
		CodeCommit:       codeCommit,
		IdempotencyKey:   idempKey,
		Status:           model.BatchStatusDraft,
		UncheckedSources: json.RawMessage(uncheckedRaw),
		CreatedBy:        strings.TrimSpace(actorID),
		ActorKind:        kind,
		ReviewedAt:       now,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	candidates := make([]model.ReviewCandidate, 0, len(in.Candidates))
	for _, ci := range in.Candidates {
		tt := strings.ToLower(strings.TrimSpace(ci.TargetType))
		act := strings.ToLower(strings.TrimSpace(ci.Action))
		ownerRole := strings.ToLower(strings.TrimSpace(ci.OwnerRole))
		if ownerRole == "" {
			ownerRole = "product"
		}
		dueStage := strings.ToLower(strings.TrimSpace(ci.DueStage))
		if dueStage == "" {
			dueStage = model.StageFreeze
		}

		targetID := strings.TrimSpace(ci.TargetID)
		targetCode := strings.TrimSpace(ci.TargetCode)
		beforeSnap := ensureJSONObject(ci.BeforeSnapshot)
		if act != model.CandidateActionAdd {
			resolvedID, resolvedCode, snap := s.store.buildBeforeSnapshot(ctx, reqObj.ID, tt, targetID, targetCode)
			if targetID == "" && resolvedID != "" {
				targetID = resolvedID
			}
			if targetCode == "" && resolvedCode != "" {
				targetCode = resolvedCode
			}
			if !isEmptyJSONObject(snap) {
				beforeSnap = snap
			}
		}

		cand := model.ReviewCandidate{
			ID:             newID("rcnd"),
			BatchID:        batch.ID,
			ReqID:          reqObj.ID,
			TargetType:     tt,
			Action:         act,
			TargetID:       targetID,
			TargetCode:     targetCode,
			ExpectRev:      ci.ExpectRev,
			Title:          strings.TrimSpace(ci.Title),
			Evidence:       strings.TrimSpace(ci.Evidence),
			Reason:         strings.TrimSpace(ci.Reason),
			BeforeSnapshot: beforeSnap,
			AfterPayload:   ensureJSONObject(ci.AfterPayload),
			OwnerRole:      ownerRole,
			DueStage:       dueStage,
			ImpactSummary:  strings.TrimSpace(ci.ImpactSummary),
			MergeStatus:    model.MergeStatusPending,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		candidates = append(candidates, cand)
	}

	stats := computeReviewBatchStats(batch, candidates)
	summaryRaw, _ := json.Marshal(struct {
		ReviewBatchStats
		InputDigest string `json:"input_digest"`
	}{stats, inputDigest})
	batch.Summary = json.RawMessage(summaryRaw)

	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&batch).Error; err != nil {
			return err
		}
		if len(candidates) > 0 {
			if err := tx.Create(&candidates).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		// 并发相同 idempotency_key 时回查已有批次以保证幂等
		if idempKey != "" {
			var existing model.ReviewBatch
			if qErr := db.Where("req_id = ? AND idempotency_key = ?", reqObj.ID, idempKey).First(&existing).Error; qErr == nil {
				return replay(existing)
			}
		}
		return nil, pkgerr.InternalError(fmt.Sprintf("保存复审批次失败: %v", err))
	}

	return &SaveReviewBatchResult{
		Batch:            batch,
		Candidates:       candidates,
		Stats:            stats,
		IdempotentReplay: false,
	}, nil
}

func (s *Store) buildBeforeSnapshot(ctx context.Context, reqID, targetType, targetID, targetCode string) (string, string, json.RawMessage) {
	db := s.data.DB(ctx)
	marshal := func(v any) json.RawMessage {
		b, err := json.Marshal(v)
		if err != nil {
			return json.RawMessage(`{}`)
		}
		return json.RawMessage(b)
	}

	switch targetType {
	case model.CandidateTargetEntry:
		var e model.Entry
		var err error
		if targetID != "" {
			err = db.Where("id = ? AND req_id = ?", targetID, reqID).First(&e).Error
		} else if targetCode != "" {
			err = db.Where("req_id = ? AND code = ?", reqID, targetCode).First(&e).Error
		} else {
			return "", "", json.RawMessage(`{}`)
		}
		if err != nil {
			return targetID, targetCode, json.RawMessage(`{}`)
		}
		state := ""
		if st, sErr := s.GetEntryState(ctx, e.ID); sErr == nil && st != nil {
			state = st.State
		}
		return e.ID, e.Code, marshal(map[string]any{
			"id":        e.ID,
			"code":      e.Code,
			"title":     e.Title,
			"group_key": e.GroupKey,
			"severity":  e.Severity,
			"body_md":   e.BodyMD,
			"rev":       e.Rev,
			"state":     state,
		})

	case model.CandidateTargetVerification:
		var v model.VerificationItem
		var err error
		if targetID != "" {
			err = db.Where("id = ? AND req_id = ?", targetID, reqID).First(&v).Error
		} else if targetCode != "" {
			err = db.Where("req_id = ? AND code = ?", reqID, targetCode).First(&v).Error
		} else {
			return "", "", json.RawMessage(`{}`)
		}
		if err != nil {
			return targetID, targetCode, json.RawMessage(`{}`)
		}
		return v.ID, v.Code, marshal(map[string]any{
			"id":          v.ID,
			"code":        v.Code,
			"cp_id":       v.CPID,
			"fact_needed": v.FactNeeded,
			"owner_role":  v.OwnerRole,
			"due_stage":   v.DueStage,
			"status":      v.Status,
			"result":      v.Result,
			"evidence":    v.Evidence,
		})

	case model.CandidateTargetSourceCoverage:
		var cov model.SourceCoverage
		var err error
		if targetID != "" {
			err = db.Where("id = ? AND req_id = ?", targetID, reqID).First(&cov).Error
		} else if targetCode != "" {
			err = db.Where("req_id = ? AND source_key = ?", reqID, targetCode).First(&cov).Error
		} else {
			return "", "", json.RawMessage(`{}`)
		}
		if err != nil {
			return targetID, targetCode, json.RawMessage(`{}`)
		}
		return cov.ID, cov.SourceKey, marshal(map[string]any{
			"id":          cov.ID,
			"source_key":  cov.SourceKey,
			"source_kind": cov.SourceKind,
			"status":      cov.Status,
			"cp_refs":     ensureJSONArray(cov.CPRefs),
			"note":        cov.Note,
		})

	case model.CandidateTargetChangePoint:
		var cp ChangePoint
		var err error
		if targetID != "" {
			err = db.Where("id = ? AND req_id = ?", targetID, reqID).First(&cp).Error
		} else if targetCode != "" {
			err = db.Where("req_id = ? AND code = ?", reqID, targetCode).First(&cp).Error
		} else {
			return "", "", json.RawMessage(`{}`)
		}
		if err != nil {
			return targetID, targetCode, json.RawMessage(`{}`)
		}
		return cp.ID, cp.Code, marshal(map[string]any{
			"id":            cp.ID,
			"code":          cp.Code,
			"type":          cp.Type,
			"req_text":      cp.ReqText,
			"current":       cp.Current,
			"target":        cp.Target,
			"gap":           cp.Gap,
			"cost_if_wrong": cp.CostIfWrong,
		})

	case model.CandidateTargetAcceptance:
		var blk model.Block
		var err error
		if targetID != "" {
			err = db.Where("id = ? AND artifact_id IN (?) AND anchor LIKE ?", targetID, db.Model(&model.Artifact{}).Select("id").Where("req_id = ? AND kind = ?", reqID, "req_spec"), "ac.%").First(&blk).Error
		} else if targetCode != "" {
			anchor := normalizeACAnchor(targetCode)
			err = db.Raw(`
				SELECT b.*
				FROM dh_block b
				JOIN dh_artifact a ON a.id = b.artifact_id
				WHERE a.req_id = ? AND a.kind = 'req_spec' AND b.anchor = ?
				LIMIT 1
			`, reqID, anchor).Scan(&blk).Error
			if err == nil && blk.ID == "" {
				err = gorm.ErrRecordNotFound
			}
		} else {
			return "", "", json.RawMessage(`{}`)
		}
		if err != nil {
			return targetID, targetCode, json.RawMessage(`{}`)
		}
		return blk.ID, blk.Anchor, marshal(map[string]any{
			"id":         blk.ID,
			"anchor":     blk.Anchor,
			"content_md": blk.ContentMD,
			"origin":     blk.Origin,
			"rev":        blk.Rev,
		})

	case model.CandidateTargetAssumption:
		if targetID == "" {
			return "", targetCode, json.RawMessage(`{}`)
		}
		var asm Assumption
		if err := db.Where("id = ? AND req_id = ?", targetID, reqID).First(&asm).Error; err != nil {
			return targetID, targetCode, json.RawMessage(`{}`)
		}
		return asm.ID, targetCode, marshal(map[string]any{
			"id":            asm.ID,
			"decision":      asm.Decision,
			"trigger_cond":  asm.TriggerCond,
			"cost_if_wrong": asm.CostIfWrong,
			"origin":        asm.Origin,
			"status":        asm.Status,
		})
	}
	return targetID, targetCode, json.RawMessage(`{}`)
}

func normalizeACAnchor(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "ac." + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	}
	if strings.HasPrefix(s, "ac.") {
		return s
	}
	return "ac." + s
}

// MergeReviewBatch 由人工勾选确认合并复审候选；AI 角色强制返回 403 Forbidden。
func (s *Service) MergeReviewBatch(ctx context.Context, batchID string, candidateIDs []string, idempotencyKey, actorID, actorRole, actorKind string) (*MergeReviewBatchResult, error) {
	// HARD GUARD: AI 角色严禁直接合并复审候选
	if strings.EqualFold(strings.TrimSpace(actorKind), "ai") || strings.EqualFold(strings.TrimSpace(actorRole), "ai") {
		return nil, pkgerr.Forbidden("AI 角色禁止直接合并复审候选，请由人工在网页端确认合并")
	}

	batchID = strings.TrimSpace(batchID)
	if batchID == "" {
		return nil, pkgerr.BadRequest("batch_id 不能为空")
	}

	// 去重并校验非空 candidateIDs
	seenIDs := make(map[string]struct{}, len(candidateIDs))
	orderedIDs := make([]string, 0, len(candidateIDs))
	for _, id := range candidateIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, dup := seenIDs[id]; !dup {
			seenIDs[id] = struct{}{}
			orderedIDs = append(orderedIDs, id)
		}
	}
	if len(orderedIDs) == 0 {
		return nil, pkgerr.BadRequest("candidate_ids 不能为空，请至少勾选一条复审候选")
	}

	var result *MergeReviewBatchResult
	err := s.store.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		scoped := NewService(NewStore(s.store.data.WithTx(tx)))
		var err error
		result, err = scoped.mergeLocked(ctx, batchID, orderedIDs, idempotencyKey, actorID, actorRole)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) mergeLocked(ctx context.Context, batchID string, orderedIDs []string, idempotencyKey, actorID, actorRole string) (*MergeReviewBatchResult, error) {
	db := s.store.data.DB(ctx)
	var batch model.ReviewBatch
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", batchID).First(&batch).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkgerr.NotFound("复审批次不存在")
		}
		return nil, err
	}
	// Serialize different batches of the same requirement, including receipt replay.
	var req model.Req
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", batch.ReqID).First(&req).Error; err != nil {
		return nil, err
	}
	reqObj, err := s.store.GetReq(ctx, batch.ReqID)
	if err != nil {
		return nil, err
	}

	idempKey := strings.TrimSpace(idempotencyKey)
	if idempKey != "" {
		if rcpt, rErr := s.store.GetIdempotencyReceipt(ctx, batch.ReqID, "reaudit_merge", idempKey); rErr != nil {
			return nil, rErr
		} else if rcpt != nil {
			var cached MergeReviewBatchResult
			if uErr := json.Unmarshal(rcpt.ResponseJSON, &cached); uErr == nil {
				if cached.Batch.ID != batchID || len(cached.Results) != len(orderedIDs) {
					return nil, pkgerr.Conflict("幂等键已用于其他合并请求")
				}
				for i, id := range orderedIDs {
					if cached.Results[i].CandidateID != id {
						return nil, pkgerr.Conflict("幂等键与勾选项不符")
					}
				}
				cached.IdempotentReplay = true
				return &cached, nil
			}
			return nil, pkgerr.InternalError("复审回执无法读取")
		}
	}

	var blocks []specBlockRow
	query := db.Table("dh_block AS b").Select("a.req_id, b.anchor, b.content_md").Joins("JOIN dh_artifact a ON a.id = b.artifact_id").Where("a.req_id = ? AND a.kind = ?", batch.ReqID, "req_spec").Order("b.id")
	if db.Dialector.Name() == "postgres" {
		query = query.Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "b"}})
	}
	if err := query.Find(&blocks).Error; err != nil {
		return nil, err
	}
	if batch.ReqVersion != reqObj.Version || batch.PRDHash != computePRDHashFromBlocks(blocks) {
		return nil, pkgerr.Conflict("需求版本或原文已变更，请重新复审")
	}
	var allCandidates []model.ReviewCandidate
	if err := db.Where("batch_id = ?", batch.ID).Order("created_at ASC, id ASC").Find(&allCandidates).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询复审候选列表失败: %v", err))
	}
	candByID := make(map[string]*model.ReviewCandidate, len(allCandidates))
	for i := range allCandidates {
		candByID[allCandidates[i].ID] = &allCandidates[i]
	}

	frozen := s.store.isReqFrozen(ctx, reqObj)
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		actorID = "human"
	}
	actorRole = defaultRole(actorRole)

	results := make([]MergeCandidateResult, 0, len(orderedIDs))
	anyMerged := false

	for _, cid := range orderedIDs {
		cand, ok := candByID[cid]
		if !ok {
			results = append(results, MergeCandidateResult{
				CandidateID: cid,
				Status:      model.MergeStatusFailed,
				Message:     "候选条目不存在或不属于该复审批次",
			})
			continue
		}

		// 已合并候选干净跳过
		if cand.MergeStatus != model.MergeStatusPending {
			results = append(results, MergeCandidateResult{
				CandidateID: cand.ID,
				TargetType:  cand.TargetType,
				Action:      cand.Action,
				Status:      model.MergeStatusSkipped,
				TargetID:    cand.MergedTargetID,
				Message:     "该候选已处理，已跳过",
			})
			continue
		}

		// 1. 冻结保护：已冻结需求的 entry / acceptance 禁止直接 revise 或 dismiss
		if frozen &&
			(cand.TargetType == model.CandidateTargetEntry || cand.TargetType == model.CandidateTargetAcceptance) &&
			(cand.Action == model.CandidateActionRevise || cand.Action == model.CandidateActionDismiss || cand.Action == model.CandidateActionAdd) {
			msg := "需求已冻结，修改业务规则请走变更升版流程"
			if err := s.markCandidateOutcome(ctx, cand, model.MergeStatusConflict, "", msg); err != nil {
				return nil, err
			}
			results = append(results, MergeCandidateResult{
				CandidateID: cand.ID,
				TargetType:  cand.TargetType,
				Action:      cand.Action,
				Status:      model.MergeStatusConflict,
				Message:     msg,
			})
			continue
		}

		// 2. expect_rev 乐观锁检查（entry / acceptance）
		if conflictMsg := s.checkCandidateConflicts(ctx, &batch, cand); conflictMsg != "" {
			if err := s.markCandidateOutcome(ctx, cand, model.MergeStatusConflict, "", conflictMsg); err != nil {
				return nil, err
			}
			results = append(results, MergeCandidateResult{
				CandidateID: cand.ID,
				TargetType:  cand.TargetType,
				Action:      cand.Action,
				Status:      model.MergeStatusConflict,
				Message:     conflictMsg,
			})
			continue
		}

		// 3. 按 target_type 分发合并
		var status, mergedTargetID, msg string
		// A rejected candidate may have created intermediate records. Roll back its savepoint only.
		rejected := errors.New("candidate rejected")
		err := db.Transaction(func(tx *gorm.DB) error {
			scoped := NewService(NewStore(s.store.data.WithTx(tx)))
			status, mergedTargetID, msg = scoped.dispatchCandidateMerge(ctx, reqObj, cand, actorID, actorRole)
			if status != model.MergeStatusMerged {
				return rejected
			}
			return nil
		})
		if err != nil && err != rejected {
			return nil, err
		}
		if err := s.markCandidateOutcome(ctx, cand, status, mergedTargetID, msg); err != nil {
			return nil, err
		}
		if status == model.MergeStatusMerged {
			anyMerged = true
		}
		results = append(results, MergeCandidateResult{
			CandidateID: cand.ID,
			TargetType:  cand.TargetType,
			Action:      cand.Action,
			Status:      status,
			TargetID:    mergedTargetID,
			Message:     msg,
		})
	}

	// 更新批次整体状态（merged vs partial）
	now := time.Now().UTC()
	hasRemaining := false
	totalMerged := 0
	for i := range allCandidates {
		c := allCandidates[i]
		if c.MergeStatus == model.MergeStatusMerged {
			totalMerged++
		} else if c.Action != model.CandidateActionKeep {
			hasRemaining = true
		}
	}
	if !hasRemaining && totalMerged > 0 {
		batch.Status = model.BatchStatusMerged
	} else if totalMerged > 0 {
		batch.Status = model.BatchStatusPartial
	}
	if anyMerged {
		batch.MergedAt = &now
		batch.MergedBy = actorID
	}
	batch.UpdatedAt = now
	if err := db.Model(&model.ReviewBatch{}).Where("id = ?", batch.ID).Updates(map[string]any{
		"status":     batch.Status,
		"merged_at":  batch.MergedAt,
		"merged_by":  batch.MergedBy,
		"updated_at": batch.UpdatedAt,
	}).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("更新复审批次状态失败: %v", err))
	}

	out := &MergeReviewBatchResult{
		Batch:      batch,
		Candidates: allCandidates,
		Results:    results,
	}
	if idempKey != "" {
		if err := s.store.SaveIdempotencyReceipt(ctx, batch.ReqID, "reaudit_merge", idempKey, actorID, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) markCandidateOutcome(ctx context.Context, cand *model.ReviewCandidate, status, mergedTargetID, message string) error {
	now := time.Now().UTC()
	cand.MergeStatus = status
	if mergedTargetID != "" {
		cand.MergedTargetID = mergedTargetID
	}
	cand.MergeMessage = message
	cand.UpdatedAt = now
	return s.store.data.DB(ctx).Model(&model.ReviewCandidate{}).
		Where("id = ?", cand.ID).
		Updates(map[string]any{
			"merge_status":     cand.MergeStatus,
			"merged_target_id": cand.MergedTargetID,
			"merge_message":    cand.MergeMessage,
			"updated_at":       cand.UpdatedAt,
		}).Error
}

// Non-versioned review targets use the server snapshot, compared under a row lock.
// An upsert must never turn an "add" suggestion into an update of an existing record.
func (s *Service) checkSnapshot(ctx context.Context, c *model.ReviewCandidate) string {
	var payload struct {
		ID, Code  string
		SourceKey string `json:"source_key"`
	}
	if err := json.Unmarshal(c.AfterPayload, &payload); err != nil {
		return "候选内容格式错误"
	}
	table, key, code := "", "code", strings.TrimSpace(payload.Code)
	switch c.TargetType {
	case model.CandidateTargetVerification:
		table = (model.VerificationItem{}).TableName()
	case model.CandidateTargetSourceCoverage:
		table = (model.SourceCoverage{}).TableName()
		key = "source_key"
		code = strings.TrimSpace(payload.SourceKey)
	case model.CandidateTargetAssumption:
		table = (Assumption{}).TableName()
		key = ""
	case model.CandidateTargetChangePoint:
		table = (ChangePoint{}).TableName()
	default:
		return "未知复审目标"
	}
	if code == "" {
		code = c.TargetCode
	}
	db := s.store.data.DB(ctx).Table(table).Select("id").Where("req_id = ?", c.ReqID).Clauses(clause.Locking{Strength: "UPDATE"})
	var target struct{ ID string }
	if c.Action == model.CandidateActionAdd {
		if payload.ID != "" || c.TargetID != "" {
			return "新增候选不能指定已有目标 ID"
		}
		if key == "" {
			return ""
		}
		if code == "" && key == "source_key" {
			code = strings.TrimSpace(c.Title)
		}
		if code == "" {
			return ""
		}
		err := db.Where(key+" = ?", code).Take(&target).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ""
		}
		return "目标已存在或无法核实，请重新比对"
	}
	if c.TargetID == "" || (payload.ID != "" && payload.ID != c.TargetID) {
		return "候选目标 ID 不一致"
	}
	if err := db.Where("id = ?", c.TargetID).Take(&target).Error; err != nil {
		return "原记录已不存在或无法核实"
	}
	_, currentCode, snap := s.store.buildBeforeSnapshot(ctx, c.ReqID, c.TargetType, c.TargetID, c.TargetCode)
	if key != "" && code != "" && code != currentCode {
		return "候选编号与原记录不一致"
	}
	var before, current map[string]any
	if json.Unmarshal(c.BeforeSnapshot, &before) != nil || json.Unmarshal(snap, &current) != nil || len(current) == 0 || !reflect.DeepEqual(before, current) {
		return "原记录已变更，请重新复审"
	}
	return ""
}
func (s *Service) checkCandidateConflicts(ctx context.Context, batch *model.ReviewBatch, cand *model.ReviewCandidate) string {
	db := s.store.data.DB(ctx)

	if cand.Action == model.CandidateActionKeep {
		return ""
	}
	if cand.TargetType != model.CandidateTargetEntry && cand.TargetType != model.CandidateTargetAcceptance {
		return s.checkSnapshot(ctx, cand)
	}
	if cand.Action == model.CandidateActionAdd {
		return ""
	}
	if cand.TargetID == "" {
		return "目标记录缺少稳定 ID，请重新复审"
	}
	locked := db.Clauses(clause.Locking{Strength: "UPDATE"})
	var rev int
	if cand.TargetType == model.CandidateTargetEntry {
		var cur model.Entry
		if err := locked.Where("id = ? AND req_id = ?", cand.TargetID, batch.ReqID).First(&cur).Error; err != nil {
			return "无法核实原条目，请重新比对"
		}
		rev = cur.Rev
		if cand.ExpectRev > 0 && cand.ExpectRev != rev {
			return fmt.Sprintf("条目版本已变更（期望 rev=%d，当前 rev=%d），请重新复审比对", cand.ExpectRev, rev)
		}
		var n int64
		if err := db.Model(&Resolution{}).Where("entry_id = ? AND resolved_at > ?", cand.TargetID, batch.ReviewedAt).Count(&n).Error; err != nil {
			return "无法核实最新答复"
		}
		if n > 0 {
			return "复审预览后收到新答复，请重新比对"
		}
	} else {
		var cur model.Block
		if err := locked.Where("id = ? AND artifact_id IN (?) AND anchor LIKE ?", cand.TargetID, db.Model(&model.Artifact{}).Select("id").Where("req_id = ? AND kind = ?", batch.ReqID, "req_spec"), "ac.%").First(&cur).Error; err != nil {
			return "无法核实原验收标准，请重新比对"
		}
		rev = cur.Rev
	}
	if cand.Action != model.CandidateActionReviewNeeded && cand.ExpectRev <= 0 {
		return "缺少 expect_rev，请重新复审"
	}
	if cand.ExpectRev > 0 && cand.ExpectRev != rev {
		return fmt.Sprintf("记录版本已变更（期望 rev=%d，当前 rev=%d），请重新复审比对", cand.ExpectRev, rev)
	}

	return ""
}

func (s *Service) dispatchCandidateMerge(ctx context.Context, reqObj *model.Req, cand *model.ReviewCandidate, actorID, actorRole string) (string, string, string) {
	// keep 动作统一标记为已合并（无写副作用）
	if cand.Action == model.CandidateActionKeep {
		return model.MergeStatusMerged, cand.TargetID, "保持原记录不变"
	}

	switch cand.TargetType {
	case model.CandidateTargetEntry:
		return s.mergeEntryCandidate(ctx, reqObj, cand, actorID, actorRole)
	case model.CandidateTargetVerification:
		return s.mergeVerificationCandidate(ctx, reqObj, cand, actorID)
	case model.CandidateTargetSourceCoverage:
		return s.mergeSourceCoverageCandidate(ctx, reqObj, cand)
	case model.CandidateTargetChangePoint:
		return s.mergeChangePointCandidate(ctx, reqObj, cand)
	case model.CandidateTargetAcceptance:
		return s.mergeAcceptanceCandidate(ctx, reqObj, cand, actorID)
	case model.CandidateTargetAssumption:
		return s.mergeAssumptionCandidate(ctx, reqObj, cand)
	default:
		return model.MergeStatusFailed, "", fmt.Sprintf("不支持的候选类型: %s", cand.TargetType)
	}
}

func (s *Service) resolveEntryIDForCandidate(ctx context.Context, reqID string, cand *model.ReviewCandidate) (*model.Entry, error) {
	db := s.store.data.DB(ctx)
	var e model.Entry
	if cand.TargetID != "" {
		if err := db.Where("id = ? AND req_id = ?", cand.TargetID, reqID).First(&e).Error; err == nil {
			return &e, nil
		}
	}
	if cand.TargetCode != "" {
		if err := db.Where("req_id = ? AND code = ?", reqID, cand.TargetCode).First(&e).Error; err == nil {
			return &e, nil
		}
	}
	return nil, pkgerr.NotFound("目标澄清条目不存在")
}

func (s *Service) mergeEntryCandidate(ctx context.Context, reqObj *model.Req, cand *model.ReviewCandidate, actorID, actorRole string) (string, string, string) {
	db := s.store.data.DB(ctx)
	var payload struct {
		Code       string `json:"code"`
		GroupKey   string `json:"group_key"`
		Severity   string `json:"severity"`
		Title      string `json:"title"`
		Kind       string `json:"kind"`
		BodyMD     string `json:"body_md"`
		SortOrder  int    `json:"sort_order"`
		Conclusion string `json:"conclusion"`
		Evidence   string `json:"evidence"`
	}
	_ = json.Unmarshal(cand.AfterPayload, &payload)

	switch cand.Action {
	case model.CandidateActionAdd:
		code := strings.TrimSpace(payload.Code)
		if code == "" {
			code = strings.TrimSpace(cand.TargetCode)
		}
		if code == "" {
			generated, err := nextReqScopedCode(db, (model.Entry{}).TableName(), reqObj.ID, "Q")
			if err != nil {
				return model.MergeStatusFailed, "", fmt.Sprintf("生成澄清条目编号失败: %v", err)
			}
			code = generated
		}
		title := strings.TrimSpace(payload.Title)
		if title == "" {
			title = strings.TrimSpace(cand.Title)
		}
		bodyMD := strings.TrimSpace(payload.BodyMD)
		if bodyMD == "" {
			bodyMD = strings.TrimSpace(cand.Reason)
			if bodyMD == "" {
				bodyMD = strings.TrimSpace(cand.Evidence)
			}
		}
		if title == "" {
			return model.MergeStatusFailed, "", "新增澄清条目缺少 title"
		}
		groupKey := strings.TrimSpace(payload.GroupKey)
		if groupKey == "" {
			groupKey = "general"
		}
		severity := strings.ToLower(strings.TrimSpace(payload.Severity))
		if !isValidEntrySeverity(severity) {
			severity = "medium"
		}
		kind := strings.TrimSpace(payload.Kind)
		if kind == "" {
			kind = "requirement"
		}
		entry := model.Entry{
			ID:          newID("ent"),
			ReqID:       reqObj.ID,
			Code:        code,
			GroupKey:    groupKey,
			Severity:    severity,
			Title:       title,
			Kind:        kind,
			BodyMD:      bodyMD,
			ContentHash: contenthash.DigestMarkdown(title + "\n" + severity + "\n" + bodyMD),
			SortOrder:   payload.SortOrder,
			Rev:         1,
			UpdatedAt:   time.Now().UTC(),
		}
		if err := db.Create(&entry).Error; err != nil {
			return model.MergeStatusFailed, "", fmt.Sprintf("新增澄清条目失败: %v", err)
		}
		return model.MergeStatusMerged, entry.ID, fmt.Sprintf("已新增澄清条目 %s", entry.Code)

	case model.CandidateActionRevise:
		existing, err := s.resolveEntryIDForCandidate(ctx, reqObj.ID, cand)
		if err != nil {
			return model.MergeStatusFailed, "", err.Error()
		}
		if t := strings.TrimSpace(payload.Title); t != "" {
			existing.Title = t
		} else if strings.TrimSpace(cand.Title) != "" && strings.TrimSpace(payload.BodyMD) == "" {
			existing.Title = strings.TrimSpace(cand.Title)
		}
		if b := strings.TrimSpace(payload.BodyMD); b != "" {
			existing.BodyMD = b
		}
		if sev := strings.ToLower(strings.TrimSpace(payload.Severity)); isValidEntrySeverity(sev) {
			existing.Severity = sev
		}
		if gk := strings.TrimSpace(payload.GroupKey); gk != "" {
			existing.GroupKey = gk
		}
		if k := strings.TrimSpace(payload.Kind); k != "" {
			existing.Kind = k
		}
		existing.Rev++
		existing.ContentHash = contenthash.DigestMarkdown(existing.Title + "\n" + existing.Severity + "\n" + existing.BodyMD)
		existing.UpdatedAt = time.Now().UTC()
		if err := db.Save(existing).Error; err != nil {
			return model.MergeStatusFailed, "", fmt.Sprintf("更新澄清条目失败: %v", err)
		}
		return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已修订澄清条目 %s（rev=%d）", existing.Code, existing.Rev)

	case model.CandidateActionDismiss:
		existing, err := s.resolveEntryIDForCandidate(ctx, reqObj.ID, cand)
		if err != nil {
			return model.MergeStatusFailed, "", err.Error()
		}
		conclusion := strings.TrimSpace(cand.Reason)
		if conclusion == "" {
			conclusion = strings.TrimSpace(payload.Conclusion)
		}
		if conclusion == "" {
			conclusion = strings.TrimSpace(cand.Title)
		}
		evidence := strings.TrimSpace(cand.Evidence)
		if evidence == "" {
			evidence = strings.TrimSpace(payload.Evidence)
		}
		if _, err := s.ResolveAdd(ctx, ResolveInput{
			ReqID:      reqObj.ID,
			EntryID:    existing.ID,
			Action:     "dismissed",
			Conclusion: conclusion,
			Evidence:   evidence,
			ActorID:    actorID,
			ActorRole:  actorRole,
		}); err != nil {
			return model.MergeStatusFailed, "", fmt.Sprintf("撤回澄清条目失败: %v", err)
		}
		return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已撤回澄清条目 %s", existing.Code)

	case model.CandidateActionReviewNeeded:
		existing, err := s.resolveEntryIDForCandidate(ctx, reqObj.ID, cand)
		if err != nil {
			return model.MergeStatusFailed, "", err.Error()
		}
		comment := strings.TrimSpace(cand.Reason)
		if comment == "" {
			comment = strings.TrimSpace(cand.Title)
		}
		if comment == "" {
			comment = "增量复审发现与现有答复可能存在冲突，请人工复核"
		}
		comment = "[复审需复核] " + comment
		if _, err := s.ResolveAdd(ctx, ResolveInput{
			ReqID:      reqObj.ID,
			EntryID:    existing.ID,
			Action:     "comment",
			Conclusion: comment,
			Evidence:   strings.TrimSpace(cand.Evidence),
			ActorID:    actorID,
			ActorRole:  actorRole,
		}); err != nil {
			return model.MergeStatusFailed, "", fmt.Sprintf("写入复核提示失败: %v", err)
		}
		return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已对 %s 标记复核评论（未覆盖原答复）", existing.Code)
	}
	return model.MergeStatusFailed, "", fmt.Sprintf("不支持的 entry 动作: %s", cand.Action)
}

func (s *Service) mergeVerificationCandidate(ctx context.Context, reqObj *model.Req, cand *model.ReviewCandidate, actorID string) (string, string, string) {
	var item model.VerificationItem
	_ = json.Unmarshal(cand.AfterPayload, &item)

	switch cand.Action {
	case model.CandidateActionAdd, model.CandidateActionRevise:
		if cand.Action == model.CandidateActionRevise && item.ID == "" {
			item.ID = cand.TargetID
		}
		if item.Code == "" {
			item.Code = cand.TargetCode
		}
		if strings.TrimSpace(item.FactNeeded) == "" {
			item.FactNeeded = strings.TrimSpace(cand.Title)
		}
		if strings.TrimSpace(item.OwnerRole) == "" && isValidVerificationOwnerRole(cand.OwnerRole) {
			item.OwnerRole = cand.OwnerRole
		}
		if strings.TrimSpace(item.DueStage) == "" && isValidVerificationDueStage(cand.DueStage) {
			item.DueStage = cand.DueStage
		}
		if strings.TrimSpace(item.Impact) == "" {
			item.Impact = strings.TrimSpace(cand.ImpactSummary)
		}
		if strings.TrimSpace(item.Evidence) == "" {
			item.Evidence = strings.TrimSpace(cand.Evidence)
		}
		res, err := s.BatchUpsertVerifications(ctx, reqObj.ID, []model.VerificationItem{item})
		if err != nil {
			return model.MergeStatusFailed, "", err.Error()
		}
		if len(res.Results) == 0 || !res.Results[0].OK {
			msg := "写入待核实事项失败"
			if len(res.Results) > 0 && res.Results[0].Message != "" {
				msg = res.Results[0].Message
			}
			return model.MergeStatusFailed, "", msg
		}
		return model.MergeStatusMerged, res.Results[0].ID, "已合入待核实事项"

	case model.CandidateActionDismiss, model.CandidateActionReviewNeeded:
		verID := strings.TrimSpace(cand.TargetID)
		if verID == "" && strings.TrimSpace(cand.TargetCode) != "" {
			var v model.VerificationItem
			if err := s.store.data.DB(ctx).Where("req_id = ? AND code = ?", reqObj.ID, cand.TargetCode).First(&v).Error; err == nil {
				verID = v.ID
			}
		}
		if verID == "" {
			return model.MergeStatusFailed, "", "目标待核实事项不存在"
		}
		targetStatus := model.VerifyNotApplicable
		msg := "已标记待核实事项为不适用"
		if cand.Action == model.CandidateActionReviewNeeded {
			targetStatus = model.VerifyStale
			msg = "已标记待核实事项为需复核（stale）"
		}
		updated, err := s.ResolveVerification(ctx, verID, targetStatus, cand.Reason, cand.Evidence, actorID)
		if err != nil {
			return model.MergeStatusFailed, "", err.Error()
		}
		return model.MergeStatusMerged, updated.ID, msg
	}
	return model.MergeStatusFailed, "", fmt.Sprintf("不支持的 verification 动作: %s", cand.Action)
}

func (s *Service) mergeSourceCoverageCandidate(ctx context.Context, reqObj *model.Req, cand *model.ReviewCandidate) (string, string, string) {
	var item model.SourceCoverage
	_ = json.Unmarshal(cand.AfterPayload, &item)
	if strings.TrimSpace(item.SourceKey) == "" {
		item.SourceKey = strings.TrimSpace(cand.TargetCode)
	}
	if strings.TrimSpace(item.SourceKey) == "" {
		item.SourceKey = strings.TrimSpace(cand.Title)
	}
	if strings.TrimSpace(item.Note) == "" {
		item.Note = strings.TrimSpace(cand.Reason)
	}

	switch cand.Action {
	case model.CandidateActionAdd, model.CandidateActionRevise:
		res, err := s.BatchUpsertSourceCoverage(ctx, reqObj.ID, []model.SourceCoverage{item})
		if err != nil {
			return model.MergeStatusFailed, "", err.Error()
		}
		if len(res.Results) == 0 || !res.Results[0].OK {
			msg := "写入来源覆盖登记失败"
			if len(res.Results) > 0 && res.Results[0].Message != "" {
				msg = res.Results[0].Message
			}
			return model.MergeStatusFailed, "", msg
		}
		return model.MergeStatusMerged, res.Results[0].ID, "已合入来源覆盖登记"

	case model.CandidateActionDismiss:
		item.Status = model.CoverageExcluded
		res, err := s.BatchUpsertSourceCoverage(ctx, reqObj.ID, []model.SourceCoverage{item})
		if err != nil || len(res.Results) == 0 || !res.Results[0].OK {
			return model.MergeStatusFailed, "", "更新来源覆盖排除状态失败"
		}
		return model.MergeStatusMerged, res.Results[0].ID, "已标记来源为 excluded"

	case model.CandidateActionReviewNeeded:
		item.Status = model.CoverageUnchecked
		res, err := s.BatchUpsertSourceCoverage(ctx, reqObj.ID, []model.SourceCoverage{item})
		if err != nil || len(res.Results) == 0 || !res.Results[0].OK {
			return model.MergeStatusFailed, "", "更新来源覆盖待复核状态失败"
		}
		return model.MergeStatusMerged, res.Results[0].ID, "已标记来源为 unchecked 待复核"
	}
	return model.MergeStatusFailed, "", fmt.Sprintf("不支持的 source_coverage 动作: %s", cand.Action)
}

func (s *Service) mergeChangePointCandidate(ctx context.Context, reqObj *model.Req, cand *model.ReviewCandidate) (string, string, string) {
	db := s.store.data.DB(ctx)
	var cp ChangePoint
	_ = json.Unmarshal(cand.AfterPayload, &cp)

	switch cand.Action {
	case model.CandidateActionAdd, model.CandidateActionRevise:
		cp.ReqID = reqObj.ID
		if cand.Action == model.CandidateActionRevise && cp.ID == "" {
			cp.ID = cand.TargetID
		}
		if strings.TrimSpace(cp.Code) == "" {
			cp.Code = strings.TrimSpace(cand.TargetCode)
		}
		if strings.TrimSpace(cp.Code) == "" {
			code, err := nextReqScopedCode(db, (ChangePoint{}).TableName(), reqObj.ID, "CP")
			if err != nil {
				return model.MergeStatusFailed, "", fmt.Sprintf("生成变更点编号失败: %v", err)
			}
			cp.Code = code
		}
		cp.Type = strings.ToLower(strings.TrimSpace(cp.Type))
		if cp.Type != "reuse" && cp.Type != "modify" && cp.Type != "conflict" && cp.Type != "add" {
			cp.Type = "modify"
		}
		if strings.TrimSpace(cp.ReqText) == "" {
			cp.ReqText = strings.TrimSpace(cand.Title)
		}
		if strings.TrimSpace(cp.Gap) == "" {
			cp.Gap = strings.TrimSpace(cand.Reason)
		}
		saved, err := s.store.UpsertChangePoint(ctx, &cp)
		if err != nil {
			return model.MergeStatusFailed, "", err.Error()
		}
		return model.MergeStatusMerged, saved.ID, fmt.Sprintf("已合入变更点 %s", saved.Code)

	case model.CandidateActionDismiss, model.CandidateActionReviewNeeded:
		var existing ChangePoint
		var err error
		if cand.TargetID != "" {
			err = db.Where("id = ? AND req_id = ?", cand.TargetID, reqObj.ID).First(&existing).Error
		} else if cand.TargetCode != "" {
			err = db.Where("req_id = ? AND code = ?", reqObj.ID, cand.TargetCode).First(&existing).Error
		} else {
			return model.MergeStatusFailed, "", "目标变更点不存在"
		}
		if err != nil {
			return model.MergeStatusFailed, "", "目标变更点不存在"
		}
		prefix := "[复审撤回] "
		if cand.Action == model.CandidateActionReviewNeeded {
			prefix = "[复审需复核] "
		}
		note := strings.TrimSpace(cand.Reason)
		if note == "" {
			note = strings.TrimSpace(cand.Title)
		}
		if note != "" {
			if existing.Gap != "" {
				existing.Gap = existing.Gap + "\n" + prefix + note
			} else {
				existing.Gap = prefix + note
			}
			if err := db.Save(&existing).Error; err != nil {
				return model.MergeStatusFailed, "", fmt.Sprintf("更新变更点失败: %v", err)
			}
		}
		return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已更新变更点 %s 复审标注", existing.Code)
	}
	return model.MergeStatusFailed, "", fmt.Sprintf("不支持的 change_point 动作: %s", cand.Action)
}

func (s *Service) mergeAcceptanceCandidate(ctx context.Context, reqObj *model.Req, cand *model.ReviewCandidate, actorID string) (string, string, string) {
	db := s.store.data.DB(ctx)
	var payload struct {
		ID        string `json:"id"`
		Anchor    string `json:"anchor"`
		Code      string `json:"code"`
		ContentMD string `json:"content_md"`
	}
	_ = json.Unmarshal(cand.AfterPayload, &payload)

	// 查找或自动创建 req_spec 产物
	now := time.Now().UTC()
	var art model.Artifact
	if err := db.Where("req_id = ? AND kind = ?", reqObj.ID, "req_spec").First(&art).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return model.MergeStatusFailed, "", fmt.Sprintf("查询 req_spec 失败: %v", err)
		}
		art = model.Artifact{
			ID:          "art_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
			ReqID:       reqObj.ID,
			Kind:        "req_spec",
			Stage:       model.StageClarify,
			Title:       reqObj.Title + " 需求基线规格",
			OwnerRole:   "product",
			Status:      "draft",
			Version:     reqObj.Version,
			ContentHash: "",
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if cErr := db.Create(&art).Error; cErr != nil {
			return model.MergeStatusFailed, "", fmt.Sprintf("创建 req_spec 失败: %v", cErr)
		}
	}

	rawAnchor := strings.TrimSpace(payload.Anchor)
	if rawAnchor == "" {
		rawAnchor = strings.TrimSpace(payload.Code)
	}
	if rawAnchor == "" {
		rawAnchor = strings.TrimSpace(cand.TargetCode)
	}
	anchor := normalizeACAnchor(rawAnchor)

	// 查找已有 block（先按 target_id，再按 artifact_id + anchor）
	var existing model.Block
	found := false
	lookupID := strings.TrimSpace(cand.TargetID)
	if lookupID == "" {
		lookupID = strings.TrimSpace(payload.ID)
	}
	if cand.Action == model.CandidateActionAdd {
		if lookupID != "" {
			return model.MergeStatusConflict, "", "新增验收标准不能指定已有记录 ID"
		}
		err := db.Where("artifact_id = ? AND anchor = ?", art.ID, anchor).First(&existing).Error
		if err == nil {
			return model.MergeStatusConflict, existing.ID, "验收标准已存在，请按修订提交"
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return model.MergeStatusFailed, "", err.Error()
		}
	} else {
		if err := db.Where("id = ? AND artifact_id = ? AND anchor LIKE ?", lookupID, art.ID, "ac.%").First(&existing).Error; err != nil || (rawAnchor != "" && existing.Anchor != anchor) {
			return model.MergeStatusConflict, "", "验收标准与原目标不一致"
		}
		found = true
	}
	switch cand.Action {
	case model.CandidateActionAdd, model.CandidateActionRevise:
		contentMD := strings.TrimSpace(payload.ContentMD)
		if contentMD == "" {
			contentMD = strings.TrimSpace(cand.Title)
			if strings.TrimSpace(cand.Reason) != "" {
				contentMD += "\n\n" + strings.TrimSpace(cand.Reason)
			}
		}
		if contentMD == "" {
			return model.MergeStatusFailed, "", "验收标准块缺少 content_md"
		}
		hash := contenthash.DigestMarkdown(contentMD)

		if found {
			// 已人工签收确认的 block 禁止静默覆盖
			if existing.Origin == model.OriginConfirmed {
				return model.MergeStatusConflict, existing.ID, "该验收标准块已签收确认（origin=confirmed），禁止静默覆盖"
			}
			existing.ContentMD = contentMD
			existing.ContentHash = hash
			existing.Origin = model.OriginHuman
			existing.Rev++
			existing.UpdatedBy = actorID
			existing.UpdatedAt = now
			if err := db.Save(&existing).Error; err != nil {
				return model.MergeStatusFailed, "", fmt.Sprintf("更新验收标准块失败: %v", err)
			}
			if err := refreshSpecArtifactHash(db, art.ID, now); err != nil {
				return model.MergeStatusFailed, "", err.Error()
			}
			return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已更新验收标准 %s（rev=%d）", existing.Anchor, existing.Rev)
		}

		blk := model.Block{
			ID:          newID("blk"),
			ArtifactID:  art.ID,
			Anchor:      anchor,
			ContentMD:   contentMD,
			ContentHash: hash,
			Origin:      model.OriginHuman,
			Rev:         1,
			UpdatedBy:   actorID,
			UpdatedAt:   now,
		}
		if err := db.Create(&blk).Error; err != nil {
			return model.MergeStatusFailed, "", fmt.Sprintf("新增验收标准块失败: %v", err)
		}
		if err := refreshSpecArtifactHash(db, art.ID, now); err != nil {
			return model.MergeStatusFailed, "", err.Error()
		}
		return model.MergeStatusMerged, blk.ID, fmt.Sprintf("已新增验收标准 %s", blk.Anchor)

	case model.CandidateActionDismiss:
		if !found {
			return model.MergeStatusFailed, "", "目标验收标准块不存在"
		}
		if existing.Origin == model.OriginConfirmed {
			return model.MergeStatusConflict, existing.ID, "该验收标准块已签收确认（origin=confirmed），禁止直接撤回"
		}
		note := strings.TrimSpace(cand.Reason)
		if note == "" {
			note = "复审已撤回"
		}
		existing.ContentMD = "[已撤回] " + note + "\n\n" + existing.ContentMD
		existing.ContentHash = contenthash.DigestMarkdown(existing.ContentMD)
		existing.Origin = model.OriginHuman
		existing.Rev++
		existing.UpdatedBy = actorID
		existing.UpdatedAt = now
		if err := db.Save(&existing).Error; err != nil {
			return model.MergeStatusFailed, "", fmt.Sprintf("撤回验收标准块失败: %v", err)
		}
		if err := refreshSpecArtifactHash(db, art.ID, now); err != nil {
			return model.MergeStatusFailed, "", err.Error()
		}
		return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已标注撤回验收标准 %s", existing.Anchor)

	case model.CandidateActionReviewNeeded:
		if !found {
			return model.MergeStatusFailed, "", "目标验收标准块不存在"
		}
		return model.MergeStatusMerged, existing.ID, fmt.Sprintf("已记录验收标准 %s 需人工复核", existing.Anchor)
	}
	return model.MergeStatusFailed, "", fmt.Sprintf("不支持的 acceptance 动作: %s", cand.Action)
}

func refreshSpecArtifactHash(db *gorm.DB, artifactID string, now time.Time) error {
	var blocks []model.Block
	if err := db.Where("artifact_id = ?", artifactID).Find(&blocks).Error; err != nil {
		return err
	}
	hashes := make(map[string]string, len(blocks))
	for _, b := range blocks {
		hashes[b.Anchor] = b.ContentHash
	}
	return db.Model(&model.Artifact{}).Where("id = ?", artifactID).Updates(map[string]any{
		"content_hash": contenthash.DigestArtifact(hashes),
		"updated_at":   now,
	}).Error
}

func (s *Service) mergeAssumptionCandidate(ctx context.Context, reqObj *model.Req, cand *model.ReviewCandidate) (string, string, string) {
	var asm Assumption
	_ = json.Unmarshal(cand.AfterPayload, &asm)

	switch cand.Action {
	case model.CandidateActionAdd, model.CandidateActionRevise:
		asm.ReqID = reqObj.ID
		if cand.Action == model.CandidateActionRevise && asm.ID == "" {
			asm.ID = cand.TargetID
		}
		if strings.TrimSpace(asm.Decision) == "" {
			asm.Decision = strings.TrimSpace(cand.Title)
		}
		if strings.TrimSpace(asm.Decision) == "" {
			return model.MergeStatusFailed, "", "假设条目缺少 decision"
		}
		if strings.TrimSpace(asm.TriggerCond) == "" {
			asm.TriggerCond = strings.TrimSpace(cand.Reason)
		}
		if strings.TrimSpace(asm.Origin) == "" {
			asm.Origin = model.OriginHuman
		}
		saved, err := s.store.UpsertAssumption(ctx, &asm)
		if err != nil {
			return model.MergeStatusFailed, "", err.Error()
		}
		return model.MergeStatusMerged, saved.ID, "已合入风险假设"

	case model.CandidateActionDismiss:
		asmID := strings.TrimSpace(cand.TargetID)
		if asmID == "" {
			asmID = strings.TrimSpace(asm.ID)
		}
		if asmID == "" {
			return model.MergeStatusFailed, "", "目标风险假设不存在"
		}
		if err := s.store.UpdateAssumptionStatus(ctx, asmID, "rejected"); err != nil {
			return model.MergeStatusFailed, "", err.Error()
		}
		return model.MergeStatusMerged, asmID, "已将风险假设标记为 rejected"

	case model.CandidateActionReviewNeeded:
		asmID := strings.TrimSpace(cand.TargetID)
		if asmID == "" {
			asmID = strings.TrimSpace(asm.ID)
		}
		if asmID == "" {
			return model.MergeStatusFailed, "", "目标风险假设不存在"
		}
		if err := s.store.UpdateAssumptionStatus(ctx, asmID, "open"); err != nil {
			return model.MergeStatusFailed, "", err.Error()
		}
		return model.MergeStatusMerged, asmID, "已将风险假设重新打开待复核"
	}
	return model.MergeStatusFailed, "", fmt.Sprintf("不支持的 assumption 动作: %s", cand.Action)
}
