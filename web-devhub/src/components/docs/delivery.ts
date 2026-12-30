import { http } from '@/api/client';
import { enrichHandoff, type FrozenHandoff } from './frozenHandoff';
import type { ChangePoint, ChangeRequestItem, GateResult, ReadinessResponse, ReqSummary, RiskLevel, SourceCoverageItem } from '@/api/devhub';

export interface DeliveryBlock {
  id: string;
  artifact_id: string;
  kind: string;
  title: string;
  anchor: string;
  content_md: string;
  origin: 'ai' | 'human' | 'confirmed';
  rev: number;
}

export interface DeliveryTask {
  id: string;
  code: string;
  title: string;
  seq: number;
  verify_cmd: string;
  state: string;
  cp_refs: string[];
  ac_refs: string[];
  depends_on: string[];
  symbol_refs: unknown[];
}

export interface HandoffVersion {
  doc_id?: string;
  snapshot_id?: string;
  version: string;
  name: string;
  created_by: string;
  created_at: string;
  doc_rev?: number;
  source_rev?: number;
}

export const testLabels = { passed: '通过', failed: '失败', blocked: '阻塞' };
interface TestPair {
  ac_id: string;
  ac_rev: number;
  test_id: string;
  test_rev: number;
}
export interface CoverageChange extends TestPair {
  expect_id: number;
  required: boolean;
}
export interface TestCoverage extends TestPair {
  id: number;
  required: boolean;
  version: string;
  source_rev: number;
  actor_id: string;
}
export interface TestInput extends TestPair {
  coverage_id: number;
  rule_id?: string;
  rule_rev?: number;
  task_id?: string;
  result: keyof typeof testLabels;
  evidence: string;
}
export interface TestRun extends TestInput {
  id: number;
  actor_id: string;
  created_at: string;
  is_current: boolean;
  version: string;
  source_rev: number;
}
export interface DeliveryChange extends ChangeRequestItem { origin_req?: string; baseline_ref?: string }
interface SavedDocument {
  rev: number;
  doc_title: string;
  markdown: string;
  source_rev: number;
}
export type PublicationSource = DeliveryOverview | (SavedDocument & { req: null });
export interface DeliveryOverview extends SavedDocument {
  req: ReqSummary;
  locked: boolean;
  published_rev: number;
  raw_rev: number;
  raw_prd: string;
  spec_revision: string;
  previous_spec: Record<string, string> | null;
  versions: HandoffVersion[];
  changes: DeliveryChange[];
  blocks: DeliveryBlock[];
  readiness: ReadinessResponse;
  points: (ChangePoint & { affects: unknown[]; symbol_refs: unknown[] })[];
  sources: SourceCoverageItem[];
  tasks: DeliveryTask[];
  coverage: { ac_ref: string; work_item_count: number; commit_count: number; reviewed_items: number }[] | null;
  downstream: { id: string; kind: string; title: string }[];
  runs: TestRun[];
  test_coverage: TestCoverage[];
}

export interface DeliveryPin { expect_rev: number; source_rev: number; version?: string }
export interface Publication { key: string; title: string; risk_level: RiskLevel }
export interface PublicationCommand extends DeliveryPin, Publication {
  req_id: string;
  doc_title: string;
  reconcile_rev?: number;
}

export function deliveryApi(docId: string) {
  const path = `/devhub/docs/${encodeURIComponent(docId)}`;
  return {
    overview: () => http.get<PublicationSource>(`${path}/delivery`),
    publish: (command: PublicationCommand) =>
      http.post<{ req: ReqSummary; source_rev: number; published_rev: number }>(`${path}/publish`, command),
    advance: (pin: DeliveryPin, stage: string, spec_revision: string, name: string) =>
      http.post<GateResult>(`${path}/${stage === 's2_freeze' ? 'freeze' : 'advance'}`, { ...pin, stage, spec_revision, name }),
    request: (pin: DeliveryPin, reason: string) => http.post<DeliveryChange>(`${path}/changes`, { ...pin, reason }),
    accept: (pin: DeliveryPin, cr: DeliveryChange) =>
      http.post<DeliveryChange>(`${path}/changes/${encodeURIComponent(cr.id)}/accept`, pin),
    add: (pin: DeliveryPin, anchor: string, text: string) => http.post(`${path}/trace-blocks`, { ...pin, block: { anchor, text } }),
    setCoverage: (pin: DeliveryPin, coverage: CoverageChange) => http.post(`${path}/test-coverage`, { ...pin, coverage }),
    record: (pin: DeliveryPin, test: TestInput) => http.post(`${path}/test-results`, { ...pin, test }),
    sign: (pin: DeliveryPin, reason: string) => http.post<GateResult>(`${path}/acceptance`, { ...pin, reason }),
    async download(version: string) {
      const handoff = await http.get<FrozenHandoff>(`${path}/handoffs/${encodeURIComponent(version)}`);
      enrichHandoff(handoff);
      const file = new Blob([JSON.stringify(handoff, null, 2)], { type: 'application/json;charset=utf-8' });
      const a = document.createElement('a');
      a.href = URL.createObjectURL(file);
      a.download = `handoff-${docId}-${version}.json`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 1000);
    },
  };
}
