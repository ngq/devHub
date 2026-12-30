<template>
  <section class="assistant" :aria-busy="!!busy" aria-label="需求助手">
    <span v-if="preview" class="dh-tag self-start">{{ mode.label }} · v{{ preview.rev }}</span>
    <p v-if="!editable" class="note">需要文档编辑权限才能生成建议或转入需求。</p>
    <template v-else-if="!preview">
      <div class="modes">
        <button
          v-for="option in orderedModes" :key="option.id" type="button"
          class="dh-btn dh-btn--sm" :aria-pressed="mode.id === option.id" :disabled="!!busy"
          @click="action = option.id; error = ''; message = ''"
        >
          <component :is="option.icon" :size="14" />{{ option.label }}
        </button>
      </div>
      <div v-if="hasSelection" class="context">
        <label class="row">
          <input v-model="useSelection" type="checkbox" :disabled="!!busy || requireSelection" />
          针对选文 · {{ selection.text.length }} 字
        </label>
        <blockquote v-if="useSelection">{{ selection.text }}</blockquote>
      </div>
      <p v-else-if="requireSelection" class="note">请在文档中选中需要澄清的文字。</p>
      <p v-if="oversizedSelection" class="warning">选文超过 4000 字，请分段选择。</p>
      <label class="stack">
        <span>{{ manual ? '澄清问题' : '补充说明（选填）' }}</span>
        <textarea
          ref="instructionInput" v-model="instruction" class="dh-textarea" rows="3" maxlength="2000"
          :placeholder="mode.hint" :disabled="!!busy"
        />
      </label>
      <p class="note">
        {{ manual ? '仅整理选文与问题，不调用模型。' : '生成时会保存文档，并将标题、正文上下文及说明发送给已配置的模型。图片数据不会发送。' }}
        预览不会改写正文或创建需求条目。
      </p>
      <button type="button" class="dh-btn dh-btn--primary" :disabled="!canGenerate || !!busy" @click="generate">
        <LoaderCircle v-if="busy" :size="15" class="animate-spin" />
        <component :is="mode.icon" v-else :size="15" />
        {{ busy ? '正在生成…' : manual ? '预览澄清问题' : '生成建议' }}
      </button>
    </template>
    <template v-else>
      <div class="row between">
        <span class="note">{{ preview.model ? `由 ${preview.model} 生成，请核实` : '手动整理 · 未调用模型' }}</span>
        <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" :disabled="!!busy" @click="discard">
          <X :size="13" />放弃预览
        </button>
      </div>
      <p v-if="preview.truncated" class="warning">正文较长，模型只参考了部分上下文。</p>
      <p v-if="stale" class="warning">文档已更新，不能直接使用旧建议。请复制所需内容后重新生成。</p>
      <details v-if="preview.selection" class="context">
        <summary>原选文</summary>
        <blockquote>{{ preview.selection.text }}</blockquote>
      </details>
      <select
        v-if="preview.items.length > 1" v-model="index" class="dh-select" aria-label="选择建议"
        :disabled="!!busy" @change="resetView"
      >
        <option :value="-1">全部建议（{{ preview.items.length }} 项）</option>
        <option v-for="(candidate, i) in preview.items" :key="i" :value="i">
          {{ i + 1 }}. {{ candidate.receipt ? '已转入 · ' : '' }}{{ candidate.title || '未命名建议' }}
        </option>
      </select>
      <div class="row between">
        <strong>{{ editing ? '编辑 Markdown' : '内容预览' }}</strong>
        <div class="row">
          <button type="button" class="dh-btn dh-btn--sm dh-btn--ghost" @click="copySuggestion">
            <Copy :size="13" />复制
          </button>
          <button
            v-if="item && !item.receipt" type="button" class="dh-btn dh-btn--sm"
            :disabled="!!busy" @click="editing = !editing"
          >
            <component :is="editing ? Eye : Pencil" :size="13" />{{ editing ? '预览' : '编辑' }}
          </button>
        </div>
      </div>
      <textarea
        v-if="editing && item" v-model="item.text" class="dh-textarea" rows="10"
        maxlength="12000" aria-label="建议正文" :disabled="!!busy"
      />
      <article v-else class="dh-prose suggestion" v-html="rendered" />
      <p v-if="!item" class="note">选择单项可分别编辑或转入需求。</p>
      <div class="row apply">
        <button type="button" class="dh-btn dh-btn--primary" :disabled="!canApply" @click="apply(false)">
          <TextCursorInput :size="14" />{{ item ? '在光标处插入' : '全部插入' }}
        </button>
        <button v-if="preview.selection" type="button" class="dh-btn" :disabled="!canApply" @click="apply(true)">
          <Replace :size="14" />替换原选文
        </button>
      </div>
      <p v-if="preview.selection" class="note">插入保留原文；替换仅改写原选区。两者均保留 Markdown 排版。</p>
      <template v-if="item">
        <div v-if="item.receipt" class="receipt stack" role="status">
          <span>{{ item.receipt.replayed ? '已转入，无需重复提交' : '转入成功' }} · {{ item.receipt.code }}</span>
          <RouterLink
            v-if="item.receipt.entry_id" class="accent"
            :to="{ name: 'req-clarify', params: { reqId: preview.req_id }, query: { entry: item.receipt.entry_id } }"
          >查看{{ item.receipt.decision_id ? '决策关联的' : '' }}澄清条目 ↗</RouterLink>
          <RouterLink v-else class="accent" :to="{ name: 'req-artifacts', params: { reqId: preview.req_id } }">
            在产物列表中查看「{{ item.title }}」↗
          </RouterLink>
        </div>
        <p v-else-if="!doc.req_id || !preview.req_id" class="note">未关联需求。可先插入或复制建议，在交付面板关联需求后再转入。</p>
        <p v-else-if="doc.req_id !== preview.req_id" class="warning">关联需求已改变，请重新生成建议。</p>
        <details v-else class="transfer" :open="manual">
          <summary>转入关联需求</summary>
          <div class="stack">
            <label class="stack">转入目标
              <select v-model="item.target" class="dh-select" :disabled="!!busy">
                <option value="clarification">澄清条目</option>
                <option value="decision">业务规则 · 待决决策</option>
                <option value="test_case">测试用例草稿</option>
              </select>
            </label>
            <label class="stack">标题
              <input v-model="item.title" class="dh-input" maxlength="120" :disabled="!!busy" />
            </label>
            <p class="note">{{ targetHint[item.target] }}</p>
            <p class="note">确认后，需求 {{ preview.req_id }} 的成员可见标题、建议正文与来源文档链接（v{{ preview.rev }}），不会发布整篇文档。</p>
            <button
              type="button" class="dh-btn" :disabled="!canApply || !item.title.trim()" @click="transfer"
            >
              <ArrowRightCircle :size="14" />{{ busy === 'transfer' ? '转入中…' : '确认转入' }}
            </button>
          </div>
        </details>
      </template>
    </template>
    <p v-if="error" class="warning" role="alert">{{ error }}</p>
    <p v-else-if="message" class="success" role="status">{{ message }}</p>
    <div v-if="editable && !preview && examples.length" class="stack examples" role="group" aria-label="提问示例">
      <strong>{{ perspective.profile.label }} · 提问示例</strong>
      <div v-if="perspective.ordered.length > 1" class="row example-tabs" role="group" aria-label="示例视角">
        <button
          v-for="role in perspective.ordered" :key="role" type="button" class="dh-btn dh-btn--sm"
          :aria-pressed="exampleRole === role" @click="exampleRole = role"
        >{{ profiles[role].label }}</button>
      </div>
      <p class="note">{{ instruction ? '清空输入后可填入示例。' : '点击填入对应模式和说明，修改后再生成。' }}</p>
      <button
        v-for="example in examples" :key="example.mode.id" type="button" class="dh-btn dh-btn--sm"
        :disabled="!!busy || !!instruction" @click="useExample(example.mode.id, example.instruction)"
      >
        <span class="accent">{{ example.mode.label }}</span>{{ example.instruction }}
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { ArrowRightCircle, Copy, Eye, LoaderCircle, Pencil, Replace, TextCursorInput, X } from 'lucide-vue-next';
import type { DocBridge, DocDetail, DocSelection } from '@/api/documents';
import { profiles } from '@/perspectives';
import { usePerspectiveStore } from '@/stores/perspective';
import {
  assistantModes, generateSuggestions, renderSuggestion, transferSuggestion,
  type AssistantAction, type SuggestionPreview,
} from './assistant';

const props = defineProps<{ doc: DocDetail; selection: DocSelection; bridge: DocBridge }>();
const emit = defineEmits<{ refresh: [] }>();
const targetHint = {
  clarification: '创建一条待澄清问题，进入需求澄清列表。',
  decision: '新建一条未决决策和关联的澄清条目，不会自动确认规则。',
  test_case: '新建未确认的测试用例产物。可在正文注明 ac.1、rules.xxx 等锚点，便于后续追溯。',
};
const editable = computed(() => props.doc.role === 'owner' || props.doc.role === 'editor');
const perspective = usePerspectiveStore();
const exampleRole = ref(perspective.active);
watch(() => perspective.ordered, (roles, previous) => {
  if (roles[0] !== previous[0] || !roles.some(role => role === exampleRole.value)) {
    exampleRole.value = perspective.active;
  }
});
function assistantMode(id: AssistantAction) {
  return assistantModes.find(option => option.id === id)!;
}
const examples = computed(() => profiles[exampleRole.value].ai.map(({ action, instruction }) => ({
  mode: assistantMode(action), instruction,
})));
const orderedModes = computed(() => {
  const primary = profiles[perspective.active].ai;
  if (!primary.length) return assistantModes;
  const first = primary.map(example => assistantMode(example.action));
  return first.concat(assistantModes.filter(option => !first.includes(option)));
});
const action = ref<AssistantAction>('draft');
const mode = computed(() => assistantMode(action.value));
const manual = computed(() => action.value === 'manual');
const instruction = ref('');
const instructionInput = ref<HTMLTextAreaElement>();
const hasSelection = computed(() => !!props.selection.text.trim());
const requireSelection = computed(() => manual.value || action.value === 'clarify');
const useSelection = ref(true);
watch(requireSelection, required => { if (required) useSelection.value = true; });
const oversizedSelection = computed(() => useSelection.value && props.selection.text.length > 4000);
const canGenerate = computed(() => (!requireSelection.value || hasSelection.value)
  && !oversizedSelection.value && (!manual.value || !!instruction.value.trim()));
const preview = ref<SuggestionPreview>();
const index = ref(0);
const item = computed(() => preview.value?.items[index.value]);
const text = computed(() => item.value?.text ?? preview.value?.items.map(candidate => candidate.text).join('\n\n') ?? '');
const rendered = computed(() => renderSuggestion(text.value));
const stale = computed(() => preview.value && (preview.value.rev !== props.doc.rev ||
  (preview.value.selection && preview.value.selection.epoch !== props.doc.epoch)));
const editing = ref(false);
const busy = ref('');
const error = ref('');
const message = ref('');
const canApply = computed(() => !busy.value && !stale.value && !!text.value.trim());
let closed = false;
onBeforeUnmount(() => { closed = true; });

function resetView() {
  editing.value = false;
  error.value = '';
  message.value = '';
}

function useExample(id: AssistantAction, prompt: string) {
  if (busy.value || instruction.value) return;
  action.value = id;
  instruction.value = prompt;
  resetView();
  instructionInput.value?.focus();
}

function discard() {
  preview.value = undefined;
  resetView();
}

async function withSavedDoc(operation: string, task: (doc: DocDetail) => Promise<void>) {
  if (busy.value || !editable.value) return;
  busy.value = operation;
  error.value = '';
  message.value = '';
  try {
    const saved = await props.bridge.flush();
    if (closed || saved.id !== props.doc.id) return;
    if (saved.role !== 'owner' && saved.role !== 'editor') throw new Error('当前没有文档编辑权限');
    if (preview.value && (preview.value.rev !== saved.rev || saved.epoch !== props.doc.epoch || stale.value)) {
      throw new Error('文档已更新，请复制所需内容后重新生成。');
    }
    await task(saved);
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '操作失败，请重试';
  } finally {
    busy.value = '';
  }
}

function generate() {
  if (!canGenerate.value) return;
  const selection = hasSelection.value && useSelection.value ? { ...props.selection } : undefined;
  return withSavedDoc('generate', async saved => {
    if (selection && (selection.epoch !== saved.epoch || !props.bridge.locate(selection))) {
      throw new Error('原选文已变化或无法唯一定位，请重新选择。');
    }
    preview.value = await generateSuggestions(saved, action.value, instruction.value.trim(), selection);
    index.value = 0;
  });
}

function apply(replace: boolean) {
  if (!canApply.value) return;
  const source = preview.value?.selection;
  return withSavedDoc('apply', async () => {
    if (replace) {
      if (!source || !props.bridge.replace(source, text.value)) {
        throw new Error('原选文已变化，未替换。请重新选择或改用插入。');
      }
    } else {
      props.bridge.insertMarkdown(text.value);
    }
    discard();
    message.value = replace ? '已替换原选文' : '已插入文档';
  });
}

function transfer() {
  const run = preview.value;
  const current = item.value;
  if (!canApply.value || !run || !current || current.receipt) return;
  return withSavedDoc('transfer', async saved => {
    if (!props.doc.req_id || props.doc.req_id !== run.req_id) throw new Error('关联需求已变化，请重新生成建议。');
    current.receipt = await transferSuggestion(saved, run, current);
    editing.value = false;
    if (!closed) emit('refresh');
  });
}

async function copySuggestion() {
  error.value = '';
  try {
    await navigator.clipboard.writeText(text.value);
    message.value = '已复制 Markdown';
  } catch {
    error.value = '无法访问剪贴板，请选中建议文字手动复制。';
  }
}
</script>

<style scoped>
.assistant, .stack { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
.assistant { gap: 12px; font-size: 13px; overflow-wrap: anywhere; }
.row { display: flex; align-items: center; gap: 8px; min-width: 0; }
.between { flex-wrap: wrap; justify-content: space-between; }
.accent { color: var(--accent); }
.modes { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 126px), 1fr)); gap: 8px; }
.modes button { justify-content: start; min-height: var(--control-height); padding-inline: 8px; }
.assistant button[aria-pressed="true"] { color: var(--accent); border-color: var(--accent); background: var(--accent-soft); }
.example-tabs { flex-wrap: wrap; gap: 6px; }
.examples { border-top: 1px solid var(--rule); padding-top: 12px; }
.examples > button { display: block; height: auto; padding: 8px 10px; text-align: start; white-space: normal; line-height: 1.6; overflow-wrap: anywhere; }
.examples .accent { display: block; }
.note, .warning, .success { font-size: 12px; line-height: 1.65; color: var(--ink-2); }
.warning { color: var(--dot-danger); }
.success, .receipt { color: var(--dot-ok); }
.context, .receipt { background: var(--surface-1); border-radius: var(--radius); padding: 10px; font-size: 12px; }
blockquote { max-height: 100px; overflow: auto; white-space: pre-wrap; border-left: 2px solid var(--accent); color: var(--ink-2); padding-left: 8px; margin-top: 8px; }
.suggestion { border-block: 1px solid var(--rule); padding-block: 12px; font-size: 14px; overflow: auto; max-height: 42dvh; }
.suggestion :deep(:is(h1, h2, h3)) { font-size: 14px; }
.apply { flex-wrap: wrap; }
.apply button { flex: 1; padding-inline: 8px; }
summary { cursor: pointer; font-weight: 500; }
.transfer { border-top: 1px solid var(--rule-strong); padding-top: 12px; }
.transfer summary { margin-bottom: 10px; }
@media (pointer: coarse) {
  summary, label.row { min-height: 44px; line-height: 44px; }
}
</style>
