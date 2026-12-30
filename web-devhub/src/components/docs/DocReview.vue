<template>
  <section class="review flex flex-col gap-3" aria-label="文档评审">
    <fieldset v-if="canComment" :disabled="busy" :aria-busy="busy" class="composer min-w-0 flex flex-col gap-2">
      <div v-if="replyId" class="row">
        <span class="truncate">回复 {{ name(replyTo?.messages[0].actor_id) }} · {{ replyTo?.messages[0].body || replyTo?.anchor?.text }}</span>
        <button class="icon ml-auto" title="退出回复" @click="startReply('')"><X :size="15" /></button>
      </div>
      <template v-else>
        <div class="modes row">
          <button :aria-pressed="kind === 'comment'" @click="kind = 'comment'"><MessageSquare :size="14" /> 评论</button>
          <button :aria-pressed="kind === 'suggestion'" @click="kind = 'suggestion'"><PencilLine :size="14" /> 修订建议</button>
        </div>
        <div v-if="anchor" class="row">
          <blockquote class="flex-1 line-clamp-3" :title="anchor.text">{{ anchor.text }}</blockquote>
          <button v-if="!suggesting" class="icon" title="移除选区，改为全文评论" @click="setAnchor()"><X :size="14" /></button>
        </div>
        <div v-else class="muted">{{ suggesting ? '在同一段落内选中要修订的原文。' : '全文评论 · 也可先在正文选中文字' }}</div>
        <button v-if="canRetarget" class="text-action self-start" @click="setAnchor(selection)">改用当前选区</button>
        <div v-if="invalidAnchor" class="danger">选区过长、已失效或无法定位，请重新选择最多 12000 字。修订仅支持同一段落。</div>
        <template v-if="suggesting && anchor">
          <textarea v-if="!deleting" v-model="proposal" rows="3" class="dh-textarea" maxlength="12000" aria-label="建议替换为" placeholder="输入修订后的文字" />
          <label class="row"><input v-model="deleting" type="checkbox" /> 建议删除这段原文</label>
          <span class="muted">提出建议不会改动正文，需由编辑者接受。</span>
        </template>
      </template>
      <div v-if="draft.mentions.length" class="row flex-wrap">
        <button v-for="id in draft.mentions" :key="id" class="mention row" title="取消提及" @click="removeMention(id)">
          @{{ name(id) }} <X :size="11" />
        </button>
      </div>
      <textarea
        ref="bodyInput" v-model="draft.body" maxlength="4000" rows="3" class="dh-textarea"
        :aria-label="replyId ? '回复' : suggesting ? '修订理由（选填）' : '评论'"
        :placeholder="replyId ? '写下回复…' : suggesting ? '说明修订理由（选填）' : '写下评论，输入 @ 提及成员…'"
        @keydown="onBodyKey"
      />
      <div v-if="picking" class="picker" @keydown.esc.stop="closePicker">
        <input ref="searchInput" v-model="search" class="dh-input" aria-label="搜索用户名" placeholder="搜索用户名" @keydown.enter.prevent="pickFirst" />
        <div v-if="peopleError" class="danger">{{ peopleError }} <button class="text-action" @click="loadPeople">重试</button></div>
        <div v-else class="max-h-36 overflow-y-auto">
          <button v-for="person in suggestions" :key="person.id" @click="addMention(person.id)">@{{ person.name }}</button>
          <div v-if="!suggestions.length" class="muted mt-1">没有匹配的成员</div>
        </div>
        <p class="muted mt-1">提及不会授予文档访问权限。</p>
      </div>
      <div v-if="replyId && replyTo?.state !== 'open'" class="danger">讨论已关闭，无法继续回复。</div>
      <div class="row">
        <button class="dh-btn dh-btn--sm dh-btn--ghost" :disabled="draft.mentions.length >= 20" :aria-expanded="picking" @click="togglePicker">
          <AtSign :size="14" /> 提及
        </button>
        <button class="dh-btn dh-btn--sm dh-btn--primary ml-auto" :disabled="!canSend" title="Ctrl / ⌘ + Enter" @click="submit">
          <Send :size="13" /> {{ replyId ? '回复' : suggesting ? '提交修订' : '发送评论' }}
        </button>
      </div>
    </fieldset>
    <div v-else class="muted">仅可查看讨论，评论需申请权限。</div>

    <div class="row">
      <select v-model="filter" class="dh-select min-w-0 flex-1" aria-label="筛选讨论">
        <option value="all">全部讨论 · {{ items.length }}</option>
        <option value="open">待处理 · {{ openCount }}</option>
        <option value="closed">已处理 · {{ items.length - openCount }}</option>
        <option value="suggestion">修订建议</option>
      </select>
      <button class="dh-btn dh-btn--sm" :class="{ 'dh-btn--primary': onlyMine }" :aria-pressed="onlyMine" @click="onlyMine = !onlyMine">
        @我 · {{ mentioned.size }}
      </button>
    </div>
    <div v-if="error" role="alert" class="danger">{{ error }} <button class="text-action" @click="refresh">重试</button></div>
    <div v-else-if="loading" role="status" class="muted text-center py-3">正在加载讨论…</div>
    <div v-else-if="!visible.length" role="status" class="muted text-center py-3">{{ onlyMine ? '暂无提及我的讨论' : '暂无相关讨论' }}</div>

    <article v-for="item in visible" :id="`review-${item.id}`" :key="item.id" class="thread flex flex-col gap-2" :class="{ focused: item.id === focused }">
      <header class="row">
        <span class="dh-tag" :class="item.state === 'open' ? 'dh-tag--open' : item.state === 'rejected' ? '' : 'dh-tag--applied'">{{ stateText[item.state] }}</span>
        <span class="muted">{{ item.kind === 'suggestion' ? '修订' : item.anchor ? '划词评论' : '全文评论' }} · v{{ item.base_rev }}</span>
        <button class="icon ml-auto" title="复制讨论链接" @click="copyLink(item)"><Link2 :size="14" /></button>
      </header>
      <button v-if="item.anchor" class="quote text-left" title="定位原文" @click="locate(item.anchor)">
        <MapPin :size="13" class="float-left mt-1 mr-1" />
        <s v-if="item.kind === 'suggestion'">{{ item.anchor.text }}</s><span v-else>{{ item.anchor.text }}</span>
      </button>
      <ins v-if="item.kind === 'suggestion'" class="proposal">{{ item.proposal || '删除上述原文' }}</ins>
      <div v-for="(message, index) in item.messages" :key="message.id" :class="{ reply: index }">
        <div class="row">
          <strong class="truncate">{{ name(message.actor_id) }}</strong>
          <time :datetime="message.created_at" :title="new Date(message.created_at).toLocaleString()" class="muted shrink-0">{{ formatDate(message.created_at) }}</time>
        </div>
        <p v-if="message.mentions.length || message.body" class="body mt-1">
          <span v-for="user in message.mentions" :key="user" class="address" :class="{ mention: user === me }">@{{ name(user) }}</span>{{ message.body }}
        </p>
      </div>
      <p v-if="item.decided_by" class="muted">{{ name(item.decided_by) }} · {{ item.state === 'open' ? '已重新打开' : stateText[item.state] }}</p>
      <footer v-if="canComment && (item.state === 'open' || item.state === 'resolved')" class="row flex-wrap">
        <button v-if="item.state === 'open'" class="text-action row" :disabled="busy" @click="startReply(item.id)"><Reply :size="14" /> 回复</button>
        <button v-if="item.kind === 'comment'" class="dh-btn dh-btn--sm dh-btn--ghost ml-auto" :disabled="busy" @click="decide(item, item.state === 'open' ? 'resolve' : 'reopen')">
          <Check v-if="item.state === 'open'" :size="13" /><RotateCcw v-else :size="13" /> {{ item.state === 'open' ? '解决' : '重新打开' }}
        </button>
        <template v-else-if="canEdit">
          <button class="dh-btn dh-btn--sm ml-auto" :disabled="busy" @click="decide(item, 'reject')">拒绝</button>
          <button class="dh-btn dh-btn--sm dh-btn--primary" :disabled="busy" @click="accept(item)"><Check :size="13" /> 接受</button>
        </template>
      </footer>
    </article>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { AtSign, Check, Link2, MapPin, MessageSquare, PencilLine, Reply, RotateCcw, Send, X } from 'lucide-vue-next';
import type { DocBridge, DocDetail, DocSelection } from '@/api/documents';
import { useAppStore } from '@/stores/app';
import { useDocReviews, type Review, type ReviewAction, type ReviewKind, type ReviewPost } from './review';

const props = defineProps<{ doc: DocDetail; selection: DocSelection; bridge: DocBridge }>();
const emit = defineEmits<{ locate: [] }>();
const app = useAppStore();
const route = useRoute();
const router = useRouter();
const { items, me, people, loading, error, peopleError, refresh, loadPeople, create, reply, decide: saveDecision } = useDocReviews(props.doc.id);
const canComment = computed(() => props.doc.role !== 'viewer');
const canEdit = computed(() => props.doc.role === 'editor' || props.doc.role === 'owner');
const stateText = { open: '待处理', resolved: '已解决', accepted: '已接受', rejected: '已拒绝' };
const dateFormat = new Intl.DateTimeFormat('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' });
const formatDate = (date: string) => dateFormat.format(new Date(date));
const names = computed(() => new Map(people.value.map((p) => [p.id, p.name])));
const name = (id?: string) => id ? names.value.get(id) || id : '';
const filter = ref<'all' | 'open' | 'closed' | 'suggestion'>('all');
const onlyMine = ref(route.query.mentioned === '1');
watch(() => route.query.mentioned, (value) => { onlyMine.value = value === '1'; });
const openCount = computed(() => items.value.filter((item) => item.state === 'open').length);
const mentioned = computed(() => new Set(items.value.filter((item) => item.messages.some((m) => m.mentions.includes(me.value))).map((item) => item.id)));
const visible = computed(() => items.value.filter((item) => {
  if (onlyMine.value && !mentioned.value.has(item.id)) return false;
  if (filter.value === 'suggestion') return item.kind === 'suggestion';
  if (filter.value === 'all') return true;
  return (filter.value === 'open') === (item.state === 'open');
}));

const focused = ref('');
watch([() => route.query.review, loading], async ([id, pending]) => {
  if (typeof id !== 'string' || pending) return;
  focused.value = id;
  await nextTick();
  document.getElementById(`review-${id}`)?.scrollIntoView({ block: 'nearest' });
}, { immediate: true });

async function copyLink(item: Review) {
  const { href } = router.resolve({ path: `/docs/${props.doc.id}`, query: { panel: 'review', review: item.id } });
  const url = new URL(href, window.location.href).href;
  try {
    await navigator.clipboard.writeText(url);
    app.notify('讨论链接已复制');
  } catch {
    window.prompt('请复制讨论链接', url);
  }
}

const busy = ref(false);
const replyId = ref('');
const replyTo = computed(() => items.value.find((item) => item.id === replyId.value));
const kind = ref<ReviewKind>('comment');
const suggesting = computed(() => !replyId.value && kind.value === 'suggestion');
const anchor = ref<DocSelection>();
const proposal = ref('');
const deleting = ref(false);
const drafts = reactive(new Map<string, ReviewPost>([['', { body: '', mentions: [] }]]));
const draft = computed(() => drafts.get(replyId.value)!);
const bodyInput = ref<HTMLTextAreaElement>();
const picking = ref(false);
const search = ref('');
const searchInput = ref<HTMLInputElement>();
const suggestions = computed(() => people.value.filter((p) => !draft.value.mentions.includes(p.id) && p.name.toLowerCase().includes(search.value.trim().toLowerCase())).slice(0, 20));

function setAnchor(selection?: DocSelection) {
  anchor.value = selection?.text.trim() ? { ...selection } : undefined;
  proposal.value = anchor.value?.text || '';
  deleting.value = false;
}

// Do not silently move an in-progress comment to another selection.
watch(() => props.selection, (sel) => {
  if (replyId.value || busy.value || deleting.value || proposal.value !== (anchor.value?.text || '')) return;
  if ((!suggesting.value || anchor.value) && (draft.value.body || draft.value.mentions.length)) return;
  setAnchor(sel);
}, { immediate: true });
const canRetarget = computed(() => props.selection.text.trim() && (
  !anchor.value || anchor.value.epoch !== props.selection.epoch || anchor.value.startRel !== props.selection.startRel ||
  anchor.value.endRel !== props.selection.endRel || anchor.value.text !== props.selection.text
));
const invalidAnchor = computed(() => {
  const a = anchor.value;
  return a && (a.epoch !== props.doc.epoch || !a.startRel || !a.endRel ||
    (suggesting.value && !a.blockId) || a.text.length > 12000);
});
const canSend = computed(() => {
  if (busy.value || !canComment.value) return false;
  if (replyId.value) return replyTo.value?.state === 'open' && !!draft.value.body.trim();
  if (invalidAnchor.value) return false;
  if (!suggesting.value) return !!draft.value.body.trim();
  return !!anchor.value && (deleting.value || (!!proposal.value.trim() && proposal.value !== anchor.value.text));
});

function startReply(id: string) {
  if (!drafts.has(id)) drafts.set(id, { body: '', mentions: [] });
  replyId.value = id;
  picking.value = false;
  nextTick(() => bodyInput.value?.focus());
}

function closePicker() {
  picking.value = false;
  bodyInput.value?.focus();
}

function togglePicker() {
  if (picking.value) return closePicker();
  search.value = '';
  picking.value = true;
  nextTick(() => searchInput.value?.focus());
}

function addMention(id: string) {
  draft.value.mentions.push(id);
  closePicker();
}

function pickFirst(event: KeyboardEvent) {
  if (!event.isComposing && suggestions.value.length) addMention(suggestions.value[0].id);
}

function removeMention(id: string) {
  draft.value.mentions = draft.value.mentions.filter((user) => user !== id);
}

function onBodyKey(event: KeyboardEvent) {
  if (event.isComposing) return;
  if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
    event.preventDefault();
    void submit();
  } else if (event.key === '@' && draft.value.mentions.length < 20) {
    const pos = bodyInput.value?.selectionStart || 0;
    if (!pos || /\s/.test(draft.value.body[pos - 1])) {
      event.preventDefault();
      togglePicker();
    }
  }
}

async function mutate(work: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  try {
    await work();
  } catch (err) {
    app.notify(err instanceof Error ? err.message : '评审操作失败', 'danger');
  } finally {
    await refresh();
    busy.value = false;
  }
}

const stale = '原文已变更或无法唯一定位，请核对后重新选择。';
function locate(sel: DocSelection) {
  if (!props.bridge.locate(sel)) app.notify(stale, 'danger');
  else emit('locate');
}

async function submit() {
  if (!canSend.value) return;
  await mutate(async () => {
    const id = replyId.value;
    const post = draft.value;
    if (id) {
      await reply(id, post);
      focused.value = id;
      drafts.delete(id);
      replyId.value = '';
    } else {
      const selected = anchor.value;
      const head = selected && canEdit.value ? await props.bridge.flush() : props.doc;
      if (selected && (selected.epoch !== head.epoch || !props.bridge.locate(selected))) throw new Error(stale);
      const result = await create({
        ...post, kind: kind.value, anchor: selected, base_rev: head.rev,
        proposal: suggesting.value ? (deleting.value ? '' : proposal.value) : undefined,
      });
      focused.value = result.id;
      drafts.set('', { body: '', mentions: [] });
      setAnchor();
      filter.value = 'all';
      onlyMine.value = false;
    }
    picking.value = false;
    app.notify(id ? '回复已发送' : '已提交评审');
  });
}

function decide(item: Review, action: ReviewAction) {
  return mutate(async () => {
    await saveDecision(item.id, action);
    focused.value = item.id;
  });
}

function accept(item: Review) {
  return mutate(async () => {
    await props.bridge.flush();
    if (!item.anchor || !props.bridge.replace(item.anchor, item.proposal, item.id)) throw new Error(stale);
    await props.bridge.flush();
    focused.value = item.id;
    app.notify('已接受修订并保存正文');
  });
}
</script>

<style scoped>
.review { font-size: 13px; color: var(--ink-body); overflow-wrap: anywhere; }
.row, .modes button, .icon { display: flex; align-items: center; gap: 8px; min-width: 0; }
.composer { padding-bottom: 16px; border-bottom: 1px solid var(--rule); }
.thread { border-top: 1px solid var(--rule); padding-block: 12px; }
.thread.focused { border-color: var(--accent); background: var(--accent-soft); margin-inline: -8px; padding-inline: 8px; }
.modes { gap: 4px; }
.modes button { flex: 1; justify-content: center; padding: 4px; border-radius: var(--radius-sm); min-height: var(--control-height); }
.modes button[aria-pressed="true"] { color: var(--accent); background: var(--accent-soft); font-weight: 600; }
.review button:not(:disabled) { cursor: pointer; }
.icon { justify-content: center; flex: none; width: var(--control-height); height: var(--control-height); color: var(--ink-3); border-radius: var(--radius-sm); }
.icon:hover, .picker button:hover, .picker button:focus { background: var(--surface-1); color: var(--accent); }
.picker { padding: 8px; border: 1px solid var(--rule); border-radius: var(--radius); }
.picker button { display: block; width: 100%; text-align: left; padding: 5px; }
.muted { color: var(--ink-3); font-size: 12px; }
.danger, s { color: var(--dot-danger); }
.text-action, .mention, .address { color: var(--accent); }
.text-action:hover { text-decoration: underline; }
.address { margin-right: 5px; }
.mention { padding: 2px 5px; background: var(--accent-soft); border-radius: var(--radius-sm); }
.reply { border-left: 2px solid var(--rule-strong); padding-left: 10px; }
.body, .quote, blockquote, .proposal { white-space: pre-wrap; }
.quote, blockquote, .proposal { background: var(--surface-1); border-left: 2px solid var(--surface-3); border-radius: 3px; padding: 6px 8px; color: var(--ink-2); max-height: 10rem; overflow-y: auto; }
.quote:hover { border-color: var(--accent); }
.proposal { color: var(--dot-ok); background: var(--alert-ok-bg); border-color: var(--dot-ok); text-decoration: none; }
@media (pointer: coarse) {
  .icon, .modes button, .picker button, button.mention, .text-action, .quote, label.row { min-height: 44px; min-width: 44px; }
}
</style>
