import { Editor, type Extensions } from '@tiptap/core';
import { DOMParser as ProseMirrorParser, type Node, type ResolvedPos } from '@tiptap/pm/model';
import { AllSelection, TextSelection } from '@tiptap/pm/state';
import { DocumentBreak, DocumentTable } from './editorTable';
import { StarterKit } from '@tiptap/starter-kit';
import { TaskList } from '@tiptap/extension-task-list';
import { TaskItem } from '@tiptap/extension-task-item';
import { TableCell, TableHeader, TableRow } from '@tiptap/extension-table';
import { TextStyle, Color, FontFamily, FontSize } from '@tiptap/extension-text-style';
import Highlight from '@tiptap/extension-highlight';
import TextAlign from '@tiptap/extension-text-align';
import { DocumentImage, DocumentLink, layoutExtensions } from './editorLayouts';
import UniqueID from '@tiptap/extension-unique-id';
import { Markdown } from 'tiptap-markdown';
import {
  absolutePositionToRelativePosition, prosemirrorToYXmlFragment, relativePositionToAbsolutePosition,
  ySyncPluginKey, type SyncPluginState,
} from '@tiptap/y-tiptap';
import * as Y from 'yjs';
import { docsApi, type DocDetail, type DocSelection } from '@/api/documents';
import { rewriteMarkdownAssetUrls } from '@/utils/markdown';
import { ExpressBlock } from './ExpressBlock';
import { decode, encode } from './editorEncoding';

const idTypes = [
  'paragraph', 'heading', 'blockquote', 'codeBlock', 'bulletList', 'orderedList', 'listItem',
  'columns', 'column', 'callout',
  'taskList', 'taskItem', 'table', 'tableRow', 'tableCell', 'tableHeader', 'horizontalRule', 'image', 'expressBlock',
];

export function contentExtensions(docId: string, fileSources?: string[]): Extensions {
  const scope = { docId, fileSources };
  return [
    StarterKit.configure({ undoRedo: false, trailingNode: false, link: false, hardBreak: false }),
    DocumentBreak,
    DocumentLink.configure(scope),
    TaskList, TaskItem.configure({ nested: true }),
    TextStyle, Color, FontFamily, FontSize, Highlight.configure({ multicolor: true }),
    TextAlign.configure({ types: ['paragraph', 'heading'] }),
    DocumentTable.configure({ resizable: true, cellMinWidth: 48, renderWrapper: true }), TableRow, TableHeader, TableCell,
    DocumentImage.configure(scope), ...layoutExtensions,
    ExpressBlock.configure({ ...scope, upload: (file: File) => docsApi.upload(docId, file) }),
    UniqueID.configure({ types: idTypes }),
    Markdown.configure({ html: false, transformPastedText: true, transformCopiedText: true }),
  ];
}

// Every client importing the uninitialized revision must create the same CRDT
// operations, including viewers who cannot win the initial CAS. Reserve a single
// client clock for the immutable Markdown seed only, never for subsequent edits.
export function initializeDocument(doc: DocDetail, live: Y.Doc) {
  if (doc.y_state) {
    Y.applyUpdate(live, decode(doc.y_state));
    return;
  }
  const parser = new Editor({
    element: null,
    extensions: contentExtensions(doc.id, doc.file_sources),
    content: rewriteMarkdownAssetUrls(doc.markdown, doc.req_id),
  });
  const seed = new Y.Doc();
  try {
    const { tr } = parser.state;
    tr.doc.descendants((node, pos) => {
      if (idTypes.includes(node.type.name)) tr.setNodeAttribute(pos, 'id', `seed-${pos}`);
    });
    seed.clientID = 0;
    prosemirrorToYXmlFragment(tr.doc, seed.getXmlFragment('default'));
    Y.applyUpdate(live, Y.encodeStateAsUpdate(seed));
  } finally {
    parser.destroy();
    seed.destroy();
  }
}

interface MarkdownStorage {
  markdown: { parser: { parse(text: string): string }; serializer: { serialize(doc: Node): string } };
}

export function projectMarkdown(editor: Editor, node = editor.state.doc): string {
  return (editor.storage as unknown as MarkdownStorage).markdown.serializer.serialize(node);
}

// Parse only sanitized imports or the editor's own HTML-disabled Markdown output.
// Passing the Fragment to Tiptap prevents a second Markdown interpretation.
function parseHTML(editor: Editor, html: string) {
  const root = new DOMParser().parseFromString(html, 'text/html').body;
  root.querySelectorAll('[data-id]').forEach(element => element.removeAttribute('data-id'));
  return ProseMirrorParser.fromSchema(editor.schema).parse(root).content;
}

export function importHTML(editor: Editor, html: string) {
  editor.chain().focus().insertContentAt(editor.state.selection.to, parseHTML(editor, html)).run();
}

export function applyMarkdown(editor: Editor, text: string, from: number, to: number) {
  const { parser } = (editor.storage as unknown as MarkdownStorage).markdown;
  const blocks = parseHTML(editor, parser.parse(text));
  blocks.descendants(node => {
    if (node.type.name === 'image' && /^(?:data:|blob:)/i.test(node.attrs.src)) {
      throw new Error('请通过图片上传或文档导入添加内嵌图片');
    }
  });
  const { doc } = editor.state;
  const $from = doc.resolve(from), $to = doc.resolve(to);
  if (!$from.sameParent($to)) {
    // Text quotes cannot identify an intervening image, expression or table
    // cell. Never delete content the assistant did not see in its selection.
    doc.nodesBetween(from, to, (node, pos) => {
      if (node.isTextblock) return false;
      if (node.isAtom || (node.type.spec.isolating && (pos >= from || pos + node.nodeSize <= to))) {
        throw new Error('选区包含非文本内容或跨越单元格，请分段替换');
      }
    });
  }
  const inline = blocks.childCount === 1 && blocks.firstChild?.type.name === 'paragraph';
  const content = inline ? blocks.firstChild!.content : blocks;
  if (!content.size) throw new Error('没有可写入的 Markdown 正文');
  if (inline && $from.sameParent($to) && $from.parent.isTextblock && !$from.parent.type.validContent(content)) {
    throw new Error('当前位置不支持该格式，请改用插入或另选段落');
  }
  // Replace complete textblocks including their wrappers. Partial selections
  // leave the surrounding text intact on either side of a heading or list.
  if (!inline && from !== to) {
    if ($from.parent.isTextblock && !$from.parentOffset) from = $from.before();
    if ($to.parent.isTextblock && $to.parentOffset === $to.parent.content.size) to = $to.after();
  }
  return editor.chain().focus().insertContentAt({ from, to }, content).run();
}

const contextSize = 32;

function contextBefore(pos: ResolvedPos) {
  const end = pos.parentOffset;
  // Don't send half of a UTF-16 surrogate pair to PostgreSQL JSONB.
  return pos.parent.textBetween(Math.max(0, end - contextSize), end, '\n', '\n').replace(/^[\uDC00-\uDFFF]/, '');
}

function contextAfter(pos: ResolvedPos) {
  const start = pos.parentOffset;
  return pos.parent.textBetween(start, Math.min(pos.parent.content.size, start + contextSize), '\n', '\n').replace(/[\uD800-\uDBFF]$/, '');
}

export function currentSelection(editor: Editor, epoch: number): DocSelection {
  const { doc, selection } = editor.state;
  if (selection.empty) return { from: selection.from, to: selection.to, blockId: '', text: '' };
  // Select-all starts and ends outside textblocks, unlike a mouse selection.
  const { from, to, $from, $to } = selection instanceof AllSelection
    ? TextSelection.between(selection.$from, selection.$to) : selection;
  const startBlockId = $from.parent.isTextblock && $from.parent.attrs.id;
  const endBlockId = $to.parent.isTextblock && $to.parent.attrs.id;
  const quote: DocSelection = { from, to, text: doc.textBetween(from, to, '\n', '\n'), blockId: '' };
  const sync = ySyncPluginKey.getState(editor.state);
  if (!quote.text || !sync || !startBlockId || !endBlockId) return quote;

  // y-tiptap associates a caret with its left neighbour. Bind the start to
  // the first selected character instead, keeping boundary insertions out.
  let start = absolutePositionToRelativePosition(from, sync.type, sync.binding.mapping);
  const point = Y.createAbsolutePositionFromRelativePosition(start, sync.doc);
  if (point?.type instanceof Y.XmlText && point.index < point.type.length) {
    start = Y.createRelativePositionFromTypeIndex(point.type, point.index, 0);
  }
  const end = absolutePositionToRelativePosition(to, sync.type, sync.binding.mapping);
  return {
    ...quote, epoch, startBlockId, endBlockId, blockId: $from.sameParent($to) ? startBlockId : '',
    startRel: encode(Y.encodeRelativePosition(start)), endRel: encode(Y.encodeRelativePosition(end)),
    prefix: contextBefore($from), suffix: contextAfter($to),
  };
}

function resolvePoint(sync: SyncPluginState, encoded: string) {
  let rel: Y.RelativePosition;
  try {
    rel = Y.decodeRelativePosition(decode(encoded));
  } catch {
    return null;
  }
  const id = rel.item ?? rel.type;
  if (!id || Y.getState(sync.doc.store, id.client) <= id.clock || encode(Y.encodeRelativePosition(rel)) !== encoded) return null;
  const pos = relativePositionToAbsolutePosition(sync.doc, sync.type, rel, sync.binding.mapping);
  // Deleted characters can still resolve to the gap left behind. That gap
  // never authorizes editing a surviving copy of the original quote.
  return { pos, deleted: Y.getItem(sync.doc.store, id).deleted };
}

// A block move can delete and recreate its Y.XmlElement. Only recover inside
// the one matching block, with a unique match for BOTH context and quote.
function movedRange(doc: Node, blockId: string, text: string, prefix: string, suffix: string) {
  let block = -1, duplicate = false;
  doc.descendants((node, pos) => {
    if (node.isAtom || duplicate) return false;
    if (!node.isTextblock) return;
    if (node.attrs.id === blockId) {
      duplicate = block >= 0;
      block = pos;
    }
    return false;
  });
  if (block < 0 || duplicate) return null;
  const node = doc.nodeAt(block)!;
  const value = node.textBetween(0, node.content.size, '\n', '\n');
  const needle = prefix + text + suffix;
  const index = value.indexOf(needle);
  if (index < 0 || index !== value.lastIndexOf(needle)) return null;
  const from = block + 1 + index + prefix.length, to = from + text.length;
  if (contextBefore(doc.resolve(from)) !== prefix || contextAfter(doc.resolve(to)) !== suffix) return null;
  return { from, to };
}

export function resolveQuote(editor: Editor, quote: DocSelection, epoch: number) {
  const { blockId, text, startBlockId, endBlockId, startRel, endRel, prefix, suffix } = quote;
  const sync = ySyncPluginKey.getState(editor.state);
  // Old offset-only anchors remain readable as quotes, never writable ranges.
  if (!sync || !text || quote.epoch !== epoch || !startRel || !endRel || !startBlockId || !endBlockId ||
      prefix == null || suffix == null || blockId !== (startBlockId === endBlockId ? startBlockId : '')) return null;
  const start = resolvePoint(sync, startRel), end = resolvePoint(sync, endRel);
  if (!start || !end) return null;
  const { doc } = editor.state;
  const $from = start.pos == null ? null : doc.resolve(start.pos);
  const $to = end.pos == null ? null : doc.resolve(end.pos);
  const sameStart = $from?.parent.attrs.id === startBlockId;
  const sameEnd = $to?.parent.attrs.id === endBlockId;
  if (blockId && !sameStart && !sameEnd) return movedRange(doc, blockId, text, prefix, suffix);
  if (!$from || !$to || !sameStart || !sameEnd || start.deleted || end.deleted || $from.pos >= $to.pos ||
      $from.sameParent($to) !== !!blockId || doc.textBetween($from.pos, $to.pos, '\n', '\n') !== text) return null;
  // A collaborator may have changed one side of a still-live selection.
  if ((prefix || suffix) && !(prefix && contextBefore($from).endsWith(prefix)) &&
      !(suffix && contextAfter($to).startsWith(suffix))) return null;
  return { from: $from.pos, to: $to.pos };
}
