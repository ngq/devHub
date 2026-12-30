package clarify

import (
	"encoding/json"
	"errors"
	"fmt"
	docdomain "github.com/ngq/admin-platform/internal/module/document"
	"strings"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/module/artifact"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
	"gorm.io/gorm"
)

// A content hash alone misses reviews that change origin without editing text.
func (s *docDelivery) specRevision() (string, error) {
	var revision string
	err := s.db.Raw(`SELECT COALESCE(string_agg(id || ':' || rev || ':' || origin, ',' ORDER BY id), '')
		FROM dh_block WHERE artifact_id = ?`, s.raw.ArtifactID).Scan(&revision).Error
	return revision, err
}

func (h *Handler) FreezeDocument(ctx gorp.Context) {
	h.runDelivery(ctx, "owner", (*docDelivery).advance)
}

func (s *docDelivery) advance() (any, error) {
	if err := s.requireBaseline(); err != nil {
		return nil, err
	}
	stage := s.req.CurrentStage
	if s.in.Stage != stage || s.in.Version != s.req.Version || stage == model.StageAccept {
		return nil, pkgerr.Conflict("请按当前阶段推进；最终验收需单独签署")
	}
	name := strings.TrimSpace(s.in.Name)
	if stage == model.StageClarify || stage == model.StageFreeze {
		if s.locked || s.doc.PublishedRev != s.doc.Rev || s.raw.ContentMD != s.doc.Markdown {
			return nil, pkgerr.Conflict("请先发布当前文档，确认工作台原文和文档一致")
		}
		rev, err := s.specRevision()
		if err != nil {
			return nil, err
		}
		if rev != s.in.SpecRevision {
			return nil, pkgerr.Conflict("规格或评审结果发生变化，请重新核对")
		}
		if stage == model.StageFreeze && name == "" {
			return nil, pkgerr.BadRequest("请命名本次冻结交付版本")
		}
	}
	if stage == model.StageTest {
		if _, err := s.acceptanceProof(); err != nil {
			return nil, err
		}
	}
	gate, err := s.art.AdvanceDocumentStage(s.ctx, s.req.ID, stage, s.actor, s.kind, name)
	if err != nil || !gate.Passed || stage != model.StageFreeze {
		return gate, err
	}
	// AdvanceStage owns version allocation and the exact spec snapshot. Bind
	// that version to a frozen AI context and a named editor snapshot together.
	frozen, err := s.svc.GetReq(s.ctx, s.req.ID)
	if err != nil {
		return nil, err
	}
	pack, err := s.art.MaterializeContextPack(s.ctx, frozen.ID, model.StageDesign, s.actor, []string{
		"confirmed_blocks", "unresolved_entries", "open_verifications", "change_points", "ac_anchors", "tasks",
	}, nil)
	if err != nil {
		return nil, err
	}
	if err := s.db.Exec(`INSERT INTO dh_doc_handoff (req_id, version, doc_id, doc_rev, source_rev, title, pack_id)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, frozen.ID, frozen.Version, s.doc.ID, s.doc.Rev, s.doc.SourceRev, frozen.Title, pack.ID).Error; err != nil {
		return nil, err
	}
	versionID, err := docdomain.Pin(s.db, s.doc, s.actor, fmt.Sprintf("冻结 %s · %s", frozen.Version, name))
	if err != nil {
		return nil, err
	}
	if err = s.db.Exec("INSERT INTO dh_doc_baseline(req_id,version,snapshot_id) VALUES(?,?,?)", frozen.ID, frozen.Version, versionID).Error; err != nil {
		return nil, err
	}
	return gate, s.pinAssets(versionID)
}

type deliveryVersion struct {
	Version   string    `json:"version"`
	Name      string    `json:"name"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	DocRev    *int      `json:"doc_rev,omitempty"`
	SnapshotID string `json:"snapshot_id,omitempty"`
	DocID string `json:"doc_id,omitempty"`
	SourceRev *int      `json:"source_rev,omitempty"`
}

func (s *docDelivery) versions() ([]deliveryVersion, error) {
	rows := []deliveryVersion{}
	err := s.db.Raw(`SELECT v.version, v.changelog AS name, v.created_by, v.created_at, h.doc_rev, h.source_rev, h.doc_id, b.snapshot_id
		FROM dh_req_version v LEFT JOIN dh_doc_handoff h USING (req_id, version)
        LEFT JOIN dh_doc_baseline b USING(req_id,version)
		WHERE v.req_id = ? AND v.state = 'frozen' ORDER BY v.created_at DESC`, s.req.ID).Scan(&rows).Error
	return rows, err
}

func (h *Handler) GetDocHandoff(ctx gorp.Context) {
	h.runDelivery(ctx, "viewer", func(s *docDelivery) (any, error) {
		if s.req == nil {
			return nil, pkgerr.NotFound("文档尚未关联需求")
		}
		// Never reconstruct an old handoff from today's artifacts, task list,
		// or editor. Pre-docdomain.Record versions have a spec but no AI context.
		var out struct {
			ReqID         string          `json:"req_id"`
			Version       string          `json:"version"`
			ParentVersion string          `json:"parent_version"`
			Name          string          `json:"name"`
			CreatedBy     string          `json:"created_by"`
			CreatedAt     time.Time       `json:"created_at"`
			Snapshot      json.RawMessage `json:"snapshot"`
			SnapshotID    string          `json:"snapshot_id,omitempty"`
			Editor        *frozenEditor   `json:"editor,omitempty" gorm:"-"`
			Title         string          `json:"title,omitempty"`
			DocID         string          `json:"doc_id,omitempty"`
			DocRev        *int            `json:"doc_rev,omitempty"`
			SourceRev     *int            `json:"source_rev,omitempty"`
			PackID        string          `json:"pack_id,omitempty"`
			ContentHash   string          `json:"content_hash,omitempty"`
			Consumed      json.RawMessage `json:"consumed,omitempty"`
			Context       json.RawMessage `json:"context,omitempty"`
		}
		err := s.db.Table("dh_req_version v").
			Select(`v.req_id, v.version, v.parent_version, v.changelog AS name, v.created_by, v.created_at, v.snapshot,
				h.title, h.doc_id, h.doc_rev, h.source_rev, h.pack_id, p.content_hash, p.consumed, p.payload AS context, b.snapshot_id`).
			Joins("LEFT JOIN dh_doc_baseline b ON b.req_id=v.req_id AND b.version=v.version").
			Joins("LEFT JOIN dh_doc_handoff h ON h.req_id = v.req_id AND h.version = v.version").
			Joins("LEFT JOIN dh_context_pack p ON p.id = h.pack_id AND p.req_id = v.req_id").
			Where("v.req_id = ? AND v.version = ? AND v.state = 'frozen'", s.req.ID, ctx.Param("version")).Take(&out).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkgerr.NotFound("未找到指定的冻结交付版本")
		}
		if err != nil {
			return nil, err
		}
		if out.SnapshotID != "" {
			if out.DocID != s.doc.ID {
				return nil, pkgerr.Forbidden("请从冻结时的源文档读取完整交付包")
			}
			out.Editor, err = s.frozenContent(out.SnapshotID)
		}
		return out, err
	})
}

// This is a signed artifact, not a test status toggle. If the underlying S8
// gate fails, the signature and artifact writes must roll back as well.
func (h *Handler) SignDocAcceptance(ctx gorp.Context) {
	h.runDelivery(ctx, "owner", (*docDelivery).sign)
}

func (s *docDelivery) sign() (any, error) {
	if err := s.requireBaseline(); err != nil {
		return nil, err
	}
	if s.req.CurrentStage != model.StageAccept || s.req.Status == "accepted" || s.req.VersionMajor == 0 || s.in.Version != s.req.Version {
		return nil, pkgerr.Conflict("只有待验收的当前冻结版本可以签署")
	}
	note := strings.TrimSpace(s.in.Reason)
	if note == "" {
		return nil, pkgerr.BadRequest("请填写验收结论")
	}
	proof, err := s.acceptanceProof()
	if err != nil {
		return nil, err
	}
	art, err := s.art.CreateArtifact(s.ctx, s.req.ID, "acceptance", model.StageAccept, "验收单 · "+s.req.Version, "product", s.actor)
	if err != nil {
		return nil, err
	}
	body := fmt.Sprintf("# %s · %s\n\n签署：%s\n\n%s\n\n%s", s.req.Key, s.req.Version, s.actor, note, proof)
	if _, _, err := s.art.ApplyBlocks(s.ctx, art.ID, []artifact.BlockPatch{{
		Anchor: "acceptance." + s.req.Version, ContentMD: body, Origin: model.OriginConfirmed,
	}}, s.actor, s.role, s.kind); err != nil {
		return nil, err
	}
	gate, err := s.art.AdvanceDocumentStage(s.ctx, s.req.ID, model.StageAccept, s.actor, s.kind, note)
	if err != nil {
		return nil, err
	}
	if !gate.Passed {
		var issues []string
		for _, issue := range gate.Missing {
			issues = append(issues, issue.Desc)
		}
		return nil, pkgerr.Conflict("未签署，验收门禁未通过：" + strings.Join(issues, "；"))
	}
	return gate, nil
}
