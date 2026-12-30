package clarify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	docdomain "github.com/ngq/admin-platform/internal/module/document"
	"net/url"
	"strings"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/module/artifact"
	"github.com/ngq/admin-platform/internal/pkg/contenthash"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type assistTransfer struct {
	Rev      *int   `json:"rev"`
	ReqID    string `json:"req_id"`
	Action   string `json:"action"`
	Target   string `json:"target"`
	Title    string `json:"title"`
	Markdown string `json:"markdown"`
}

type assistReceipt struct {
	Target     string `json:"target"`
	EntryID    string `json:"entry_id,omitempty"`
	DecisionID string `json:"decision_id,omitempty"`
	ArtifactID string `json:"artifact_id,omitempty"`
	Code       string `json:"code"`
	Replayed   bool   `json:"replayed"`
}

func (h *Handler) TransferDocumentSuggestion(ctx gorp.Context) {
	var in assistTransfer
	if err := decodeAssistInput(ctx, &in); err != nil {
		httpx.Error(ctx, err)
		return
	}
	actor, role, kind := actorMetaFromContext(ctx)
	out, err := h.svc.transferDocumentSuggestion(ctx.Context(), ctx.Param("doc_id"), actor, role, kind, in)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, out)
}

func (s *Service) transferDocumentSuggestion(ctx context.Context, id, actor, role, kind string, in assistTransfer) (*assistReceipt, error) {
	if !strings.EqualFold(kind, "human") || strings.EqualFold(role, "ai") {
		return nil, pkgerr.Forbidden("转入需求须由本人确认")
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Markdown = strings.TrimSpace(in.Markdown)
	if in.Target != "clarification" && in.Target != "decision" && in.Target != "test_case" {
		return nil, pkgerr.BadRequest("请选择澄清、决策或测试用例")
	}
	if task, _ := assistTask(in.Action); task == "" && in.Action != "manual" {
		return nil, pkgerr.BadRequest("未知的建议来源")
	}
	if in.Title == "" || !assistValidText(in.Title, 120) || strings.ContainsAny(in.Title, "\r\n") {
		return nil, pkgerr.BadRequest("标题必填，限单行 120 字")
	}
	if in.Markdown == "" || !assistValidText(in.Markdown, assistOutputLimit) {
		return nil, pkgerr.BadRequest("请填写正文，最多 12000 字")
	}
	// The key covers the normalized, user-approved content and its source revision. It
	// survives refresh and is independent of the client tab or a repeated button press.
	key, err := contenthash.DigestCanonicalJSON([]any{id, in})
	if err != nil {
		return nil, pkgerr.InternalError("无法计算转入内容摘要")
	}
	const scope = "doc_assist_transfer"
	out := &assistReceipt{Target: in.Target}
	err = s.store.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		doc, err := docdomain.Load(tx, id, actor, "editor", true)
		if err != nil {
			return err
		}
		if err := checkAssistDocument(doc, in.Rev); err != nil {
			return err
		}
		if doc.Kind != "doc" || doc.ReqID == nil || *doc.ReqID == "" {
			return pkgerr.BadRequest("请先在交付面板关联需求，再转入建议")
		}
		if in.ReqID != *doc.ReqID {
			return pkgerr.Conflict("文档关联的需求已变化，请刷新后确认目标需求")
		}
		var req model.Req
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND workspace_id = ? AND archived_at IS NULL", in.ReqID, doc.WorkspaceID).First(&req).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return pkgerr.NotFound("关联需求不存在或已归档")
		}
		if err != nil {
			return pkgerr.InternalError("无法读取关联需求")
		}
		store := NewStore(s.store.data.WithTx(tx))
		receipt, err := store.GetIdempotencyReceipt(ctx, req.ID, scope, key)
		if err != nil {
			return pkgerr.InternalError("无法读取转入回执")
		}
		if receipt != nil {
			if err := json.Unmarshal(receipt.ResponseJSON, out); err != nil {
				return pkgerr.InternalError("转入回执损坏，请联系管理员")
			}
			out.Replayed = true
			return nil
		}
		snapshotID, err := docdomain.Pin(tx, doc, actor, "建议来源 · "+in.Title)
		if err != nil {
			return err
		}
		body := fmt.Sprintf("%s\n\n[来源文档 · v%d](/docs/%s/versions/%s)", in.Markdown, doc.Rev, url.PathEscape(doc.ID), snapshotID)
		if in.Target == "test_case" {
			if err := artifact.EnsureTestWritable(&req); err != nil {
				return err
			}
			svc := artifact.NewService(artifact.NewStore(store.data))
			test, err := svc.CreateArtifact(ctx, req.ID, "test_case", "", in.Title, "", actor)
			if err != nil {
				return pkgerr.InternalError("创建测试用例草稿失败")
			}
			origin := model.OriginAI
			if in.Action == "manual" {
				origin = model.OriginHuman
			}
			out.ArtifactID, out.Code = test.ID, "test."+test.ID
			_, _, err = svc.ApplyBlocks(ctx, test.ID, []artifact.BlockPatch{{
				Anchor: out.Code, ContentMD: body, Origin: origin, ExpectRev: 0,
			}}, actor, role, kind)
			if err != nil {
				return pkgerr.InternalError("写入测试用例失败，已撤销本次转入")
			}
		} else {
			if deliveryLocked(&req) {
				return pkgerr.Conflict("需求已冻结，请先发起需求变更")
			}
			entry := &model.Entry{
				ReqID: req.ID, Code: newID("DOC"), GroupKey: "doc_clarify", Kind: "requirement",
				Title: in.Title, BodyMD: body, Severity: "medium",
			}
			if in.Target == "decision" {
				entry.GroupKey, entry.Kind = "doc_rule", "constraint"
			}
			if _, err := store.UpsertEntry(ctx, entry); err != nil {
				return pkgerr.InternalError("创建澄清条目失败")
			}
			out.EntryID, out.Code = entry.ID, entry.Code
			if in.Target == "decision" {
				decision, err := store.UpsertDecision(ctx, &Decision{
					ReqID: req.ID, EntryID: &entry.ID, Code: entry.Code, Statement: in.Markdown,
					Observable: true, ResolvedBy: "unresolved",
				})
				if err != nil {
					return pkgerr.InternalError("写入决策台账失败，已撤销本次转入")
				}
				out.DecisionID = decision.ID
			}
		}
		if err := store.SaveIdempotencyReceipt(ctx, req.ID, scope, key, actor, out); err != nil {
			return pkgerr.InternalError("保存回执失败，已撤销本次转入")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
