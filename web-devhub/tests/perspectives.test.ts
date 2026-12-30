import { afterEach, expect, it, vi } from 'vitest';
import { createPinia } from 'pinia';
import { mount, enableAutoUnmount, flushPromises } from '@vue/test-utils';
import { createMemoryHistory, createRouter } from 'vue-router';
import contract from '../../backend/internal/module/iam/testdata/perspectives.json';
import { currentSession } from '@/api/client';
import { perspectiveApi, type PerspectiveRecord } from '@/api/perspective';
import { usePerspectiveStore } from '@/stores/perspective';
import { useAppStore } from '@/stores/app';
import { combinedProfile, groupNavigation, moduleLabels, roleIds, profiles, type ModuleKey } from '@/perspectives';
import PerspectiveSwitcher from '@/components/PerspectiveSwitcher.vue';
import AppSidebar from '@/components/AppSidebar.vue';
import PerspectiveOnboarding from '@/components/PerspectiveOnboarding.vue';
import appRouter from '@/router';

enableAutoUnmount(afterEach);
const base: PerspectiveRecord = {
  revision: 0,
  selected_perspectives: [],
  primary_perspective: null,
  startup_mode: 'last',
  default_perspectives: [],
  default_primary: null,
  onboarding_completed: false,
};

it('八种工作视角与服务端一致，十个模块都能到达，收起的当前页仍可见', () => {
  expect(roleIds).toEqual(contract);
  const keys = Object.keys(moduleLabels) as ModuleKey[];
  const modules = keys.map((name) => ({ name }));
  for (const id of ['all', ...roleIds] as const) {
    const profile = profiles[id];
    const { visible, more } = groupNavigation(modules, profile, null);
    expect([...visible, ...more].map((m) => m.name).sort()).toEqual([...keys].sort());
    expect(more.map((m) => m.name).sort()).toEqual([...profile.more].sort());
    expect(visible.slice(0, profile.primary.length).map((m) => m.name)).toEqual(profile.primary);
    for (const name of profile.more) {
      const current = groupNavigation(modules, profile, name);
      expect(current.visible.some((m) => m.name === name)).toBe(true);
      expect(current.more.some((m) => m.name === name)).toBe(false);
    }
    for (const key of profile.shortcuts) expect(appRouter.hasRoute(key)).toBe(true);
    expect(visible.some((item) => item.name === profile.landing)).toBe(true);
  }
});

it('正在浏览的实施切片不消失，最近需求入口改变但复审深链和门禁保留', async () => {
  const pinia = createPinia();
  const store = usePerspectiveStore(pinia);
  const app = useAppStore(pinia);
  app.activeWorkspaceId = 'ws';
  app.reqs = [
    {
      id: 'r',
      workspace_id: 'ws',
      key: 'R',
      current_stage: 's4_plan',
      version: 'v1.0',
      reaudit_hint: '建议复审',
      residual_count: 0,
      status: 'confirmed',
      title: '审批',
      updated_at: '',
    },
  ];
  const router = createRouter({ history: createMemoryHistory(), routes: appRouter.options.routes });
  await router.push('/reqs/r/plan?src=review');
  const wrapper = mount(AppSidebar, { props: { mobile: true }, global: { plugins: [router, pinia] } });
  store.apply({ selected: ['designer'], primary: 'designer' });
  await flushPromises();
  expect(wrapper.get('.recent-req-link').attributes('href')).toBe('/reqs/r/artifacts');
  expect(wrapper.get('[aria-label="需求阶段"] .is-active').attributes('href')).toBe('/reqs/r/plan');
  expect(wrapper.get('a[href*="tab=reaudit"]').text()).toContain('建议复审');
  expect(wrapper.get('[title="门禁检查与推进"]').isVisible()).toBe(true);
  await wrapper.get('button[title="更多功能"]').trigger('click');
  expect(wrapper.get('a[href="/reqs/r/workitems"]').text()).toContain('工位看板');
  expect(router.currentRoute.value.fullPath).toBe('/reqs/r/plan?src=review');
});

it.each([true, false])('首次引导可跳过，也可同时启用多岗位并固定启动组合：跳过=%s', async (skip) => {
  const pinia = createPinia();
  const store = usePerspectiveStore(pinia);
  vi.spyOn(perspectiveApi, 'get').mockResolvedValue(base);
  const save = vi
    .spyOn(perspectiveApi, 'update')
    .mockImplementation(async (patch) => ({ ...base, ...patch, revision: 1 }));
  const view = mount(PerspectiveOnboarding, { global: { plugins: [pinia] } });
  expect(view.text()).toBe('');
  await store.start(7, currentSession());
  expect(view.text()).toContain('不改变权限');
  if (!skip) {
    await view.get('input[value=product]').setValue(true);
    await view.get('input[value=qa]').setValue(true);
    await view.get('select').setValue('qa');
    await view.get('.controls input').setValue(true);
  }
  await view
    .findAll('button')
    .find((b) => b.text() === (skip ? '跳过' : '开始使用'))!
    .trigger('click');
  await flushPromises();
  expect(save).toHaveBeenCalledTimes(1);
  expect(view.text()).toBe('');
  expect(store.settings.default_primary).toBe(skip ? null : 'qa');
  expect(store.active).toBe(skip ? 'all' : 'qa');
  expect(store.settings.default_perspectives).toEqual(skip ? [] : ['product', 'qa']);
  expect(store.ordered).toEqual(skip ? [] : ['qa', 'product']);
});

it('七个岗位的每种组合都合并常用区、去重，只有全部收起的模块才进入更多', () => {
  const links = (Object.keys(moduleLabels) as ModuleKey[]).map((name) => ({ name }));
  for (let mask = 1; mask < 2 ** roleIds.length; mask++) {
    const roles = roleIds.filter((_, i) => mask & (1 << i));
    const p = combinedProfile(roles);
    const { visible, more } = groupNavigation(links, p, null);
    expect(more).toEqual(links.filter((link) => roles.every((id) => profiles[id].more.includes(link.name))));
    expect(visible.map((link) => link.name).slice(0, profiles[roles[0]].primary.length)).toEqual(
      profiles[roles[0]].primary,
    );
    expect(new Set([...visible, ...more].map((link) => link.name)).size).toBe(links.length);
    expect(visible.length + more.length).toBe(links.length);
    expect(p.shortcuts).toEqual([...new Set(roles.flatMap((id) => profiles[id].shortcuts))]);
  }
});

it('勾选后不立即生效，取消无写入，移除主岗位选择剩余第一项，取消最后岗位回到全部', async () => {
  const pinia = createPinia();
  const store = usePerspectiveStore(pinia);
  vi.spyOn(perspectiveApi, 'get').mockResolvedValue(base);
  const save = vi
    .spyOn(perspectiveApi, 'update')
    .mockImplementation(async (patch, rev) => ({
      ...base,
      ...patch,
      onboarding_completed: true,
      revision: rev + 1,
    }));
  await store.start(7, currentSession());
  const view = mount(PerspectiveSwitcher, {
    attachTo: document.body,
    global: {
      plugins: [pinia],
      stubs: { UiDialog: { props: ['open'], template: '<section v-if="open"><slot /></section>' } },
    },
  });
  await view.get('.switch').trigger('click');
  await view.get('input[value=product]').setValue(true);
  expect(store.active).toBe('all');
  await view.get('.bottom .ml-auto').trigger('click');
  expect(save).not.toHaveBeenCalled();
  await view.get('.switch').trigger('click');
  expect(view.get('.all').attributes('aria-pressed')).toBe('true');
  for (const id of ['backend', 'product', 'qa']) await view.get(`input[value=${id}]`).setValue(true);
  expect(view.get('select[aria-label=主视角]').element.value).toBe('backend');
  await view.get('select[aria-label=主视角]').setValue('product');
  await view.get('input[value=product]').setValue(false);
  expect(view.get('select[aria-label=主视角]').element.value).toBe('backend');
  await view.get('.bottom .dh-btn--primary').trigger('click');
  await flushPromises();
  expect(store.ordered).toEqual(['backend', 'qa']);
  expect(view.get('.switch').text()).toContain('+1');
  await view.get('.switch').trigger('click');
  await view.get('input[value=backend]').setValue(false);
  await view.get('input[value=qa]').setValue(false);
  expect(view.get('.all').attributes('aria-pressed')).toBe('true');
  await view.get('.bottom .dh-btn--primary').trigger('click');
  await flushPromises();
  expect(store.active).toBe('all');
  expect(save).toHaveBeenCalledTimes(2);
});
