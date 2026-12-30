import { Node, type Editor } from '@tiptap/core'
import type { DOMOutputSpec, Node as PMNode } from '@tiptap/pm/model'
import { VueNodeViewRenderer } from '@tiptap/vue-3'
import ExpressView from './ExpressView.vue'
import { initial, labels, readFields, type Kind, type Upload } from './expressData'
import { documentFile, documentFileUrl, inlinePicture, type DocumentScope } from './documentAssets'
import { expressText } from './expressMarkdown'

// Yjs merges attribute writes to the same element with last-writer-wins.
// Replace a field's child with the opposite node type on each edit so the
// binding emits delete + insert, never an in-place overwrite. Concurrent
// replacements then coexist as siblings and can be resolved in the view.
function versionNode(name: string) {
  return Node.create({
    name,
    selectable: false,
    addAttributes: () => ({ value: { default: '', rendered: false } }),
    parseHTML: () => [{ tag: `span[data-version="${name}"]`, getAttrs: el => ({ value: el.textContent }) }],
    renderHTML: ({ node }) => ['span', { 'data-version': name }, String(node.attrs.value)],
  })
}
const field = Node.create({
  name: 'expressField',
  content: '(expressA | expressB)*',
  selectable: false,
  addAttributes: () => ({ name: { default: '', rendered: false } }),
  parseHTML: () => [{ tag: 'div[data-express-field]', getAttrs: el => ({ name: el.dataset.expressField }) }],
  renderHTML: ({ node }) => ['div', { 'data-express-field': node.attrs.name }, 0],
})

export const ExpressBlock = Node.create<DocumentScope & { upload?: Upload }>({
  name: 'expressBlock',
  group: 'block',
  content: 'expressField*',
  atom: true,
  isolating: true,
  draggable: true,
  addExtensions: () => [field, versionNode('expressA'), versionNode('expressB')],
  addAttributes: () => ({ kind: { default: 'flow', rendered: false } }),
  parseHTML: () => [{
    tag: 'section[data-express-kind]', contentElement: '[data-express-values]',
    getAttrs: el => {
      const kind = el.dataset.expressKind
      return kind && Object.hasOwn(labels, kind) && el.querySelector('[data-express-values]') ? { kind } : false
    },
  }],
  renderHTML({ node, HTMLAttributes }) {
    const summary = expressText(node, this.options, false)
    const children: DOMOutputSpec[] = []
    if (node.attrs.kind === 'image' || node.attrs.kind === 'prototype') {
      const { data } = readFields(node)
      if (documentFile(data.url) || inlinePicture.test(data.url)) {
        const src = documentFileUrl(data.url, this.options.docId, this.options.fileSources)
        children.push(['img', { src, alt: data.title || labels[node.attrs.kind as Kind] }])
      }
    }
    return ['section', { ...HTMLAttributes, 'data-express-kind': node.attrs.kind },
      ...children,
      ['pre', { style: 'white-space:pre-wrap;overflow-wrap:anywhere' }, summary],
      ['div', { hidden: '', 'data-express-values': '' }, 0]]
  },
  renderText({ node }) { return expressText(node, this.options) },
  addStorage() {
    const scope = this.options
    return {
      markdown: {
        serialize(state: { inTable?: boolean; write: (s: string) => void; closeBlock: (n: PMNode) => void }, node: PMNode) {
          state.write(expressText(node, scope))
          if (!state.inTable) state.closeBlock(node)
        },
      },
    }
  },
  addNodeView: () => VueNodeViewRenderer(ExpressView),
})

export const expressTools: { label: string; insert: (editor: Editor) => void }[] = (Object.keys(labels) as Kind[]).map(kind => ({
  label: labels[kind],
  insert(editor) {
    if (!editor.isEditable) return
    const content = Object.entries(initial(kind)).map(([name, value]) => ({
      type: 'expressField', attrs: { name }, content: [{ type: 'expressA', attrs: { value } }],
    }))
    const { doc, selection: { $to } } = editor.state
    const block = { type: 'expressBlock', attrs: { kind }, content }
    // The document editor disables trailing nodes. Leave a typing position
    // after an atom at the end instead of selecting it for replacement.
    editor.chain().focus().insertContent($to.pos + $to.depth === doc.content.size ? [block, { type: 'paragraph' }] : block).run()
  },
}))
