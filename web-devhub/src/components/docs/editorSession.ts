import type { Editor } from '@tiptap/core';
import type { Node } from '@tiptap/pm/model';
import { initProseMirrorDoc, updateYFragment } from '@tiptap/y-tiptap';
import * as Y from 'yjs';
import { Awareness, applyAwarenessUpdate, encodeAwarenessUpdate } from 'y-protocols/awareness';
import { ApiError } from '@/api/client';
import { docsApi, type DocDetail } from '@/api/documents';
import { initializeDocument, projectMarkdown } from './editorContent';
import { decode, encode } from './editorEncoding';
import { applyProjection, projectionPatch } from './editorProjection';

type Role = DocDetail['role'];
interface Callbacks {
  saved(doc: DocDetail): void;
  status(text: string): void;
  warn(text: string): void;
  editable(value: boolean): void;
}

function writable(role: Role) {
  return role === 'owner' || role === 'editor';
}

// CollaborationCaret consumes awareness and UniqueID waits for the provider's
// initial "synced" event before assigning any missing identifiers.
class SyncProvider extends EventTarget {
  constructor(readonly awareness: Awareness) { super(); }
  on(name: string, fn: EventListener) { this.addEventListener(name, fn); }
  off(name: string, fn: EventListener) { this.removeEventListener(name, fn); }
}

export class EditorSession {
  readonly live = new Y.Doc();
  readonly provider = new SyncProvider(new Awareness(this.live));
  private disconnected = false;
  private head: DocDetail;
  private editor?: Editor;
  private readonly updates: Uint8Array[] = [];
  private initialized: boolean;
  private superseded = false;
  private inflight?: Promise<void>;
  private timer?: number;
  private due = 0;
  private closed = false;
  private failures = 0;
  private proposal?: { rev: number; decision_id: string; update: Uint8Array; markdown: string };

  constructor(doc: DocDetail, private callbacks: Callbacks) {
    this.initialized = !!doc.y_state;
    this.head = { ...doc };
    initializeDocument(this.head, this.live);
  }

  get epoch() { return this.head.epoch; }
  get canEdit() { return writable(this.head.role) && !this.superseded && !this.disconnected && !this.proposal && !this.closed; }
  get pending() { return this.dirty || !!this.proposal; }
  private get dirty() { return this.updates.length !== 0; }

  start(editor: Editor) {
    this.editor = editor;
    editor.on('create', () => this.provider.dispatchEvent(new Event('synced')));
    this.live.on('update', (_update: Uint8Array, _origin: unknown, _doc: Y.Doc, tr: Y.Transaction) => {
      // Remote edits and accepted suggestions are already committed on the server.
      if (!tr.local || this.closed || !writable(this.head.role)) return;
      this.updates.push(_update);
      this.callbacks.status('待保存');
      if (!this.failures && !this.inflight) this.schedule(430);
    });
    window.addEventListener('online', this.wake);
    window.addEventListener('offline', this.disconnect);
    window.addEventListener('beforeunload', this.beforeUnload);
    document.addEventListener('visibilitychange', this.wake);
    this.setEditable();
    this.schedule(0);
  }

  private setEditable() {
    if (this.closed) return;
    if (this.editor && this.editor.isEditable !== this.canEdit) this.editor.setEditable(this.canEdit, false);
    this.callbacks.editable(this.canEdit);
  }

  setRole(role: Role) {
    if (role === this.head.role || this.closed) return;
    if (!writable(role) && writable(this.head.role)) {
      this.callbacks.warn(this.dirty ? '编辑权限已变更，修改未保存，请在离开前复制需要的内容' : '编辑权限已变更，文档已切换为只读');
    }
    this.head = { ...this.head, role };
    this.setEditable();
  }

  // Keep suggestions entirely outside the live Y.Doc until the locked server
  // transaction accepts both the decision and the new document.
  stageDecision(decisionId: string, replacement: Node): boolean {
    if (!this.editor || !this.canEdit || this.dirty || this.inflight || !this.initialized) return false;
    const staged = new Y.Doc();
    try {
      Y.applyUpdate(staged, Y.encodeStateAsUpdate(this.live));
      const fragment = staged.getXmlFragment('default');
      const { doc, meta } = initProseMirrorDoc(fragment, this.editor.schema);
      if (!doc.eq(this.editor.state.doc)) return false;
      updateYFragment(staged, fragment, replacement, meta);
      this.proposal = {
        decision_id: decisionId, rev: this.head.rev,
        update: Y.encodeStateAsUpdate(staged, Y.encodeStateVector(this.live)), markdown: projectMarkdown(this.editor, replacement),
      };
      this.setEditable();
      return true;
    } finally {
      staged.destroy();
    }
  }

  private schedule(delay: number) {
    if (this.closed) return;
    if (this.superseded) return;
    const due = Date.now() + delay;
    if (this.timer && this.due <= due) return;
    this.due = due;
    window.clearTimeout(this.timer);
    this.timer = window.setTimeout(this.poll, delay);
  }

  private wake = () => this.schedule(0);
  private disconnect = () => {
    this.disconnected = true;
    this.setEditable();
    this.callbacks.status(this.pending ? '连接中断 · 修改未保存，请勿关闭' : '连接中断 · 已暂停编辑');
  };

  private beforeUnload = (event: BeforeUnloadEvent) => {
    if (!this.pending) return;
    event.preventDefault();
    event.returnValue = true;
  };

  private poll = () => {
    if (this.closed) return;
    // exchange() publishes connection failures to the status bar; explicit
    // flush callers also receive the error and may not proceed with delivery.
    void this.send().catch((error: Error) => {
      if (!this.closed && this.failures === 1 && this.dirty) this.callbacks.warn(error.message);
    });
  };

  private send() {
    if (this.inflight) return this.inflight;
    window.clearTimeout(this.timer);
    this.timer = undefined;
    this.inflight = this.exchange().finally(() => {
      this.inflight = undefined;
      const interval = this.failures ? Math.min(15000, 1000 * 2 ** this.failures)
        : (this.dirty || this.proposal) && writable(this.head.role) ? 300 : document.hidden ? 9000 : 1100;
      this.schedule(interval);
    });
    return this.inflight;
  }

  private async exchange() {
    const { head, proposal, editor } = this;
    const sent = this.updates.length;
    const writing = writable(head.role) && (sent > 0 || !this.initialized || !!proposal);
    const { awareness } = this.provider;
    try {
      if (proposal && (!writing || head.rev !== proposal.rev)) throw new Error('文档已变更，请重新核对建议');
      if (writing && !this.disconnected) this.callbacks.status('保存中…');
      if (!editor) throw new Error('文档未打开');
      const markdown = writing ? proposal?.markdown ?? projectMarkdown(editor) : head.markdown;
      // The first writer establishes the deterministic seed. Afterwards only
      // local updates up to this request's watermark may be acknowledged.
      const delta = writing ? proposal?.update ?? (!this.initialized ? Y.encodeStateAsUpdate(this.live)
        : sent === 1 ? this.updates[0] : Y.mergeUpdates(this.updates)) : undefined;
      const response = await docsApi.sync(head.id, {
        client: String(this.live.clientID), epoch: head.epoch, rev: head.rev,
        awareness: encode(encodeAwarenessUpdate(awareness, [awareness.clientID])),
        ...(delta && { delta: encode(delta), patch: projectionPatch(head.markdown, markdown), decision_id: proposal?.decision_id }),
      });
      if (this.closed) return;
      const { rev, title, role, req_id, source_rev, published_rev, updated_at } = response;
      if (response.epoch !== head.epoch) {
        this.superseded = true;
        this.setEditable();
        if (this.dirty) {
          this.callbacks.status('其他成员已恢复版本，当前修改未保存。请复制后刷新');
          this.callbacks.warn('当前内容未合入恢复版本，请先复制未提交的修改，再刷新页面');
        } else if (response.head) {
          this.callbacks.saved({ ...response.head, file_sources: head.file_sources });
        }
        return;
      }
      const changed = role !== head.role || title !== head.title || rev !== head.rev || req_id !== head.req_id
        || source_rev !== head.source_rev || published_rev !== head.published_rev;
      this.setRole(role);
      let projection = head.markdown;
      if (response.saved) {
        this.updates.splice(0, sent);
        if (proposal) Y.applyUpdate(this.live, proposal.update);
        projection = markdown;
        this.initialized = true;
      } else if (response.head) {
        projection = response.head.markdown;
        if (response.head.y_state) Y.applyUpdate(this.live, decode(response.head.y_state));
        this.initialized = !!response.head.y_state;
      } else if (response.updates?.length) {
        Y.transact(this.live, () => {
          for (const item of response.updates!) {
            Y.applyUpdate(this.live, decode(item.delta));
            projection = applyProjection(projection, item.patch);
          }
        }, 'sync', false);
        this.initialized = true;
      }
      if (changed) {
        this.head = { ...this.head, rev, title, role, req_id, source_rev, published_rev, updated_at,
          markdown: projection, y_state: rev === head.rev ? head.y_state : '' };
        this.callbacks.saved(this.head);
      }
      for (const peer of response.peers || []) {
        try {
          applyAwarenessUpdate(awareness, decode(peer), 'remote');
        } catch {
          // An invalid ephemeral presence packet must never fail a content save.
          continue;
        }
      }
      this.failures = 0;
      if (this.disconnected) {
        this.disconnected = false;
        this.setEditable();
      }
      this.callbacks.status(this.dirty ? (writable(this.head.role) ? '待保存' : '只读 · 修改未保存')
        : writable(this.head.role) ? '已保存' : '只读');
      if (proposal && !response.saved) throw new Error('文档已变更，未应用建议，请重新核对');
    } catch (error) {
      if (this.closed) return;
      this.failures++;
      if (error instanceof ApiError && [401, 403, 404].includes(error.status)) {
        this.setRole('viewer');
        this.callbacks.saved(this.head);
      }
      // Keep validation failures editable so the author can shorten an oversized document.
      if (error instanceof TypeError || error instanceof DOMException || (error instanceof ApiError && error.status >= 500)) {
        this.disconnect();
      } else {
        this.disconnected = false;
        this.setEditable();
        this.callbacks.status(this.dirty ? '未保存 · 请检查修改' : '同步失败');
      }
      throw error;
    } finally {
      if (proposal) {
        this.proposal = undefined;
        this.setEditable();
      }
    }
  }

  async flush(): Promise<DocDetail> {
    for (let attempt = 0; attempt < 6; attempt++) {
      if (this.closed || this.superseded) throw new Error('当前版本已关闭，请刷新文档');
      await this.send();
      if (this.closed || this.superseded) throw new Error('文档已切换版本，请重新核对');
      if (!this.dirty && !this.proposal && (this.initialized || !this.canEdit)) {
        if (!this.head.y_state && this.initialized) this.head.y_state = encode(Y.encodeStateAsUpdate(this.live));
        return this.head;
      }
      if (!writable(this.head.role)) throw new Error('当前没有编辑权限，修改未保存');
    }
    throw new Error('多人同时修改，尚未完成合并，请稍后再试');
  }

  close() {
    this.closed = true;
    window.clearTimeout(this.timer);
    window.removeEventListener('online', this.wake);
    window.removeEventListener('offline', this.disconnect);
    window.removeEventListener('beforeunload', this.beforeUnload);
    document.removeEventListener('visibilitychange', this.wake);
    this.editor?.destroy();
    this.live.destroy();
  }
}
