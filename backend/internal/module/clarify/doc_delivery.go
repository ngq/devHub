package clarify

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	docdomain "github.com/ngq/admin-platform/internal/module/document"
	"strings"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/module/artifact"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Only the server's saved docdomain.Record is eligible for publication. The target
// requirement and the identity of the signer are never client-supplied.
type deliveryCommand struct {
	ExpectRev    *int                  `json:"expect_rev"`
	DocTitle     string                `json:"doc_title"`
	ReqID        *string               `json:"req_id"`
	Coverage     deliveryCoverageInput `json:"coverage"`
	SourceRev    *int                  `json:"source_rev"`
	ReconcileRev *int                  `json:"reconcile_rev"`
	Key          string                `json:"key"`
	Title        string                `json:"title"`
	RiskLevel    string                `json:"risk_level"`
	Version      string                `json:"version"`
	Stage        string                `json:"stage"`
	Name         string                `json:"name"`
	Reason       string                `json:"reason"`
	SpecRevision string                `json:"spec_revision"`
	Test         deliveryTestInput     `json:"test"`
	Block        deliveryBlockInput    `json:"block"`
}

type docDelivery struct {
	ctx    context.Context
	db     *gorm.DB
	svc    *Service
	art    *artifact.Service
	actor  string
	role   string
	kind   string
	doc    *docdomain.Record
	req    *model.Req
	raw    model.Block
	locked bool
	in     deliveryCommand
}

func deliveryLocked(req *model.Req) bool {
	return req.CurrentStage != model.StageClarify && req.CurrentStage != model.StageFreeze ||
		req.CurrentStage == model.StageClarify && req.VersionMajor > 0 && req.Status != "reopened"
}

func (h *Handler) runDelivery(ctx gorp.Context, minimum string, action func(*docDelivery) (any, error)) {
	actor, role, kind := actorMetaFromContext(ctx)
	write := minimum != "viewer"
	s := &docDelivery{ctx: ctx.Context(), actor: actor, role: role, kind: kind}
	if write {
		if !strings.EqualFold(kind, "human") || strings.EqualFold(role, "ai") {
			httpx.Error(ctx, pkgerr.Forbidden("发布、交付与签署须由本人确认"))
			return
		}
		if err := ctx.Bind(&s.in); err != nil || s.in.ExpectRev == nil || s.in.SourceRev == nil {
			httpx.Error(ctx, pkgerr.BadRequest("请提供文档版本 expect_rev 和来源版本 source_rev"))
			return
		}
	}
	var result any
	err := h.svc.store.data.DB(s.ctx).Transaction(func(tx *gorm.DB) error {
		data := h.svc.store.data.WithTx(tx)
		s.db, s.svc, s.art = tx, NewService(NewStore(data)), artifact.NewService(artifact.NewStore(data))
		if err := s.load(ctx.Param("doc_id"), minimum, write); err != nil {
			return err
		}
		var err error
		result, err = action(s)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		var conflict *artifact.RevConflictDetail
		var dbErr interface{ SQLState() string }
		switch {
		case errors.As(err, &conflict):
			err = pkgerr.Conflict(conflict.Message)
		case errors.As(err, &dbErr) && (dbErr.SQLState() == "40001" || dbErr.SQLState() == "55P03" || dbErr.SQLState() == "23505"):
			err = pkgerr.Conflict("交付数据已变更，请刷新后重新确认")
		}
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, result)
}

func (s *docDelivery) load(id, minimum string, write bool) error {
	d, err := docdomain.Load(s.db, id, s.actor, minimum, write)
	if err != nil {
		return err
	}
	if d.Kind != "doc" {
		return pkgerr.BadRequest("只有普通文档可以交付为需求")
	}
	s.doc = d
	if write && (d.Rev != *s.in.ExpectRev || d.SourceRev != *s.in.SourceRev) {
		return pkgerr.Conflict("文档或来源版本已更新，请刷新后重新确认")
	}
	if d.ReqID == nil {
		return nil
	}
	q := s.db
	if write {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var req model.Req
	if err := q.Where("id = ? AND workspace_id = ? AND archived_at IS NULL", *d.ReqID, d.WorkspaceID).First(&req).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return pkgerr.NotFound("关联需求不存在或已归档")
		}
		return err
	}
	s.req = &req
	if write && s.in.Version != "" && req.Version != s.in.Version {
		return pkgerr.Conflict("需求基线已升版，请刷新后重新确认")
	}
	s.locked = deliveryLocked(&req)
	if !s.locked && req.VersionMajor > 0 {
		// Even if a legacy client has moved the stage backwards, the last
		// frozen baseline still requires an accepted CR before revision.
		if err := s.db.Raw(`SELECT NOT dh_doc_revision_open(r) FROM dh_req r WHERE id = ?`, req.ID).Scan(&s.locked).Error; err != nil {
			return err
		}
	}
	// Match artifact.GetReqSpecArtifact's primary-key order. Lock before
	// ApplyBlocks checks expect_rev, not just when it issues the UPDATE.
	q = s.db.Where(`artifact_id = (SELECT id FROM dh_artifact WHERE req_id = ? AND kind = 'req_spec' ORDER BY id LIMIT 1)
		AND anchor = 'raw_prd'`, req.ID)
	if write {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return q.Limit(1).Find(&s.raw).Error
}

func (s *docDelivery) requireBaseline() error {
	if s.req == nil || s.raw.Rev == 0 {
		return pkgerr.BadRequest("请先将文档发布至需求工作台")
	}
	if s.raw.Rev != s.doc.SourceRev {
		return pkgerr.Conflict("工作台原文已变更，请核对差异后再操作")
	}
	return nil
}

func (h *Handler) PublishDocument(ctx gorp.Context) {
	h.runDelivery(ctx, "editor", (*docDelivery).publish)
}

func (s *docDelivery) publish() (any, error) {
	d := s.doc
	if s.in.DocTitle != d.Title || s.in.ReqID == nil || (s.req == nil && *s.in.ReqID != "") ||
		(s.req != nil && (*s.in.ReqID != s.req.ID || s.in.Version != s.req.Version || s.in.Title != s.req.Title || s.in.Key != s.req.Key || s.in.RiskLevel != s.req.RiskLevel)) {
		return nil, pkgerr.Conflict("文档或发布目标已变更，请重新核对")
	}
	if strings.TrimSpace(d.Markdown) == "" {
		return nil, pkgerr.BadRequest("不能发布空白文档")
	}
	if s.locked {
		return nil, pkgerr.Conflict("需求已冻结，须先提交并接受变更请求；草稿将继续保留")
	}
	if s.in.ReconcileRev != nil {
		if s.raw.Rev == 0 || s.raw.Rev != *s.in.ReconcileRev || s.raw.Rev == d.SourceRev {
			return nil, pkgerr.Conflict("工作台原文与已对比版本不一致，请重新对比")
		}
	} else if s.raw.Rev != d.SourceRev {
		return nil, pkgerr.Conflict(fmt.Sprintf("工作台原文已从 r%d 变更为 r%d，请先对比合并", d.SourceRev, s.raw.Rev))
	}
	if s.req == nil {
		var taken bool
		if err := s.db.Raw(`SELECT EXISTS (SELECT FROM dh_req WHERE workspace_id = ? AND key = ?)`, d.WorkspaceID, strings.TrimSpace(s.in.Key)).Scan(&taken).Error; err != nil {
			return nil, err
		}
		if taken {
			return nil, pkgerr.Conflict("当前工作区已有该需求编号，请更换编号")
		}
		req, err := s.svc.CreateReq(s.ctx, d.WorkspaceID, s.in.Key, s.in.Title, s.in.RiskLevel)
		if err != nil {
			return nil, err
		}
		s.req = req
	}
	if s.raw.ContentMD != d.Markdown {
		spec, err := s.art.EnsureReqSpec(s.ctx, s.req.ID)
		if err != nil {
			return nil, err
		}
		blocks, _, err := s.art.ApplyBlocks(s.ctx, spec.ID, []artifact.BlockPatch{{
			Anchor: "raw_prd", ContentMD: d.Markdown, Origin: model.OriginHuman, ExpectRev: s.raw.Rev,
		}}, s.actor, s.role, s.kind)
		if err != nil {
			return nil, err
		}
		s.raw = blocks[0]
	} else if d.PublishedRev == d.Rev && d.SourceRev == s.raw.Rev {
		return nil, pkgerr.Conflict("当前文档版本已发布")
	}
	d.ReqID, d.SourceRev, d.PublishedRev = &s.req.ID, s.raw.Rev, d.Rev
	if err := s.db.Model(d).Updates(map[string]any{
		"req_id": s.req.ID, "source_rev": d.SourceRev, "published_rev": d.Rev, "updated_at": time.Now().UTC(),
	}).Error; err != nil {
		return nil, err
	}
	if err := docdomain.Snapshot(s.db, d, s.actor, fmt.Sprintf("发布 %s · 原文 r%d", s.req.Key, d.SourceRev)); err != nil {
		return nil, err
	}
	return map[string]any{"req": s.req, "source_rev": d.SourceRev, "published_rev": d.PublishedRev}, nil
}

func (h *Handler) RequestDocChange(ctx gorp.Context) {
	h.runDelivery(ctx, "editor", func(s *docDelivery) (any, error) {
		if !s.locked || s.in.Version != s.req.Version {
			return nil, pkgerr.Conflict("请针对当前已冻结的版本发起变更")
		}
		reason := strings.TrimSpace(s.in.Reason)
		if reason == "" {
			return nil, pkgerr.BadRequest("请描述变更原因及影响")
		}
		origin := fmt.Sprintf("doc:%s@%d", s.doc.ID, s.doc.Rev)
		cr, err := s.art.CreateChangeRequest(s.ctx, s.req.ID, origin, reason, s.req.Version)
		if err != nil {
			return nil, err
		}
		return cr, docdomain.Snapshot(s.db, s.doc, s.actor, "变更提案 "+cr.ID+" · "+s.req.Version)
	})
}

func (h *Handler) AcceptDocChange(ctx gorp.Context) {
	h.runDelivery(ctx, "owner", func(s *docDelivery) (any, error) {
		if !s.locked || s.in.Version != s.req.Version {
			return nil, pkgerr.Conflict("请重新核对当前冻结版本")
		}
		var cr artifact.ChangeRequest
		err := s.db.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND req_id = ?", ctx.Param("cr_id"), s.req.ID).First(&cr).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkgerr.NotFound("该需求没有此变更请求")
		}
		if err != nil {
			return nil, err
		}
		if cr.BaselineRef != "" && cr.BaselineRef != s.req.Version {
			return nil, pkgerr.Conflict("变更请求属于其他基线版本")
		}
		return s.art.AcceptChangeRequest(s.ctx, cr.ID, s.actor, s.kind)
	})
}
