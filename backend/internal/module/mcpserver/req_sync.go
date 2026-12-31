package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/module/artifact"
	"github.com/ngq/admin-platform/internal/module/clarify"
	"github.com/ngq/admin-platform/internal/pkg/prdimage"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"regexp"
)

type syncPRDInput struct {
	ReqID     string            `json:"req_id"`
	Markdown  string            `json:"prd_md"`
	ExpectRev *int              `json:"expect_rev"`
	Images    map[string][]byte `json:"images"`
}

var syncImageName = regexp.MustCompile(`^sync/[a-f0-9]{64}\.(png|jpg|gif|webp|bmp)$`)

type syncPRDResult struct {
	ReqID         string `json:"req_id"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	Rev           int    `json:"rev"`
	State         string `json:"state"`
	Origin        string `json:"origin"`
	PreviousBytes int    `json:"previous_bytes"`
}

// Omission of expect_rev is a read-only comparison, including for requirements
// that have never had a req_spec. Pin the resolved ID for the subsequent write.
func (e *Engine) syncPRD(ctx context.Context, raw json.RawMessage, actor, role, kind string, write bool) (any, error) {
	var in syncPRDInput
	if err := decodeStrictJSON(raw, &in); err != nil {
		return nil, err
	}
	in.ReqID = strings.TrimSpace(in.ReqID)
	if in.ReqID == "" || strings.TrimSpace(in.Markdown) == "" || strings.ContainsRune(in.Markdown, 0) || len(in.Markdown) > 8<<20 {
		return nil, fmt.Errorf("请提供需求编号及非空 Markdown 正文（最多 8 MiB）")
	}
	if in.ExpectRev != nil && !write {
		return nil, fmt.Errorf("同步需求需要 write 权限")
	}
	if in.ExpectRev == nil && len(in.Images) > 0 {
		return nil, fmt.Errorf("预检不接受图片数据")
	}
	total := 0
	for name, data := range in.Images {
		total += len(data)
		if total > prdimage.MaxTotal || len(in.Images) > prdimage.MaxFiles {
			return nil, fmt.Errorf("同步图片超过限制")
		}
		actual, err := prdimage.Name(data)
		if err != nil || actual != name {
			return nil, fmt.Errorf("图片校验失败：%q", name)
		}
	}
	var out syncPRDResult
	err := e.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []model.Req
		q := tx.Where("archived_at IS NULL AND (id=? OR lower(key)=lower(?))", in.ReqID, in.ReqID)
		if in.ExpectRev != nil {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := q.Limit(2).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return fmt.Errorf("需求不存在或已归档")
		}
		if len(rows) > 1 {
			return fmt.Errorf("需求编号不唯一，请使用需求 ID")
		}
		req := rows[0]
		references := make(map[string]bool)
		markdown, err := prdimage.Rewrite([]byte(in.Markdown), func(name string) (string, error) {
			if !syncImageName.MatchString(name) {
				return "", fmt.Errorf("图片 %q 尚未上传，请使用 devhub-cli sync 同步", name)
			}
			references[name] = true
			return "/api/v1/devhub/reqs/" + req.ID + "/assets/" + name, nil
		})
		if err != nil {
			return err
		}
		if len(markdown) > 8<<20 {
			return fmt.Errorf("转换图片地址后正文超过 8 MiB")
		}
		in.Markdown = markdown
		var block model.Block
		q = tx.Where(`artifact_id=(SELECT id FROM dh_artifact WHERE req_id=? AND kind='req_spec' ORDER BY id LIMIT 1) AND anchor='raw_prd'`, req.ID)
		if in.ExpectRev != nil {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := q.Limit(1).Find(&block).Error; err != nil {
			return err
		}
		out = syncPRDResult{ReqID: req.ID, Key: req.Key, Title: req.Title, Rev: block.Rev, State: "unchanged", Origin: block.Origin, PreviousBytes: len(block.ContentMD)}
		if block.ContentMD == in.Markdown {
			return nil
		}
		if req.Status == "accepted" || (req.CurrentStage != model.StageClarify && req.CurrentStage != model.StageFreeze) {
			return fmt.Errorf("需求已冻结，请先走变更流程")
		}
		if req.VersionMajor > 0 {
			var open bool
			if err := tx.Raw("SELECT dh_doc_revision_open(r) FROM dh_req r WHERE id=?", req.ID).Scan(&open).Error; err != nil {
				return err
			}
			if !open {
				return fmt.Errorf("冻结基线未开放变更")
			}
		}
		if block.Origin == model.OriginConfirmed || (block.Rev > 0 && block.Origin != model.OriginAI && (kind != "human" || role == "ai")) {
			return fmt.Errorf("不能覆盖人工或已确认的正文，请由负责人在工作台核对")
		}
		if in.ExpectRev == nil {
			out.State = "preview"
			return nil
		}
		if *in.ExpectRev != block.Rev {
			return fmt.Errorf("线上正文已变更（rev %d），请重新核对", block.Rev)
		}
		if len(references) != len(in.Images) {
			return fmt.Errorf("正文引用与上传的图片数量不一致")
		}
		for name := range references {
			data, ok := in.Images[name]
			if !ok {
				return fmt.Errorf("图片未上传：%s", name)
			}
			if err := clarify.SaveSyncImage(ctx, tx, req.ID, name, data); err != nil {
				return err
			}
		}
		svc := artifact.NewService(artifact.NewStore(e.data.WithTx(tx)))
		art, err := svc.EnsureReqSpec(ctx, req.ID)
		if err != nil {
			return err
		}
		updated, _, err := svc.ApplyBlocks(ctx, art.ID, []artifact.BlockPatch{{Anchor: "raw_prd", ContentMD: in.Markdown, ExpectRev: block.Rev}}, actor, role, kind)
		if err != nil {
			return err
		}
		out.Rev, out.Origin, out.State = updated[0].Rev, updated[0].Origin, "synced"
		return nil
	})
	return out, err
}
