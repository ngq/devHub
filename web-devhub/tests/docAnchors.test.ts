import { afterEach, describe, expect, it, vi } from 'vitest';
import { Editor } from '@tiptap/core';
import { Collaboration } from '@tiptap/extension-collaboration';
import * as Y from 'yjs';
import type { DocDetail, DocSelection } from '@/api/documents';
import { makeBridge } from '@/components/docs/editorBridge';
import { contentExtensions, currentSelection, initializeDocument, projectMarkdown, resolveQuote } from '@/components/docs/editorContent';
import { encode } from '@/components/docs/editorEncoding';
import { EditorSession } from '@/components/docs/editorSession';

const sessions: EditorSession[] = [];
afterEach(() => {
  for (const session of sessions) session.close();
  sessions.length = 0;
});

function openDocument(markdown: string, epoch = 1) {
  const doc: DocDetail = {
    id: 'doc_refund', workspace_id: 'ws_shop', owner_id: 'owner', title: '退款', role: 'owner', kind: 'doc',
    rev: 3, epoch, markdown, y_state: '', source_rev: 0, published_rev: 0, updated_at: '2026-01-02T00:00:00Z',
    favorite: false, trashed: false,
  };
  const seed = new Y.Doc();
  initializeDocument(doc, seed);
  doc.y_state = encode(Y.encodeStateAsUpdate(seed));
  seed.destroy();
  const session = new EditorSession(doc, { saved: vi.fn(), status: vi.fn(), warn: vi.fn(), editable: vi.fn() });
  sessions.push(session);
  const editor = new Editor({
    element: document.createElement('div'),
    extensions: [
      ...contentExtensions(doc.id, doc.file_sources),
      Collaboration.configure({ document: session.live, provider: session.provider }),
    ],
  });
  session.start(editor);
  function select(from: number, to: number): DocSelection {
    editor.commands.setTextSelection({ from, to });
    return JSON.parse(JSON.stringify(currentSelection(editor, session.epoch)));
  }
  return { session, editor, select, bridge: makeBridge(editor, session) };
}

describe('persisted document selections', () => {
  it('replaces the original second occurrence after another client moves the first into its old offsets', () => {
    const original = '普通会员可退款，高级会员可退款。';
    const writer = openDocument(original);
    const reader = openDocument(original);
    const from = original.lastIndexOf('可退款') + 1;
    const anchor = writer.select(from, from + 3);
    writer.editor.view.dispatch(writer.editor.state.tr.insertText('一二三四五六七八', 1));
    Y.applyUpdate(reader.session.live, Y.encodeStateAsUpdate(writer.session.live, Y.encodeStateVector(reader.session.live)));
    expect(reader.editor.state.doc.textBetween(anchor.from, anchor.to)).toBe('可退款');
    expect(reader.bridge.replace(anchor, '**不可退款**')).toBe(true);
    expect(reader.editor.state.doc.textContent).toBe('一二三四五六七八普通会员可退款，高级会员不可退款。');
    expect(reader.editor.getHTML()).toContain('<strong>不可退款</strong>');
  });

  it('keeps an insertion at the left boundary outside the selection', () => {
    const { editor, select, bridge } = openDocument('前文原文后文');
    const quote = select(3, 5);
    editor.view.dispatch(editor.state.tr.insertText('补充', 3));
    expect(bridge.replace(quote, '修订')).toBe(true);
    expect(editor.state.doc.textContent).toBe('前文补充修订后文');
  });

  it('does not retarget a deleted quote to a surviving copy or to identical retyped characters', () => {
    const { editor, select, bridge } = openDocument('甲原文乙原文丙');
    const quote = select(5, 7);
    editor.view.dispatch(editor.state.tr.delete(quote.from, quote.to));
    expect(bridge.replace(quote, '修订')).toBe(false);
    editor.view.dispatch(editor.state.tr.insertText('原文', quote.from));
    expect(bridge.locate(quote)).toBe(false);
    expect(bridge.replace(quote, '修订', 'review_deleted')).toBe(false);
    expect(editor.state.doc.textContent).toBe('甲原文乙原文丙');
  });

  it('recovers a moved block by its original ID and both sides of the quote', () => {
    const { editor, select, bridge } = openDocument('甲相同乙相同丙\n\n甲相同乙相同丙');
    const quote = select(5, 7);
    const { doc, tr } = editor.state;
    const block = doc.firstChild!;
    editor.view.dispatch(tr.delete(0, block.nodeSize).insert(doc.content.size - block.nodeSize, block));
    expect(bridge.replace(quote, '修订')).toBe(true);
    expect(editor.state.doc.child(0).textContent).toBe('甲相同乙相同丙');
    expect(editor.state.doc.child(1).textContent).toBe('甲相同乙修订丙');
  });

  it('refuses a structurally recreated block containing two matches for the entire context', () => {
    const line = '甲'.repeat(32) + '原文' + '乙'.repeat(32);
    const { editor, select, bridge } = openDocument(`${line}\n\n保留段落`);
    const quote = select(33, 35);
    const block = editor.state.doc.firstChild!;
    editor.view.dispatch(editor.state.tr.delete(0, block.nodeSize));
    const duplicate = block.type.create(block.attrs, editor.schema.text(line + line));
    editor.view.dispatch(editor.state.tr.insert(editor.state.doc.content.size, duplicate));
    expect(bridge.replace(quote, '修订')).toBe(false);
    expect(editor.state.doc.lastChild!.textContent).toBe(line + line);
  });

  it('rejects stale restores, damaged anchors, legacy offsets and changed cross-block text', () => {
    const { editor, select, session, bridge } = openDocument('甲原文\n\n中间\n\n后文乙');
    const quote = select(2, editor.state.doc.content.size - 2);
    expect(quote.startBlockId).not.toBe(quote.endBlockId);
    expect(resolveQuote(editor, quote, session.epoch)).toEqual({ from: quote.from, to: quote.to });
    const restored = openDocument('甲原文\n\n中间\n\n后文乙', session.epoch + 1);
    expect(restored.bridge.replace(quote, '修订')).toBe(false);
    expect(bridge.replace({ ...quote, startRel: '!' }, '修订')).toBe(false);
    expect(bridge.replace({ ...quote, startRel: undefined, endRel: undefined }, '修订')).toBe(false);
    editor.view.dispatch(editor.state.tr.insertText('插入', editor.state.doc.child(0).nodeSize + 1));
    expect(bridge.replace(quote, '修订')).toBe(false);
    expect(editor.state.doc.child(1).textContent).toBe('插入中间');
  });
});

it('projects copied table images and links with the new grant while leaving unrelated links alone', () => {
  const editor = new Editor({ element: null, extensions: contentExtensions('doc_copy', ['file_granted']) });
  try {
    const { schema } = editor;
    const src = '/docs/doc_source/files/file_granted';
    const other = '/docs/doc_source/files/file_other';
    const cell = schema.node('tableCell', null, [
      schema.node('image', { src, alt: '凭证' }),
      schema.node('paragraph', null, [
        schema.text('附件', [schema.mark('link', { href: src })]),
        schema.text('外部文档', [schema.mark('link', { href: other })]),
      ]),
    ]);
    const table = schema.node('table', null, [schema.node('tableRow', null, [cell])]);
    const markdown = projectMarkdown(editor, schema.node('doc', null, [table]));
    expect(markdown).toContain('![凭证](/docs/doc_copy/files/file_granted)');
    expect(markdown).toContain('[附件](/docs/doc_copy/files/file_granted)');
    expect(markdown).toContain(`[外部文档](${other})`);
  } finally {
    editor.destroy();
  }
});

describe('assistant and review replacements', () => {
  it('inserts a heading, marked text and a list instead of Markdown delimiters or empty wrapper paragraphs', () => {
    const { editor, select, bridge } = openDocument('上文\n\n旧段落\n\n下文');
    const from = editor.state.doc.child(0).nodeSize + 1;
    expect(bridge.replace(select(from, from + 3), '## 退款条件\n\n**检查** *期限*\n\n- 商品未使用\n- 七天内')).toBe(true);
    const { doc } = editor.state;
    expect(doc.content.content.map(node => node.type.name)).toEqual(['paragraph', 'heading', 'paragraph', 'bulletList', 'paragraph']);
    expect(doc.child(0).textContent).toBe('上文');
    expect(doc.child(1).attrs.level).toBe(2);
    expect(doc.child(1).textContent).toBe('退款条件');
    expect(doc.child(2).firstChild!.marks[0].type.name).toBe('bold');
    expect(doc.child(2).lastChild!.marks[0].type.name).toBe('italic');
    expect(doc.child(3).content.content.map(node => node.textContent)).toEqual(['商品未使用', '七天内']);
    expect(doc.child(4).textContent).toBe('下文');
  });

  it('preserves both unselected text fragments around a block replacement', () => {
    const { editor, select, bridge } = openDocument('前缀原文后缀');
    expect(bridge.replace(select(3, 5), '# 标题\n\n1. 步骤')).toBe(true);
    expect(editor.state.doc.content.content.map(node => [node.type.name, node.textContent])).toEqual([
      ['paragraph', '前缀'], ['heading', '标题'], ['orderedList', '步骤'], ['paragraph', '后缀'],
    ]);
  });

  it('does not erase an unquoted block between two selected paragraphs', () => {
    const { editor, select, bridge } = openDocument('第一段\n\n---\n\n最后一段');
    const quote = select(1, editor.state.doc.content.size - 1);
    expect(() => bridge.replace(quote, '# 改写')).toThrow('选区包含非文本内容');
    expect(editor.state.doc.child(1).type.name).toBe('horizontalRule');
  });

  it('does not turn raw HTML or script URLs into active nodes or links', () => {
    const { editor, select, bridge } = openDocument('前文旧后文');
    expect(bridge.replace(select(3, 4), '<img src="x" onerror="alert(1)"> [危险](javascript:alert(1))')).toBe(true);
    expect(editor.state.doc.textContent).toContain('前文<img');
    expect(editor.getHTML()).not.toMatch(/<img\b|href="javascript:/i);
    expect(editor.state.doc.textContent.endsWith('后文')).toBe(true);
  });

  it('stages a literal review proposal without changing live content before the server commits it', () => {
    const { editor, select, session, bridge } = openDocument('前文旧后文');
    const staged = vi.spyOn(session, 'stageDecision');
    expect(bridge.replace(select(3, 4), '**原样**', 'review_literal')).toBe(true);
    expect(staged.mock.calls[0][1].textContent).toBe('前文**原样**后文');
    expect(editor.state.doc.textContent).toBe('前文旧后文');
  });
});
