import type { Editor } from '@tiptap/core';
import { absolutePositionToRelativePosition, relativePositionToAbsolutePosition, ySyncPluginKey } from '@tiptap/y-tiptap';
import { docsApi, type DocBridge } from '@/api/documents';
import { foldKey } from './editorBlocks';
import { applyMarkdown, importHTML, projectMarkdown, resolveQuote } from './editorContent';
import type { EditorSession } from './editorSession';

export function normalizeLink(input: string): string {
  let value = input.trim();
  if (!value || /[\u0000-\u0020]/.test(value)) return '';
  if (/^(?:#|\/(?![\\/]))/.test(value)) return value;
  if (!/^[a-z][a-z\d+.-]*:/i.test(value)) value = `https://${value}`;
  try {
    const url = new URL(value);
    return ['https:', 'http:', 'mailto:', 'tel:'].includes(url.protocol) ? url.href : '';
  } catch {
    return '';
  }
}

export function makeBridge(editor: Editor, session: EditorSession): DocBridge {
  function requireWrite() {
    if (!session.canEdit || !editor.isEditable) throw new Error('当前文档不可编辑');
  }

  return {
    flush: () => session.flush(),
    hasPendingChanges: () => session.pending,
    markdown: () => projectMarkdown(editor),
    html: () => editor.getHTML(),
    insertMarkdown(text) {
      requireWrite();
      const pos = editor.state.selection.to;
      if (!applyMarkdown(editor, text, pos, pos)) throw new Error('无法插入 Markdown 正文');
    },
    insertHTML(html) {
      requireWrite();
      importHTML(editor, html);
    },
    insertLink(title, url) {
      requireWrite();
      const href = normalizeLink(url);
      if (!href) throw new Error('链接地址无效');
      editor.chain().focus().insertContentAt(editor.state.selection.to, {
        type: 'text', text: title.trim() || href, marks: [{ type: 'link', attrs: { href } }],
      }).unsetMark('link').run();
    },
    replace(selection, text, decisionId) {
      if (!session.canEdit || !editor.isEditable) return false;
      const range = resolveQuote(editor, selection, session.epoch);
      if (!range) return false;
      if (!decisionId) return applyMarkdown(editor, text, range.from, range.to);
      if (!selection.blockId) return false;
      // Review proposals are literal text, including an explicit deletion.
      const tr = editor.state.tr.insertText(text, range.from, range.to);
      return session.stageDecision(decisionId, tr.doc);
    },
    locate(selection) {
      if (editor.isDestroyed) return false;
      const range = resolveQuote(editor, selection, session.epoch);
      if (!range) return false;
      return editor.chain().setMeta(foldKey, '*').setTextSelection(range).focus().scrollIntoView().run();
    },
  };
}

export async function insertImages(editor: Editor, docId: string, files: File[], position: number) {
  const sync = ySyncPluginKey.getState(editor.state);
  if (!sync || !editor.isEditable) return;
  // Resolve the drop/caret location after upload, even when remote edits have
  // shifted positions or the user has moved the selection in the meantime.
  const anchor = absolutePositionToRelativePosition(position, sync.type, sync.binding.mapping);
  const images = await Promise.all(files.map(async file => {
    const { url } = await docsApi.upload(docId, file);
    return { type: 'image', attrs: { src: url, alt: file.name } };
  }));
  if (editor.isDestroyed || !editor.isEditable) return;
  const pos = relativePositionToAbsolutePosition(sync.doc, sync.type, anchor, sync.binding.mapping);
  if (pos == null) throw new Error('插入位置已被删除，请重新选择位置');
  editor.chain().focus().insertContentAt(pos, images).run();
}
