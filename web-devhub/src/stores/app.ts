import { defineStore } from 'pinia';
import { authApi, devhubApi, type ReqSummary, type UserInfo, type Workspace } from '@/api/devhub';
import { clearTokens, currentSession, getToken } from '@/api/client';
import { usePerspectiveStore } from './perspective';

import { loadAppearance, type Appearance } from '@/appearance';
import { readSetting, writeSetting } from '@/settings';

function initialAppearance() {
  const appearance = loadAppearance();
  if (!readSetting('devhub_ui_style_v3')) writeSetting('devhub_ui_style_v3', appearance.uiStyle);
  Object.assign(document.documentElement.dataset, appearance);
  return appearance;
}

export const useAppStore = defineStore('app', {
  state: () => ({
    user: null as UserInfo | null,
    ...initialAppearance(),
    workspaces: [] as Workspace[],
    reqs: [] as ReqSummary[],
    activeWorkspaceId: readSetting('devhub_ws_id') || '',
    loadingContext: false,
    contextError: '',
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

    setAppearance(update: Partial<Appearance>) {
      Object.assign(this, update);
      Object.assign(document.documentElement.dataset, update);
      if (update.uiStyle) writeSetting('devhub_ui_style_v3', update.uiStyle);
      if (update.colorScheme) writeSetting('devhub_theme', update.colorScheme);
      if (update.density) writeSetting('devhub_density', update.density);
    },

    setActiveWorkspace(id: string) {
      this.activeWorkspaceId = id;
      writeSetting('devhub_ws_id', id);
    },

    getReqById(id: string): ReqSummary | undefined {
      return this.reqs.find((r) => r.id === id);
    },

    async bootstrap() {
      if (!getToken()) return;
      const auth = currentSession();
      const perspective = usePerspectiveStore();
      this.loadingContext = true;
      this.contextError = '';
      try {
        const [me, wsRes, reqRes] = await Promise.allSettled([
          authApi.me(),
          devhubApi.listWorkspaces(),
          devhubApi.listReqs(),
        ]);
        if (auth.aborted) return;
        if (me.status === 'fulfilled') {
          this.user = me.value;
          void perspective.start(me.value.id, auth);
        }
        if (wsRes.status === 'fulfilled') {
          this.workspaces = wsRes.value.items || [];
          if (!this.workspaces.some((w) => w.id === this.activeWorkspaceId)) {
            this.setActiveWorkspace(this.workspaces[0]?.id || '');
          }
        }
        if (reqRes.status === 'fulfilled') this.reqs = reqRes.value.items || [];
        const failure = [me, wsRes, reqRes].find((result) => result.status === 'rejected');
        if (failure) this.contextError = failure.reason?.message || '工作区数据加载失败';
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
