import { Fragment, Slice, type Node as PMNode } from '@tiptap/pm/model';
import { Plugin, type EditorState } from '@tiptap/pm/state';
import type { EditorView } from '@tiptap/pm/view';
import { docsApi } from '@/api/documents';
import { useAppStore } from '@/stores/app';
import { embeddedFile } from './documentAssets';

// A browser may provide just HTML (or Markdown text), without any File items.
// Work on the parsed clipboard slice so a mixed paste retains its formatting.
function pastedImages(slice: Slice) {
  const images = new Map<PMNode, string>();
  slice.content.descendants((node, _, parent) => {
    const src = node.type.name === 'image' ? node.attrs.src
      : parent?.type.name === 'expressField' && parent.attrs.name === 'url' ? node.attrs.value : '';
    if (typeof src === 'string' && /^(?:data|blob):/i.test(src)) images.set(node, src);
  });
  return images;
}

async function insertPaste(
  view: EditorView, state: EditorState, docId: string, slice: Slice, images: Map<PMNode, string>, drop?: number,
) {
  const uploads = new Map<string, string>();
  for (const src of images.values()) {
    if (/^blob:/i.test(src)) throw new Error('临时图片不能粘贴，请选择本地图片上传');
    if (!uploads.has(src)) uploads.set(src, (await docsApi.upload(docId, embeddedFile(src))).url);
  }
  if (view.isDestroyed || !view.editable) return;
  if (view.state.doc !== state.doc || !view.state.selection.eq(state.selection)) {
    throw new Error('粘贴位置已变化，请重新选择位置粘贴');
  }
  function replace(fragment: Fragment): Fragment {
    const items: PMNode[] = [];
    fragment.forEach((node) => {
      const src = images.get(node);
      if (src) {
        const attr = node.type.name === 'image' ? 'src' : 'value';
        items.push(node.type.create({ ...node.attrs, [attr]: uploads.get(src) }, node.content, node.marks));
      } else items.push(node.isLeaf ? node : node.copy(replace(node.content)));
    });
    return Fragment.fromArray(items);
  }
  const content = new Slice(replace(slice.content), slice.openStart, slice.openEnd);
  const tr = drop == null ? view.state.tr.replaceSelection(content) : view.state.tr.replaceRange(drop, drop, content);
  view.dispatch(tr.setMeta('uiEvent', drop == null ? 'paste' : 'drop').scrollIntoView());
}

export function imagePaste(docId: string) {
  function handle(view: EditorView, slice: Slice, pos?: number) {
    const images = pastedImages(slice);
    if (!images.size) return false;
    void insertPaste(view, view.state, docId, slice, images, pos).catch((error) => {
      useAppStore().notify(error.message, 'danger');
    });
    return true;
  }
  return new Plugin({
    props: {
      handlePaste: (view, _, slice) => handle(view, slice),
      handleDrop(view, event, slice, moved) {
        if (moved) return false;
        const target = view.posAtCoords({ left: event.clientX, top: event.clientY });
        return handle(view, slice, target?.pos);
      },
    },
  });
}
