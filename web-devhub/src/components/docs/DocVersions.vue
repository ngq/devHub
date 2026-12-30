<template>
  <section class="flex flex-col gap-3 text-[13px]" aria-label="版本记录" :aria-busy="busy">
    <form v-if="editable" class="flex gap-2" @submit.prevent="nameVersion">
      <input v-model="name" class="dh-input min-w-0 flex-1" aria-label="命名当前版本" maxlength="180" placeholder="命名当前版本" required />
      <button class="dh-btn" :disabled="busy || !name.trim()">保存</button>
    </form>
    <p class="text-xs text-[var(--ink-3)]">每隔约 5 分钟保留一个检查点，保留最近 96 个。命名、评审来源和冻结版本长期保留。</p>
    <p v-if="!editable" class="text-xs text-[var(--ink-3)]">只读 · 可以预览并对比版本，不能命名或恢复正文。</p>
    <p v-if="error && !historic" role="alert" class="text-[var(--dot-danger)]">{{ error }}</p>
    <button v-if="error && !versions.length" class="dh-btn" :disabled="busy" @click="loadVersions">重试</button>
    <p v-else-if="!versions.length" role="status" class="text-center py-4 text-[var(--ink-3)]">{{ busy ? '正在读取版本…' : '暂无版本' }}</p>
    <button
      v-for="v in versions"
      :key="v.id"
      class="version"
      :title="v.name"
      aria-haspopup="dialog"
      :disabled="busy"
      @click="preview(v)"
    >
      <span class="block font-semibold truncate">{{ v.name }}</span>
      <span class="text-xs text-[var(--ink-3)]"
        >v{{ v.rev }} · {{ new Date(v.created_at).toLocaleString() }} ·
        {{ people.find((p) => p.id === v.actor_id)?.name || v.actor_id }}</span
      >
    </button>
    <button v-if="more" class="dh-btn" :disabled="busy" @click="run(() => load(true))">加载更多版本</button>
    <UiDialog
      :open="!!historic"
      wide
      :title="`${selected?.name} · v${historic?.rev}`"
      @update:open="historic = undefined"
    >
      <template v-if="historic && selected">
        <div class="flex flex-wrap gap-2 items-center">
          <span class="dh-tag">历史版本 · 只读</span>
          <button class="dh-btn dh-btn--sm" :aria-pressed="compare" @click="compare = !compare">
            {{ compare ? '查看原文' : '对比差异' }}
          </button>
          <select
            v-if="compare"
            :value="baseId"
            class="dh-select max-w-52"
            :disabled="busy"
            aria-label="对比目标"
            @change="changeBase(($event.target as HTMLSelectElement).value)"
          >
            <option value="">当前草稿</option>
            <option v-for="v in versions.filter((v) => v.id !== selected?.id)" :key="v.id" :value="v.id">
              v{{ v.rev }} · {{ v.name }}
            </option>
          </select>
          <button
            v-if="editable"
            class="dh-btn dh-btn--sm dh-btn--primary ml-auto"
            :disabled="busy"
            @click="restore"
          >
            恢复此版正文
          </button>
        </div>
        <p v-if="error" role="alert" class="text-[var(--dot-danger)]">{{ error }}</p>
        <template v-if="compare">
          <p class="text-xs text-[var(--ink-3)]">从所选版本到对比目标的文字变化，图片、颜色及布局请查看原文。</p>
          <pre
            class="whitespace-pre-wrap break-all text-[13px] max-h-[55dvh] overflow-auto" tabindex="0" aria-label="版本文字差异"
          ><span v-for="(part,i) in diff" :key="i" :class="{added:part.added,removed:part.removed}">{{ part.value }}</span></pre>
        </template>
        <article v-else class="max-h-[60dvh] overflow-auto" tabindex="0" aria-label="历史正文">
          <h2 class="font-[650] text-2xl [overflow-wrap:anywhere] mb-3">{{ historic.title }}</h2>
          <DocumentSnapshot :key="selected.id" :doc="historic" />
        </article>
      </template>
    </UiDialog>
  </section>
</template>
<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue';
import { diffLines } from 'diff';
import UiDialog from '@/components/ui/UiDialog.vue';
import DocumentSnapshot from './DocumentSnapshot.vue';
import { docsApi, type DocDetail, type DocBridge, type DocPerson, type DocVersion } from '@/api/documents';
import { useAppStore } from '@/stores/app';
const props = defineProps<{ doc: DocDetail; bridge: DocBridge }>();
const app = useAppStore();
const emit = defineEmits<{ restored: [doc: DocDetail] }>();
const more = ref(false);
const reviewed = ref(0);
const editable = computed(() => ['owner', 'editor'].includes(props.doc.role));
const busy = ref(false);
const error = ref('');
const name = ref('');
const people = ref<DocPerson[]>([]);
const versions = ref<DocVersion[]>([]);
const historic = shallowRef<DocDetail>();
const selected = ref<DocVersion>();
const compare = ref(false);
const base = ref('');
const baseId = ref('');
const strip = (s: string) => s.replace(/data:image\/[^;)]+;base64,[a-zA-Z0-9+/=]+/gi, '内嵌图片');
const diff = computed(
  () =>
    diffLines(strip(historic.value?.markdown || ''), strip(base.value), { maxEditLength: 1500 }) || [
      { value: '差异过大，请直接查看原文。', added: false, removed: false },
    ],
);
async function run(action: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = '';
  try {
    await action();
  } catch (e: any) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
async function load(append = false) {
  const page = await docsApi.versions(props.doc.id, {offset: append ? versions.value.length : 0});
  versions.value = append ? [...versions.value, ...page.items] : page.items;
  more.value = page.more;
}
function loadVersions() {
  return run(async () => {
    await load();
    people.value = await docsApi.people();
  });
}
onMounted(loadVersions);
function nameVersion() {
  return run(async () => {
    const head = await props.bridge.flush();
    await docsApi.nameVersion(head.id, name.value, head.rev);
    name.value = '';
    await load();
  });
}
function preview(version: DocVersion) {
  return run(async () => {
    selected.value = version;
    compare.value = false;
    baseId.value = '';
    const head = await props.bridge.flush();
    reviewed.value = head.rev;
    base.value = head.markdown;
    historic.value = await docsApi.get(props.doc.id, version.id);
  });
}
function changeBase(id: string) {
  return run(async () => {
    if (id) base.value = (await docsApi.get(props.doc.id, id)).markdown;
    else {
      const head = await props.bridge.flush();
      base.value = head.markdown;
      reviewed.value = head.rev;
    }
    baseId.value = id;
  });
}
function restore() {
  const version = historic.value;
  const target = selected.value;
  const expected = reviewed.value;
  if (!version || !target || !window.confirm(`将备份当前 v${expected}，再用 v${version.rev} 替换正文。其他协作者将切换到新版本，已发布的需求不变。`)) return;
  return run(async () => {
    if (props.bridge.hasPendingChanges() || props.doc.rev !== expected) throw new Error('预览后已有修改，请重新核对后再恢复');
    const restored = await docsApi.restore(props.doc.id, target.id, expected);
    historic.value = undefined;
    emit('restored', restored);
    app.notify(`已恢复 v${version.rev} 正文`);
  });
}
</script>
<style scoped>
.version { min-width: 0; text-align: left; padding: 12px 8px; margin-block: -6px; border-top: 1px solid var(--rule); overflow-wrap: anywhere; }
.version:not(:disabled) { cursor: pointer; }
.version:hover:not(:disabled) { background: var(--surface-1); color: var(--accent); }
.added {
  background: var(--diff-add-bg);
  text-decoration: underline;
  color: var(--dot-ok);
}
.removed {
  background: var(--diff-del-bg);
  color: var(--dot-danger);
  text-decoration: line-through;
}
</style>
