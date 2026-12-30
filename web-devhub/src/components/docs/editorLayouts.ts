import { Node, getRenderedAttributes } from '@tiptap/core';
import type { Mark, Node as PMNode } from '@tiptap/pm/model';
import Image, { type ImageOptions } from '@tiptap/extension-image';
import Link, { type LinkOptions } from '@tiptap/extension-link';
import { defaultMarkdownSerializer, type MarkdownSerializerState } from 'prosemirror-markdown';
import { displayPicture, documentFileUrl, type DocumentScope } from './documentAssets';
import { imagePaste } from './imagePaste';

interface Writer {
  renderContent(node: PMNode): void;
  closeBlock(node: PMNode): void;
  wrapBlock(prefix: string, first: string, node: PMNode, render: () => void): void;
}

// Layout lives in the document schema. Markdown consumers see columns in
// reading order and a quotation for a callout, never an opaque HTML payload.
function layout(name: string, content: string, style: string, group?: string) {
  return Node.create({
    name, group, content, isolating: true, defining: true,
    parseHTML: () => [{ tag: `div[data-layout="${name}"]` }],
    renderHTML: ({ HTMLAttributes }) => ['div', { ...HTMLAttributes, 'data-layout': name, style }, 0],
    addStorage: () => ({
      markdown: {
        serialize(state: Writer, node: PMNode) {
          if (name === 'callout') state.wrapBlock('> ', '> ', node, () => state.renderContent(node));
          else state.renderContent(node);
          state.closeBlock(node);
        },
      },
    }),
  });
}

export const layoutExtensions = [
  layout('columns', 'column column', 'display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:1em;margin:1em 0', 'block'),
  layout('column', 'block+', 'padding:0 1em;border:1px solid #94a3b855;border-radius:8px'),
  layout('callout', 'block+', 'padding:.25em 1em;background:#818cf820;border-left:3px solid #818cf8;border-radius:6px', 'block'),
];

export const DocumentLink = Link.extend<LinkOptions & DocumentScope>({
  renderHTML(props) {
    const { docId, fileSources } = this.options;
    const href = documentFileUrl(props.HTMLAttributes.href, docId, fileSources);
    return this.parent!({ ...props, HTMLAttributes: { ...props.HTMLAttributes, href } });
  },
  addStorage() {
    const { docId, fileSources } = this.options;
    const link = defaultMarkdownSerializer.marks.link;
    return {
      markdown: {
        serialize: {
          ...link,
          close(state: MarkdownSerializerState, mark: Mark, parent: PMNode, index: number) {
            const href = documentFileUrl(mark.attrs.href, docId, fileSources);
            const projected = href === mark.attrs.href ? mark : mark.type.create({ ...mark.attrs, href });
            return typeof link.close === 'string' ? link.close : link.close(state, projected, parent, index);
          },
        },
      },
    };
  },
}).configure({ openOnClick: false, defaultProtocol: 'https', HTMLAttributes: { rel: 'noopener noreferrer' } });

export const DocumentImage = Image.extend<ImageOptions & DocumentScope>({
  addProseMirrorPlugins() {
    return this.options.docId ? [imagePaste(this.options.docId)] : [];
  },
  addNodeView() {
    const { docId, fileSources } = this.options;
    return ({ HTMLAttributes, editor, node }) => {
      const img = document.createElement('img');
      img.referrerPolicy = 'no-referrer';
      const src = documentFileUrl(HTMLAttributes.src, docId, fileSources);
      function setAttributes(attrs: Record<string, unknown>) {
        for (const [key, value] of Object.entries(attrs)) {
          if (key === 'src') continue;
          if (value == null) img.removeAttribute(key);
          else img.setAttribute(key, String(value));
        }
      }
      setAttributes(HTMLAttributes);
      displayPicture(img, src);
      return {
        dom: img,
        ignoreMutation: () => true,
        update(next) {
          if (next.type !== node.type || next.attrs.src !== node.attrs.src) return false;
          const attrs = getRenderedAttributes(next, editor.extensionManager.attributes);
          for (const key of Object.keys(HTMLAttributes)) {
            if (key !== 'src' && !(key in attrs)) img.removeAttribute(key);
          }
          setAttributes(attrs);
          HTMLAttributes = attrs;
          return true;
        },
        destroy() { delete img.dataset.documentSrc; },
      };
    };
  },
  renderHTML({ HTMLAttributes }) {
    const { docId, fileSources } = this.options;
    const src = documentFileUrl(HTMLAttributes.src, docId, fileSources);
    return ['img', { ...HTMLAttributes, src }];
  },
  addStorage() {
    const { docId, fileSources, inline } = this.options;
    return {
      markdown: {
        serialize(state: MarkdownSerializerState, node: PMNode, parent: PMNode, index: number) {
          const src = documentFileUrl(node.attrs.src, docId, fileSources);
          const projected = src === node.attrs.src ? node : node.type.create({ ...node.attrs, src });
          defaultMarkdownSerializer.nodes.image(state, projected, parent, index);
          if (!inline && !('inTable' in state && state.inTable)) state.closeBlock(node);
        },
      },
    };
  },
  addAttributes() {
    return {
      ...this.parent?.(),
      scale: {
        default: null,
        parseHTML: el => el.getAttribute('data-scale'),
        renderHTML: attrs => {
          const size = Number(attrs.scale);
          return size >= 10 && size <= 100 ? { 'data-scale': size, style: `width:${size}%;height:auto` } : {};
        },
      },
      align: {
        default: 'left',
        parseHTML: el => el.getAttribute('data-align') || 'left',
        renderHTML: attrs => ({
          'data-align': attrs.align,
          style: `display:block;margin-inline:${attrs.align === 'center' ? 'auto' : attrs.align === 'right' ? 'auto 0' : '0 auto'}`,
        }),
      },
    };
  },
}).configure({ allowBase64: true, inline: false });
