import { requestClient } from '#/api/request';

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
  default_branch: string;
  head_commit?: string;
  probe_mode: string;
  last_probed_at?: string;
}

export interface ReqSummary {
  id: string;
  workspace_id: string;
  key: string;
  title: string;
  status: string;
  current_stage: string;
  version: string;
  residual_count: number;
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
  body_md: string;
  rev: number;
  state: 'open' | 'clarified' | 'stale' | 'reopened';
  awaiting_reply: boolean;
  applied: boolean;
  latest_resolution_id?: string;
  resolved_against_hash?: string;
  current_hash: string;
  has_answer: boolean;
  updated_at: string;
}

export interface Resolution {
  id: string;
  entry_id: string;
  conclusion: string;
  evidence?: string;
  resolved_by: string;
  actor_role: string;
  action: 'resolved' | 'reopened' | 'ack_reply' | 'comment';
  resolved_at: string;
}

export interface Assumption {
  id: string;
  req_id: string;
  decision: string;
  trigger_cond?: string;
  cost_if_wrong: string;
  status: 'open' | 'accepted' | 'overridden' | 'rejected';
}

export interface DriftStatus {
  req_id: string;
  grounding_id: string;
  repo_id: string;
  base_commit: string;
  head_commit?: string;
  code_drift_id?: string;
  waived: boolean;
  drift_status: 'unprobed' | 'clean' | 'file' | 'symbol';
  drift_reason: string;
}

export interface GateIssue {
  severity: 'hard' | 'soft';
  type: string;
  target: string;
  desc: string;
}

export interface GateResult {
  req_id: string;
  stage: string;
  passed: boolean;
  missing: GateIssue[];
  warnings: GateIssue[];
}

export interface PATRecord {
  id: string;
  user_id: number;
  name: string;
  scopes: string[];
  last_used_at?: string;
  expires_at?: string;
  revoked_at?: string;
  created_at: string;
}

export interface ArtifactItem {
  id: string;
  req_id: string;
  kind: string;
  stage: string;
  title: string;
  status: string;
  owner_role: string;
  version: string;
  content_hash: string;
}

export interface BlockItem {
  id: string;
  artifact_id: string;
  anchor: string;
  content_md: string;
  content_hash: string;
  origin: 'ai' | 'human' | 'confirmed';
  rev: number;
  updated_by?: string;
}

export interface ImplTaskItem {
  id?: string;
  artifact_id?: string;
  req_id?: string;
  seq: number;
  title: string;
  slice_type: 'vertical' | 'horizontal';
  ac_refs: string[];
  cp_refs: string[];
  symbol_refs: string[];
  depends_on: string[];
  verify_cmd: string;
  freedom: 'free' | 'constrained';
  state?: string;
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

export const devhubApi = {
  // Workspaces & Repos
  listWorkspaces: () =>
    requestClient.get<{ items: Workspace[] }>('/devhub/workspaces'),
  createWorkspace: (name: string) =>
    requestClient.post<Workspace>('/devhub/workspaces', { name }),
  listRepos: (workspaceId?: string) =>
    requestClient.get<{ items: Repo[] }>('/devhub/repos', {
      params: workspaceId ? { workspace_id: workspaceId } : undefined,
    }),
  createRepo: (payload: {
    workspace_id: string;
    name: string;
    local_path: string;
    remote_url?: string;
    default_branch?: string;
    probe_mode?: string;
  }) => requestClient.post<Repo>('/devhub/repos', payload),

  // Drift
  getDriftStatus: (reqId: string) =>
    requestClient.get<{ items: DriftStatus[] }>(`/devhub/reqs/${reqId}/drift`),
  runDriftCheck: (reqId: string) =>
    requestClient.post<{ items: any[] }>(`/devhub/reqs/${reqId}/drift/check`),
  waiveFileDrift: (codeDriftId: string, reason: string) =>
    requestClient.post('/devhub/drift/waive', {
      code_drift_id: codeDriftId,
      reason,
    }),

  // Reqs & Clarify
  listReqs: (workspaceId?: string) =>
    requestClient.get<{ items: ReqSummary[] }>('/devhub/reqs', {
      params: workspaceId ? { workspace_id: workspaceId } : undefined,
    }),
  createReq: (payload: { workspace_id: string; key: string; title: string }) =>
    requestClient.post<ReqSummary>('/devhub/reqs', payload),
  getReq: (reqId: string) =>
    requestClient.get<ReqSummary>(`/devhub/reqs/${reqId}`),
  listEntries: (
    reqId: string,
    params?: { group_key?: string; severity?: string; state?: string },
  ) =>
    requestClient.get<{ items: EntryState[] }>(
      `/devhub/reqs/${reqId}/entries`,
      { params },
    ),
  listResolutions: (entryId: string) =>
    requestClient.get<{ items: Resolution[] }>(
      `/devhub/entries/${entryId}/resolutions`,
    ),
  resolveEntry: (
    entryId: string,
    payload: {
      action: 'resolved' | 'reopened' | 'ack_reply' | 'comment' | 'applied';
      conclusion?: string;
      evidence?: string;
      base_rev?: number;
      base_hash?: string;
      resolution_id?: string;
      note?: string;
    },
  ) => requestClient.post<any>(`/devhub/entries/${entryId}/resolve`, payload),
  listAssumptions: (reqId: string) =>
    requestClient.get<{ items: Assumption[] }>(
      `/devhub/reqs/${reqId}/assumptions`,
    ),
  updateAssumptionStatus: (id: string, status: Assumption['status']) =>
    requestClient.post(`/devhub/assumptions/${id}/status`, { status }),

  // Gate & Baseline & Artifacts (Iteration 1 + 2)
  batchUpsertClarify: (reqId: string, payload: Record<string, any>) =>
    requestClient.post(`/devhub/reqs/${reqId}/clarify/batch`, payload),
  listArtifacts: (reqId: string, kind?: string) =>
    requestClient.get<{ items: ArtifactItem[] }>('/devhub/artifacts', {
      params: { req_id: reqId, ...(kind ? { kind } : {}) },
    }),
  createArtifact: (payload: {
    req_id: string;
    kind: string;
    title: string;
    owner_role?: string;
  }) => requestClient.post<ArtifactItem>('/devhub/artifacts', payload),
  getArtifact: (artifactId: string) =>
    requestClient.get<{ artifact: ArtifactItem; blocks: BlockItem[] }>(
      `/devhub/artifacts/${artifactId}`,
    ),
  applyBlocks: (
    artifactId: string,
    patches: Array<{
      anchor: string;
      content_md: string;
      origin?: string;
      expect_rev: number;
    }>,
  ) =>
    requestClient.post<any>(`/devhub/artifacts/${artifactId}/blocks`, {
      patches,
    }),
  listDeps: (artifactId: string) =>
    requestClient.get<{ dependencies: any[]; stale: any[] }>(
      `/devhub/artifacts/${artifactId}/deps`,
    ),
  manageDep: (artifactId: string, toArtifactId: string) =>
    requestClient.post(`/devhub/artifacts/${artifactId}/deps`, {
      to_artifact_id: toArtifactId,
    }),
  listReviews: (artifactId: string) =>
    requestClient.get<{ reviews: any[]; comments: any[] }>(
      `/devhub/artifacts/${artifactId}/reviews`,
    ),
  submitReview: (
    artifactId: string,
    payload: {
      verdict: 'approve' | 'request_changes' | 'reject';
      summary: string;
      comments?: Array<{ anchor?: string; content: string }>;
    },
  ) => requestClient.post(`/devhub/artifacts/${artifactId}/reviews`, payload),
  listImplTasks: (reqId: string) =>
    requestClient.get<{
      tasks: ImplTaskItem[];
      uncovered_change_points: UncoveredCP[];
    }>(`/devhub/reqs/${reqId}/impl-tasks`),
  upsertImplTasks: (reqId: string, tasks: ImplTaskItem[]) =>
    requestClient.post(`/devhub/reqs/${reqId}/impl-tasks`, { tasks }),
  listChangeRequests: (reqId: string) =>
    requestClient.get<{ items: ChangeRequestItem[] }>(
      `/devhub/reqs/${reqId}/change-requests`,
    ),
  createChangeRequest: (reqId: string, reason: string) =>
    requestClient.post(`/devhub/reqs/${reqId}/change-requests`, { reason }),
  acceptChangeRequest: (crId: string) =>
    requestClient.post(`/devhub/change-requests/${crId}/accept`),
  materializeContextPack: (reqId: string, stage: string) =>
    requestClient.post(`/devhub/reqs/${reqId}/context-pack`, { stage }),
  checkGate: (reqId: string, stage = 's2_freeze') =>
    requestClient.get<GateResult>(`/devhub/reqs/${reqId}/gate`, {
      params: { stage },
    }),
  advanceStage: (reqId: string, stage: string, changelog?: string) =>
    requestClient.post<GateResult>(`/devhub/reqs/${reqId}/advance`, {
      stage,
      changelog,
    }),
  ensureReqSpec: (reqId: string) =>
    requestClient.post<{ id: string }>(`/devhub/reqs/${reqId}/req-spec`),
  exportArtifactMarkdown: (artifactId: string) =>
    requestClient.get<{ markdown: string }>(
      `/devhub/artifacts/${artifactId}/export`,
    ),
  exportArtifactHTML: (artifactId: string) =>
    requestClient.get<{ html: string }>(
      `/devhub/artifacts/${artifactId}/export-html`,
    ),
  listWorkItems: (reqId?: string) =>
    requestClient.get<{ items: any[] }>('/devhub/workitems', {
      params: reqId ? { req_id: reqId } : undefined,
    }),
  workItemAction: (payload: Record<string, any>) =>
    requestClient.post('/devhub/workitems/action', payload),
  getACCoverage: (reqId: string) =>
    requestClient.get<{ ac_coverage: any[]; code_reviews: any[] }>(
      `/devhub/reqs/${reqId}/coverage`,
    ),

  // PAT Tokens
  listMyTokens: () =>
    requestClient.get<{ items: PATRecord[] }>('/devhub/tokens'),
  createToken: (payload: {
    name: string;
    scopes: string[];
    expires_days?: number;
  }) =>
    requestClient.post<{ token: string; record: PATRecord }>(
      '/devhub/tokens',
      payload,
    ),
  revokeToken: (id: string) =>
    requestClient.post(`/devhub/tokens/${id}/revoke`),
};
