import { createPinia } from 'pinia';
import { DOMWrapper, enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils';
import { afterEach, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import { routeLocationKey } from 'vue-router';
import { http } from '@/api/client';
import { devhubApi, type ArtifactItem } from '@/api/devhub';
import type { DocBridge, DocDetail, DocRole } from '@/api/documents';
import DocAssistant from '@/components/docs/DocAssistant.vue';
import { roleIds, profiles, type Perspective, type Role } from '@/perspectives';
import { usePerspectiveStore } from '@/stores/perspective';
import ArtifactView from '@/views/ArtifactView.vue';
import WorkItemView from '@/views/WorkItemView.vue';

enableAutoUnmount(afterEach);

function context() {
  const pinia = createPinia();
  const store = usePerspectiveStore(pinia);
  return {
    global: {
      plugins: [pinia], stubs: { RouterLink: RouterLinkStub },
      provide: { [routeLocationKey as symbol]: { params: { reqId: 'refund' } } },
    },
    async switchTo(primary: Perspective, ...others: Role[]) {
      store.apply(primary === 'all' ? { selected: [], primary: null } : { selected: [...others, primary], primary });
      await nextTick();
    },
  };
}

it('工位推荐只筛选负责岗位，保留手动筛选和新建工位的实际角色', async () => {
  const { global, switchTo } = context();
  const list = vi.spyOn(devhubApi, 'listWorkItems').mockResolvedValue({ items: [
    { id: 'server', assignee_role: 'be', role: 'fe', title: '退款事务' },
    { id: 'page', role: 'fe', title: '退款弹窗', state: 'claimed' },
    { id: 'tests', assignee_role: 'qa', title: '退款回归', state: 'done' },
  ] });
  vi.spyOn(devhubApi, 'listRepos').mockResolvedValue({ items: [] });
  const action = vi.spyOn(devhubApi, 'workItemAction').mockResolvedValue({});
  const view = mount(WorkItemView, { global, attachTo: document.body });
  await flushPromises();
  const board = () => view.get('.flow-board').text();
  const recommendation = () => view.findAll('[role=group] button').find(b => b.text().includes('推荐'))!;
  await switchTo('backend');
  expect(board()).toContain('退款弹窗');
  await recommendation().trigger('click');
  expect(board()).toContain('退款事务');
  expect(board()).not.toContain('退款弹窗');
  await switchTo('frontend');
  expect(board()).not.toContain('退款弹窗');
  expect(recommendation().text()).toContain('前端');
  await switchTo('product', 'frontend', 'qa');
  expect(board()).not.toContain('退款弹窗');
  expect(view.get('[role=group] [aria-pressed=true]').text()).toBe('后端（be）');
  const suggestions = view.findAll('[role=group] button').filter(b => b.text().includes('推荐'));
  expect(suggestions.map(b => b.text())).toEqual(['前端（fe） · 推荐', '测试（qa） · 推荐']);
  await suggestions[0].trigger('click');
  expect(board()).toContain('退款弹窗');
  expect(board()).not.toContain('退款事务');
  await switchTo('qa');
  await recommendation().trigger('click');
  await switchTo('all');
  expect(board()).toContain('退款回归');
  expect(board()).not.toContain('退款弹窗');
  await view.get('[role=group] button').trigger('click');
  expect(board()).toContain('退款弹窗');
  expect(list).toHaveBeenCalledTimes(1);

  await switchTo('qa');
  await view.findAll('button').find(b => b.text() === '新建工位')!.trigger('click');
  await flushPromises();
  const dialog = new DOMWrapper(document.body).get('[role=dialog]');
  await dialog.get('#wi-name').setValue('退款确认');
  await dialog.get('#wi-role').setValue('fe');
  await switchTo('backend');
  expect(action).not.toHaveBeenCalled();
  await dialog.findAll('button').find(b => b.text() === '创建')!.trigger('click');
  expect(action).toHaveBeenCalledWith(expect.objectContaining({
    action: 'create', req_id: 'refund', slot_anchor: '退款确认', assignee_role: 'fe',
  }));
  await flushPromises();
});

it('空需求切换视角不会出现岗位归属、契约推荐或额外业务请求', async () => {
  const { global, switchTo } = context();
  const list = vi.spyOn(devhubApi, 'listWorkItems').mockResolvedValue({ items: [] });
  vi.spyOn(devhubApi, 'listRepos').mockResolvedValue({ items: [] });
  const artifacts = vi.spyOn(devhubApi, 'listArtifacts').mockResolvedValue({ items: [] });
  const post = vi.spyOn(http, 'post');
  const jobs = mount(WorkItemView, { global });
  const reader = mount(ArtifactView, { global });
  await flushPromises();
  for (const active of ['backend', 'frontend', 'qa'] as const) {
    await switchTo(active);
    expect(jobs.text()).toContain('暂无工位');
    expect(jobs.find('[aria-label="按负责岗位筛选工位"]').exists()).toBe(false);
    expect(reader.find('[aria-label="视角推荐产物"]').exists()).toBe(false);
  }
  expect(list).toHaveBeenCalledTimes(1);
  expect(artifacts).toHaveBeenCalledTimes(1);
  expect(post).not.toHaveBeenCalled();
});

it('仅推荐实际存在的契约，切换视角保留选中的同类型产物及评审草稿', async () => {
  const { global, switchTo } = context();
  const items = [
    { id: 'spec', title: '退款需求', kind: 'req_spec' },
    { id: 'api1', title: '申请接口', kind: 'api_contract' },
    { id: 'api2', title: '撤回接口', kind: 'api_contract' },
  ] as ArtifactItem[];
  vi.spyOn(devhubApi, 'listArtifacts').mockResolvedValue({ items });
  const open = vi.spyOn(devhubApi, 'getArtifact').mockImplementation(async id => ({
    artifact: items.find(a => a.id === id)!, blocks: [],
  }));
  vi.spyOn(devhubApi, 'listReviews').mockResolvedValue({ reviews: [], comments: [] });
  vi.spyOn(devhubApi, 'listDeps').mockResolvedValue({ dependencies: [], stale: [] });
  const view = mount(ArtifactView, { global });
  const reader = view.get<HTMLElement>('[aria-label="产物内容"]').element;
  // jsdom does not implement scrollTo.
  reader.scrollTo = (x?: number | ScrollToOptions, y?: number) => {
    if (typeof x === 'number') reader.scrollLeft = x;
    if (y !== undefined) reader.scrollTop = y;
  };
  await flushPromises();
  await switchTo('backend');
  const choices = view.get('[aria-label="视角推荐产物"]');
  expect(choices.text()).not.toContain('data_contract');
  expect(choices.text()).not.toContain('退款需求');
  expect(view.get('.artifact-reader h2').text()).toBe('退款需求');
  await choices.findAll('button').find(b => b.text().includes('撤回接口'))!.trigger('click');
  await flushPromises();
  const review = view.get('textarea');
  await review.setValue('撤回接口需校验权限');
  await switchTo('designer');
  expect(view.find('[aria-label="视角推荐产物"]').exists()).toBe(false);
  await switchTo('product');
  expect(view.get('[aria-label="视角推荐产物"]').text()).toContain('退款需求');
  await switchTo('qa', 'frontend', 'backend', 'product');
  const recommendations = view.get('[aria-label="视角推荐产物"]');
  expect(recommendations.findAll('button').map(b => b.text())).toEqual([
    expect.stringContaining('退款需求'), expect.stringContaining('申请接口'), expect.stringContaining('撤回接口'),
  ]);
  expect(recommendations.get('[aria-current=true]').text()).toContain('撤回接口');
  expect(view.get('.artifact-reader h2').text()).toBe('撤回接口');
  expect(view.get('textarea').element.value).toBe('撤回接口需校验权限');
  expect(open.mock.calls).toEqual([['spec'], ['api2']]);
});

function assistant(role: DocRole) {
  const { global, switchTo } = context();
  const doc = { id: 'draft', role, epoch: 2, rev: 7 } as DocDetail;
  const selection = { blockId: 'refund', from: 2, to: 6, text: '申请退款', epoch: 2 };
  const bridge = {
    flush: vi.fn().mockResolvedValue(doc), locate: vi.fn().mockReturnValue(true),
    insertMarkdown: vi.fn(), replace: vi.fn(),
  };
  const post = vi.spyOn(http, 'post').mockResolvedValue({ rev: 7, items: ['核对退款条件'] });
  const view = mount(DocAssistant, { global, props: { doc, selection, bridge: bridge as unknown as DocBridge } });
  return { view, switchTo, bridge, post };
}

it.each(['viewer', 'commenter'] as const)('任何视角都不为 %s 开放助手操作', async role => {
  const { view, switchTo, post, bridge } = assistant(role);
  for (const active of ['all', ...roleIds] as const) {
    await switchTo(active);
    expect(view.text()).toContain('需要文档编辑权限');
    expect(view.find('button, textarea').exists()).toBe(false);
  }
  expect(bridge.flush).not.toHaveBeenCalled();
  expect(post).not.toHaveBeenCalled();
});

it('主视角示例优先，其他视角的同模式示例可独立选用且不触发生成', async () => {
  const { view, switchTo, post, bridge } = assistant('editor');
  await switchTo('backend', 'frontend', 'qa');
  const tabs = view.get('[aria-label="示例视角"]');
  const examples = view.get('[aria-label="提问示例"]');
  const buttons = tabs.findAll('button');
  expect(buttons.map(b => b.text())).toEqual(['后端开发', '前端开发', '测试工程师']);
  expect(tabs.get('[aria-pressed=true]').text()).toBe('后端开发');
  expect(examples.text()).toContain(profiles.backend.ai[1].instruction);
  await view.get('input').setValue(false);
  await view.get('textarea').setValue('保留退款限制');
  await buttons[2].trigger('click');
  expect(examples.text()).toContain(profiles.qa.ai[1].instruction);
  expect(examples.text()).not.toContain(profiles.backend.ai[1].instruction);
  expect(view.get('.modes [aria-pressed=true]').text()).toBe('起草需求');
  expect(view.get('textarea').element.value).toBe('保留退款限制');
  expect(view.get('input').element.checked).toBe(false);
  await view.get('textarea').setValue('');
  await buttons[1].trigger('click');
  const prompt = profiles.frontend.ai[0].instruction;
  await examples.findAll('button').find(b => b.text().includes(prompt))!.trigger('click');
  await switchTo('backend', 'qa');
  expect(tabs.get('[aria-pressed=true]').text()).toBe('后端开发');
  expect(view.get('.modes [aria-pressed=true]').text()).toBe('质量检查');
  expect(view.get('textarea').element.value).toBe(prompt);
  expect(view.get('input').element.checked).toBe(false);
  expect(bridge.flush).not.toHaveBeenCalled();
  expect(post).not.toHaveBeenCalled();
});

it('示例仅在点击后填入，切换不覆盖模式、选文、输入或正在编辑的预览', async () => {
  const { view, switchTo, post, bridge } = assistant('editor');
  await view.findAll('button').find(b => b.text() === '润色文字')!.trigger('click');
  await switchTo('backend');
  expect(view.get('.modes button').text()).toBe('提取业务规则');
  expect(view.get('button[aria-pressed=true]').text()).toBe('润色文字');
  const input = view.get('textarea');
  expect(input.element.value).toBe('');
  await view.get('[aria-label="提问示例"] button').trigger('click');
  expect(input.element.value).toBe(profiles.backend.ai[0].instruction);
  await input.setValue('只检查重复提交的幂等规则');
  await switchTo('qa');
  expect(view.get<HTMLButtonElement>('[aria-label="提问示例"] button').element.disabled).toBe(true);
  expect(view.get('button[aria-pressed=true]').text()).toBe('提取业务规则');
  expect(view.get('textarea').element.value).toBe('只检查重复提交的幂等规则');
  expect(bridge.flush).not.toHaveBeenCalled();
  expect(post).not.toHaveBeenCalled();
  await view.get('.dh-btn--primary').trigger('click');
  await flushPromises();
  expect(post).toHaveBeenCalledWith('/devhub/docs/draft/assist', {
    action: 'rules', rev: 7, instruction: '只检查重复提交的幂等规则', selection: '申请退款',
  });
  await view.findAll('button').find(b => b.text() === '编辑')!.trigger('click');
  await view.get('textarea').setValue('仅首次提交退款');
  await switchTo('frontend', 'qa');
  expect(view.find('[aria-label="提问示例"]').exists()).toBe(false);
  expect(view.get('textarea').element.value).toBe('仅首次提交退款');
  await switchTo('all');
  expect(view.get('textarea').element.value).toBe('仅首次提交退款');
  expect(post).toHaveBeenCalledTimes(1);
  expect(bridge.insertMarkdown).not.toHaveBeenCalled();
  expect(bridge.replace).not.toHaveBeenCalled();
});

it('模型未配置时，切换不会重试、隐藏失败提示或重新勾选选文', async () => {
  const { view, switchTo, post } = assistant('owner');
  post.mockRejectedValue(new Error('尚未配置模型'));
  await view.get('input').setValue(false);
  await switchTo('frontend');
  await view.get('.dh-btn--primary').trigger('click');
  await flushPromises();
  await switchTo('product');
  expect(view.get('[role=alert]').text()).toContain('尚未配置模型');
  expect(view.get('input').element.checked).toBe(false);
  expect(post).toHaveBeenCalledTimes(1);
});
