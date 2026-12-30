import { afterEach, describe, expect, it } from 'vitest';
import { Editor } from '@tiptap/core';
import * as Y from 'yjs';
import { EditorSession } from '@/components/docs/editorSession';
import { applyProjection, projectionPatch } from '@/components/docs/editorProjection';
import { contentExtensions, initializeDocument } from '@/components/docs/editorContent';
import { encode } from '@/components/docs/editorEncoding';
import { yXmlFragmentToProseMirrorRootNode } from '@tiptap/y-tiptap';
import type { DocDetail } from '@/api/documents';

const doc: DocDetail = {
  id: 'refund', title:'退款规则', workspace_id:'finance', owner_id:'u:1', kind:'doc', role:'owner', rev:1,
  epoch:0, published_rev:0, source_rev:0, updated_at:'', favorite:false, trashed:false, markdown:'原文', y_state:'',
};
const cleanup: (()=>void)[] = [];
afterEach(() => { while (cleanup.length) cleanup.pop()!(); });

describe('协作投影', () => {
  it.each([
    ['前文\u{20000}校验', '前文\u{20001}校验'], ['原文', ''], ['', '新建'],
    ['相同', '相同'], ['a\u{20000}x','b\u{20000}x'], ['共享前缀甲尾', '共享前缀乙尾'],
  ])('按 Unicode 码点拼接 %s → %s', (before, after) => {
    expect(applyProjection(before, projectionPatch(before,after))).toBe(after);
  });
  it('大段未变正文不会再次进入上传补丁', () => {
    const before='需求'.repeat(10000);
    expect(projectionPatch(before, before+'。')).toEqual({prefix:20000,suffix:0,text:'。'});
  });
  it('各标签首次打开未初始化正文时生成兼容状态，合并不重复插入模板', () => {
    const a = new Y.Doc(), b = new Y.Doc();
    initializeDocument(doc,a); initializeDocument(doc,b);
    const editor = new Editor({element:null, extensions:contentExtensions(doc.id)});
    cleanup.push(()=>{a.destroy();b.destroy();editor.destroy()});
    Y.applyUpdate(a,Y.encodeStateAsUpdate(b));
    const content = yXmlFragmentToProseMirrorRootNode(a.getXmlFragment('default'), editor.schema);
    expect(content.textContent).toBe('原文');
    expect(content.childCount).toBe(1);
  });
  it('已确认的远端状态不回传，本地事务未确认时阻止关闭，断连暂停编辑', () => {
    const remote = new Y.Doc();
    initializeDocument(doc,remote);
    const session = new EditorSession({...doc, y_state:encode(Y.encodeStateAsUpdate(remote))}, {
      saved(){}, status(){}, warn(){}, editable(){},
    });
    const editor = new Editor({element:null, extensions:contentExtensions(doc.id)});
    cleanup.push(()=>{session.close();remote.destroy()});
    session.start(editor);
    remote.getText('note').insert(0,'远端');
    Y.applyUpdate(session.live,Y.encodeStateAsUpdate(remote));
    expect(session.pending).toBe(false);
    session.live.getText('note').insert(0,'本地');
    const close = new Event('beforeunload',{cancelable:true});
    window.dispatchEvent(close);
    expect(close.defaultPrevented).toBe(true);
    window.dispatchEvent(new Event('offline'));
    expect(session.canEdit).toBe(false);
    expect(session.pending).toBe(true);
  });
});
