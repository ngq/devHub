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

  // Gate & Baseline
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
