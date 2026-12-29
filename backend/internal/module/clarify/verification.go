package clarify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/contenthash"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	"gorm.io/gorm"
)

// EscalateVerificationResult 核实事项升级为产品澄清条目后的事务返回结果。
type EscalateVerificationResult struct {
	Verification *model.VerificationItem `json:"verification"`
	Entry        *model.Entry            `json:"entry"`
}

func isValidVerificationOwnerRole(role string) bool {
	switch role {
	case "dev", "product", "qa", "ops":
		return true
	default:
		return false
	}
}

func isValidVerificationDueStage(stage string) bool {
	switch stage {
	case model.StageClarify, model.StageFreeze, model.StageDesign, model.StagePlan:
		return true
	default:
		return false
	}
}

func isValidVerificationStatus(status string) bool {
	switch status {
	case model.VerifyOpen, model.VerifyVerified, model.VerifyEscalated, model.VerifyNotApplicable, model.VerifyStale:
		return true
	default:
		return false
	}
}

func isValidVerificationResolveStatus(status string) bool {
	switch status {
	case model.VerifyVerified, model.VerifyNotApplicable, model.VerifyStale, model.VerifyOpen:
		return true
	default:
		return false
	}
}

func isValidSourceKind(kind string) bool {
	switch kind {
	case "section", "attachment", "diagram", "table":
		return true
	default:
		return false
	}
}

func isValidSourceCoverageStatus(status string) bool {
	switch status {
	case model.CoverageLinked, model.CoverageBackground, model.CoverageDuplicate, model.CoverageExcluded, model.CoverageUnreadable, model.CoverageUnchecked:
		return true
	default:
		return false
	}
}

func isValidEntrySeverity(sev string) bool {
	switch sev {
	case "blocking", "high", "medium", "low":
		return true
	default:
		return false
	}
}

func nextReqScopedCode(db *gorm.DB, table, reqID, prefix string) (string, error) {
	var codes []string
	if err := db.Table(table).Where("req_id = ?", reqID).Pluck("code", &codes).Error; err != nil {
		return "", err
	}
	upperPrefix := strings.ToUpper(prefix)
	existing := make(map[string]struct{}, len(codes))
	maxNum := 0
	for _, c := range codes {
		upper := strings.ToUpper(strings.TrimSpace(c))
		existing[upper] = struct{}{}
		if strings.HasPrefix(upper, upperPrefix) {
			suffix := upper[len(upperPrefix):]
			if suffix != "" {
				if n, err := strconv.Atoi(suffix); err == nil && n > maxNum {
					maxNum = n
				}
			}
		}
	}
	for n := maxNum + 1; ; n++ {
		candidate := fmt.Sprintf("%s%d", prefix, n)
		if _, dup := existing[strings.ToUpper(candidate)]; !dup {
			return candidate, nil
		}
	}
}

// ListVerifications 查询需求的待核实事项列表（按 created_at ASC 排序，支持按 status/owner_role/due_stage 筛选）。
func (s *Store) ListVerifications(ctx context.Context, reqID, status, ownerRole, dueStage string) ([]model.VerificationItem, error) {
	q := s.data.DB(ctx).Where("req_id = ?", reqID)
	if v := strings.ToLower(strings.TrimSpace(status)); v != "" && v != "all" {
		q = q.Where("status = ?", v)
	}
	if v := strings.ToLower(strings.TrimSpace(ownerRole)); v != "" && v != "all" {
		q = q.Where("owner_role = ?", v)
	}
	if v := strings.ToLower(strings.TrimSpace(dueStage)); v != "" && v != "all" {
		q = q.Where("due_stage = ?", v)
	}
	var rows []model.VerificationItem
	if err := q.Order("created_at ASC, code ASC").Find(&rows).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询待核实事项失败: %v", err))
	}
	if rows == nil {
		rows = make([]model.VerificationItem, 0)
	}
	return rows, nil
}

// UpsertVerification 按 id 或 (req_id, code) 创建/更新待核实事项；新建且 code 为空时自动生成 V1/V2/...。
func (s *Store) UpsertVerification(ctx context.Context, item *model.VerificationItem) (*model.VerificationItem, error) {
	db := s.data.DB(ctx)
	now := time.Now().UTC()

	var existing model.VerificationItem
	found := false
	if item.ID != "" {
		if err := db.Where("id = ? AND req_id = ?", item.ID, item.ReqID).First(&existing).Error; err == nil {
			found = true
		}
	}
	if !found && item.Code != "" {
		if err := db.Where("req_id = ? AND code = ?", item.ReqID, item.Code).First(&existing).Error; err == nil {
			found = true
		}
	}

	if found {
		if item.Code != "" {
			existing.Code = item.Code
		}
		existing.CPID = item.CPID
		existing.FactNeeded = item.FactNeeded
		existing.RequiredMaterial = item.RequiredMaterial
		if item.OwnerRole != "" {
			existing.OwnerRole = item.OwnerRole
		}
		if item.DueStage != "" {
			existing.DueStage = item.DueStage
		}
		existing.Impact = item.Impact
		if item.Status != "" {
			existing.Status = item.Status
		}
		if item.Result != "" {
			existing.Result = item.Result
		}
		if item.Evidence != "" {
			existing.Evidence = item.Evidence
		}
		existing.UpdatedAt = now
		if err := db.Save(&existing).Error; err != nil {
			return nil, pkgerr.InternalError(fmt.Sprintf("更新待核实事项失败: %v", err))
		}
		return &existing, nil
	}

	if item.ID == "" {
		item.ID = newID("ver")
	}
	if item.Code == "" {
		code, err := nextReqScopedCode(db, (model.VerificationItem{}).TableName(), item.ReqID, "V")
		if err != nil {
			return nil, pkgerr.InternalError(fmt.Sprintf("生成核实编号失败: %v", err))
		}
		item.Code = code
	}
	if item.OwnerRole == "" {
		item.OwnerRole = "dev"
	}
	if item.DueStage == "" {
		item.DueStage = model.StageFreeze
	}
	if item.Status == "" {
		item.Status = model.VerifyOpen
	}
	item.CreatedAt = now
	item.UpdatedAt = now
	if err := db.Create(item).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("创建待核实事项失败: %v", err))
	}
	return item, nil
}

// ResolveVerification 更新待核实事项状态、核实结论、证据及核实人/时间。
func (s *Store) ResolveVerification(ctx context.Context, itemID, status, result, evidence, actorID string) (*model.VerificationItem, error) {
	db := s.data.DB(ctx)
	var item model.VerificationItem
	if err := db.Where("id = ?", itemID).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkgerr.NotFound("核实事项不存在")
		}
		return nil, pkgerr.InternalError(fmt.Sprintf("查询核实事项失败: %v", err))
	}

	now := time.Now().UTC()
	item.Status = status
	item.Result = strings.TrimSpace(result)
	item.Evidence = strings.TrimSpace(evidence)
	item.VerifiedBy = strings.TrimSpace(actorID)
	item.VerifiedAt = &now
	item.UpdatedAt = now

	if err := db.Save(&item).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("更新核实结果失败: %v", err))
	}
	return &item, nil
}

// EscalateVerification 在事务内将待核实事项升级为 dh_entry 条目并标记为 escalated（禁止重复升级）。
func (s *Store) EscalateVerification(ctx context.Context, itemID, groupKey, severity, title, bodyMD, actorID string) (*EscalateVerificationResult, error) {
	var out *EscalateVerificationResult
	err := s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		var item model.VerificationItem
		if err := tx.Where("id = ?", itemID).First(&item).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return pkgerr.NotFound("核实事项不存在")
			}
			return pkgerr.InternalError(fmt.Sprintf("查询核实事项失败: %v", err))
		}
		if item.Status == model.VerifyEscalated || strings.TrimSpace(item.LinkedEntryID) != "" {
			return pkgerr.Conflict("该核实事项已升级为产品待决条目，禁止重复升级")
		}

		entryCode, err := nextReqScopedCode(tx, (model.Entry{}).TableName(), item.ReqID, "VE")
		if err != nil {
			return pkgerr.InternalError(fmt.Sprintf("生成澄清条目编号失败: %v", err))
		}

		finalTitle := strings.TrimSpace(title)
		if finalTitle == "" {
			finalTitle = strings.TrimSpace(item.FactNeeded)
		}
		finalBody := strings.TrimSpace(bodyMD)
		if finalBody == "" {
			var sb strings.Builder
			fmt.Fprintf(&sb, "来源核实事项：[%s] %s", item.Code, item.FactNeeded)
			if strings.TrimSpace(item.RequiredMaterial) != "" {
				fmt.Fprintf(&sb, "\n\n所需材料：%s", strings.TrimSpace(item.RequiredMaterial))
			}
			if strings.TrimSpace(item.Result) != "" {
				fmt.Fprintf(&sb, "\n\n核实结论：%s", strings.TrimSpace(item.Result))
			}
			if strings.TrimSpace(item.Evidence) != "" {
				fmt.Fprintf(&sb, "\n\n核实证据：%s", strings.TrimSpace(item.Evidence))
			}
			finalBody = sb.String()
		}

		now := time.Now().UTC()
		entry := model.Entry{
			ID:          newID("ent"),
			ReqID:       item.ReqID,
			Code:        entryCode,
			GroupKey:    groupKey,
			Severity:    severity,
			Title:       finalTitle,
			Kind:        "requirement",
			BodyMD:      finalBody,
			ContentHash: contenthash.DigestMarkdown(finalTitle + "\n" + severity + "\n" + finalBody),
			SortOrder:   0,
			Rev:         1,
			UpdatedAt:   now,
		}
		if err := tx.Create(&entry).Error; err != nil {
			return pkgerr.InternalError(fmt.Sprintf("创建升级澄清条目失败: %v", err))
		}

		item.Status = model.VerifyEscalated
		item.LinkedEntryID = entry.ID
		item.VerifiedBy = strings.TrimSpace(actorID)
		item.VerifiedAt = &now
		item.UpdatedAt = now
		if err := tx.Save(&item).Error; err != nil {
			return pkgerr.InternalError(fmt.Sprintf("更新核实事项升级状态失败: %v", err))
		}

		out = &EscalateVerificationResult{
			Verification: &item,
			Entry:        &entry,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListSourceCoverage 查询需求的来源覆盖登记列表（按 source_key ASC 排序）。
func (s *Store) ListSourceCoverage(ctx context.Context, reqID string) ([]model.SourceCoverage, error) {
	var rows []model.SourceCoverage
	if err := s.data.DB(ctx).Where("req_id = ?", reqID).Order("source_key ASC").Find(&rows).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询来源覆盖登记失败: %v", err))
	}
	if rows == nil {
		rows = make([]model.SourceCoverage, 0)
	}
	for i := range rows {
		rows[i].CPRefs = ensureJSONArray(rows[i].CPRefs)
	}
	return rows, nil
}

// UpsertSourceCoverage 按 (req_id, source_key) 创建/更新来源覆盖登记项。
func (s *Store) UpsertSourceCoverage(ctx context.Context, item *model.SourceCoverage) (*model.SourceCoverage, error) {
	db := s.data.DB(ctx)
	now := time.Now().UTC()

	var existing model.SourceCoverage
	err := db.Where("req_id = ? AND source_key = ?", item.ReqID, item.SourceKey).First(&existing).Error
	if err == nil {
		if item.SourceKind != "" {
			existing.SourceKind = item.SourceKind
		}
		if item.Status != "" {
			existing.Status = item.Status
		}
		if raw := strings.TrimSpace(string(item.CPRefs)); raw != "" && raw != "null" {
			existing.CPRefs = ensureJSONArray(item.CPRefs)
		} else {
			existing.CPRefs = ensureJSONArray(existing.CPRefs)
		}
		existing.Note = item.Note
		existing.UpdatedAt = now
		if saveErr := db.Save(&existing).Error; saveErr != nil {
			return nil, pkgerr.InternalError(fmt.Sprintf("更新来源覆盖登记失败: %v", saveErr))
		}
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, pkgerr.InternalError(fmt.Sprintf("查询来源覆盖登记失败: %v", err))
	}

	if item.ID == "" {
		item.ID = newID("cov")
	}
	if item.SourceKind == "" {
		item.SourceKind = "section"
	}
	if item.Status == "" {
		item.Status = model.CoverageUnchecked
	}
	if raw := strings.TrimSpace(string(item.CPRefs)); raw == "" || raw == "null" {
		item.CPRefs = json.RawMessage(`[]`)
	}
	item.UpdatedAt = now
	if err := db.Create(item).Error; err != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("创建来源覆盖登记失败: %v", err))
	}
	return item, nil
}

// --- Service 层方法 ---

func (s *Service) ListVerifications(ctx context.Context, reqID, status, ownerRole, dueStage string) ([]model.VerificationItem, error) {
	if strings.TrimSpace(reqID) == "" {
		return nil, pkgerr.BadRequest("req_id 不能为空")
	}
	return s.store.ListVerifications(ctx, reqID, status, ownerRole, dueStage)
}

func (s *Service) BatchUpsertVerifications(ctx context.Context, reqID string, items []model.VerificationItem) (*BatchUpsertResult, error) {
	if strings.TrimSpace(reqID) == "" {
		return nil, pkgerr.BadRequest("req_id 不能为空")
	}
	if _, err := s.store.GetReq(ctx, reqID); err != nil {
		return nil, err
	}

	out := &BatchUpsertResult{Results: make([]BatchItemResult, 0, len(items))}
	record := func(target, id string, err error) {
		if err != nil {
			out.FailedCount++
			out.Results = append(out.Results, BatchItemResult{
				Target:    target,
				OK:        false,
				ErrorCode: "UPSERT_FAILED",
				Message:   err.Error(),
			})
		} else {
			out.OKCount++
			out.Results = append(out.Results, BatchItemResult{
				Target: target,
				OK:     true,
				ID:     id,
			})
		}
	}

	for i := range items {
		it := items[i]
		it.ReqID = reqID
		it.ID = strings.TrimSpace(it.ID)
		it.Code = strings.TrimSpace(it.Code)
		it.CPID = strings.TrimSpace(it.CPID)
		it.FactNeeded = strings.TrimSpace(it.FactNeeded)
		it.RequiredMaterial = strings.TrimSpace(it.RequiredMaterial)
		it.OwnerRole = strings.ToLower(strings.TrimSpace(it.OwnerRole))
		it.DueStage = strings.ToLower(strings.TrimSpace(it.DueStage))
		it.Impact = strings.TrimSpace(it.Impact)
		it.Status = strings.ToLower(strings.TrimSpace(it.Status))
		it.Result = strings.TrimSpace(it.Result)
		it.Evidence = strings.TrimSpace(it.Evidence)

		target := fmt.Sprintf("verification[%d]", i)
		if it.Code != "" {
			target = "verification:" + it.Code
		} else if it.ID != "" {
			target = "verification:" + it.ID
		}

		if it.FactNeeded == "" {
			record(target, "", pkgerr.BadRequest("fact_needed 不能为空"))
			continue
		}
		if it.OwnerRole != "" && !isValidVerificationOwnerRole(it.OwnerRole) {
			record(target, "", pkgerr.BadRequest(fmt.Sprintf("owner_role 必须为 dev|product|qa|ops（当前为 %q）", it.OwnerRole)))
			continue
		}
		if it.DueStage != "" && !isValidVerificationDueStage(it.DueStage) {
			record(target, "", pkgerr.BadRequest(fmt.Sprintf("due_stage 必须为 s1_clarify|s2_freeze|s3_design|s4_plan（当前为 %q）", it.DueStage)))
			continue
		}
		if it.Status != "" && !isValidVerificationStatus(it.Status) {
			record(target, "", pkgerr.BadRequest(fmt.Sprintf("status 必须为 open|verified|escalated|not_applicable|stale（当前为 %q）", it.Status)))
			continue
		}

		saved, err := s.store.UpsertVerification(ctx, &it)
		if saved != nil {
			target = "verification:" + saved.Code
			record(target, saved.ID, err)
		} else {
			record(target, "", err)
		}
	}
	return out, nil
}

func (s *Service) ResolveVerification(ctx context.Context, itemID, status, result, evidence, actorID string) (*model.VerificationItem, error) {
	itemID = strings.TrimSpace(itemID)
	if itemID == "" {
		return nil, pkgerr.BadRequest("item_id 不能为空")
	}
	st := strings.ToLower(strings.TrimSpace(status))
	if !isValidVerificationResolveStatus(st) {
		return nil, pkgerr.BadRequest(fmt.Sprintf("status 必须为 verified|not_applicable|stale|open（当前为 %q）", status))
	}
	return s.store.ResolveVerification(ctx, itemID, st, result, evidence, actorID)
}

func (s *Service) EscalateVerification(ctx context.Context, itemID, groupKey, severity, title, bodyMD, actorID string) (*EscalateVerificationResult, error) {
	itemID = strings.TrimSpace(itemID)
	if itemID == "" {
		return nil, pkgerr.BadRequest("item_id 不能为空")
	}
	gk := strings.TrimSpace(groupKey)
	if gk == "" {
		gk = "general"
	}
	sev := strings.ToLower(strings.TrimSpace(severity))
	if sev == "" {
		sev = "medium"
	} else if !isValidEntrySeverity(sev) {
		return nil, pkgerr.BadRequest(fmt.Sprintf("severity 必须为 blocking|high|medium|low（当前为 %q）", severity))
	}
	return s.store.EscalateVerification(ctx, itemID, gk, sev, title, bodyMD, actorID)
}

func (s *Service) ListSourceCoverage(ctx context.Context, reqID string) ([]model.SourceCoverage, error) {
	if strings.TrimSpace(reqID) == "" {
		return nil, pkgerr.BadRequest("req_id 不能为空")
	}
	return s.store.ListSourceCoverage(ctx, reqID)
}

func (s *Service) BatchUpsertSourceCoverage(ctx context.Context, reqID string, items []model.SourceCoverage) (*BatchUpsertResult, error) {
	if strings.TrimSpace(reqID) == "" {
		return nil, pkgerr.BadRequest("req_id 不能为空")
	}
	if _, err := s.store.GetReq(ctx, reqID); err != nil {
		return nil, err
	}

	out := &BatchUpsertResult{Results: make([]BatchItemResult, 0, len(items))}
	record := func(target, id string, err error) {
		if err != nil {
			out.FailedCount++
			out.Results = append(out.Results, BatchItemResult{
				Target:    target,
				OK:        false,
				ErrorCode: "UPSERT_FAILED",
				Message:   err.Error(),
			})
		} else {
			out.OKCount++
			out.Results = append(out.Results, BatchItemResult{
				Target: target,
				OK:     true,
				ID:     id,
			})
		}
	}

	for i := range items {
		it := items[i]
		it.ReqID = reqID
		it.SourceKey = strings.TrimSpace(it.SourceKey)
		it.SourceKind = strings.ToLower(strings.TrimSpace(it.SourceKind))
		it.Status = strings.ToLower(strings.TrimSpace(it.Status))
		it.Note = strings.TrimSpace(it.Note)

		target := fmt.Sprintf("source_coverage[%d]", i)
		if it.SourceKey != "" {
			target = "source_coverage:" + it.SourceKey
		}

		if it.SourceKey == "" {
			record(target, "", pkgerr.BadRequest("source_key 不能为空"))
			continue
		}
		if it.SourceKind != "" && !isValidSourceKind(it.SourceKind) {
			record(target, "", pkgerr.BadRequest(fmt.Sprintf("source_kind 必须为 section|attachment|diagram|table（当前为 %q）", it.SourceKind)))
			continue
		}
		if it.Status != "" && !isValidSourceCoverageStatus(it.Status) {
			record(target, "", pkgerr.BadRequest(fmt.Sprintf("status 必须为 linked|background|duplicate|excluded|unreadable|unchecked（当前为 %q）", it.Status)))
			continue
		}
		if raw := strings.TrimSpace(string(it.CPRefs)); raw == "" || raw == "null" {
			it.CPRefs = nil
		} else {
			var refs []string
			if err := json.Unmarshal([]byte(raw), &refs); err != nil {
				record(target, "", pkgerr.BadRequest("cp_refs 必须为字符串数组 JSON"))
				continue
			}
		}

		saved, err := s.store.UpsertSourceCoverage(ctx, &it)
		id := ""
		if saved != nil {
			id = saved.ID
		}
		record(target, id, err)
	}
	return out, nil
}
