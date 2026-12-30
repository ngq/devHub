import { describe, it, expect } from 'vitest';
import { mount } from '@vue/test-utils';
import { getSchema } from '@tiptap/core';
import { prosemirrorToYXmlFragment } from '@tiptap/y-tiptap';
import * as Y from 'yjs';
import DocumentSnapshot from '@/components/docs/DocumentSnapshot.vue';
import { contentExtensions } from '@/components/docs/editorContent';
import { encode } from '@/components/docs/editorEncoding';
import type { DocDetail } from '@/api/documents';

describe('历史快照',()=>{
  it('按不可变状态还原排版和高级块，而非展示当前文档或文字摘要', async()=>{
    const schema = getSchema(contentExtensions('A'));
    const root = schema.node('doc',null,[
      schema.node('paragraph',null,[schema.text('冻结前的规则',[schema.mark('bold')])]),
      schema.node('expressBlock',{kind:'board'},[
        schema.node('expressField',{name:'node:a'},[schema.node('expressA',{value:'会议结论'})]),
        schema.node('expressField',{name:'pos:a'},[schema.node('expressA',{value:'15,20'})]),
      ]),
    ]);
    const source = new Y.Doc();
    prosemirrorToYXmlFragment(root,source.getXmlFragment('default'));
    const doc:DocDetail = {id:'A',title:'旧版',role:'viewer',kind:'doc',owner_id:'u:1',workspace_id:'ws',rev:12,source_rev:1,published_rev:12,updated_at:'',favorite:false,trashed:false,epoch:0,markdown:'不同的纯文本',y_state:encode(Y.encodeStateAsUpdate(source))};
    source.destroy();
    const view=mount(DocumentSnapshot,{props:{doc}});
    try {
      await view.vm.$nextTick();
      expect(view.get('strong').text()).toBe('冻结前的规则');
      expect(view.get('[aria-label="历史版本正文"]').attributes('contenteditable')).toBe('false');
      expect(view.get('.express').text()).toContain('会议结论');
      expect(view.text()).not.toContain(doc.markdown);
    } finally {view.unmount()}
  });
});
