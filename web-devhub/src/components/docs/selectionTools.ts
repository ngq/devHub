import type { Editor } from '@tiptap/core';
import { TextSelection } from '@tiptap/pm/state';

export function canFormatSelection(editor: Editor): boolean {
  if (editor.isDestroyed || !editor.isEditable || editor.view.composing) return false;
  const { doc, selection } = editor.state;
  if (!(selection instanceof TextSelection) || selection.empty) return false;

  // A text selection can start outside a table and end inside it, or span a
  // picture or whiteboard. Checking only the active node misses those ranges.
  let hasText = false;
  let blocked = false;
  doc.nodesBetween(selection.from, selection.to, node => {
    if (blocked) return false;
    if (node.isText) hasText = true;
    else if (node.type.spec.code || node.type.spec.tableRole || (node.isAtom && !node.isInline)) blocked = true;
    return !blocked;
  });
  return hasText && !blocked;
}
