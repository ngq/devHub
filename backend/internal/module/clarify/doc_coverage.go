package clarify

import (
	"fmt"
	"strings"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/module/artifact"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
)

type deliveryCoverageInput struct {
	ACID     string `json:"ac_id"`
	ACRev    int    `json:"ac_rev"`
	TestID   string `json:"test_id"`
	TestRev  int    `json:"test_rev"`
	ExpectID *int64 `json:"expect_id"`
	Required *bool  `json:"required"`
}

type deliveryCoverage struct {
	ID        int64  `json:"id"`
	Version   string `json:"version"`
	SourceRev int    `json:"source_rev"`
	ACID      string `json:"ac_id"`
	ACRev     int    `json:"ac_rev"`
	TestID    string `json:"test_id"`
	TestRev   int    `json:"test_rev"`
	Required  bool   `json:"required"`
	ActorID   string `json:"actor_id"`
}

func (s *docDelivery) testCoverage() ([]deliveryCoverage, error) {
	links := []deliveryCoverage{}
	err := s.db.Table("v_doc_test_coverage").Where("req_id = ? AND version = ?", s.req.ID, s.req.Version).
		Order("ac_id, test_id").Find(&links).Error
	return links, err
}

func (s *docDelivery) requireTestBaseline() error {
	if err := s.requireBaseline(); err != nil {
		return err
	}
	if err := artifact.EnsureTestWritable(s.req); err != nil {
		return err
	}
	// Reopening a frozen requirement does not allocate its next version until
	// freeze. Never attach new decisions or runs to the old signed version.
	if s.in.Version != s.req.Version || s.req.VersionMajor > 0 && !s.locked {
		return pkgerr.Conflict("请针对当前需求版本操作；变更重开后须先重新冻结")
	}
	return nil
}

func (h *Handler) SetDocTestCoverage(ctx gorp.Context) {
	h.runDelivery(ctx, "owner", (*docDelivery).setTestCoverage)
}

func (s *docDelivery) setTestCoverage() (any, error) {
	if err := s.requireTestBaseline(); err != nil {
		return nil, err
	}
	in := s.in.Coverage
	if in.ExpectID == nil || in.Required == nil {
		return nil, pkgerr.BadRequest("请确认必测关系及其版本")
	}
	var prev deliveryCoverage
	if err := s.db.Table("v_doc_test_coverage").Where("req_id = ? AND version = ? AND ac_id = ? AND test_id = ?",
		s.req.ID, s.req.Version, in.ACID, in.TestID).Find(&prev).Error; err != nil {
		return nil, err
	}
	if prev.ID != *in.ExpectID {
		return nil, pkgerr.Conflict("必测关系已变更，请重新核对")
	}
	if prev.Required == *in.Required && (!prev.Required || prev.SourceRev == s.raw.Rev && prev.ACRev == in.ACRev && prev.TestRev == in.TestRev) {
		return nil, pkgerr.BadRequest("必测关系没有变化")
	}
	var valid bool
	if err := s.db.Raw(`SELECT EXISTS (SELECT FROM dh_block ac JOIN dh_block tc ON tc.id = ? AND tc.rev = ?
		JOIN dh_artifact a ON a.id = tc.artifact_id AND a.kind = 'test_case' AND a.req_id = ?
		WHERE ac.artifact_id = ? AND ac.id = ? AND ac.rev = ? AND ac.anchor LIKE 'ac.%'
		AND btrim(tc.content_md) <> '' AND btrim(ac.content_md) <> '')`, in.TestID, in.TestRev,
		s.req.ID, s.raw.ArtifactID, in.ACID, in.ACRev).Scan(&valid).Error; err != nil {
		return nil, err
	}
	if !valid {
		return nil, pkgerr.Conflict("验收项或用例已变更、为空或不属于当前需求，请重新核对")
	}
	// A write to the locked parent makes an overlapping REPEATABLE READ
	// signature (or second edit) conflict even if it took its snapshot first.
	if err := s.db.Exec(`UPDATE dh_req SET updated_at = NOW() WHERE id = ?`, s.req.ID).Error; err != nil {
		return nil, err
	}
	var id int64
	err := s.db.Raw(`INSERT INTO dh_doc_test_coverage
		(req_id, version, source_rev, ac_id, ac_rev, test_id, test_rev, required, actor_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, s.req.ID, s.req.Version, s.raw.Rev,
		in.ACID, in.ACRev, in.TestID, in.TestRev, *in.Required, s.actor).Scan(&id).Error
	return map[string]any{"id": id}, err
}

type coveragePair struct{ ac, test string }

func assembleAcceptanceProof(version string, sourceRev int, blocks []deliveryBlock, links []deliveryCoverage, runs []deliveryRun) (string, error) {
	criteria := make(map[string]deliveryBlock)
	tests := make(map[string]deliveryBlock)
	for _, b := range blocks {
		switch {
		case b.Kind == "test_case":
			if b.Origin != model.OriginConfirmed || strings.TrimSpace(b.ContentMD) == "" {
				return "", pkgerr.Conflict(fmt.Sprintf("测试用例 %s 尚未确认或缺少内容", b.Anchor))
			}
			tests[b.ID] = b
		case b.Kind == "req_spec" && strings.HasPrefix(b.Anchor, "ac."):
			criteria[b.ID] = b
		}
	}
	latest := make(map[coveragePair]deliveryRun)
	for _, r := range runs {
		pair := coveragePair{r.ACID, r.TestID}
		if r.Version == version && r.SourceRev == sourceRev && latest[pair].ID < r.ID {
			latest[pair] = r
		}
	}
	var proof strings.Builder
	mapped := make(map[string]bool)
	for _, link := range links {
		if !link.Required || link.Version != version {
			continue
		}
		ac, tc := criteria[link.ACID], tests[link.TestID]
		if ac.ID == "" || tc.ID == "" || link.SourceRev != sourceRev || ac.Rev != link.ACRev || tc.Rev != link.TestRev || strings.TrimSpace(ac.ContentMD) == "" {
			return "", pkgerr.Conflict(fmt.Sprintf("必测关系 #%d 已失效，请核对验收项和用例后重新确认", link.ID))
		}
		r := latest[coveragePair{ac.ID, tc.ID}]
		if r.ID == 0 || r.CoverageID != link.ID || !r.IsCurrent || r.ACRev != ac.Rev || r.TestRev != tc.Rev ||
			r.Result != "passed" || strings.TrimSpace(r.Evidence) == "" || r.ActorID == "" {
			return "", pkgerr.Conflict(fmt.Sprintf("%s ← %s 没有有效的最新通过记录，请完成测试", ac.Anchor, tc.Anchor))
		}
		mapped[ac.ID], mapped[tc.ID] = true, true
		fmt.Fprintf(&proof, "- %s ← %s · 必测 #%d · 测试报告 run.%d（%s）\n", ac.Anchor, tc.Anchor, link.ID, r.ID, r.ActorID)
	}
	for _, b := range blocks {
		if (criteria[b.ID].ID != "" || tests[b.ID].ID != "") && !mapped[b.ID] {
			return "", pkgerr.Conflict(fmt.Sprintf("%s 尚未分配必测关系", b.Anchor))
		}
	}
	if proof.Len() == 0 {
		return "", pkgerr.Conflict("当前版本尚无必测关系")
	}
	return proof.String(), nil
}
