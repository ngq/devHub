package clarify

import (
	"fmt"
	"strings"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/module/artifact"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
)

type deliveryTestInput struct {
	CoverageID int64  `json:"coverage_id"`
	ACID       string `json:"ac_id"`
	ACRev      int    `json:"ac_rev"`
	TestID     string `json:"test_id"`
	TestRev    int    `json:"test_rev"`
	RuleID     string `json:"rule_id"`
	RuleRev    int    `json:"rule_rev"`
	TaskID     string `json:"task_id"`
	Result     string `json:"result"`
	Evidence   string `json:"evidence"`
}

type deliveryRun struct {
	CoverageID int64     `json:"coverage_id"`
	ID         int64     `json:"id"`
	Version    string    `json:"version"`
	SourceRev  int       `json:"source_rev"`
	ACID       string    `json:"ac_id"`
	ACRev      int       `json:"ac_rev"`
	TestID     string    `json:"test_id"`
	TestRev    int       `json:"test_rev"`
	RuleID     string    `json:"rule_id,omitempty"`
	RuleRev    int       `json:"rule_rev,omitempty"`
	TaskID     string    `json:"task_id,omitempty"`
	Result     string    `json:"result"`
	Evidence   string    `json:"evidence"`
	ActorID    string    `json:"actor_id"`
	CreatedAt  time.Time `json:"created_at"`
	IsCurrent  bool      `json:"is_current"`
}

func (s *docDelivery) testRuns(latestOnly bool) ([]deliveryRun, error) {
	runs := []deliveryRun{}
	source := "dh_doc_test_run"
	args := []any{s.req.Version, s.raw.Rev}
	if latestOnly {
		// Select the latest attempt before testing validity: a stale or failed
		// retest must not resurrect an earlier pass.
		source = `(SELECT DISTINCT ON (ac_id, test_id) * FROM dh_doc_test_run
			WHERE req_id = ? AND version = ? AND source_rev = ? ORDER BY ac_id, test_id, id DESC)`
		args = append(args, s.req.ID, s.req.Version, s.raw.Rev)
	}
	args = append(args, s.req.ID)
	err := s.db.Raw(`SELECT r.id, r.version, r.source_rev, r.ac_id, r.ac_rev, r.test_id, r.test_rev,
		r.rule_id, r.rule_rev, r.task_id, r.result, r.evidence, r.actor_id, r.created_at,
		COALESCE(r.coverage_id, CASE WHEN c.legacy THEN c.id END, 0) AS coverage_id,
		(r.version = ? AND r.source_rev = ? AND c.required AND c.source_rev = r.source_rev
		 AND (c.id = r.coverage_id OR (c.legacy AND r.coverage_id IS NULL))
		 AND ac.rev = r.ac_rev AND tc.rev = r.test_rev AND tc.origin = 'confirmed'
		 AND c.ac_rev = ac.rev AND c.test_rev = tc.rev
		 AND (r.rule_id IS NULL OR b.rev = r.rule_rev AND b.artifact_id = ac.artifact_id AND b.anchor LIKE 'rules.%')
		 AND (r.task_id IS NULL OR t.req_id = r.req_id AND t.ac_refs @> jsonb_build_array(ac.anchor))) IS TRUE AS is_current
		FROM `+source+` r JOIN dh_block ac ON ac.id = r.ac_id JOIN dh_block tc ON tc.id = r.test_id
		LEFT JOIN v_doc_test_coverage c USING (req_id, version, ac_id, test_id)
		LEFT JOIN dh_block b ON b.id = r.rule_id LEFT JOIN dh_impl_task t ON t.id = r.task_id
		WHERE r.req_id = ? ORDER BY r.id DESC`, args...).Scan(&runs).Error
	return runs, err
}

func (h *Handler) RecordDocTest(ctx gorp.Context) {
	h.runDelivery(ctx, "editor", (*docDelivery).recordTest)
}

func (s *docDelivery) recordTest() (any, error) {
	if err := s.requireTestBaseline(); err != nil {
		return nil, err
	}
	in := s.in.Test
	in.Evidence = strings.TrimSpace(in.Evidence)
	if (in.Result != "passed" && in.Result != "failed" && in.Result != "blocked") || in.Evidence == "" {
		return nil, pkgerr.BadRequest("请填写实际测试结果和证据")
	}
	// Never infer a successful test from text matches. The operator must
	// select real blocks belonging to this requirement at the reviewed revs.
	var refs struct{ Criterion, Test, Rule string }
	q := s.db.Raw(`SELECT ac.anchor AS criterion, tc.anchor AS test, b.anchor AS rule
		FROM dh_block ac JOIN dh_block tc ON tc.id = ? AND tc.rev = ?
		JOIN dh_artifact a ON a.id = tc.artifact_id AND a.kind = 'test_case' AND a.req_id = ?
		JOIN v_doc_test_coverage c ON c.req_id = a.req_id AND c.version = ? AND c.source_rev = ? AND c.required AND c.id = ?
		 AND c.ac_id = ac.id AND c.ac_rev = ac.rev AND c.test_id = tc.id AND c.test_rev = tc.rev
		LEFT JOIN dh_block b ON b.id = ? AND b.rev = ? AND b.artifact_id = ac.artifact_id AND b.anchor LIKE 'rules.%'
		WHERE ac.artifact_id = ? AND ac.id = ? AND ac.rev = ? AND ac.anchor LIKE 'ac.%'
		  AND tc.origin = 'confirmed' AND btrim(tc.content_md) <> '' AND btrim(ac.content_md) <> ''
		FOR SHARE OF tc, ac`, in.TestID, in.TestRev, s.req.ID, s.req.Version, s.raw.Rev, in.CoverageID, in.RuleID, in.RuleRev,
		s.raw.ArtifactID, in.ACID, in.ACRev).Scan(&refs)
	if q.Error != nil {
		return nil, q.Error
	}
	if q.RowsAffected == 0 || in.RuleID != "" && refs.Rule == "" {
		return nil, pkgerr.Conflict("请核对必测关系、规则和验收项版本，并先在产物评审中确认用例")
	}
	if in.TaskID != "" {
		var linked bool
		if err := s.db.Raw(`SELECT EXISTS (SELECT FROM dh_impl_task WHERE req_id = ? AND id = ?
			AND ac_refs @> jsonb_build_array(CAST(? AS text)))`, s.req.ID, in.TaskID, refs.Criterion).Scan(&linked).Error; err != nil {
			return nil, err
		}
		if !linked {
			return nil, pkgerr.BadRequest("所选任务未关联当前验收项")
		}
	}
	var id int64
	if err := s.db.Raw(`INSERT INTO dh_doc_test_run (req_id, version, source_rev, ac_id, ac_rev, test_id, test_rev,
		rule_id, rule_rev, task_id, result, evidence, actor_id, coverage_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, 0), NULLIF(?, ''), ?, ?, ?, ?) RETURNING id`,
		s.req.ID, s.req.Version, s.raw.Rev, in.ACID, in.ACRev, in.TestID, in.TestRev, in.RuleID, in.RuleRev,
		in.TaskID, in.Result, in.Evidence, s.actor, in.CoverageID).Scan(&id).Error; err != nil {
		return nil, err
	}
	reports, err := s.art.ListArtifacts(s.ctx, s.req.ID, "test_report")
	if err != nil {
		return nil, err
	}
	var reportID string
	if len(reports) > 0 {
		reportID = reports[0].ID
	} else {
		a, err := s.art.CreateArtifact(s.ctx, s.req.ID, "test_report", model.StageTest, "测试执行记录", "qa", s.actor)
		if err != nil {
			return nil, err
		}
		reportID = a.ID
	}
	body := fmt.Sprintf("**%s** · %s · 原文 r%d · %s\n\n- %s r%d → %s r%d\n", in.Result,
		s.req.Version, s.raw.Rev, s.actor, refs.Test, in.TestRev, refs.Criterion, in.ACRev)
	if refs.Rule != "" {
		body += fmt.Sprintf("- 规则：%s r%d\n", refs.Rule, in.RuleRev)
	}
	if in.TaskID != "" {
		body += "- 任务：" + in.TaskID + "\n"
	}
	_, _, err = s.art.ApplyBlocks(s.ctx, reportID, []artifact.BlockPatch{{
		Anchor: fmt.Sprintf("run.%d", id), Origin: model.OriginHuman, ContentMD: body + "\n" + in.Evidence,
	}}, s.actor, s.role, s.kind)
	return map[string]any{"id": id, "artifact_id": reportID}, err
}

func (s *docDelivery) acceptanceProof() (string, error) {
	// Task AC references are mutable independently from test artifacts. Hold
	// them through the stage change so a concurrent unlink cannot race it.
	if err := s.db.Exec(`SELECT id FROM dh_impl_task t WHERE t.req_id = ? AND EXISTS (
		SELECT FROM dh_doc_test_run r WHERE r.req_id = t.req_id AND r.version = ? AND r.task_id = t.id
	) FOR SHARE`, s.req.ID, s.req.Version).Error; err != nil {
		return "", err
	}
	runs, err := s.testRuns(true)
	if err != nil {
		return "", err
	}
	blocks, err := s.traceBlocks()
	if err != nil {
		return "", err
	}
	links, err := s.testCoverage()
	if err != nil {
		return "", err
	}
	return assembleAcceptanceProof(s.req.Version, s.raw.Rev, blocks, links, runs)
}
