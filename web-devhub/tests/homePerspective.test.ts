import { enableAutoUnmount, mount } from '@vue/test-utils';
import { createPinia } from 'pinia';
import { afterEach, beforeEach, expect, it } from 'vitest';
import { nextTick } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';
import type { ReqSummary } from '@/api/devhub';
import appRouter from '@/router';
import { useAppStore } from '@/stores/app';
import { usePerspectiveStore } from '@/stores/perspective';
import HomeView from '@/views/HomeView.vue';

enableAutoUnmount(afterEach);
beforeEach(() => {
  const style = localStorage.getItem('devhub_ui_style_v3');
  const root = document.documentElement;
  const attributes = ['data-ui-style', 'data-density', 'data-color-scheme'].map(
    (name) => [name, root.getAttribute(name)] as const,
  );
  return () => {
    if (style === null) localStorage.removeItem('devhub_ui_style_v3');
    for (const [name, value] of attributes) {
      if (value === null) root.removeAttribute(name);
      else root.setAttribute(name, value);
    }
  };
});

function req(id: string, current_stage: string, extra: Partial<ReqSummary> = {}): ReqSummary {
  return {
    id,
    key: `REQ-${id}`,
    title: `退款${id}`,
    workspace_id: 'shop',
    current_stage,
    status: 'confirmed',
    residual_count: 0,
    version: 'v1',
    updated_at: '',
    ...extra,
  };
}

async function openHome(reqs: ReqSummary[]) {
  const router = createRouter({ history: createMemoryHistory(), routes: appRouter.options.routes });
  await router.push('/?source=search');
  const pinia = createPinia();
  const app = useAppStore(pinia);
  app.workspaces = [
    { id: 'shop', name: '商城', created_at: '' },
    { id: 'wallet', name: '钱包', created_at: '' },
  ];
  app.activeWorkspaceId = 'shop';
  app.reqs = reqs;
  const perspective = usePerspectiveStore(pinia);
  const view = mount(HomeView, { global: { plugins: [pinia, router] } });
  const titles = () => view.findAll('article a.title').map((link) => link.text());
  return { view, perspective, app, router, titles };
}

it('同一条需求随视角改变标题和快捷入口，但保留阶段操作、复审深链及当前地址', async () => {
  const { view, perspective, router } = await openHome([req('12', 's4_plan', { reaudit_hint: '建议复审' })]);
  await view.get('[aria-label="REQ-12 更多操作"]').trigger('click');
  for (const [active, landing, shortcuts] of [
    ['product', 'prd', ['clarify']],
    ['designer', 'artifacts', ['artifacts', 'prd']],
    ['architect', 'artifacts', ['artifacts', 'drift']],
    ['backend', 'workitems', ['workitems', 'artifacts']],
    ['frontend', 'workitems', ['workitems', 'artifacts', 'prd']],
    ['qa', 'drift', ['drift', 'artifacts', 'workitems']],
    ['manager', 'plan', ['workitems', 'drift']],
    ['all', 'prd', []],
  ] as const) {
    perspective.apply(
      active === 'all' ? { selected: [], primary: null } : { selected: [active], primary: active },
    );
    await nextTick();
    expect(view.get('article .title').attributes('href')).toBe(`/reqs/12/${landing}`);
    expect(view.findAll('article .req-shortcuts a').map((link) => link.attributes('href'))).toEqual(
      shortcuts.map((path) => `/reqs/12/${path}`),
    );
    expect(view.get('article .next').attributes('href')).toBe('/reqs/12/plan');
    expect(view.get('a[href="/reqs/12/clarify?tab=reaudit"]').text()).toBe('建议复审');
    expect(view.get('article .extra').text()).toContain('改名');
    expect(router.currentRoute.value.fullPath).toBe('/?source=search');
  }
});

it('先按工作区、搜索和手动条件过滤，再稳定排序；仅看关注阶段始终可见、可单独清除', async () => {
  const { view, perspective, titles } = await openHome([
    req('1', 's7_test', { residual_count: 1 }),
    req('2', 's5_impl_be', { residual_count: 1 }),
    req('3', 's5_impl_be', { residual_count: 1, workspace_id: 'wallet' }),
    req('4', 's5_impl_be', { residual_count: 1, title: '充值' }),
    req('5', 's5_impl_be'),
    req('6', 's5_impl_be', { residual_count: 1 }),
  ]);
  await view.get('input[type=search]').setValue(' 退款 ');
  await view.get('.switches button:nth-child(2)').trigger('click');
  perspective.apply({ selected: ['backend'], primary: 'backend' });
  await nextTick();
  expect(titles()).toEqual(['退款2', '退款6', '退款1']);
  await view.get('.focus-filter').trigger('click');
  expect(titles()).toEqual(['退款2', '退款6']);
  perspective.apply({ selected: ['qa'], primary: 'qa' });
  await nextTick();
  expect(titles()).toEqual(['退款2', '退款6']);
  expect(view.get('.focus-filter').text()).toContain('S5');
  await view.get('select[aria-label="按阶段筛选需求"]').setValue('s7_test');
  expect(view.text()).toContain('没有符合条件的需求');
  perspective.apply({ selected: [], primary: null });
  await nextTick();
  await view.get('.focus-filter').trigger('click');
  expect(titles()).toEqual(['退款1']);
  await view.get('select[aria-label="按阶段筛选需求"]').setValue('');
  expect(titles()).toEqual(['退款1', '退款2', '退款6']);
});

it('搜索结果按主视角优先而非勾选顺序排序，关注阶段和快捷入口取并集', async () => {
  const { view, perspective, titles } = await openHome([
    req('1', 's3_design'),
    req('2', 's5_impl_be'),
    req('3', 's7_test'),
    req('4', 's8_accept'),
  ]);
  await view.get('input[type=search]').setValue('退款');
  perspective.apply({ selected: ['backend', 'qa'], primary: 'qa' });
  await nextTick();
  expect(titles()).toEqual(['退款3', '退款4', '退款2', '退款1']);
  expect(view.get('article .title').attributes('href')).toBe('/reqs/3/drift');
  await view.get('.focus-filter').trigger('click');
  expect(titles()).toEqual(['退款3', '退款4', '退款2']);
  perspective.apply({ selected: ['backend', 'qa'], primary: 'backend' });
  await nextTick();
  expect(titles()).toEqual(['退款2', '退款3', '退款4']);
  expect(view.get('article .title').attributes('href')).toBe('/reqs/2/workitems');
});

it('阶段统计跟随工作区范围；过滤为空可清除，空工作区和加载失败不展示错误的需求入口', async () => {
  const { view, perspective, app, titles } = await openHome([
    req('1', 's1_clarify'),
    req('2', 's1_clarify', { workspace_id: 'wallet' }),
  ]);
  perspective.apply({ selected: ['manager'], primary: 'manager' });
  await nextTick();
  expect(view.get('[aria-label="工作区各阶段需求数"]').text()).toContain('S1 澄清 1');
  await view.get('.scope input').setValue(true);
  expect(view.get('[aria-label="工作区各阶段需求数"]').text()).toContain('S1 澄清 2');
  await view.get('.focus-filter').trigger('click');
  expect(view.get('[role=status]').text()).toContain('没有符合条件的需求');
  await view.get('[role=status] button').trigger('click');
  expect(titles()).toEqual(['退款1', '退款2']);
  app.reqs = [];
  await nextTick();
  expect(view.text()).toContain('还没有需求');
  expect(view.findAll('a[href^="/reqs/"]:not([href="/reqs/new"])')).toHaveLength(0);
  app.contextError = '需求加载失败';
  await nextTick();
  expect(view.get('[role=alert]').text()).toContain('需求加载失败');
  expect(view.text()).not.toContain('还没有需求');
});
