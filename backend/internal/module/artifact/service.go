package artifact

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"gorm.io/gorm"
)

type Service struct {
	store *Store
}

func NewService(store *Store) *Service {
	return &Service{store: store}
}

func (s *Service) EnsureReqSpec(ctx context.Context, reqID string) (*model.Artifact, error) {
	art, err := s.store.GetReqSpecArtifact(ctx, reqID)
	if err == nil && art != nil {
		return art, nil
	}
	return s.store.CreateArtifact(ctx, &model.Artifact{
		ReqID:     reqID,
		Kind:      "req_spec",
		Stage:     model.StageClarify,
		Title:     "需求基线规格 (req_spec)",
		Status:    "draft",
		OwnerRole: "product",
		Version:   "v0.1",
	})
}

func (s *Service) ListArtifacts(ctx context.Context, reqID, kind string) ([]model.Artifact, error) {
	return s.store.ListArtifacts(ctx, reqID, kind)
}

func (s *Service) GetArtifactWithBlocks(ctx context.Context, artifactID string, anchors []string) (*model.Artifact, []model.Block, error) {
	art, err := s.store.GetArtifact(ctx, artifactID)
	if err != nil {
		return nil, nil, err
	}
	blocks, err := s.store.ListBlocks(ctx, artifactID, anchors)
	if err != nil {
		return nil, nil, err
	}
	return art, blocks, nil
}

func (s *Service) ApplyBlocks(ctx context.Context, artifactID string, patches []BlockPatch, actorID, actorRole, actorKind string) ([]model.Block, string, error) {
	if len(patches) == 0 {
		return nil, "", errors.BadRequest("patches 不能为空")
	}
	art, err := s.store.GetArtifact(ctx, artifactID)
	if err != nil {
		return nil, "", err
	}
	return s.store.ApplyBlocksTx(ctx, art, patches, actorID, actorRole, actorKind)
}

// ExportMarkdown 将产物按 anchor 顺序拼接为标准 Markdown 文档。
func (s *Service) ExportMarkdown(ctx context.Context, artifactID string) (string, error) {
	art, blocks, err := s.GetArtifactWithBlocks(ctx, artifactID, nil)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s (%s · %s)\n\n", art.Title, art.Kind, art.Version)
	for _, blk := range blocks {
		fmt.Fprintf(&b, "## [%s] (%s · rev %d)\n\n%s\n\n", blk.Anchor, blk.Origin, blk.Rev, strings.TrimSpace(blk.ContentMD))
	}
	return b.String(), nil
}

// EvaluateGate 执行指定阶段机器可检门禁，并把结果追加写入 dh_gate_run。
func (s *Service) EvaluateGate(ctx context.Context, reqID, stage string) (*GateResult, error) {
	res := &GateResult{
		ReqID:    reqID,
		Stage:    stage,
		Missing:  make([]GateIssue, 0),
		Warnings: make([]GateIssue, 0),
	}
	db := s.store.DB(ctx)

	switch stage {
	case model.StageClarify:
		// 1. 至少存在 1 条 grounding 且 read_files 非空
		var grdCount int64
		_ = db.Raw(`SELECT COUNT(*) FROM dh_grounding WHERE req_id = ? AND jsonb_array_length(read_files) > 0`, reqID).Scan(&grdCount).Error
		if grdCount == 0 {
			res.Missing = append(res.Missing, GateIssue{
				Severity: "hard", Type: "missing_grounding", Target: reqID,
				Desc: "尚未建立有效接地清单（grounding.read_files 为空）",
			})
		}
		// 2. 每条未关闭假设必须有 trigger_cond 与 cost_if_wrong
		var badAssumptions []string
		_ = db.Raw(`SELECT id FROM dh_assumption WHERE req_id = ? AND (BTRIM(COALESCE(trigger_cond,'')) = '' OR BTRIM(COALESCE(cost_if_wrong,'')) = '')`, reqID).Scan(&badAssumptions).Error
		for _, id := range badAssumptions {
			res.Missing = append(res.Missing, GateIssue{
				Severity: "hard", Type: "assumption_incomplete", Target: id,
				Desc: "假设缺少触发反驳条件（trigger_cond）或拒绝成本（cost_if_wrong）",
			})
		}

	case model.StageFreeze:
		// 1. 决策残余量 = 0
		var residual int64
		_ = db.Raw(`SELECT COALESCE(residual_count, 0) FROM v_req_residual WHERE req_id = ?`, reqID).Scan(&residual).Error
		if residual > 0 {
			res.Missing = append(res.Missing, GateIssue{
				Severity: "hard", Type: "residual_decision", Target: reqID,
				Desc: fmt.Sprintf("仍有 %d 条可观察决策未决（残余量必须归零）", residual),
			})
		}

		// 2. 条目状态：无 stale/reopened；所有 blocking/high 条目必须 clarified && applied && !awaiting_reply
		type entryCheck struct {
			Code          string
			Severity      string
			State         string
			AwaitingReply bool
			Applied       bool
		}
		var entries []entryCheck
		_ = db.Raw(`SELECT code, severity, state, awaiting_reply, applied FROM v_entry_state WHERE req_id = ?`, reqID).Scan(&entries).Error
		for _, e := range entries {
			if e.State == "stale" || e.State == "reopened" {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "stale_entry", Target: e.Code,
					Desc: fmt.Sprintf("条目 %s 状态为 %s，冻结前必须复核确认", e.Code, e.State),
				})
				continue
			}
			if e.Severity == "blocking" || e.Severity == "high" {
				if e.State != "clarified" {
					res.Missing = append(res.Missing, GateIssue{
						Severity: "hard", Type: "unclarified_high_entry", Target: e.Code,
						Desc: fmt.Sprintf("高优先级条目 %s（%s）尚未澄清", e.Code, e.Severity),
					})
				} else if e.AwaitingReply {
					res.Missing = append(res.Missing, GateIssue{
						Severity: "hard", Type: "awaiting_reply", Target: e.Code,
						Desc: fmt.Sprintf("高优先级条目 %s 存在未回复追问", e.Code),
					})
				} else if !e.Applied {
					res.Missing = append(res.Missing, GateIssue{
						Severity: "hard", Type: "unapplied_clarification", Target: e.Code,
						Desc: fmt.Sprintf("高优先级条目 %s 结论尚未回填至 req_spec 并标记 applied", e.Code),
					})
				}
			} else if e.AwaitingReply {
				res.Warnings = append(res.Warnings, GateIssue{
					Severity: "soft", Type: "awaiting_reply", Target: e.Code,
					Desc: fmt.Sprintf("中/低优先级条目 %s 存在未回复追问", e.Code),
				})
			}
		}

		// 3. req_spec 领域规则块（rules.*）全部 confirmed + 至少存在 1 条 AC 块（ac.*）
		art, artErr := s.store.GetReqSpecArtifact(ctx, reqID)
		if artErr != nil || art == nil {
			res.Missing = append(res.Missing, GateIssue{
				Severity: "hard", Type: "missing_req_spec", Target: reqID,
				Desc: "缺少 req_spec 需求基线产物",
			})
		} else {
			blocks, _ := s.store.ListBlocks(ctx, art.ID, nil)
			acCount := 0
			for _, blk := range blocks {
				if strings.HasPrefix(blk.Anchor, "rules.") && blk.Origin != model.OriginConfirmed {
					res.Missing = append(res.Missing, GateIssue{
						Severity: "hard", Type: "unconfirmed_rule", Target: blk.Anchor,
						Desc: fmt.Sprintf("领域规则块 %s 来源为 %s，冻结前必须由产品确认（confirmed）", blk.Anchor, blk.Origin),
					})
				}
				if strings.HasPrefix(blk.Anchor, "ac.") && strings.TrimSpace(blk.ContentMD) != "" {
					acCount++
				}
			}
			if acCount == 0 {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "missing_ac", Target: art.ID,
					Desc: "req_spec 中尚未定义验收标准块（ac.*）",
				})
			}
		}

		// 4. Git 漂移检查（unprobed / symbol / 未豁免 file 均拦截）
		type driftRow struct {
			GroundingID string
			DriftStatus string
			Waived      bool
			DriftReason string
		}
		var drifts []driftRow
		_ = db.Raw(`SELECT grounding_id, drift_status, waived, drift_reason FROM v_code_drift WHERE req_id = ?`, reqID).Scan(&drifts).Error
		if len(drifts) == 0 {
			res.Missing = append(res.Missing, GateIssue{
				Severity: "hard", Type: "missing_grounding", Target: reqID,
				Desc: "缺少代码库接地记录，无法验证代码未漂移",
			})
		}
		for _, d := range drifts {
			switch d.DriftStatus {
			case model.DriftUnprobed:
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "grounding_unprobed", Target: d.GroundingID,
					Desc: "接地尚未执行 Git 漂移探测（unprobed 不能视作未漂移）",
				})
			case model.DriftSymbol:
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "symbol_drift", Target: d.GroundingID,
					Desc: d.DriftReason,
				})
			case model.DriftFile:
				if !d.Waived {
					res.Missing = append(res.Missing, GateIssue{
						Severity: "hard", Type: "file_drift", Target: d.GroundingID,
						Desc: d.DriftReason + "（若确认无影响请提交 file 级漂移豁免）",
					})
				}
			}
		}

		// 5. 接地符号存在性检查（v_grounding_symbol_check）
		type symRow struct {
			Symbol      string
			CheckStatus string
		}
		var badSyms []symRow
		_ = db.Raw(`SELECT symbol, check_status FROM v_grounding_symbol_check WHERE req_id = ? AND check_status <> 'ok'`, reqID).Scan(&badSyms).Error
		for _, bs := range badSyms {
			res.Missing = append(res.Missing, GateIssue{
				Severity: "hard", Type: "unverified_symbol", Target: bs.Symbol,
				Desc: fmt.Sprintf("接地符号 %s 校验失败（%s），必须经 code_symbol 实测登记", bs.Symbol, bs.CheckStatus),
			})
		}

	default:
		return nil, errors.BadRequest(fmt.Sprintf("暂不支持或未实现的门禁阶段: %s", stage))
	}

	res.Passed = len(res.Missing) == 0
	if err := s.store.AppendGateRun(ctx, res); err != nil {
		return nil, errors.InternalError(fmt.Sprintf("记录门禁结果失败: %v", err))
	}
	return res, nil
}

// AdvanceStage 是需求阶段转移的唯一合法入口：禁止 AI 推进，内部强制调用 EvaluateGate。
func (s *Service) AdvanceStage(ctx context.Context, reqID, targetStage, actorID, actorKind, changelog string) (*GateResult, error) {
	if strings.EqualFold(actorKind, "ai") {
		return nil, errors.Forbidden("AI 角色禁止推进阶段或冻结基线")
	}
	gateRes, err := s.EvaluateGate(ctx, reqID, targetStage)
	if err != nil {
		return nil, err
	}
	if !gateRes.Passed {
		return gateRes, nil
	}

	nextStage := targetStage
	nextStatus := "clarifying"
	switch targetStage {
	case model.StageClarify:
		nextStage = model.StageFreeze
		nextStatus = "confirmed"
	case model.StageFreeze:
		nextStage = model.StageDesign
		nextStatus = "frozen"
	}

	err = s.store.DB(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var req model.Req
		if err := tx.Where("id = ?", reqID).First(&req).Error; err != nil {
			return errors.NotFound("需求不存在")
		}

		updates := map[string]any{
			"current_stage": nextStage,
			"status":        nextStatus,
			"updated_at":    now,
		}

		// s2_freeze 冻结生成不可变 req_version 快照
		if targetStage == model.StageFreeze {
			major, minor := req.VersionMajor, req.VersionMinor
			if major == 0 {
				major, minor = 1, 0
			} else {
				minor++
			}
			verStr := fmt.Sprintf("v%d.%d", major, minor)
			updates["version"] = verStr
			updates["version_major"] = major
			updates["version_minor"] = minor

			var blocks []model.Block
			if art, err := s.store.GetReqSpecArtifact(ctx, reqID); err == nil && art != nil {
				_ = tx.Where("artifact_id = ?", art.ID).Order("anchor ASC").Find(&blocks).Error
			}
			snapJSON, _ := json.Marshal(map[string]any{
				"req_key": req.Key,
				"version": verStr,
				"blocks":  blocks,
			})
			if err := tx.Exec(`
				INSERT INTO dh_req_version (id, req_id, version, parent_version, state, snapshot, changelog, created_by, created_at)
				VALUES (?, ?, ?, ?, 'frozen', ?::jsonb, ?, ?, ?)
			`, newID("ver"), reqID, verStr, req.Version, string(snapJSON), changelog, actorID, now).Error; err != nil {
				return err
			}
		}

		if err := tx.Model(&model.Req{}).Where("id = ?", reqID).Updates(updates).Error; err != nil {
			return err
		}
		detailJSON, _ := json.Marshal(map[string]any{"gate_stage": targetStage, "next_stage": nextStage})
		return tx.Exec(`
			INSERT INTO dh_audit_log (id, req_id, actor_id, actor_role, action, target, detail, created_at)
			VALUES (?, ?, ?, 'product', 'advance', ?, ?::jsonb, ?)
		`, newID("aud"), reqID, actorID, targetStage, string(detailJSON), now).Error
	})
	if err != nil {
		return nil, err
	}
	return gateRes, nil
}
