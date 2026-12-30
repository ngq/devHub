import { describe, expect, it } from 'vitest';
import type { DocDetail } from '@/api/documents';
import { traceDelivery } from '@/components/docs/deliveryAnalysis';
import { capturePublication, checkPublication } from '@/components/docs/deliveryPublication';
import type { DeliveryOverview, Publication, TestCoverage, TestRun } from '@/components/docs/delivery';

const form: Publication = { key: 'P-01', title: '结算需求', risk_level: 'light' };
const draft = { id: 'doc1', title: '结算草稿', rev: 10, source_rev: 0 } as DocDetail;
const unbound = { req: null, doc_title: draft.title, rev: 10, source_rev: 0, markdown: '步骤一' };
const doc = { ...draft, req_id: 'req1', source_rev: 3 };
function overview(): DeliveryOverview {
  return {
    ...unbound, source_rev: 3, raw_rev: 3, locked: false,
    req: { id: doc.req_id, key: 'REQ-1', title: '结算', risk_level: 'strict', version: 'v1.0' },
  } as DeliveryOverview;
}

describe('publication approval', () => {
  it('rejects a first publication if a flush returned an unseen revision or the form changed', () => {
    const review = capturePublication(draft, form, undefined, false);
    expect(() => checkPublication(review, { ...draft, rev: 11 }, form, unbound, false)).toThrow(/重新预览/);
    expect(() => checkPublication(review, draft, { ...form, title: '新标题' }, unbound, false)).toThrow(/重新预览/);
    expect(() => checkPublication(review, draft, form, unbound, true)).toThrow(/未保存/);
    expect(() => checkPublication(review, doc, form, overview(), false)).toThrow(/重新预览/);
  });

  it('uses the bound target rather than the new-requirement form and rejects metadata-only changes', () => {
    const data = overview();
    const review = capturePublication(doc, form, data, false);
    checkPublication(review, doc, form, data, false);
    expect(review.command).toMatchObject({ req_id: 'req1', title: '结算', key: 'REQ-1', risk_level: 'strict', version: 'v1.0', expect_rev: 10 });
    expect(() => checkPublication(review, { ...doc, title: '改名' }, form, data, false)).toThrow(/重新预览/);
    expect(() => checkPublication(review, doc, form, { ...data, doc_title: '改名' }, false)).toThrow(/重新预览/);
    expect(() => checkPublication(review, doc, form, { ...data, rev: 11 }, false)).toThrow(/重新预览/);
    for (const patch of [{ title: '调整' }, { version: 'v1.1' }, { id: 'other' }, { key: 'REQ-2' }, { risk_level: 'light' as const }]) {
      expect(() => checkPublication(review, doc, form, { ...data, req: { ...data.req, ...patch } }, false)).toThrow(/重新预览/);
    }
  });

  it('pins the reviewed raw revision and source independently, even if the overview object mutates', () => {
    const data = overview();
    data.raw_rev = 4;
    const review = capturePublication(doc, form, data, false);
    data.raw_rev = 5;
    expect(() => checkPublication(review, doc, form, data, false)).toThrow(/重新预览/);
    expect(review.command).toMatchObject({ source_rev: 3, reconcile_rev: 4 });
    expect(() => checkPublication(review, { ...doc, source_rev: 4 }, form, { ...data, source_rev: 4, raw_rev: 4 }, false)).toThrow(/重新预览/);
  });
});

function matrix() {
  const data = overview();
  const block = { rev: 1, title: '', artifact_id: 'artifact', origin: 'confirmed' as const, content_md: '' };
  data.blocks = [
    { ...block, kind: 'req_spec', id: 'a', anchor: 'ac.1' },
    { ...block, kind: 'req_spec', id: 'b', anchor: 'ac.2' },
    { ...block, kind: 'test_case', id: 'x', anchor: 'test.1', content_md: '文中提及 ac.2，非必测关系' },
    { ...block, kind: 'test_case', id: 'y', anchor: 'test.2' },
  ];
  data.readiness = { traceability_rows: [] } as unknown as DeliveryOverview['readiness'];
  data.tasks = [];
  const pair = (id: number, ac_id: string, test_id: string): TestCoverage => ({
    id, ac_id, test_id, ac_rev: 1, test_rev: 1, version: 'v1.0', source_rev: 3, required: true, actor_id: 'owner',
  });
  data.test_coverage = [pair(1, 'a', 'x'), pair(2, 'b', 'y'), pair(3, 'a', 'y'), { ...pair(4, 'b', 'x'), required: false }];
  const pass = (link: TestCoverage): TestRun => ({
    ...link, coverage_id: link.id, is_current: true, result: 'passed', evidence: 'CI #50', actor_id: 'qa', created_at: '',
  });
  data.runs = [pass(data.test_coverage[0]), pass(data.test_coverage[1]), pass(data.test_coverage[3])];
  return data;
}

describe('required pair matrix', () => {
  it('shows a missing cross-pair despite complete individual coverage and ignores removed links and mentions', () => {
    const data = matrix();
    const { rows } = traceDelivery(data);
    expect(rows.map(row => row.cases.map(c => [c.test.id, c.status]))).toEqual([
      [['x', 'passed'], ['y', '未执行']], [['y', 'passed']],
    ]);
  });

  it('uses the latest matching attempt and disables unconfirmed or stale pairs', () => {
    const data = matrix();
    data.runs.push({ ...data.runs[0], id: 6, result: 'failed' }, { ...data.runs[0], id: 7, version: 'v0.9' });
    data.blocks[3].origin = 'ai';
    data.test_coverage[2].source_rev = 2;
    const { rows } = traceDelivery(data);
    expect(rows[0].cases[0].status).toBe('failed');
    expect(rows[0].cases[1]).toMatchObject({ status: '关系待复核', executable: false });
    expect(rows[1].cases[0]).toMatchObject({ status: '用例未确认', executable: false });
  });
});
