package artifact

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"strings"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/qualitylint"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	return s.evaluateGate(ctx, reqID, stage, true)
}

func (s *Service) evaluateGate(ctx context.Context, reqID, stage string, persist bool) (*GateResult, error) {
	switch stage {
	case model.StageClarify, model.StageFreeze, model.StageDesign, model.StagePlan,
		model.StageImplBE, model.StageImplFE, model.StageTest, model.StageAccept:
	default:
		return nil, errors.BadRequest(fmt.Sprintf("暂不支持或未实现的门禁阶段: %s", stage))
	}

	res := &GateResult{
		ReqID:    reqID,
		Stage:    stage,
		Missing:  make([]GateIssue, 0),
		Warnings: make([]GateIssue, 0),
	}
	db := s.store.DB(ctx)

	recordCheckFailed := func(target, desc string, err error) {
		res.Missing = append(res.Missing, GateIssue{
			Severity: "hard",
			Type:     "check_failed",
			Target:   target,
			Desc:     fmt.Sprintf("%s: %v", desc, err),
		})
		res.Summary.FailedCheckCount++
	}

	riskLevel := model.RiskStandard
	var reqObj model.Req
	if err := db.Where("id = ? AND archived_at IS NULL", reqID).First(&reqObj).Error; err != nil {
		if !stderrors.Is(err, gorm.ErrRecordNotFound) {
			recordCheckFailed("dh_req", "查询需求风险档位失败", err)
		}
	} else {
		riskLevel = normalizeRiskLevel(reqObj.RiskLevel)
	}

	switch stage {
	case model.StageClarify:
		// 1. 若未绑定接地，仅做软提醒（light 模式跳过 no_grounding）
		if riskLevel != model.RiskLight {
			var readFileRows []json.RawMessage
			if err := db.Table("dh_grounding").Where("req_id = ?", reqID).Pluck("read_files", &readFileRows).Error; err != nil {
				recordCheckFailed("dh_grounding", "查询代码接地失败", err)
			} else {
				grdCount := 0
				for _, rf := range readFileRows {
					files, parseErr := parseStringSliceJSON(rf)
					if parseErr == nil && len(files) > 0 {
						grdCount++
					}
				}
				if grdCount == 0 {
					res.Warnings = append(res.Warnings, GateIssue{
						Severity: "soft", Type: "no_grounding", Target: reqID,
						Desc: "尚未绑定代码库接地（纯业务讨论期可放行；接入代码仓库后建议补充接地）",
					})
				}
			}
		}
		// 2. 每条假设必须有 decision、trigger_cond 与 cost_if_wrong
		var badAssumptions []string
		if err := db.Raw(`
			SELECT id FROM dh_assumption
			WHERE req_id = ?
			  AND (
			    TRIM(COALESCE(decision,'')) = ''
			    OR TRIM(COALESCE(trigger_cond,'')) = ''
			    OR TRIM(COALESCE(cost_if_wrong,'')) = ''
			  )
		`, reqID).Scan(&badAssumptions).Error; err != nil {
			recordCheckFailed("dh_assumption", "查询假设完整性失败", err)
		} else {
			for _, id := range badAssumptions {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "assumption_incomplete", Target: id,
					Desc: "假设缺少默认方案（decision）、触发反驳条件（trigger_cond）或拒绝成本（cost_if_wrong）",
				})
			}
		}
		// 3. 每条差距项必须具备合法四分类 type（reuse|modify|conflict|add）与非空需求描述
		var badChangePoints []string
		if err := db.Raw(`
			SELECT COALESCE(NULLIF(TRIM(code), ''), id) FROM dh_change_point
			WHERE req_id = ?
			  AND (
			    LOWER(TRIM(COALESCE(type,''))) NOT IN ('reuse','modify','conflict','add')
			    OR (TRIM(COALESCE(req_text,'')) = '' AND TRIM(COALESCE(gap,'')) = '')
			  )
		`, reqID).Scan(&badChangePoints).Error; err != nil {
			recordCheckFailed("dh_change_point", "查询差距项完整性失败", err)
		} else {
			for _, target := range badChangePoints {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "change_point_incomplete", Target: target,
					Desc: "差距项缺少合法的 type（reuse|modify|conflict|add）或缺少 req_text/gap 说明",
				})
			}
		}
		// 4. 每条未撤回（非 dismissed）的澄清条目必须具备非空 title 与 body_md
		var badEntries []string
		if err := db.Raw(`
			SELECT COALESCE(NULLIF(TRIM(e.code), ''), e.id)
			FROM dh_entry e
			LEFT JOIN v_entry_state ves ON ves.entry_id = e.id
			WHERE e.req_id = ?
			  AND COALESCE(ves.state, '') <> 'dismissed'
			  AND (TRIM(COALESCE(e.title,'')) = '' OR TRIM(COALESCE(e.body_md,'')) = '')
		`, reqID).Scan(&badEntries).Error; err != nil {
			recordCheckFailed("dh_entry", "查询澄清条目完整性失败", err)
		} else {
			for _, target := range badEntries {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "entry_incomplete", Target: target,
					Desc: "澄清条目缺少 title 或 body_md 正文",
				})
			}
		}
		// 5. 每个 type = 'conflict' 的差距项必须至少关联 1 条澄清条目（通过 entry_id 或在条目标题/正文中引用其 code）
		var unclosedConflicts []string
		if err := db.Raw(`
			SELECT COALESCE(NULLIF(TRIM(cp.code), ''), cp.id)
			FROM dh_change_point cp
			WHERE cp.req_id = ? AND LOWER(TRIM(cp.type)) = 'conflict'
			  AND NOT EXISTS (
			    SELECT 1 FROM dh_entry e
			    WHERE e.req_id = cp.req_id
			      AND (
			        (cp.entry_id IS NOT NULL AND cp.entry_id <> '' AND e.id = cp.entry_id)
			        OR (TRIM(COALESCE(cp.code,'')) <> '' AND (e.body_md LIKE '%' || cp.code || '%' OR e.title LIKE '%' || cp.code || '%'))
			      )
			  )
		`, reqID).Scan(&unclosedConflicts).Error; err != nil {
			recordCheckFailed("dh_change_point", "查询冲突差距项关联失败", err)
		} else {
			for _, target := range unclosedConflicts {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "conflict_unlinked", Target: target,
					Desc: fmt.Sprintf("冲突差距项 %s 尚未关联任何待澄清条目（请设置 change_points.entry_id 或在对应澄清条目中引用 %s）", target, target),
				})
			}
		}
		// 5b. 若 conflict 差距项关联的澄清条目已被撤回（dismissed）且无其他有效关联条目，输出软提醒以免漏跟冲突项本身
		var dismissedConflicts []string
		if err := db.Raw(`
			SELECT COALESCE(NULLIF(TRIM(cp.code), ''), cp.id)
			FROM dh_change_point cp
			WHERE cp.req_id = ? AND LOWER(TRIM(cp.type)) = 'conflict'
			  AND EXISTS (
			    SELECT 1 FROM dh_entry e
			    JOIN v_entry_state ves ON ves.entry_id = e.id
			    WHERE e.req_id = cp.req_id
			      AND ves.state = 'dismissed'
			      AND (
			        (cp.entry_id IS NOT NULL AND cp.entry_id <> '' AND e.id = cp.entry_id)
			        OR (TRIM(COALESCE(cp.code,'')) <> '' AND (e.body_md LIKE '%' || cp.code || '%' OR e.title LIKE '%' || cp.code || '%'))
			      )
			  )
			  AND NOT EXISTS (
			    SELECT 1 FROM dh_entry e
			    LEFT JOIN v_entry_state ves ON ves.entry_id = e.id
			    WHERE e.req_id = cp.req_id
			      AND COALESCE(ves.state, '') <> 'dismissed'
			      AND (
			        (cp.entry_id IS NOT NULL AND cp.entry_id <> '' AND e.id = cp.entry_id)
			        OR (TRIM(COALESCE(cp.code,'')) <> '' AND (e.body_md LIKE '%' || cp.code || '%' OR e.title LIKE '%' || cp.code || '%'))
			      )
			  )
		`, reqID).Scan(&dismissedConflicts).Error; err != nil {
			recordCheckFailed("dh_change_point", "查询已撤回冲突差距项关联失败", err)
		} else {
			for _, target := range dismissedConflicts {
				res.Warnings = append(res.Warnings, GateIssue{
					Severity: "soft", Type: "conflict_entry_dismissed", Target: target,
					Desc: fmt.Sprintf("冲突差距项 %s 关联的澄清条目已撤回（dismissed），请核实该冲突差距项是否需要更新或重新分类", target),
				})
			}
		}
		// 6. 对每条未撤回（非 dismissed）的澄清条目运行确定性内容质量检查（软提醒，指导 AI / 人工提升条目可读性与原子性）
		var allEntries []model.Entry
		if err := db.Raw(`
			SELECT e.*
			FROM dh_entry e
			LEFT JOIN v_entry_state ves ON ves.entry_id = e.id
			WHERE e.req_id = ?
			  AND COALESCE(ves.state, '') <> 'dismissed'
			ORDER BY e.sort_order ASC, e.code ASC
		`, reqID).Scan(&allEntries).Error; err != nil {
			recordCheckFailed("dh_entry", "查询澄清条目质量检查失败", err)
		} else {
			for _, ent := range allEntries {
				for _, qw := range qualitylint.LintEntry(ent) {
					res.Warnings = append(res.Warnings, GateIssue{
						Severity: "soft", Type: qw.Code, Target: qw.Target, Desc: qw.Message,
					})
				}
			}
		}

	case model.StageFreeze:
		// 1. 决策残余量 = 0
		var residual int64
		if err := db.Raw(`SELECT COALESCE(residual_count, 0) FROM v_req_residual WHERE req_id = ?`, reqID).Scan(&residual).Error; err != nil {
			recordCheckFailed("v_req_residual", "查询决策残余量失败", err)
		} else if residual > 0 {
			res.Missing = append(res.Missing, GateIssue{
				Severity: "hard", Type: "residual_decision", Target: reqID,
				Desc: fmt.Sprintf("仍有 %d 条可观察决策未决（残余量必须归零）", residual),
			})
		}

		// 2. 条目状态：忽略已撤回（dismissed）；其余无 stale/reopened；所有 blocking/high 条目必须 clarified && applied && !awaiting_reply
		type entryCheck struct {
			Code          string
			Severity      string
			State         string
			AwaitingReply bool
			Applied       bool
		}
		var entries []entryCheck
		if err := db.Raw(`SELECT code, severity, state, awaiting_reply, applied FROM v_entry_state WHERE req_id = ? AND state <> 'dismissed'`, reqID).Scan(&entries).Error; err != nil {
			recordCheckFailed("v_entry_state", "查询澄清条目状态失败", err)
		} else {
			for _, e := range entries {
				if e.State == "dismissed" {
					continue
				}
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
		}

		// 3. req_spec 领域规则块（rules.*）全部 confirmed + 至少存在 1 条 AC 块（ac.*）
		art, artErr := s.store.GetReqSpecArtifact(ctx, reqID)
		if artErr != nil {
			if stderrors.Is(artErr, gorm.ErrRecordNotFound) {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "missing_req_spec", Target: reqID,
					Desc: "缺少 req_spec 需求基线产物",
				})
			} else {
				recordCheckFailed("dh_artifact", "查询 req_spec 产物失败", artErr)
			}
		} else if art == nil {
			res.Missing = append(res.Missing, GateIssue{
				Severity: "hard", Type: "missing_req_spec", Target: reqID,
				Desc: "缺少 req_spec 需求基线产物",
			})
		} else {
			blocks, blkErr := s.store.ListBlocks(ctx, art.ID, nil)
			if blkErr != nil {
				recordCheckFailed("dh_block", "查询 req_spec 块列表失败", blkErr)
			} else {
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
		}

		// 4. Git 漂移检查：仅在需求已绑定代码接地时硬拦；纯业务期输出软提醒（light 模式跳过 no_grounding）
		type driftRow struct {
			GroundingID string
			DriftStatus string
			Waived      bool
			DriftReason string
		}
		var drifts []driftRow
		if err := db.Raw(`SELECT grounding_id, drift_status, waived, drift_reason FROM v_code_drift WHERE req_id = ?`, reqID).Scan(&drifts).Error; err != nil {
			recordCheckFailed("v_code_drift", "查询代码漂移视图失败", err)
		} else {
			if len(drifts) == 0 && riskLevel != model.RiskLight {
				res.Warnings = append(res.Warnings, GateIssue{
					Severity: "soft", Type: "no_grounding", Target: reqID,
					Desc: "尚未绑定代码库接地（纯业务基线冻结放行；技术设计前建议补接地）",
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
		}

		// 5. 接地符号存在性检查（仅当已接地时触发）
		type symRow struct {
			Symbol      string
			CheckStatus string
		}
		var badSyms []symRow
		if err := db.Raw(`SELECT symbol, check_status FROM v_grounding_symbol_check WHERE req_id = ? AND check_status <> 'ok'`, reqID).Scan(&badSyms).Error; err != nil {
			recordCheckFailed("v_grounding_symbol_check", "查询接地符号校验失败", err)
		} else {
			for _, bs := range badSyms {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "unverified_symbol", Target: bs.Symbol,
					Desc: fmt.Sprintf("接地符号 %s 校验失败（%s），必须经 code_symbol 实测登记", bs.Symbol, bs.CheckStatus),
				})
			}
		}

	case model.StageDesign:
		// s3_design：设计契约（api_contract/data_contract/ui_spec）至少存在 1 份且全部 block 已 confirmed，无陈旧依赖
		designArts, err := s.store.ListArtifacts(ctx, reqID, "")
		if err != nil {
			recordCheckFailed("dh_artifact", "查询设计契约产物失败", err)
		} else {
			designCount := 0
			for _, a := range designArts {
				if a.Kind != "api_contract" && a.Kind != "data_contract" && a.Kind != "ui_spec" {
					continue
				}
				designCount++
				blks, blkErr := s.store.ListBlocks(ctx, a.ID, nil)
				if blkErr != nil {
					recordCheckFailed("dh_block", fmt.Sprintf("查询设计契约 %s 块列表失败", a.ID), blkErr)
					continue
				}
				for _, b := range blks {
					if b.Origin != model.OriginConfirmed {
						res.Missing = append(res.Missing, GateIssue{
							Severity: "hard", Type: "unconfirmed_contract_block", Target: a.Kind + "." + b.Anchor,
							Desc: fmt.Sprintf("设计契约块 %s.%s 来源为 %s，需评审确认（confirmed）", a.Kind, b.Anchor, b.Origin),
						})
					}
				}
			}
			if designCount == 0 {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "missing_design_contract", Target: reqID,
					Desc: "尚未产出任何技术契约（api_contract / data_contract / ui_spec）",
				})
			}
		}
		if stale, err := s.store.ListStaleArtifacts(ctx, reqID, ""); err != nil {
			recordCheckFailed("v_stale_artifact", "查询陈旧产物依赖失败", err)
		} else {
			for _, st := range stale {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "stale_upstream", Target: st.FromArtifactID,
					Desc: fmt.Sprintf("下游产物依赖的上游已从 %s 变更为 %s，请复核或 rebase", st.DependedOnVersion, st.CurrentVersion),
				})
			}
		}

	case model.StagePlan:
		// s4_plan：差距表非 reuse 变更点 100% 覆盖 + 任务依赖无环 + 至少 1 条任务；light 模式跳过 missing_verify_cmd
		tasks, uncovered, err := s.ListImplTasksWithCoverage(ctx, reqID)
		if err != nil {
			recordCheckFailed("dh_impl_task", "查询实施任务与覆盖情况失败", err)
		} else {
			if len(tasks) == 0 {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "missing_impl_tasks", Target: reqID,
					Desc: "实施计划尚未拆解任何任务（impl_task）",
				})
			}
			for _, cp := range uncovered {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "uncovered_change_point", Target: cp.CPID,
					Desc: fmt.Sprintf("差距表变更点 %s（%s）未被任何实施任务覆盖", cp.CPID, cp.CPType),
				})
			}
			if hasCycle, nodes := DetectTaskCycle(tasks); hasCycle {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "task_dependency_cycle", Target: strings.Join(nodes, ","),
					Desc: "实施任务依赖存在循环环路",
				})
			}
			if riskLevel != model.RiskLight {
				for _, t := range tasks {
					if strings.TrimSpace(t.VerifyCmd) == "" {
						res.Warnings = append(res.Warnings, GateIssue{
							Severity: "soft", Type: "missing_verify_cmd", Target: t.ID,
							Desc: fmt.Sprintf("任务 %s 缺少可执行 verify_cmd（若交由 AI 执行请补齐）", t.Title),
						})
					}
				}
			}
		}

	case model.StageImplBE, model.StageImplFE:
		if stale, err := s.store.ListStaleArtifacts(ctx, reqID, ""); err != nil {
			recordCheckFailed("v_stale_artifact", "查询陈旧上游契约失败", err)
		} else {
			for _, st := range stale {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "stale_upstream", Target: st.FromArtifactID,
					Desc: fmt.Sprintf("实现依赖的上游契约已变更为 %s，请复核后再继续", st.CurrentVersion),
				})
			}
		}
		if cov, err := s.ListACCoverage(ctx, reqID); err != nil {
			recordCheckFailed("v_ac_impl_coverage", "查询 AC 实现覆盖失败", err)
		} else {
			if len(cov) == 0 {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "missing_work_items", Target: reqID,
					Desc: "尚未创建任何工位或关联实现 commit",
				})
			}
			for _, c := range cov {
				if c.CommitCount == 0 {
					res.Missing = append(res.Missing, GateIssue{
						Severity: "hard", Type: "ac_no_commit", Target: c.ACRef,
						Desc: fmt.Sprintf("验收标准 %s 尚未关联任何实现 commit", c.ACRef),
					})
				}
			}
		}

	case model.StageTest, model.StageAccept:
		testCases, err := s.store.ListArtifacts(ctx, reqID, "test_case")
		if err != nil {
			recordCheckFailed("dh_artifact", "查询测试用例产物失败", err)
		} else {
			if stage == model.StageTest && len(testCases) == 0 {
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard", Type: "missing_test_case", Target: reqID,
					Desc: "尚未产出测试用例产物（test_case）",
				})
			}
			for _, tc := range testCases {
				blks, blkErr := s.store.ListBlocks(ctx, tc.ID, nil)
				if blkErr != nil {
					recordCheckFailed("dh_block", fmt.Sprintf("查询测试用例 %s 块列表失败", tc.ID), blkErr)
					continue
				}
				if len(blks) == 0 {
					res.Missing = append(res.Missing, GateIssue{Severity: "hard", Type: "empty_test_case", Target: tc.ID,
						Desc: fmt.Sprintf("测试用例产物 %s 没有用例内容", tc.Title)})
				}
				for _, b := range blks {
					if b.Origin != model.OriginConfirmed || strings.TrimSpace(b.ContentMD) == "" {
						res.Missing = append(res.Missing, GateIssue{
							Severity: "hard", Type: "unconfirmed_test_case", Target: b.Anchor,
							Desc: fmt.Sprintf("测试用例块 %s 尚未确认（confirmed）", b.Anchor),
						})
					}
				}
			}
		}

		if stage != model.StageAccept {
			break
		}
		if stale, err := s.store.ListStaleArtifacts(ctx, reqID, ""); err != nil {
			recordCheckFailed("v_stale_artifact", "查询陈旧产物引用失败", err)
		} else if len(stale) > 0 {
			res.Missing = append(res.Missing, GateIssue{
				Severity: "hard", Type: "stale_artifacts", Target: reqID,
				Desc: fmt.Sprintf("仍有 %d 处未处理的陈旧产物引用", len(stale)),
			})
		}
		if crs, err := s.store.ListChangeRequests(ctx, reqID); err != nil {
			recordCheckFailed("dh_change_request", "查询变更请求失败", err)
		} else {
			for _, cr := range crs {
				if cr.Status == "open" {
					res.Missing = append(res.Missing, GateIssue{
						Severity: "hard", Type: "open_change_request", Target: cr.ID,
						Desc: "存在未决变更请求（change_request），验收前须关闭",
					})
				}
			}
		}
		accArts, err := s.store.ListArtifacts(ctx, reqID, "acceptance")
		if err != nil {
			recordCheckFailed("dh_artifact", "查询验收单产物失败", err)
		} else if len(accArts) == 0 {
			res.Missing = append(res.Missing, GateIssue{
				Severity: "hard", Type: "missing_acceptance", Target: reqID,
				Desc: "缺少产品签署的验收单产物（acceptance）",
			})
		}
	}

	// 跨阶段风险档位检查 1：待核实事项（due_stage <= 当前阶段）
	var verItems []model.VerificationItem
	if err := db.Where("req_id = ? AND status IN ?", reqID, []string{model.VerifyOpen, model.VerifyStale}).
		Order("created_at ASC, code ASC").Find(&verItems).Error; err != nil {
		recordCheckFailed("dh_verification_item", "查询待核实事项失败", err)
	} else {
		curOrder := stageOrder(stage)
		for _, vi := range verItems {
			due := strings.TrimSpace(vi.DueStage)
			if due == "" {
				due = model.StageFreeze
			}
			if stageOrder(due) > curOrder {
				continue
			}
			res.Summary.PendingVerifyCount++
			target := strings.TrimSpace(vi.Code)
			if target == "" {
				target = vi.ID
			}
			switch riskLevel {
			case model.RiskStrict:
				res.Missing = append(res.Missing, GateIssue{
					Severity: "hard",
					Type:     "pending_verification",
					Target:   target,
					Desc:     fmt.Sprintf("高风险模式：待核实事项 %s（截止 %s）尚未核实：%s", target, due, vi.FactNeeded),
				})
			case model.RiskStandard:
				res.Warnings = append(res.Warnings, GateIssue{
					Severity: "soft",
					Type:     "pending_verification",
					Target:   target,
					Desc:     fmt.Sprintf("待核实事项 %s（截止 %s）尚未核实：%s", target, due, vi.FactNeeded),
				})
			}
		}
	}

	// 跨阶段风险档位检查 2：来源覆盖登记（unreadable / unchecked）
	var coverages []model.SourceCoverage
	if err := db.Where("req_id = ?", reqID).Order("source_key ASC").Find(&coverages).Error; err != nil {
		recordCheckFailed("dh_source_coverage", "查询来源覆盖登记失败", err)
	} else {
		for _, sc := range coverages {
			switch sc.Status {
			case model.CoverageUnreadable:
				res.Summary.UncheckedSourceCount++
				if riskLevel == model.RiskStrict {
					res.Missing = append(res.Missing, GateIssue{
						Severity: "hard",
						Type:     "unreadable_source",
						Target:   sc.SourceKey,
						Desc:     fmt.Sprintf("高风险模式：来源 %s（%s）不可读，须补充可读内容或人工转录", sc.SourceKey, sc.SourceKind),
					})
				} else if riskLevel == model.RiskStandard {
					res.Warnings = append(res.Warnings, GateIssue{
						Severity: "soft",
						Type:     "unreadable_source",
						Target:   sc.SourceKey,
						Desc:     fmt.Sprintf("来源 %s（%s）标记为不可读，请确认是否遗漏关键需求", sc.SourceKey, sc.SourceKind),
					})
				}
			case model.CoverageUnchecked:
				res.Summary.UncheckedSourceCount++
				if riskLevel == model.RiskStandard || riskLevel == model.RiskStrict {
					res.Warnings = append(res.Warnings, GateIssue{
						Severity: "soft",
						Type:     "unchecked_source",
						Target:   sc.SourceKey,
						Desc:     fmt.Sprintf("来源 %s（%s）尚未检查覆盖情况", sc.SourceKey, sc.SourceKind),
					})
				}
			}
		}
	}

	// 评估分母统计（0 变更点且 0 任务时 has_eval_targets = false，绝不虚报 100%）
	var cpCount int64
	if err := db.Table("dh_change_point").Where("req_id = ?", reqID).Count(&cpCount).Error; err != nil {
		recordCheckFailed("dh_change_point", "统计变更点数量失败", err)
	}
	var taskCount int64
	if err := db.Table("dh_impl_task").Where("req_id = ?", reqID).Count(&taskCount).Error; err != nil {
		recordCheckFailed("dh_impl_task", "统计实施任务数量失败", err)
	}
	res.Summary.HasEvalTargets = cpCount > 0 || taskCount > 0

	// 汇总四态门禁状态与统计计数
	res.Summary.BlockedCount = len(res.Missing) - res.Summary.FailedCheckCount
	if res.Summary.BlockedCount < 0 {
		res.Summary.BlockedCount = 0
	}

	switch {
	case res.Summary.FailedCheckCount > 0:
		res.Status = model.GateStatusCheckFailed
		res.Passed = false
		res.Summary.ReadyCount = 0
	case len(res.Missing) > 0:
		res.Status = model.GateStatusBlocked
		res.Passed = false
		if res.Summary.HasEvalTargets {
			totalTargets := int(cpCount)
			if totalTargets == 0 {
				totalTargets = int(taskCount)
			}
			ready := totalTargets - res.Summary.BlockedCount
			if ready < 0 {
				ready = 0
			}
			res.Summary.ReadyCount = ready
		}
	case riskLevel != model.RiskLight && res.Summary.PendingVerifyCount > 0:
		res.Status = model.GateStatusPending
		res.Passed = true
		if res.Summary.HasEvalTargets {
			totalTargets := int(cpCount)
			if totalTargets == 0 {
				totalTargets = int(taskCount)
			}
			ready := totalTargets - res.Summary.PendingVerifyCount
			if ready < 0 {
				ready = 0
			}
			res.Summary.ReadyCount = ready
		}
	default:
		res.Status = model.GateStatusReady
		res.Passed = true
		if res.Summary.HasEvalTargets {
			totalTargets := int(cpCount)
			if totalTargets == 0 {
				totalTargets = int(taskCount)
			}
			res.Summary.ReadyCount = totalTargets
		}
	}

	if persist {
		if err := s.store.AppendGateRun(ctx, res); err != nil {
			recordCheckFailed("dh_gate_run", "记录门禁结果失败", err)
			res.Status = model.GateStatusCheckFailed
			res.Passed = false
			res.Summary.ReadyCount = 0
			return res, nil
		}
	}
	return res, nil
}

// AdvanceStage is the legacy workbench/MCP entry point. A linked document
// must instead pass its owner's revision, coverage and signature checks.
func (s *Service) AdvanceStage(ctx context.Context, reqID, targetStage, actorID, actorKind, changelog string) (*GateResult, error) {
	return s.advanceStage(ctx, reqID, targetStage, actorID, actorKind, changelog, false)
}

// AdvanceDocumentStage is called only inside the locked document transaction.
func (s *Service) AdvanceDocumentStage(ctx context.Context, reqID, targetStage, actorID, actorKind, changelog string) (*GateResult, error) {
	return s.advanceStage(ctx, reqID, targetStage, actorID, actorKind, changelog, true)
}

func (s *Service) advanceStage(ctx context.Context, reqID, targetStage, actorID, actorKind, changelog string, document bool) (*GateResult, error) {
	if strings.EqualFold(actorKind, "ai") {
		return nil, errors.Forbidden("AI 角色禁止推进阶段或冻结基线")
	}
	var gateRes *GateResult

	nextStage := targetStage
	nextStatus := "clarifying"
	switch targetStage {
	case model.StageClarify:
		nextStage = model.StageFreeze
		nextStatus = "confirmed"
	case model.StageFreeze:
		nextStage = model.StageDesign
		nextStatus = "frozen"
	case model.StageDesign:
		nextStage = model.StagePlan
		nextStatus = "confirmed"
	case model.StagePlan:
		nextStage = model.StageImplBE
		nextStatus = "implementing"
	case model.StageImplBE, model.StageImplFE:
		nextStage = model.StageTest
		nextStatus = "testing"
	case model.StageTest:
		nextStage = model.StageAccept
		nextStatus = "testing"
	case model.StageAccept:
		nextStage = model.StageAccept
		nextStatus = "accepted"
	}

	err := s.store.DB(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var req model.Req
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND archived_at IS NULL", reqID).First(&req).Error; err != nil {
			if stderrors.Is(err, gorm.ErrRecordNotFound) {
				return errors.NotFound("需求不存在或已归档")
			}
			return err
		}
		var linked bool
		if err := tx.Raw(`SELECT EXISTS (SELECT FROM dh_document WHERE req_id = ?)`, reqID).Scan(&linked).Error; err != nil {
			return err
		}
		if document != linked || document && req.CurrentStage != targetStage {
			return errors.Conflict("请从关联文档的研发交付面板核对并推进当前阶段")
		}
		if err := EnsureTestWritable(&req); err != nil {
			return err
		}
		svc := NewService(NewStore(s.store.data.WithTx(tx)))
		var err error
		gateRes, err = svc.EvaluateGate(ctx, reqID, targetStage)
		if err != nil || !gateRes.Passed {
			return err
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
			if art, err := svc.store.GetReqSpecArtifact(ctx, reqID); err == nil && art != nil {
				if err := tx.Where("artifact_id = ?", art.ID).Order("anchor ASC").Find(&blocks).Error; err != nil {
					return err
				}
			} else if !stderrors.Is(err, gorm.ErrRecordNotFound) {
				return err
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
			if document {
				// Carry the approved obligations forward, not their executions.
				// Preserve old revisions so stale links require explicit review.
				if err := tx.Exec(`INSERT INTO dh_doc_test_coverage
					(req_id, version, source_rev, ac_id, ac_rev, test_id, test_rev, required, actor_id)
					SELECT req_id, ?, source_rev, ac_id, ac_rev, test_id, test_rev, TRUE, actor_id
					FROM v_doc_test_coverage WHERE req_id = ? AND version = ? AND required`,
					verStr, reqID, req.Version).Error; err != nil {
					return err
				}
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
