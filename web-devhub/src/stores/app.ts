import { reactive } from 'vue';
import { authApi, devhubApi, type ReqSummary, type UserInfo, type Workspace } from '@/api/devhub';
import { clearTokens, getToken } from '@/api/client';

export type ThemeMode = 'system' | 'light' | 'dark';

const savedTheme = (localStorage.getItem('devhub_theme') as ThemeMode) || 'system';
document.documentElement.setAttribute('data-color-scheme', savedTheme);

export const appStore = reactive({
  user: null as UserInfo | null,
  theme: savedTheme as ThemeMode,
  workspaces: [] as Workspace[],
  reqs: [] as ReqSummary[],
  activeWorkspaceId: localStorage.getItem('devhub_ws_id') || '',
  activeReqId: localStorage.getItem('devhub_req_id') || '',
  loadingContext: false,
  toast: '' as string,
  toastTone: 'ok' as 'ok' | 'danger',

  notify(msg: string, tone: 'ok' | 'danger' = 'ok') {
    this.toast = msg;
    this.toastTone = tone;
    setTimeout(() => {
      if (this.toast === msg) this.toast = '';
    }, 3200);
  },

  cycleTheme() {
    const order: ThemeMode[] = ['system', 'light', 'dark'];
    const next = order[(order.indexOf(this.theme) + 1) % order.length];
    this.theme = next;
    localStorage.setItem('devhub_theme', next);
    document.documentElement.setAttribute('data-color-scheme', next);
  },

  setActiveWorkspace(id: string) {
    this.activeWorkspaceId = id;
    localStorage.setItem('devhub_ws_id', id);
  },

  setActiveReq(id: string) {
    this.activeReqId = id;
    localStorage.setItem('devhub_req_id', id);
  },

  get activeReq(): ReqSummary | undefined {
    return this.reqs.find((r) => r.id === this.activeReqId) || this.reqs[0];
  },

  async bootstrap() {
    if (!getToken()) return;
    this.loadingContext = true;
    try {
      const [me, wsRes, reqRes] = await Promise.all([
        authApi.me().catch(() => null),
        devhubApi.listWorkspaces().catch(() => ({ items: [] })),
        devhubApi.listReqs().catch(() => ({ items: [] })),
      ]);
      this.user = me;
      this.workspaces = wsRes.items || [];
      this.reqs = reqRes.items || [];
      if (!this.activeWorkspaceId && this.workspaces.length) {
        this.setActiveWorkspace(this.workspaces[0].id);
      }
      if (
        (!this.activeReqId || !this.reqs.some((r) => r.id === this.activeReqId)) &&
        this.reqs.length
      ) {
        this.setActiveReq(this.reqs[0].id);
      }
    } finally {
      this.loadingContext = false;
    }
  },

  async refreshReqs() {
    const res = await devhubApi.listReqs();
    this.reqs = res.items || [];
    if (
      (!this.activeReqId || !this.reqs.some((r) => r.id === this.activeReqId)) &&
      this.reqs.length
    ) {
      this.setActiveReq(this.reqs[0].id);
    }
  },

  logout() {
    clearTokens();
    this.user = null;
    window.location.href = '/login';
  },
});
