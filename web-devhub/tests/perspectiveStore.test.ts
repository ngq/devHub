import { createPinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, currentSession, setTokens } from '@/api/client';
import { perspectiveApi, type PerspectiveRecord } from '@/api/perspective';
import { usePerspectiveStore } from '@/stores/perspective';
import type { RoleSelection } from '@/perspectives';

const base: PerspectiveRecord = {
  selected_perspectives: [],
  primary_perspective: null,
  startup_mode: 'last',
  default_perspectives: [],
  default_primary: null,
  onboarding_completed: false,
  revision: 0,
};
const prefs: PerspectiveRecord = { ...base, revision: 2, onboarding_completed: true };
const dual: RoleSelection = { selected: ['backend', 'frontend'], primary: 'frontend' };
const current = { selected_perspectives: dual.selected, primary_perspective: dual.primary };
const setup = () => usePerspectiveStore(createPinia());
const tokenKey = 'devhub_access_token';
let original: string | null;
beforeEach(() => {
  original = localStorage.getItem(tokenKey);
  setTokens('session-a');
});
afterEach(() => {
  setTokens(original || '');
  if (original === null) localStorage.removeItem(tokenKey);
  vi.unstubAllGlobals();
});

describe('组合工作视角', () => {
  it('临时切换不改固定组合，刷新优先使用原固定主视角，取消固定后记住上次选择', async () => {
    const fixed: PerspectiveRecord = {
      ...prefs,
      startup_mode: 'fixed',
      default_perspectives: ['manager', 'product'],
      default_primary: 'product',
    };
    const read = vi.spyOn(perspectiveApi, 'get').mockResolvedValue(fixed);
    const update = vi.spyOn(perspectiveApi, 'update').mockResolvedValueOnce({ ...fixed, ...current, revision: 3 });
    const store = setup();
    await store.start(1, currentSession());
    expect(store.ordered).toEqual(['product', 'manager']);
    await store.apply(dual);
    await store.start(1, currentSession());
    expect(store.ordered).toEqual(['frontend', 'backend']);
    expect(store.settings.default_primary).toBe('product');
    expect(read).toHaveBeenCalledTimes(1);
    expect(update).toHaveBeenCalledWith(current, 2, expect.anything());
    const fresh = setup();
    read.mockResolvedValueOnce(store.committed!);
    await fresh.start(1, currentSession());
    expect(fresh.active).toBe('product');
    update.mockResolvedValueOnce({ ...prefs, ...current, revision: 4 });
    await fresh.apply(dual, 'last');
    expect(update).toHaveBeenLastCalledWith(
      { startup_mode: 'last', default_perspectives: [], default_primary: null },
      3,
      expect.anything(),
    );
    read.mockResolvedValueOnce(fresh.committed!);
    const again = setup();
    await again.start(1, currentSession());
    expect(again.ordered).toEqual(['frontend', 'backend']);
  });
  it('连续切换可以回到全部，同时保留在途的固定组合', async () => {
    vi.spyOn(perspectiveApi, 'get').mockResolvedValue(base);
    const { promise, resolve: finish } = Promise.withResolvers<PerspectiveRecord>();
    const fixed: PerspectiveRecord = {
      ...prefs,
      startup_mode: 'fixed',
      default_perspectives: dual.selected,
      default_primary: dual.primary,
    };
    const save = vi.spyOn(perspectiveApi, 'update').mockReturnValueOnce(promise).mockResolvedValueOnce(fixed);
    const store = setup();
    await store.start(1, currentSession());
    expect(store.onboard).toBe(true);
    const first = store.apply(dual, 'fixed');
    store.apply({ selected: ['qa'], primary: 'qa' });
    store.apply({ selected: [], primary: null });
    expect(save).toHaveBeenCalledTimes(1);
    finish({ ...fixed, ...current, revision: 1 });
    await first;
    expect(save).toHaveBeenLastCalledWith(
      { selected_perspectives: [], primary_perspective: null },
      1,
      expect.anything(),
    );
    expect(store.active).toBe('all');
    expect(store.onboard).toBe(false);
    expect(store.pending).toBe(false);
  });
  it.each(['reapply', 'adopt'])('切换主视角时发生跨设备冲突：%s', async (decision) => {
    const second: PerspectiveRecord = {
      ...prefs,
      ...current,
      startup_mode: 'fixed',
      default_perspectives: ['designer'],
      default_primary: 'designer',
      revision: 3,
    };
    vi.spyOn(perspectiveApi, 'get')
      .mockResolvedValueOnce({ ...prefs, ...current })
      .mockResolvedValueOnce(second);
    const save = vi
      .spyOn(perspectiveApi, 'update')
      .mockRejectedValueOnce(new ApiError('冲突', 409))
      .mockResolvedValueOnce({ ...second, revision: 4, primary_perspective: 'backend' });
    const store = setup();
    await store.start(1, currentSession());
    await store.apply({ ...dual, primary: 'backend' });
    expect(store.status).toBe('conflict');
    expect(store.active).toBe('backend');
    if (decision === 'adopt') {
      store.adopt();
      expect(store.active).toBe('designer');
      expect(save).toHaveBeenCalledTimes(1);
    } else {
      await store.retry();
      expect(save).toHaveBeenLastCalledWith({ ...current, primary_perspective: 'backend' }, 3, expect.anything());
      expect(store.active).toBe('backend');
    }
    expect(store.settings.default_perspectives).toEqual(['designer']);
    expect(store.status).toBe('ready');
  });
  it('读取失败仅暂用本页视角，读到完整版本并确认后才保存', async () => {
    vi.spyOn(perspectiveApi, 'get').mockRejectedValueOnce(new TypeError('offline')).mockResolvedValueOnce(prefs);
    const save = vi.spyOn(perspectiveApi, 'update').mockResolvedValue({ ...prefs, ...current, revision: 3 });
    const store = setup();
    await store.start(1, currentSession());
    expect(store.onboard).toBe(false);
    await store.apply(dual);
    await store.retry();
    expect(save).not.toHaveBeenCalled();
    expect(store.status).toBe('unsaved');
    await store.retry();
    expect(save).toHaveBeenCalledWith(current, 2, expect.anything());
  });
  it('响应丢失时重读，已保存组合不重复提交', async () => {
    vi.spyOn(perspectiveApi, 'get')
      .mockResolvedValueOnce(prefs)
      .mockResolvedValueOnce({ ...prefs, ...current, revision: 3 });
    const save = vi
      .spyOn(perspectiveApi, 'update')
      .mockRejectedValueOnce(new DOMException('Timeout', 'TimeoutError'));
    const store = setup();
    await store.start(1, currentSession());
    await store.apply(dual);
    expect(store.status).toBe('error');
    await store.retry();
    expect(save).toHaveBeenCalledTimes(1);
    expect(store.status).toBe('ready');
    expect(store.committed?.revision).toBe(3);
  });
  it('前一账号的在途写入和队列不能影响新账号', async () => {
    vi.spyOn(perspectiveApi, 'get').mockResolvedValueOnce(prefs).mockResolvedValueOnce(base);
    const { promise, resolve: finish } = Promise.withResolvers<PerspectiveRecord>();
    const save = vi.spyOn(perspectiveApi, 'update').mockReturnValueOnce(promise);
    const store = setup();
    await store.start(1, currentSession());
    const first = store.apply(dual);
    store.apply({ selected: ['manager'], primary: 'manager' });
    setTokens('session-b');
    expect(save.mock.calls[0][2].aborted).toBe(true);
    await store.start(2, currentSession());
    finish({ ...prefs, ...current, revision: 3 });
    await first;
    expect(store.active).toBe('all');
    expect(store.onboard).toBe(true);
    expect(save).toHaveBeenCalledTimes(1);
  });
  it('跨标签换号时旧页不能带新令牌提交旧组合', async () => {
    vi.spyOn(perspectiveApi, 'get').mockResolvedValue(prefs);
    const store = setup();
    await store.start(1, currentSession());
    const network = vi.fn();
    vi.stubGlobal('fetch', network);
    localStorage.setItem(tokenKey, 'other-tab');
    await store.apply(dual);
    expect(network).not.toHaveBeenCalled();
    expect(store.pending).toBe(false);
    expect(store.committed).toBeUndefined();
  });
});
