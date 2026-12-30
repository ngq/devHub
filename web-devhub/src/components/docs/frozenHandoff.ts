import { getSchema, type JSONContent } from '@tiptap/core';
import { DOMSerializer } from '@tiptap/pm/model';
import { yXmlFragmentToProseMirrorRootNode } from '@tiptap/y-tiptap';
import DOMPurify from 'dompurify';
import * as Y from 'yjs';
import { decode } from './editorEncoding';
import { contentExtensions } from './editorContent';
import { documentFile, rasterType } from './documentAssets';

interface FrozenFile {
  id: string;
  content_type: string;
  content: string;
}
export interface FrozenHandoff {
  doc_id: string;
  editor?: {
    y_state: string;
    files: FrozenFile[];
    file_sources?: string[];
    json?: JSONContent;
    html?: string;
  };
}

// Derive portable projections strictly from frozen bytes. Never request the
// current editor, mutable image URLs or attachments added after publication.
export function enrichHandoff(handoff: FrozenHandoff) {
  const { editor } = handoff;
  if (!editor?.y_state) return; // Legacy workbench-only freezes have a spec but no Yjs state.
  const snapshot = new Y.Doc();
  try {
    Y.applyUpdate(snapshot, decode(editor.y_state));
    const schema = getSchema(contentExtensions(handoff.doc_id, editor.file_sources));
    const root = yXmlFragmentToProseMirrorRootNode(snapshot.getXmlFragment('default'), schema);
    root.check();
    editor.json = root.toJSON();
    const article = document.createElement('article');
    article.append(DOMSerializer.fromSchema(schema).serializeFragment(root.content));
    const assets = new Map(editor.files.map(file => [file.id, file]));
    for (const img of article.querySelectorAll('img')) {
      const src = img.getAttribute('src') || '';
      const file = assets.get(documentFile(src)?.fileId || src);
      if (file && rasterType.test(file.content_type)) img.src = `data:${file.content_type};base64,${file.content}`;
    }
    // Structured JSON retains the full canvas paths, not the abbreviated
    // Markdown preview. The portable HTML additionally renders those strokes.
    for (const board of article.querySelectorAll('[data-express-kind="board"]')) {
      const values = new Map<string,string>();
      for (const field of board.querySelectorAll<HTMLElement>('[data-express-field]')) {
        values.set(field.dataset.expressField!, field.lastElementChild?.textContent || '');
      }
      const ns = 'http://www.w3.org/2000/svg';
      const svg = document.createElementNS(ns, 'svg');
      svg.setAttribute('viewBox', `0 0 ${Number(values.get('width')) || 680} ${Number(values.get('height')) || 320}`);
      for (const [key, points] of values) {
        if (!key.startsWith('ink:') || values.get(`deleted:${key}`)) continue;
        const stroke = document.createElementNS(ns,'polyline');
        stroke.setAttribute('points',points);
        const color = values.get('color:' + key.slice(4)) || '';
        stroke.setAttribute('stroke', /^#[\da-f]{6}$/i.test(color) ? color : '#444');
        stroke.setAttribute('fill','none');
        svg.append(stroke);
      }
      if (svg.childElementCount) board.prepend(svg);
    }
    article.querySelectorAll('[data-express-values]').forEach(el => el.remove());
    editor.html = DOMPurify.sanitize(article.outerHTML, { USE_PROFILES: {html: true, svg: true} });
  } finally {
    snapshot.destroy();
  }
}
