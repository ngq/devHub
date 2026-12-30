import { it, expect } from 'vitest';
import { getSchema } from '@tiptap/core';
import { prosemirrorToYXmlFragment } from '@tiptap/y-tiptap';
import * as Y from 'yjs';
import { contentExtensions } from '@/components/docs/editorContent';
import { encode } from '@/components/docs/editorEncoding';
import { enrichHandoff, type FrozenHandoff } from '@/components/docs/frozenHandoff';

it('冻结交付保留底图与整条笔迹，即使正文摘要被截短', () => {
  const schema = getSchema(contentExtensions('base'));
  const points = Array.from({length:27},(_,i)=>`${i},${3*i}`).join(' ');
  const root = schema.node('doc',null,[
    schema.node('image',{src:'/docs/base/files/file1',alt:'审批流程'}),
    schema.node('expressBlock',{kind:'board'},[
      schema.node('expressField',{name:'ink:first'},[schema.node('expressA',{value:points})]),
    ]),
  ]);
  const source = new Y.Doc();
  prosemirrorToYXmlFragment(root,source.getXmlFragment('default'));
  const handoff: FrozenHandoff = {doc_id:'base',editor:{y_state:encode(Y.encodeStateAsUpdate(source)), files:[{id:'file1',content_type:'image/png',content:'YWJj'}]}};
  source.destroy();
  enrichHandoff(handoff);
  expect(handoff.editor?.html).toContain('data:image/png;base64,YWJj');
  expect(handoff.editor?.html).toContain(points);
  expect(handoff.editor?.json).toEqual(root.toJSON());
});
