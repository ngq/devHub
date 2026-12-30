import { createPinia } from 'pinia';
import { mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import { useAppStore } from '@/stores/app';
import { loadAppearance } from '@/appearance';
import { writeSetting } from '@/settings';
import AppearanceButton from '@/components/AppearanceButton.vue';

const keys = ['devhub_ui_style_v2', 'devhub_ui_style_v3', 'devhub_theme', 'devhub_density'];
const restore: Array<() => void> = [];
beforeEach(() => {
  for (const key of keys) {
    const old = localStorage.getItem(key);
    localStorage.removeItem(key);
    restore.push(() => (old === null ? localStorage.removeItem(key) : localStorage.setItem(key, old)));
  }
  for (const key of ['uiStyle', 'colorScheme', 'density']) {
    const prev = document.documentElement.dataset[key];
    restore.push(() => {
      if (prev === undefined) delete document.documentElement.dataset[key];
      else document.documentElement.dataset[key] = prev;
    });
  }
});
afterEach(() => {
  vi.unstubAllGlobals();
  for (const key of keys) writeSetting(key, null);
  while (restore.length) restore.pop()!();
});

describe('外观偏好', () => {
  it.each([
    ['modern', 'graphite'],
    ['mono', 'mono'],
  ])('升级保留旧偏好 %s，但不覆盖后续选择', (old, expected) => {
    localStorage.setItem(keys[0], old);
    localStorage.setItem(keys[2], 'dark');
    const app = useAppStore(createPinia());
    expect(app.uiStyle).toBe(expected);
    expect(app.colorScheme).toBe('dark');
    expect(localStorage.getItem(keys[1])).toBe(expected);
    app.setAppearance({ uiStyle: 'ocean' });
    expect(localStorage.getItem(keys[0])).toBe(old);
    expect(useAppStore(createPinia()).uiStyle).toBe('ocean');
  });
  it('首次使用默认跟随系统，重新加载后保留配色和密度', () => {
    const app = useAppStore(createPinia());
    expect(app.uiStyle).toBe('graphite');
    expect(app.colorScheme).toBe('system');
    app.setAppearance({uiStyle:'forest', density:'compact'});
    const fresh = useAppStore(createPinia());
    expect(fresh.uiStyle).toBe('forest');
    expect(fresh.density).toBe('compact');
    expect(fresh.colorScheme).toBe('system');
  });
  it('配置不合法时保持可读的确定默认值', () => {
    for (const key of keys) localStorage.setItem(key, 'unavailable');
    expect(loadAppearance()).toEqual({ uiStyle: 'graphite', colorScheme: 'system', density: 'standard' });
  });
  it('浏览器拒绝持久化时仍能即时切换', () => {
    vi.stubGlobal('localStorage', {
      getItem() {
        throw new DOMException('unavailable', 'SecurityError');
      },
      setItem() {
        throw new DOMException('unavailable', 'SecurityError');
      },
    });
    const app = useAppStore(createPinia());
    app.setAppearance({ uiStyle: 'forest', density: 'compact' });
    expect(document.documentElement.dataset).toMatchObject({
      uiStyle: 'forest',
      colorScheme: 'system',
      density: 'compact',
    });
  });
  it('从设置面板操作 24 种组合，重新打开时控件状态与根属性一致', async () => {
    const view = mount(AppearanceButton, { attachTo: document.body, global: { plugins: [createPinia()] } });
    restore.push(() => view.unmount());
    await view.get('button').trigger('click');
    await nextTick();
    await nextTick();
    for (const uiStyle of ['ocean', 'forest', 'mono', 'graphite']) {
      for (const colorScheme of ['dark', 'system', 'light']) {
        for (const density of ['compact', 'standard']) {
          for (const value of [uiStyle, colorScheme, density]) {
            document.querySelector<HTMLInputElement>(`[role=dialog] input[value=${value}]`)!.click();
          }
          await nextTick();
          expect(loadAppearance()).toEqual({ uiStyle, colorScheme, density });
          expect(document.documentElement.dataset).toMatchObject({ uiStyle, colorScheme, density });
          expect(
            Array.from(
              document.querySelectorAll<HTMLInputElement>('[role=dialog] input:checked'),
              (el) => el.value,
            ),
          ).toEqual([uiStyle, colorScheme, density]);
        }
      }
    }
  });
});
