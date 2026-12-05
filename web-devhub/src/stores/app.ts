import { defineStore } from 'pinia';
import { authApi, devhubApi, type ReqSummary, type UserInfo, type Workspace } from '@/api/devhub';
import { clearTokens, getToken } from '@/api/client';

export type ColorScheme = 'system' | 'light' | 'dark';
export type UiStyle = 'mono' | 'modern';

function applyThemeAttrs(style: UiStyle, scheme: ColorScheme) {
  document.documentElement.setAttribute('data-ui-style', style);
  document.documentElement.setAttribute('data-color-scheme', scheme);
}

const initStyle = (localStorage.getItem('devhub_ui_style_v2') as UiStyle) || 'modern';
const initScheme = (localStorage.getItem('devhub_theme') as ColorScheme) || 'system';
applyThemeAttrs(initStyle, initScheme);

export const useAppStore = defineStore('app', {
  state: () => ({
    user: null as UserInfo | null,
    uiStyle: initStyle as UiStyle,
    colorScheme: initScheme as ColorScheme,
    workspaces: [] as Workspace[],
    reqs: [] as ReqSummary[],
    activeWorkspaceId: localStorage.getItem('devhub_ws_id') || '',
    loadingContext: false,
    toast: '',
    toastTone: 'ok' as 'ok' | 'danger',
  }),

  actions: {
    notify(msg: string, tone: 'ok' | 'danger' = 'ok') {
      this.toast = msg;
      this.toastTone = tone;
      setTimeout(() => {
        if (this.toast === msg) this.toast = '';
      }, 3200);
    },

    setUiStyle(style: UiStyle) {
      this.uiStyle = style;
      localStorage.setItem('devhub_ui_style_v2', this.uiStyle);
      applyThemeAttrs(this.uiStyle, this.colorScheme);
    },

    toggleUiStyle() {
      this.setUiStyle(this.uiStyle === 'mono' ? 'modern' : 'mono');
      this.notify(
        this.uiStyle === 'mono'
          ? '已切换为 A · spec-clarify 极简黑白风'
          : '已切换为 B · Linear / 飞书现代协作风',
      );
    },

    cycleColorScheme() {
      const order: ColorScheme[] = ['system', 'light', 'dark'];
      this.colorScheme = order[(order.indexOf(this.colorScheme) + 1) % order.length];
      localStorage.setItem('devhub_theme', this.colorScheme);
      applyThemeAttrs(this.uiStyle, this.colorScheme);
    },

    setActiveWorkspace(id: string) {
      this.activeWorkspaceId = id;
      localStorage.setItem('devhub_ws_id', id);
    },

    getReqById(id: string): ReqSummary | undefined {
      return this.reqs.find((r) => r.id === id);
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
      } finally {
        this.loadingContext = false;
      }
    },

    async refreshReqs() {
      const res = await devhubApi.listReqs();
      this.reqs = res.items || [];
    },

    logout() {
      clearTokens();
      this.user = null;
      window.location.href = '/login';
    },
  },
});
