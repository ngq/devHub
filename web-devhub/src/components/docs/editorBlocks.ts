import { Extension, type Editor } from '@tiptap/core';
import { isChangeOrigin } from '@tiptap/extension-collaboration';
import { Fragment, type Node } from '@tiptap/pm/model';
import { Plugin, PluginKey, Selection } from '@tiptap/pm/state';
import { Decoration, DecorationSet } from '@tiptap/pm/view';

interface FoldState {
  ids: Set<string>;
  decorations: DecorationSet;
}

export const foldKey = new PluginKey<FoldState>('documentFold');

// setEditable(false) only prevents native text input. Node views, resize
// plugins and queued commands can still try to dispatch local mutations.
export const ReadOnlyGuard = Extension.create({
  name: 'readOnlyGuard',
  addProseMirrorPlugins() {
    return [new Plugin({
      filterTransaction: tr => !tr.docChanged || isChangeOrigin(tr) || this.editor.isEditable,
    })];
  },
});

// Folding is a local view preference. Do not hide content for collaborators,
// change the Markdown projection, or add a folding step to shared undo history.
export const FoldBlocks = Extension.create({
  name: 'documentFold',
  addProseMirrorPlugins() {
    return [new Plugin<FoldState>({
      key: foldKey,
      state: {
        init: () => ({ ids: new Set(), decorations: DecorationSet.empty }),
        apply(tr, previous) {
          const toggle: string | undefined = tr.getMeta(foldKey);
          if (toggle === '*') return { ids: new Set(), decorations: DecorationSet.empty };
          if (!toggle && (!previous.ids.size || (!tr.docChanged && !tr.selectionSet))) return previous;
          const ids = new Set(previous.ids);
          if (toggle) {
            if (ids.has(toggle)) ids.delete(toggle);
            else ids.add(toggle);
          }
          const decorations: Decoration[] = [];
          let hiddenUntil = 0;
          tr.doc.forEach((node, pos, index) => {
            if (pos < hiddenUntil) {
              decorations.push(Decoration.node(pos, pos + node.nodeSize, { class: 'doc-folded' }));
              return;
            }
            const id: string = node.attrs.id;
            if (!ids.has(id)) return;
            let end = pos + node.nodeSize;
            if (node.type.name === 'heading') {
              for (let i = index + 1; i < tr.doc.childCount; i++) {
                const next = tr.doc.child(i);
                if (next.type.name === 'heading' && next.attrs.level <= node.attrs.level) break;
                end += next.nodeSize;
              }
            }
            // Moving the caret, jumping to an anchor or typing into a folded
            // block must reveal it, never leave the user editing invisible text.
            if (!toggle && tr.selection.from >= pos && tr.selection.from < end && (tr.selectionSet || tr.docChanged)) {
              ids.delete(id);
              return;
            }
            hiddenUntil = end;
            const summary = node.textContent.trim().slice(0, 48) || node.attrs.alt || '内容块';
            decorations.push(Decoration.node(pos, pos + node.nodeSize, { class: 'doc-folded' }));
            decorations.push(Decoration.widget(pos, view => {
              const button = document.createElement('button');
              button.type = 'button';
              button.className = 'fold-summary';
              button.title = '展开内容';
              button.textContent = `▸  ${summary}`;
              button.addEventListener('click', () => view.dispatch(view.state.tr.setMeta(foldKey, id)));
              return button;
            }, { side: -1, key: `${id}:${summary}`, stopEvent: () => true }));
          });
          return { ids, decorations: DecorationSet.create(tr.doc, decorations) };
        },
      },
      props: { decorations: state => foldKey.getState(state)?.decorations },
    })];
  },
});

export function selectedBlockId(editor: Editor): string {
  const { $from } = editor.state.selection;
  return ($from.depth ? $from.node(1) : $from.nodeAfter)?.attrs.id || '';
}

function duplicate(node: Node): Node {
  if (node.isText) return node;
  const attrs = node.attrs.id ? { ...node.attrs, id: null } : node.attrs;
  return node.type.create(attrs, Fragment.fromArray(node.content.content.map(duplicate)), node.marks);
}

export type BlockAction = 'up' | 'down' | 'duplicate' | 'delete' | 'fold' | 'after';

export function actOnBlock(editor: Editor, id: string, action: BlockAction): boolean {
  if (!id || (!editor.isEditable && action !== 'fold')) return false;
  const { doc, tr } = editor.state;
  const index = doc.content.content.findIndex(node => node.attrs.id === id);
  if (index < 0) return false;
  const node = doc.child(index);
  const pos = doc.resolve(0).posAtIndex(index);
  const end = pos + node.nodeSize;
  let destination = pos;
  if (action === 'fold') {
    editor.view.dispatch(tr.setMeta(foldKey, id));
    return true;
  }
  if (action === 'up' || action === 'down') {
    const neighbor = doc.maybeChild(index + (action === 'up' ? -1 : 1));
    if (!neighbor) return false;
    destination += action === 'up' ? -neighbor.nodeSize : neighbor.nodeSize;
    tr.delete(pos, end).insert(destination, node);
  } else if (action === 'delete') {
    tr.delete(pos, end);
  } else {
    destination = end;
    tr.insert(end, action === 'duplicate' ? duplicate(node) : editor.schema.nodes.paragraph.create());
  }
  tr.setSelection(Selection.near(tr.doc.resolve(Math.min(destination, tr.doc.content.size))));
  editor.view.dispatch(tr.scrollIntoView());
  editor.view.focus();
  return true;
}
