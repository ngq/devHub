package clarify

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/contenthash"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	"gorm.io/gorm/clause"
)

// UpdateReq 更新需求标题、可选编号（key）与可选风险档位（risk_level）。
func (s *Service) UpdateReq(ctx context.Context, reqID, key, title string, riskLevel ...string) (*model.Req, error) {
	title = strings.TrimSpace(title)
	key = strings.TrimSpace(key)
	if title == "" {
		return nil, pkgerr.BadRequest("需求标题不能为空")
	}
	updates := map[string]any{
		"title":      title,
		"updated_at": time.Now().UTC(),
	}
	if key != "" {
		updates["key"] = key
	}
	if len(riskLevel) > 0 {
		rl, err := normalizeRiskLevel(riskLevel[0], false)
		if err != nil {
			return nil, err
		}
		if rl != "" {
			updates["risk_level"] = rl
		}
	}
	res := s.store.data.DB(ctx).Model(&model.Req{}).Where("id = ? AND archived_at IS NULL", reqID).Updates(updates)
	if res.Error != nil {
		return nil, pkgerr.InternalError(fmt.Sprintf("更新需求失败: %v", res.Error))
	}
	if res.RowsAffected == 0 {
		return nil, pkgerr.NotFound("需求不存在或已归档")
	}
	return s.store.GetReq(ctx, reqID)
}

// DeleteReq 软归档删除需求（写入 archived_at，永不触发物理 DELETE，完整保护 append-only 审计触发器）。
func (s *Service) DeleteReq(ctx context.Context, reqID string) error {
	now := time.Now().UTC()
	res := s.store.data.DB(ctx).Model(&model.Req{}).
		Where("id = ? AND archived_at IS NULL", reqID).
		Updates(map[string]any{
			"archived_at": now,
			"updated_at":  now,
		})
	if res.Error != nil {
		return pkgerr.InternalError(fmt.Sprintf("归档删除需求失败: %v", res.Error))
	}
	if res.RowsAffected == 0 {
		return pkgerr.NotFound("需求不存在或已归档")
	}
	return nil
}

// ApplyClarificationsResult 返回一键合入规格基线结果。
type ApplyClarificationsResult struct {
	OK           bool   `json:"ok"`
	ArtifactID   string `json:"artifact_id"`
	Anchor       string `json:"anchor"`
	AppliedCount int    `json:"applied_count"`
	UsedAI       bool   `json:"used_ai"`
	Markdown     string `json:"markdown"`
}

// ApplyClarificationsToSpec 产品澄清拍板后，一键将所有「已澄清且未落地」的结论合入 req_spec 基线并自动打 applied 回执，
// 供开发直接拿走执行（支持纯结构化合入或可选 AI 融合最终版规格）。
func (s *Service) ApplyClarificationsToSpec(ctx context.Context, reqID, actorID string, useAI bool) (*ApplyClarificationsResult, error) {
	reqObj, err := s.store.GetReq(ctx, reqID)
	if err != nil {
		return nil, err
	}
	states, err := s.store.ListEntryStates(ctx, reqID, "", "", "")
	if err != nil {
		return nil, err
	}

	var ready []EntryStateRow
	for _, st := range states {
		if st.State == "clarified" && !st.Applied {
			ready = append(ready, st)
		}
	}
	if len(ready) == 0 {
		return nil, pkgerr.BadRequest("当前没有「已澄清且未落地」的条目可合入")
	}

	// 按模块汇总已澄清结论
	var sb strings.Builder
	fmt.Fprintf(&sb, "## 澄清决议汇总（%s · %s）\n\n", reqObj.Key, time.Now().Format("2006-01-02 15:04"))
	byGroup := map[string][]EntryStateRow{}
	var groupOrder []string
	for _, item := range ready {
		g := item.GroupKey
		if g == "" {
			g = "general"
		}
		if _, ok := byGroup[g]; !ok {
			groupOrder = append(groupOrder, g)
		}
		byGroup[g] = append(byGroup[g], item)
	}
	for _, g := range groupOrder {
		fmt.Fprintf(&sb, "### 模块：%s\n\n", g)
		for _, item := range byGroup[g] {
			resList, _ := s.store.ListResolutions(ctx, item.EntryID)
			conclusion := ""
			for i := len(resList) - 1; i >= 0; i-- {
				if resList[i].Action == "resolved" && strings.TrimSpace(resList[i].Conclusion) != "" {
					conclusion = strings.TrimSpace(resList[i].Conclusion)
					break
				}
			}
			fmt.Fprintf(&sb, "- **[%s] %s**（%s）\n  - 确认结论：%s\n", item.Code, item.Title, item.Severity, conclusion)
		}
		sb.WriteString("\n")
	}

	finalMD := sb.String()
	anchor := "clarified_spec"
	usedAI := false

	// 可选：若勾选 AI 融合且大模型已启用，将原始 PRD 与澄清结论融合为完整可执行规格
	if useAI {
		if cfg, cfgErr := s.store.getLLMConfig(ctx); cfgErr == nil && cfg.Enabled && strings.TrimSpace(cfg.APIKey) != "" {
			rawPRD, _ := s.store.getRawPRD(ctx, reqID)
			prompt := "请将下方「原始 PRD」与「已确认澄清决议」融合成一份清晰、无歧义、可直接交给研发实现的最终需求规格文档（Markdown 格式，包含业务流程、规则边界、异常处理与可验收 AC）。只输出 Markdown 正文，不要附加解释。"
			msg, llmErr := callOpenAICompat(ctx, cfg, []chatMessage{
				{Role: "system", Content: prompt},
				{Role: "user", Content: "=== 原始 PRD ===\n" + rawPRD + "\n\n=== 已确认澄清决议 ===\n" + finalMD},
			}, nil)
			if llmErr == nil {
				if text, ok := msg.Content.(string); ok && strings.TrimSpace(text) != "" {
					finalMD = strings.TrimSpace(text)
					anchor = "final_spec"
					usedAI = true
				}
			}
		}
	}

	// 确保 req_spec 产物存在并写入块
	artID, err := s.ensureAndWriteSpecBlock(ctx, reqID, reqObj.Title, anchor, finalMD)
	if err != nil {
		return nil, err
	}

	// 自动为每条已合入澄清条目打 applied 回执
	if actorID == "" {
		actorID = "pm"
	}
	applied := 0
	for _, item := range ready {
		if item.LatestResolutionID == nil || *item.LatestResolutionID == "" {
			continue
		}
		_, rErr := s.ResolveAdd(ctx, ResolveInput{
			ReqID:        reqID,
			EntryID:      item.EntryID,
			Action:       "applied",
			ResolutionID: *item.LatestResolutionID,
			ActorID:      actorID,
			ActorRole:    "pm",
			Note:         fmt.Sprintf("已一键合入 req_spec #%s 移交开发", anchor),
		})
		if rErr == nil {
			applied++
		}
	}

	return &ApplyClarificationsResult{
		OK:           true,
		ArtifactID:   artID,
		Anchor:       anchor,
		AppliedCount: applied,
		UsedAI:       usedAI,
		Markdown:     finalMD,
	}, nil
}

func (s *Service) ensureAndWriteSpecBlock(ctx context.Context, reqID, reqTitle, anchor, contentMD string) (string, error) {
	db := s.store.data.DB(ctx)
	var art model.Artifact
	err := db.Where("req_id = ? AND kind = ?", reqID, "req_spec").First(&art).Error
	now := time.Now().UTC()
	if err != nil {
		art = model.Artifact{
			ID:          "art_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
			ReqID:       reqID,
			Kind:        "req_spec",
			Stage:       "s1_clarify",
			Title:       reqTitle + " 需求基线规格",
			OwnerRole:   "pm",
			Status:      "draft",
			Version:     "v0.1",
			ContentHash: contenthash.DigestMarkdown(contentMD),
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if cErr := db.Create(&art).Error; cErr != nil {
			return "", pkgerr.InternalError(fmt.Sprintf("创建 req_spec 失败: %v", cErr))
		}
	}

	var existing model.Block
	bErr := db.Where("artifact_id = ? AND anchor = ?", art.ID, anchor).First(&existing).Error
	hash := contenthash.DigestMarkdown(contentMD)
	if bErr != nil {
		blk := model.Block{
			ID:          "blk_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
			ArtifactID:  art.ID,
			Anchor:      anchor,
			ContentMD:   contentMD,
			Origin:      "human",
			Rev:         1,
			ContentHash: hash,
			UpdatedAt:   now,
		}
		if err := db.Create(&blk).Error; err != nil {
			return "", pkgerr.InternalError(fmt.Sprintf("写入规格块失败: %v", err))
		}
	} else {
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Model(&model.Block{}).
			Where("id = ?", existing.ID).
			Updates(map[string]any{
				"content_md":   contentMD,
				"content_hash": hash,
				"rev":          existing.Rev + 1,
				"updated_at":   now,
			}).Error; err != nil {
			return "", pkgerr.InternalError(fmt.Sprintf("更新规格块失败: %v", err))
		}
	}
	return art.ID, nil
}
