import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createPinia } from 'pinia';
import { nextTick } from 'vue';
import { mount } from '@vue/test-utils';
import { EditorContent, type Editor } from '@tiptap/vue-3';
import type { DocDetail } from '@/api/documents';
import { useAppStore } from '@/stores/app';
import CollaborativeEditor from '@/components/docs/CollaborativeEditor.vue';
import DocumentSnapshot from '@/components/docs/DocumentSnapshot.vue';
import { canFormatSelection } from '@/components/docs/selectionTools';

const doc: DocDetail = {
  id: 'refund', title: '退款规则', workspace_id: 'finance', owner_id: 'u:1', kind: 'doc', role: 'owner', rev: 1,
  epoch: 0, published_rev: 0, source_rev: 0, updated_at: '', favorite: false, trashed: false, markdown: '申请退款后', y_state: '',
};

let cleanUp: (() => void)[];
beforeEach(() => {
  // The session's first server poll is scheduled on a timer. Only run Vue updates.
  vi.useFakeTimers();
  cleanUp = [];
  for (const key of ['devhub_ui_style_v3', 'devhub_theme', 'devhub_density']) {
    const value = localStorage.getItem(key);
    cleanUp.push(() => value === null ? localStorage.removeItem(key) : localStorage.setItem(key, value));
  }
  const root = document.documentElement;
  for (const key of ['uiStyle', 'colorScheme', 'density']) {
    const value = root.dataset[key];
    cleanUp.push(() => {
      if (value === undefined) delete root.dataset[key];
      else root.dataset[key] = value;
    });
  }
});
afterEach(() => {
  while (cleanUp.length) cleanUp.pop()!();
  vi.clearAllTimers();
  vi.useRealTimers();
});

async function openEditor(markdown = doc.markdown) {
  const pinia = createPinia();
  const app = useAppStore(pinia);
  app.user = { id: 1, username: 'author' };
  const host = document.body.appendChild(document.createElement('div'));
  cleanUp.push(() => host.remove());
  const wrapper = mount(CollaborativeEditor, {
    props: { doc: { ...doc, markdown } }, attachTo: host, global: { plugins: [pinia] },
  });
  cleanUp.push(() => wrapper.unmount());
  await nextTick();
  await nextTick();
  const editor = wrapper.getComponent(EditorContent).props('editor') as Editor;
  return { app, wrapper, editor };
}

describe('文档工具与选区', () => {
  it('专注时可以展开工具栏，切换外观不重建会话或改变待格式化的原文', async () => {
    const { app, wrapper, editor } = await openEditor();
    editor.commands.setTextSelection({ from: 3, to: 5 });
    const original = editor.state.doc;
    const toolbar = wrapper.get('[role="toolbar"][aria-label="文档工具栏"]');
    await wrapper.setProps({ focused: true });
    expect(toolbar.isVisible()).toBe(false);
    const restore = wrapper.get('[aria-label="展开工具栏"]');
    expect(restore.attributes('aria-controls')).toBe(toolbar.attributes('id'));
    (restore.element as HTMLButtonElement).focus();
    await restore.trigger('click');
    expect(restore.attributes('aria-expanded')).toBe('true');
    expect(toolbar.isVisible()).toBe(true);
    app.setAppearance({ uiStyle: 'ocean', colorScheme: 'dark', density: 'compact' });
    await wrapper.setProps({ focused: false });
    expect(wrapper.getComponent(EditorContent).props('editor')).toBe(editor);
    expect(editor.state.doc).toBe(original);
    expect(editor.state.selection).toMatchObject({ from: 3, to: 5 });
    await toolbar.get('[title^="加粗"]').trigger('click');
    expect(editor.getHTML()).toContain('申请<strong>退款</strong>后');
  });

  it('Esc 关闭工具菜单后将焦点交还触发按钮，输入法处理的 Esc 不关闭菜单', async () => {
    const { wrapper } = await openEditor();
    const button = wrapper.get('[title^="插入内容"]');
    (button.element as HTMLButtonElement).focus();
    await button.trigger('click');
    await nextTick();
    const search = document.querySelector<HTMLInputElement>('[aria-label="搜索插入工具"]')!;
    expect(document.activeElement).toBe(search);
    // Vue ignores bubbling events timestamped no later than listener attachment.
    vi.setSystemTime(Date.now() + 10);
    search.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, isComposing: true }));
    await nextTick();
    expect(document.activeElement).toBe(search);
    search.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await nextTick();
    expect(search.isConnected).toBe(false);
    expect(document.activeElement).toBe(button.element);
  });

  it('只对可编辑的纯文本选区提供浮条，排除输入法、图片及表格', async () => {
    const { editor } = await openEditor('前文\n\n![示意图](/diagram.png)\n\n后文\n\n| 列名 |\n| --- |\n| 内容 |');
    editor.commands.setTextSelection({ from: 1, to: 3 });
    expect(canFormatSelection(editor)).toBe(true);
    editor.view.dom.dispatchEvent(new CompositionEvent('compositionstart', { bubbles: true }));
    expect(canFormatSelection(editor)).toBe(false);
    editor.view.dom.dispatchEvent(new CompositionEvent('compositionend', { bubbles: true }));
    const positions = new Map<string, number>();
    editor.state.doc.descendants((node, pos) => {
      if (node.isText) positions.set(node.text!, pos);
    });
    editor.commands.setTextSelection({ from: 1, to: positions.get('后文')! + 2 });
    expect(canFormatSelection(editor)).toBe(false);
    const cell = positions.get('内容')!;
    editor.commands.setTextSelection({ from: cell, to: cell + 2 });
    expect(canFormatSelection(editor)).toBe(false);
    editor.commands.setTextSelection({ from: 1, to: 3 });
    expect(canFormatSelection(editor)).toBe(true);
  });

  it('撤销编辑权限后，不允许工具栏或残留的编辑命令更改原文', async () => {
    const { editor, wrapper } = await openEditor();
    editor.commands.setTextSelection({ from: 3, to: 5 });
    expect(canFormatSelection(editor)).toBe(true);
    await wrapper.setProps({ doc: { ...doc, role: 'commenter' } });
    expect(canFormatSelection(editor)).toBe(false);
    expect(wrapper.find('[title^="加粗"]').exists()).toBe(false);
    expect(wrapper.text()).toContain('可评论');
    const original = editor.getHTML();
    editor.commands.toggleBold();
    expect(editor.getHTML()).toBe(original);
    await wrapper.setProps({ doc: { ...doc, role: 'editor' } });
    expect(editor.isEditable).toBe(true);
    expect(wrapper.get('[aria-label="文档工具栏"]').text()).toContain('插入');
  });

  it('即使版本所有者也不能通过格式化或输入命令改写历史快照', async () => {
    const wrapper = mount(DocumentSnapshot, { props: { doc } });
    cleanUp.push(() => wrapper.unmount());
    await nextTick();
    const editor = wrapper.getComponent(EditorContent).props('editor') as Editor;
    expect(wrapper.get('[aria-label="历史版本正文"]').attributes('contenteditable')).toBe('false');
    editor.commands.setTextSelection({ from: 3, to: 5 });
    editor.commands.toggleBold();
    editor.commands.insertContent('新内容');
    expect(editor.getText()).toBe(doc.markdown);
    expect(editor.getHTML()).not.toContain('<strong>');
  });
});
