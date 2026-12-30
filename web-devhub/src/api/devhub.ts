import { http } from './client';

export interface UserInfo {
  id: number;
  username: string;
  nickname?: string;
  realName?: string;
  roles?: string[];
}

export interface Workspace {
  id: string;
  name: string;
  created_at: string;
}

export interface Repo {
  id: string;
  workspace_id: string;
  name: string;
  local_path: string;
  remote_url?: string;
  has_auth_token?: boolean;
  default_branch: string;
  head_commit?: string;
  probe_mode: string;
  sync_status?: string;
  sync_error?: string;
  last_synced_at?: string;
  last_probed_at?: string;
}

export interface GitRef {
  name: string;
  kind: 'branch' | 'tag';
  commit: string;
}

export interface LLMConfig {
  id?: string;
  name: string;
  base_url: string;
  api_key?: string;
  has_api_key?: boolean;
  model: string;
  enabled: boolean;
  updated_at?: string;
}

export interface AIAuditResult {
  ok: boolean;
  model: string;
  repo_name?: string;
  branch?: string;
  tool_calls?: string[];
  created_entries: number;
  created_assumptions: number;
  created_change_points: number;
  summary: string;
}

export type RiskLevel = 'light' | 'standard' | 'strict';

export const RISK_LEVELS = [
  { key: 'light' as const, label: '轻量', desc: '小改动 / 宽松核实' },
  { key: 'standard' as const, label: '标准', desc: '常规迭代需求' },
  { key: 'strict' as const, label: '高风险', desc: '核心链路 / 严格门禁' },
] as const;

export interface ReqSummary {
  id: string;
  workspace_id: string;
  key: string;
  title: string;
  status: string;
  current_stage: string;
  risk_level?: RiskLevel;
  version: string;
  residual_count: number;
  target_repo_id?: string;
  target_branch?: string;
  reaudit_hint?: '' | '建议复审' | '尚未核实';
  reaudit_reasons?: string[];
  updated_at: string;
}

export interface EntryState {
  entry_id: string;
  req_id: string;
  code: string;
  group_key: string;
  severity: 'blocking' | 'high' | 'medium' | 'low';
  title: string;
  kind: string;
  body_md?: string;
  source_ref?: string;
  rev: number;
  content_hash?: string;
  current_hash?: string;
  latest_action?: string;
  state: 'open' | 'clarified' | 'stale' | 'reopened' | 'dismissed';
  dismissed_reason?: string;
  awaiting_reply: boolean;
  applied: boolean;
  latest_res_id?: string;
  latest_resolution_id?: string;
}

export interface Resolution {
  id: string;
  entry_id: string;
  action: 'resolved' | 'reopened' | 'ack_reply' | 'comment' | 'applied' | 'dismissed';
  conclusion?: string;
  evidence?: string;
  base_rev: number;
  base_hash: string;
  created_by: number;
  created_at: string;
}

export interface ChangePoint {
  id: string;
  req_id: string;
  entry_id?: string;
  code: string;
  type: 'reuse' | 'modify' | 'conflict' | 'add' | string;
  req_text: string;
  current: string;
  target: string;
  gap: string;
  cost_if_wrong: string;
}

export interface AssetItem {
  rel_path: string;
  url: string;
  size: number;
  content_type?: string;
  is_image: boolean;
}

export interface ImportZipResult {
  markdown: string;
  md_filename: string;
  asset_count: number;
  assets: AssetItem[];
}

export interface Assumption {
  id: string;
  req_id: string;
  code: string;
  statement: string;
  impact: string;
  status: 'unverified' | 'confirmed' | 'rejected' | 'superseded';
}

export interface ArtifactItem {
  id: string;
  req_id: string;
  kind: string;
  title: string;
  owner_role: string;
  status: string;
  version: string;
  rev: number;
  content_hash: string;
  updated_at: string;
}

export interface BlockItem {
  id: string;
  artifact_id: string;
  anchor: string;
  content_md: string;
  origin: 'human' | 'ai' | 'confirmed';
  rev: number;
  content_hash: string;
  updated_at: string;
}

export interface ImplTaskItem {
  id?: string;
  req_id?: string;
  code: string;
  title: string;
  role: string;
  change_point_ids?: string[];
  depends_on?: string[];
  files_plan?: string[];
  verify_cmd?: string;
  executor_type?: string;
  status?: string;
}

export interface UncoveredCP {
  req_id: string;
  cp_id: string;
  cp_type: string;
  summary: string;
  cost_if_wrong: string;
}

export interface ChangeRequestItem {
  id: string;
  req_id: string;
  reason: string;
  status: 'open' | 'accepted' | 'dismissed';
  created_at: string;
}

export interface DriftStatus {
  req_id: string;
  repo_id: string;
  repo_name: string;
  baseline_commit: string;
  current_head: string;
  drift_status: string;
  severity: string;
  code_drift_id?: string;
}

export type VerificationStatus = 'open' | 'verified' | 'escalated' | 'not_applicable' | 'stale';

export interface VerificationItem {
  id: string;
  req_id: string;
  code: string;
  cp_id?: string;
  fact_needed: string;
  required_material?: string;
  owner_role: string;
  due_stage: string;
  impact?: string;
  status: VerificationStatus;
  result?: string;
  evidence?: string;
  linked_entry_id?: string;
  verified_by?: number | string;
  verified_at?: string;
  created_at: string;
  updated_at: string;
}

export type SourceCoverageKind = 'section' | 'attachment' | 'diagram' | 'table';
export type SourceCoverageStatus =
  | 'linked'
  | 'background'
  | 'duplicate'
  | 'excluded'
  | 'unreadable'
  | 'unchecked';

export interface SourceCoverageItem {
  id: string;
  req_id: string;
  source_key: string;
  source_kind: SourceCoverageKind;
  status: SourceCoverageStatus;
  cp_refs: string[];
  note?: string;
  updated_at: string;
}

export interface SourceCoverageSummary {
  total: number;
  linked: number;
  background: number;
  duplicate: number;
  excluded: number;
  unreadable: number;
  unchecked: number;
}

export type GateStatus = 'ready' | 'blocked' | 'pending_verification' | 'check_failed';

export interface GateSummary {
  ready_count: number;
  blocked_count: number;
  pending_verify_count: number;
  unchecked_source_count: number;
  failed_check_count: number;
  has_eval_targets: boolean;
}

export interface GateIssue {
  severity?: 'hard' | 'soft' | string;
  type?: string;
  target?: string;
  desc?: string;
  code?: string;
  detail?: string;
  count?: number;
}

export interface GateResult {
  req_id: string;
  stage: string;
  passed?: boolean;
  verdict?: 'pass' | 'fail';
  status?: GateStatus;
  summary?: GateSummary;
  missing: GateIssue[];
  warnings?: GateIssue[];
  gate_run_id?: string;
}

export interface TraceabilityEntryRef {
  id: string;
  code: string;
  title: string;
  state: string;
}

export interface TraceabilityVerificationRef {
  id: string;
  code: string;
  fact_needed: string;
  status: string;
  due_stage: string;
}

export interface TraceabilityTaskRef {
  id: string;
  code?: string;
  seq: number;
  title: string;
  state: string;
}

export interface TraceabilityRow {
  cp_id: string;
  cp_code: string;
  cp_type: string;
  req_text: string;
  linked_entries: TraceabilityEntryRef[];
  linked_verifications: TraceabilityVerificationRef[];
  ac_refs: string[];
  tasks: TraceabilityTaskRef[];
  status: 'ready' | 'blocked' | 'pending_verification' | 'reuse';
  blocker?: string;
}

export interface ReadinessResponse {
  req_id: string;
  risk_level?: RiskLevel;
  current_stage: string;
  gate: GateResult;
  source_coverage_summary: SourceCoverageSummary;
  traceability_rows: TraceabilityRow[];
}

export type ReauditTargetType =
  | 'entry'
  | 'verification'
  | 'source_coverage'
  | 'change_point'
  | 'acceptance'
  | 'assumption';

export type ReauditAction = 'keep' | 'revise' | 'dismiss' | 'review_needed' | 'add';

export type ReviewBatchStatus = 'draft' | 'partial' | 'merged' | 'archived';

export type ReviewMergeStatus = 'pending' | 'merged' | 'skipped' | 'conflict' | 'failed';

export interface ReauditBaseline {
  prd_hash: string;
  skill_version: string;
  code_commit: string;
  code_drift_files?: string[];
}

export interface ReviewBatch {
  id: string;
  req_id: string;
  req_version: string;
  trigger_reasons: string[];
  prd_hash: string;
  skill_version: string;
  code_commit: string;
  status: ReviewBatchStatus;
  summary?: any;
  unchecked_sources?: string[];
  created_by: number | string;
  actor_kind: string;
  reviewed_at: string;
  merged_at?: string;
  merged_by?: number | string;
}

export interface ReviewCandidate {
  id: string;
  batch_id: string;
  req_id: string;
  target_type: ReauditTargetType;
  action: ReauditAction;
  target_id?: string;
  target_code?: string;
  expect_rev: number;
  title: string;
  evidence?: string;
  reason?: string;
  before_snapshot?: any;
  after_payload?: any;
  owner_role: string;
  due_stage: string;
  impact_summary?: string;
  merge_status: ReviewMergeStatus;
  merged_target_id?: string;
  merge_message?: string;
}

export interface ReviewBatchStats {
  original_total: number;
  keep: number;
  revise: number;
  dismiss: number;
  review_needed: number;
  unchecked: number;
  new_by_type: Record<string, number>;
  new_total?: number;
}

export interface ReauditPreview {
  req_id: string;
  req_version: string;
  current_stage: string;
  frozen: boolean;
  baseline: ReauditBaseline;
  latest_batch?: ReviewBatch;
  trigger_reasons: string[];
  recommended_hint: string;
  existing_counts: Record<string, number>;
  batches: ReviewBatch[];
}

export interface ReviewBatchDetail {
  batch: ReviewBatch;
  candidates: ReviewCandidate[];
  stats: ReviewBatchStats;
}

export interface ReviewMergeItemResult {
  candidate_id: string;
  target_type: ReauditTargetType | string;
  action: ReauditAction | string;
  status: 'merged' | 'skipped' | 'conflict' | 'failed';
  target_id?: string;
  message?: string;
}

export interface ReviewMergeResponse {
  batch: ReviewBatch;
  candidates: ReviewCandidate[];
  results: ReviewMergeItemResult[];
  idempotent_replay?: boolean;
}

export interface PATRecord {
  id: string;
  user_id: number;
  name: string;
  scopes: string[];
  expires_at?: string;
  revoked_at?: string;
  last_used_at?: string;
  created_at: string;
}

export const STAGES = [
  { key: 's1_clarify', label: 'S1 澄清' },
  { key: 's2_freeze', label: 'S2 冻结' },
  { key: 's3_design', label: 'S3 设计' },
  { key: 's4_plan', label: 'S4 计划' },
  { key: 's5_impl_be', label: 'S5 后端实现' },
  { key: 's6_impl_fe', label: 'S6 前端实现' },
  { key: 's7_test', label: 'S7 测试' },
  { key: 's8_accept', label: 'S8 验收' },
] as const;

export const authApi = {
  login: (username: string, password: string) =>
    http.post<{ access_token: string; refresh_token: string }>(
      '/auth/login',
      { username, password },
      true,
    ),
  me: () => http.get<UserInfo>('/auth/current'),
};

export const devhubApi = {
  listWorkspaces: () => http.get<{ items: Workspace[] }>('/devhub/workspaces'),
  createWorkspace: (name: string) => http.post<Workspace>('/devhub/workspaces', { name }),
  listRepos: (workspaceId?: string) =>
    http.get<{ items: Repo[] }>('/devhub/repos', workspaceId ? { workspace_id: workspaceId } : undefined),
  createRepo: (payload: {
    workspace_id: string;
    name: string;
    local_path?: string;
    remote_url?: string;
    auth_token?: string;
    default_branch?: string;
    probe_mode?: string;
  }) => http.post<Repo>('/devhub/repos', payload),
  syncRepo: (repoId: string) => http.post<Repo>(`/devhub/repos/${repoId}/sync`),
  updateRepo: (
    repoId: string,
    payload: { name?: string; remote_url?: string; local_path?: string; auth_token?: string; default_branch?: string },
  ) => http.post<Repo>(`/devhub/repos/${repoId}/update`, payload),
  deleteRepo: (repoId: string) => http.post<{ deleted: boolean }>(`/devhub/repos/${repoId}/delete`),
  listRepoRefs: (repoId: string) => http.get<{ items: GitRef[] }>(`/devhub/repos/${repoId}/refs`),
  readRepoFile: (repoId: string, params: { ref?: string; path: string; start?: number; end?: number }) =>
    http.get<{
      repo_name: string;
      ref: string;
      path: string;
      start_line: number;
      end_line: number;
      total_lines: number;
      content: string;
    }>(`/devhub/repos/${repoId}/file`, params),
  getLLMConfig: () => http.get<LLMConfig>('/devhub/llm-config'),
  saveLLMConfig: (payload: LLMConfig) => http.post<LLMConfig>('/devhub/llm-config', payload),
  updateReq: (reqId: string, payload: string | { title: string; key?: string; risk_level?: RiskLevel }) =>
    http.post<ReqSummary>(
      `/devhub/reqs/${reqId}/update`,
      typeof payload === 'string' ? { title: payload } : payload,
    ),
  deleteReq: (reqId: string) => http.post<{ deleted: boolean }>(`/devhub/reqs/${reqId}/delete`),
  applyClarifications: (reqId: string, use_ai = false) =>
    http.post<{ ok: boolean; artifact_id: string; anchor: string; applied_count: number; used_ai: boolean }>(
      `/devhub/reqs/${reqId}/apply-clarifications`,
      { use_ai },
    ),
  updateReqTarget: (reqId: string, target_repo_id: string, target_branch: string) =>
    http.post<ReqSummary>(`/devhub/reqs/${reqId}/target`, { target_repo_id, target_branch }),
  runAIAudit: (reqId: string, payload?: { repo_id?: string; branch?: string; max_turns?: number }) =>
    http.post<AIAuditResult>(`/devhub/reqs/${reqId}/ai-audit`, payload || {}),

  getDriftStatus: (reqId: string) => http.get<{ items: DriftStatus[] }>(`/devhub/reqs/${reqId}/drift`),
  runDriftCheck: (reqId: string) => http.post<{ items: any[] }>(`/devhub/reqs/${reqId}/drift/check`),
  waiveFileDrift: (codeDriftId: string, reason: string) =>
    http.post('/devhub/drift/waive', { code_drift_id: codeDriftId, reason }),

  listReqs: (workspaceId?: string) =>
    http.get<{ items: ReqSummary[] }>('/devhub/reqs', workspaceId ? { workspace_id: workspaceId } : undefined),
  createReq: (payload: { workspace_id: string; key: string; title: string; risk_level?: RiskLevel }) =>
    http.post<ReqSummary>('/devhub/reqs', payload),
  getReq: (reqId: string) => http.get<ReqSummary>(`/devhub/reqs/${reqId}`),

  listEntries: (reqId: string, params?: { group_key?: string; severity?: string; state?: string }) =>
    http.get<{ items: EntryState[] }>(`/devhub/reqs/${reqId}/entries`, params),
  listResolutions: (entryId: string) =>
    http.get<{ items: Resolution[] }>(`/devhub/entries/${entryId}/resolutions`),
  resolveEntry: (
    entryId: string,
    payload: {
      action: 'resolved' | 'reopened' | 'ack_reply' | 'comment' | 'applied' | 'dismissed';
      conclusion?: string;
      evidence?: string;
      base_rev?: number;
      base_hash?: string;
      resolution_id?: string;
      note?: string;
    },
  ) => http.post<any>(`/devhub/entries/${entryId}/resolve`, payload),
  batchUpsertClarify: (reqId: string, payload: Record<string, any>) =>
    http.post(`/devhub/reqs/${reqId}/clarify/batch`, payload),
  listAssumptions: (reqId: string) => http.get<{ items: Assumption[] }>(`/devhub/reqs/${reqId}/assumptions`),
  listChangePoints: (reqId: string) => http.get<{ items: ChangePoint[] }>(`/devhub/reqs/${reqId}/change-points`),

  listReqAssets: (reqId: string) => http.get<{ items: AssetItem[] }>(`/devhub/reqs/${reqId}/assets-list`),
  uploadReqAssets: (reqId: string, entries: Array<{ file: File; relPath?: string }>) => {
    const fd = new FormData();
    for (const item of entries) {
      fd.append('files', item.file, item.file.name);
      fd.append('paths', item.relPath || '');
    }
    return http.upload<{ items: AssetItem[] }>(`/devhub/reqs/${reqId}/assets`, fd);
  },
  importReqZip: (reqId: string, file: File) => {
    const fd = new FormData();
    fd.append('file', file, file.name);
    return http.upload<ImportZipResult>(`/devhub/reqs/${reqId}/assets/import-zip`, fd);
  },
  importReqDoc: (reqId: string, file: File) => {
    const fd = new FormData();
    fd.append('file', file, file.name);
    return http.upload<ImportZipResult>(`/devhub/reqs/${reqId}/assets/import-doc`, fd);
  },
  updateAssumptionStatus: (id: string, status: Assumption['status']) =>
    http.post(`/devhub/assumptions/${id}/status`, { status }),

  listArtifacts: (reqId: string, kind?: string) =>
    http.get<{ items: ArtifactItem[] }>('/devhub/artifacts', { req_id: reqId, ...(kind ? { kind } : {}) }),
  createArtifact: (payload: { req_id: string; kind: string; title: string; owner_role?: string }) =>
    http.post<ArtifactItem>('/devhub/artifacts', payload),
  getArtifact: (artifactId: string) =>
    http.get<{ artifact: ArtifactItem; blocks: BlockItem[] }>(`/devhub/artifacts/${artifactId}`),
  applyBlocks: (
    artifactId: string,
    patches: Array<{ anchor: string; content_md: string; origin?: string; expect_rev: number }>,
  ) => http.post<any>(`/devhub/artifacts/${artifactId}/blocks`, { patches }),
  listDeps: (artifactId: string) =>
    http.get<{ dependencies: any[]; stale: any[] }>(`/devhub/artifacts/${artifactId}/deps`),
  manageDep: (artifactId: string, toArtifactId: string) =>
    http.post(`/devhub/artifacts/${artifactId}/deps`, { to_artifact_id: toArtifactId }),
  listReviews: (artifactId: string) =>
    http.get<{ reviews: any[]; comments: any[] }>(`/devhub/artifacts/${artifactId}/reviews`),
  submitReview: (
    artifactId: string,
    payload: {
      verdict: 'approve' | 'request_changes' | 'reject';
      summary: string;
      comments?: Array<{ anchor?: string; content: string }>;
    },
  ) => http.post(`/devhub/artifacts/${artifactId}/reviews`, payload),
  exportArtifactMarkdown: (artifactId: string) =>
    http.get<{ markdown: string }>(`/devhub/artifacts/${artifactId}/export`),
  exportArtifactHTML: (artifactId: string) =>
    http.get<{ html: string }>(`/devhub/artifacts/${artifactId}/export-html`),
  ensureReqSpec: (reqId: string) => http.post<{ id: string }>(`/devhub/reqs/${reqId}/req-spec`),

  listImplTasks: (reqId: string) =>
    http.get<{ tasks: ImplTaskItem[]; uncovered_change_points: UncoveredCP[] }>(
      `/devhub/reqs/${reqId}/impl-tasks`,
    ),
  upsertImplTasks: (reqId: string, tasks: ImplTaskItem[]) =>
    http.post(`/devhub/reqs/${reqId}/impl-tasks`, { tasks }),
  syncImplTasksToWorkItems: (reqId: string) =>
    http.post<{ ok: boolean; total_tasks: number; created_count: number; skipped_count: number }>(
      `/devhub/reqs/${reqId}/impl-tasks/sync-workitems`,
    ),
  listChangeRequests: (reqId: string) =>
    http.get<{ items: ChangeRequestItem[] }>(`/devhub/reqs/${reqId}/change-requests`),
  createChangeRequest: (reqId: string, reason: string) =>
    http.post(`/devhub/reqs/${reqId}/change-requests`, { reason }),
  acceptChangeRequest: (crId: string) => http.post(`/devhub/change-requests/${crId}/accept`),

  listVerifications: (
    reqId: string,
    params?: { status?: string; owner_role?: string; due_stage?: string },
  ) => http.get<{ items: VerificationItem[] }>(`/devhub/reqs/${reqId}/verifications`, params),
  batchUpsertVerifications: (reqId: string, items: Partial<VerificationItem>[]) =>
    http.post<{
      items?: VerificationItem[];
      ok_count?: number;
      failed_count?: number;
      results?: Array<{ error?: string; message?: string; ok?: boolean }>;
    }>(`/devhub/reqs/${reqId}/verifications/batch`, { items }),
  resolveVerification: (
    itemId: string,
    payload: {
      status: 'verified' | 'not_applicable' | 'stale' | 'open';
      result?: string;
      evidence?: string;
    },
  ) => http.post<VerificationItem>(`/devhub/verifications/${itemId}/resolve`, payload),
  escalateVerification: (
    itemId: string,
    payload: {
      group_key?: string;
      severity?: 'blocking' | 'high' | 'medium' | 'low';
      title?: string;
      body_md?: string;
    },
  ) =>
    http.post<{ verification: VerificationItem; entry: Partial<EntryState> & { id?: string } }>(
      `/devhub/verifications/${itemId}/escalate`,
      payload,
    ),

  listSourceCoverage: (reqId: string) =>
    http.get<{ items: SourceCoverageItem[] }>(`/devhub/reqs/${reqId}/source-coverage`),
  batchUpsertSourceCoverage: (reqId: string, items: Partial<SourceCoverageItem>[]) =>
    http.post<{
      items?: SourceCoverageItem[];
      ok_count?: number;
      failed_count?: number;
      results?: Array<{ error?: string; message?: string; ok?: boolean }>;
    }>(`/devhub/reqs/${reqId}/source-coverage/batch`, { items }),

  getReadiness: (reqId: string) => http.get<ReadinessResponse>(`/devhub/reqs/${reqId}/readiness`),

  previewReaudit: (reqId: string) =>
    http.get<ReauditPreview>(`/devhub/reqs/${reqId}/reaudit/preview`),
  listReviewBatches: (reqId: string) =>
    http.get<{ items: ReviewBatch[] }>(`/devhub/reqs/${reqId}/reaudit/batches`),
  getReviewBatch: (batchId: string) =>
    http.get<ReviewBatchDetail>(`/devhub/reaudit/batches/${batchId}`),
  saveReviewBatch: (reqId: string, payload: Record<string, any>) =>
    http.post<{
      batch: ReviewBatch;
      candidates: ReviewCandidate[];
      idempotent_replay?: boolean;
    }>(`/devhub/reqs/${reqId}/reaudit/batches`, payload),
  mergeReviewBatch: (
    batchId: string,
    payload: { candidate_ids: string[]; idempotency_key?: string },
  ) => http.post<ReviewMergeResponse>(`/devhub/reaudit/batches/${batchId}/merge`, payload),

  checkGate: (reqId: string, stage = 's2_freeze') =>
    http.get<GateResult>(`/devhub/reqs/${reqId}/gate`, { stage }),
  advanceStage: (reqId: string, stage: string, changelog?: string) =>
    http.post<GateResult>(`/devhub/reqs/${reqId}/advance`, { stage, changelog }),

  listWorkItems: (reqId?: string) =>
    http.get<{ items: any[] }>('/devhub/workitems', reqId ? { req_id: reqId } : undefined),
  workItemAction: (payload: Record<string, any>) => http.post('/devhub/workitems/action', payload),
  getACCoverage: (reqId: string) =>
    http.get<{ ac_coverage: any[]; code_reviews: any[] }>(`/devhub/reqs/${reqId}/coverage`),

  listMyTokens: () => http.get<{ items: PATRecord[] }>('/devhub/tokens'),
  createToken: (payload: { name: string; scopes: string[]; expires_days?: number }) =>
    http.post<{ token: string; record: PATRecord }>('/devhub/tokens', payload),
  revokeToken: (id: string) => http.post(`/devhub/tokens/${id}/revoke`),
};
