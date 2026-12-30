import { diffLines, type Change } from 'diff';
import type { DeliveryBlock, DeliveryOverview, DeliveryTask, TestCoverage, TestRun } from './delivery';

// An anchor is a whole identifier: ac.1 must not match ac.10 or ac.1.foo.
function mentions(text: string, identifier: string) {
  if (!identifier || !text.includes(identifier)) return false;
  const escaped = identifier.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  return new RegExp(`(?:^|[^a-zA-Z0-9_.-])${escaped}(?![a-zA-Z0-9_-]|\\.[a-zA-Z0-9])`).test(text);
}

export function traceDelivery(data: DeliveryOverview) {
  const rules = data.blocks.filter(b => b.kind === 'req_spec' && b.anchor.startsWith('rules.'));
  const tests = data.blocks.filter(b => b.kind === 'test_case');
  const signatures = data.blocks.filter(b => b.kind === 'acceptance');
  const byTest = new Map(tests.map(test => [test.id, test]));
  const required = new Map<string, TestCoverage[]>();
  for (const link of data.test_coverage) {
    if (!link.required || link.version !== data.req.version) continue;
    const group = required.get(link.ac_id) ?? [];
    group.push(link);
    required.set(link.ac_id, group);
  }
  const latestByLink = new Map<number, TestRun>();
  for (const run of data.runs) {
    if (run.version !== data.req.version || run.source_rev !== data.raw_rev) continue;
    if ((latestByLink.get(run.coverage_id)?.id ?? 0) < run.id) latestByLink.set(run.coverage_id, run);
  }
  const rows = data.blocks.filter(b => b.kind === 'req_spec' && b.anchor.startsWith('ac.')).map(ac => {
    const runs = data.runs.filter(r => r.ac_id === ac.id);
    const cases = (required.get(ac.id) ?? []).flatMap(link => {
      const test = byTest.get(link.test_id);
      if (!test) return [];
      const current = link.source_rev === data.raw_rev && link.ac_rev === ac.rev && link.test_rev === test.rev;
      const latest = latestByLink.get(link.id);
      const executable = current && test.origin === 'confirmed';
      const status = !current ? '关系待复核' : !executable ? '用例未确认'
        : !latest ? '未执行' : !latest.is_current ? '需复测' : latest.result;
      return [{ test, coverage: link, latest, executable, status }];
    });
    const linkedRules = rules.filter(rule => mentions(ac.content_md, rule.anchor) || mentions(rule.content_md, ac.anchor) ||
      cases.some(c => mentions(c.test.content_md, rule.anchor)) || runs.some(r => r.rule_id === rule.id));
    const tasks = data.tasks.filter(t => t.ac_refs?.some(a => a.trim() === ac.anchor));
    const points = data.readiness.traceability_rows.filter(p => p.ac_refs.includes(ac.anchor));
    const coverage = data.coverage?.find(c => c.ac_ref === ac.anchor);
    const signed = signatures.filter(b => mentions(b.content_md, ac.anchor));
    return { ac, rules: linkedRules, tasks, cases, points, coverage, signed, runs };
  });
  return {
    rows, rules, tests, signatures,
    unlinkedRules: rules.filter(rule => !rows.some(row => row.rules.includes(rule))),
    unlinkedTests: tests.filter(t => !rows.some(row => row.cases.some(c => c.test.id === t.id))),
    unlinkedTasks: data.tasks.filter(t => !rows.some(row => row.tasks.includes(t))),
  };
}

const artifactLabels: Record<string, string> = {
  api_contract: '接口', data_contract: '数据', ui_spec: '界面', impl_plan: '计划', test_case: '用例',
  test_report: '测试报告', acceptance: '验收', be_impl: '后端', fe_impl: '前端',
};
export const artifactLabel = (kind: string) => artifactLabels[kind] || kind;
export const taskLabel = (task: DeliveryTask) => `${task.code || '#' + task.seq} ${task.title}`;
export const blockLabel = (block: DeliveryBlock) => `${block.anchor} · ${block.content_md.trim().slice(0, 68)}`;

function refs(values: unknown[] | null) {
  return Array.isArray(values) ? values.map(value => typeof value === 'string' ? value : JSON.stringify(value)) : [];
}

export interface DeliveryLinks {
  rows: {
    ac: DeliveryBlock;
    rules: DeliveryBlock[];
    tasks: DeliveryTask[];
    cases: { test: DeliveryBlock }[];
  }[];
  tests: DeliveryBlock[];
  rules: DeliveryBlock[];
}

export function compareDelivery(data: DeliveryOverview, againstRaw: boolean, trace: DeliveryLinks) {
  const previous = againstRaw ? null : data.previous_spec;
  const base = previous?.raw_prd ?? data.raw_prd;
  // Bound the edit distance for large imports. Beyond that, show both full
  // versions as a replacement instead of attempting a quadratic diff.
  const changes = diffLines(base, data.markdown, { maxEditLength: 1500 });
  const parts: Change[] = changes ?? [{ value: base, removed: true }, { value: data.markdown, added: true }];
  const deltas: { label: string; text: string; added: boolean }[] = [];
  const headings = new Set<string>();
  let before = '', after = '';
  for (const part of parts) {
    const heading = part.added ? after : before;
    if (part.added || part.removed) {
      if (heading) headings.add(heading);
      deltas.push({ label: heading || '需求原文', text: part.value, added: !!part.added });
    }
    for (const match of part.value.matchAll(/^#{1,6}\s+(.+)$/gm)) {
      if (!part.added) before = match[1].trim();
      if (!part.removed) after = match[1].trim();
      if (part.added || part.removed) headings.add(match[1].trim());
    }
  }
  if (previous) {
    const current = new Map(data.blocks.filter(b => b.kind === 'req_spec').map(b => [b.anchor, b.content_md]));
    for (const anchor of new Set([...Object.keys(previous), ...current.keys()])) {
      if (anchor === 'raw_prd' || current.get(anchor) === previous[anchor]) continue;
      if (anchor in previous) deltas.push({ label: anchor, text: previous[anchor], added: false });
      if (current.has(anchor)) deltas.push({ label: anchor, text: current.get(anchor)!, added: true });
    }
  }
  const changed = deltas.map(d => `${d.label}\n${d.text}`).join('\n');
  const quoted = (text: string) => !!text && text.trim().length >= 4 && changed.includes(text.trim());
  const hits = (id: string) => mentions(changed, id);
  const blockHit = (block: DeliveryBlock) => hits(block.anchor) || quoted(block.content_md);
  const linkedSources = data.sources.filter(source => source.status === 'linked' &&
    (headings.has(source.source_key) || quoted(source.source_key)));
  const cpRefs = new Set(linkedSources.flatMap(source => source.cp_refs));
  const points = data.points.filter(cp => cpRefs.has(cp.id) || cpRefs.has(cp.code) || hits(cp.code) ||
    quoted(cp.req_text) || quoted(cp.target) || [...refs(cp.affects), ...refs(cp.symbol_refs)].some(quoted));
  for (const cp of points) { cpRefs.add(cp.id); cpRefs.add(cp.code); }
  const tasks = new Set(data.tasks.filter(task => hits(task.code) || quoted(task.title) ||
    task.cp_refs?.some(cp => cpRefs.has(cp.trim())) || refs(task.symbol_refs).some(quoted)));
  const affected = trace.rows.filter(row => blockHit(row.ac) || row.rules.some(blockHit) ||
    row.cases.some(c => blockHit(c.test)) || row.tasks.some(t => tasks.has(t)));
  for (const row of affected) for (const task of row.tasks) tasks.add(task);
  // Walk actual depends_on references, including indirect consumers.
  const dependents = new Map<string, DeliveryTask[]>();
  for (const task of data.tasks) for (const ref of task.depends_on || []) {
    const items = dependents.get(ref) ?? [];
    items.push(task);
    dependents.set(ref, items);
  }
  for (const task of tasks) {
    for (const key of [task.id, task.code]) if (key) for (const dependent of dependents.get(key) || []) tasks.add(dependent);
  }
  const rows = trace.rows.filter(row => affected.includes(row) || row.tasks.some(t => tasks.has(t)));
  const touched = (block: DeliveryBlock) => blockHit(block) || rows.some(row =>
    row.rules.includes(block) || row.cases.some(c => c.test.id === block.id) || mentions(block.content_md, row.ac.anchor));
  const contracts = data.blocks.filter(b => ['api_contract', 'data_contract', 'ui_spec'].includes(b.kind) && touched(b));
  const modules = new Set([
    ...points.flatMap(cp => [...refs(cp.affects), ...refs(cp.symbol_refs)]),
    ...Array.from(tasks).flatMap(task => refs(task.symbol_refs)),
  ]);
  return {
    deltas, large: !changes, headings: [...headings], modules: [...modules], points, contracts,
    tasks: [...tasks], tests: trace.tests.filter(touched), rules: trace.rules.filter(touched),
    criteria: rows.map(row => row.ac), downstream: deltas.length ? data.downstream : [],
  };
}
