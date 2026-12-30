package clarify

import (
	"regexp"
	"strings"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/module/artifact"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
)

// Keep changed attachments distinguishable in diffs without sending the
// complete base64 payload for every version (handoff downloads stay lossless).
var deliveryDataURI = regexp.MustCompile(`(?i)data:[a-z0-9.+/-]+;base64,[a-z0-9+/=]+`)

func deliveryText(text string) string {
	if !strings.Contains(text, ";") {
		return text
	}
	return deliveryDataURI.ReplaceAllStringFunc(text, func(uri string) string {
		return "[内嵌资源 " + sha256Hex(uri)[:12] + "]"
	})
}

type deliveryBlock struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Anchor     string `json:"anchor"`
	ContentMD  string `json:"content_md"`
	Rev        int    `json:"rev"`
	Origin     string `json:"origin"`
}

type deliveryBlockInput struct {
	Anchor string `json:"anchor"`
	Text   string `json:"text"`
}

var deliveryAnchor = regexp.MustCompile(`^(rules|ac|test)\.[\p{L}\p{N}][\p{L}\p{N}_.-]{0,79}$`)

func (h *Handler) AddDocDeliveryBlock(ctx gorp.Context) {
	h.runDelivery(ctx, "editor", func(s *docDelivery) (any, error) {
		if err := s.requireBaseline(); err != nil {
			return nil, err
		}
		anchor := strings.TrimSpace(s.in.Block.Anchor)
		text := strings.TrimSpace(s.in.Block.Text)
		if !deliveryAnchor.MatchString(anchor) || text == "" || len(text) > 64<<10 {
			return nil, pkgerr.BadRequest("请输入有效的规则、验收项或用例编号与内容（最多 64 KiB）")
		}
		if err := artifact.EnsureTestWritable(s.req); err != nil {
			return nil, err
		}
		if s.in.Version != s.req.Version {
			return nil, pkgerr.Conflict("请重新核对需求版本与验收状态")
		}
		artifactID := s.raw.ArtifactID
		if strings.HasPrefix(anchor, "test.") {
			cases, err := s.art.ListArtifacts(s.ctx, s.req.ID, "test_case")
			if err != nil {
				return nil, err
			}
			if len(cases) == 0 {
				a, err := s.art.CreateArtifact(s.ctx, s.req.ID, "test_case", model.StageTest, "测试用例", "qa", s.actor)
				if err != nil {
					return nil, err
				}
				artifactID = a.ID
			} else {
				artifactID = cases[0].ID
			}
		} else if s.locked {
			return nil, pkgerr.Conflict("规格已冻结，请先通过变更请求重开需求")
		}
		blocks, _, err := s.art.ApplyBlocks(s.ctx, artifactID, []artifact.BlockPatch{{
			Anchor: anchor, ContentMD: text, Origin: model.OriginHuman, ExpectRev: 0,
		}}, s.actor, s.role, s.kind)
		return blocks, err
	})
}

func (s *docDelivery) traceBlocks() ([]deliveryBlock, error) {
	blocks := []deliveryBlock{}
	err := s.db.Raw(`SELECT b.id, a.id AS artifact_id, a.kind, a.title, b.anchor, b.content_md, b.rev, b.origin
		FROM dh_block b JOIN dh_artifact a ON a.id = b.artifact_id
		WHERE a.req_id = ? AND (
		  (a.id = ? AND (b.anchor LIKE 'rules.%' OR b.anchor LIKE 'ac.%'))
		  OR a.kind IN ('api_contract', 'data_contract', 'ui_spec', 'test_case', 'acceptance'))
		ORDER BY a.kind, a.created_at, b.anchor`, s.req.ID, s.raw.ArtifactID).Scan(&blocks).Error
	for i := range blocks {
		blocks[i].ContentMD = deliveryText(blocks[i].ContentMD)
	}
	return blocks, err
}

// Reverse dependencies include transitive consumers (e.g. spec → API → test).
// UNION, not UNION ALL, also terminates on a cyclic dependency graph.
func (s *docDelivery) downstream() (any, error) {
	rows := []struct {
		ID    string `json:"id"`
		Kind  string `json:"kind"`
		Title string `json:"title"`
	}{}
	err := s.db.Raw(`WITH RECURSIVE consumers(id) AS (
		SELECT from_artifact_id FROM dh_artifact_dependency WHERE req_id = ? AND to_artifact_id = ?
		UNION
		SELECT d.from_artifact_id FROM dh_artifact_dependency d JOIN consumers c ON c.id = d.to_artifact_id
		WHERE d.req_id = ?
	) SELECT a.id, a.kind, a.title FROM consumers c JOIN dh_artifact a ON a.id = c.id
	WHERE a.req_id = ? AND a.id <> ? ORDER BY a.kind, a.title`, s.req.ID, s.raw.ArtifactID, s.req.ID, s.req.ID, s.raw.ArtifactID).Scan(&rows).Error
	return rows, err
}

func (s *docDelivery) previousSpec(version string) (map[string]string, error) {
	var rows []struct{ Anchor, Text string }
	if err := s.db.Raw(`SELECT b->>'anchor' AS anchor, b->>'content_md' AS text
		FROM dh_req_version v CROSS JOIN LATERAL jsonb_array_elements(NULLIF(v.snapshot->'blocks', 'null'::jsonb)) b
		WHERE v.req_id = ? AND v.version = ? AND v.state = 'frozen'
		  AND (b->>'anchor' = 'raw_prd' OR b->>'anchor' LIKE 'rules.%' OR b->>'anchor' LIKE 'ac.%')`, s.req.ID, version).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.Anchor] = deliveryText(row.Text)
	}
	return out, nil
}

func (h *Handler) GetDocDelivery(ctx gorp.Context) {
	h.runDelivery(ctx, "viewer", (*docDelivery).overview)
}

func (s *docDelivery) overview() (any, error) {
	if s.req == nil {
		return map[string]any{"req": nil, "rev": s.doc.Rev, "source_rev": s.doc.SourceRev,
			"doc_title": s.doc.Title, "markdown": deliveryText(s.doc.Markdown)}, nil
	}
	versions, err := s.versions()
	if err != nil {
		return nil, err
	}
	var previous map[string]string
	if len(versions) > 0 {
		previous, err = s.previousSpec(versions[0].Version)
		if err != nil {
			return nil, err
		}
	}
	revision, err := s.specRevision()
	if err != nil {
		return nil, err
	}
	readiness, err := s.art.GetReadiness(s.ctx, s.req.ID, s.req.CurrentStage)
	if err != nil {
		return nil, err
	}
	changes, err := s.art.ListChangeRequests(s.ctx, s.req.ID)
	if err != nil {
		return nil, err
	}
	blocks, err := s.traceBlocks()
	if err != nil {
		return nil, err
	}
	points, err := s.svc.store.ListChangePoints(s.ctx, s.req.ID)
	if err != nil {
		return nil, err
	}
	sources, err := s.svc.ListSourceCoverage(s.ctx, s.req.ID)
	if err != nil {
		return nil, err
	}
	tasks, err := artifact.NewStore(s.svc.store.data).ListImplTasks(s.ctx, s.req.ID)
	if err != nil {
		return nil, err
	}
	coverage, err := s.art.ListACCoverage(s.ctx, s.req.ID)
	if err != nil {
		return nil, err
	}
	downstream, err := s.downstream()
	if err != nil {
		return nil, err
	}
	runs, err := s.testRuns(false)
	if err != nil {
		return nil, err
	}
	links, err := s.testCoverage()
	if err != nil {
		return nil, err
	}
	if s.req.Status != "accepted" && (s.req.CurrentStage == model.StageTest || s.req.CurrentStage == model.StageAccept) {
		if _, err := assembleAcceptanceProof(s.req.Version, s.raw.Rev, blocks, links, runs); err != nil {
			gate := readiness.Gate
			gate.Passed, gate.Status = false, model.GateStatusBlocked
			gate.Missing = append(gate.Missing, artifact.GateIssue{Severity: "hard", Type: "test_coverage", Target: s.req.ID, Desc: err.Error()})
			gate.Summary.BlockedCount++
		}
	}
	return map[string]any{
		"req": s.req, "locked": s.locked, "rev": s.doc.Rev, "doc_title": s.doc.Title, "markdown": deliveryText(s.doc.Markdown),
		"source_rev": s.doc.SourceRev, "published_rev": s.doc.PublishedRev, "raw_rev": s.raw.Rev,
		"raw_prd": deliveryText(s.raw.ContentMD), "spec_revision": revision, "previous_spec": previous,
		"versions": versions, "changes": changes, "blocks": blocks, "readiness": readiness,
		"points": points, "sources": sources, "tasks": tasks, "coverage": coverage,
		"downstream": downstream, "runs": runs, "test_coverage": links,
	}, nil
}
