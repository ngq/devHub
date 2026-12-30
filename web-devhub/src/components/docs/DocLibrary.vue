<template>
  <div class="flex flex-col gap-3 text-[13px]">
    <h3>文档引用</h3>
    <input v-model="query" type="search" class="dh-input" placeholder="搜索本工作区的标题和正文" />
    <div class="max-h-52 overflow-auto">
      <div v-for="item in results.items" :key="item.id" class="flex gap-2 items-center py-1">
        <router-link class="truncate flex-1 hover:underline" :to="`/docs/${item.id}`">{{
          item.title
        }}</router-link>
        <button
          v-if="editable"
          class="dh-btn dh-btn--sm"
          @click="bridge.insertLink(item.title, `/docs/${item.id}`)"
        >
          <Link2 :size="13" />引用
        </button>
      </div>
      <button v-if="results.more" class="dh-btn dh-btn--sm" :disabled="results.loading" @click="results.load">
        {{ results.label }}
      </button>
      <p v-else-if="!results.items.length" class="hint">暂无可引用的文档</p>
    </div>
    <h3>引用本文的文档</h3>
    <router-link
      v-for="item in backlinks.items"
      :key="item.id"
      class="truncate text-[var(--accent)]"
      :to="`/docs/${item.id}`"
      >{{ item.title }}</router-link
    >
    <button v-if="backlinks.more" class="dh-btn dh-btn--sm" :disabled="backlinks.loading" @click="backlinks.load">
      {{ backlinks.label }}
    </button>
    <p v-else-if="!backlinks.items.length" class="hint">尚无可见的反向引用</p>
    <template v-if="editable">
      <h3>插入到光标处</h3>
      <div class="flex flex-wrap gap-2">
        <button class="dh-btn dh-btn--sm" :disabled="busy" @click="source?.click()">
          <FileInput :size="14" />导入文档
        </button>
        <button class="dh-btn dh-btn--sm" :disabled="busy" @click="attachment?.click()">
          <Paperclip :size="14" />添加附件
        </button>
      </div>
      <input
        ref="source"
        hidden
        type="file"
        accept=".md,.markdown,.txt,.docx,.html,.htm,.zip"
        @change="pick($event, false)"
      />
      <input ref="attachment" hidden type="file" @change="pick($event, true)" />
      <p class="hint">
        支持 Markdown、TXT、Word (.docx)、HTML 与含图 Markdown ZIP（≤ 8 MiB）。附件限 25
        MiB。附件随副本独立授权；跨文档引用需具备来源文档查看权限。
      </p>
    </template>
    <h3>导出当前内容</h3>
    <div class="flex flex-wrap gap-2">
      <button
        v-for="f in formats"
        :key="f.key"
        class="dh-btn dh-btn--sm"
        :disabled="busy"
        @click="run(() => exportDoc(doc.title, bridge, f.key, doc.id, doc.file_sources))"
      >
        {{ f.label }}
      </button>
    </div>
    <p class="hint">打印时可选择另存为 PDF。图表等交互块按文字摘要导出；完整编辑状态请使用文档版本。</p>
    <p v-if="busy">处理中…</p>
    <p v-if="error" role="alert" class="text-[var(--dot-danger)] break-words">{{ error }}</p>
  </div>
</template>
<script setup lang="ts">
import { computed, ref } from 'vue';
import { FileInput, Link2, Paperclip } from 'lucide-vue-next';
import { docsApi, type DocBridge, type DocDetail } from '@/api/documents';
import { useDocumentPage } from './documentPages';
import { exportDoc, importDoc } from './documentIO';
const props = defineProps<{ doc: DocDetail; bridge: DocBridge }>();
const editable = computed(() => ['editor', 'owner'].includes(props.doc.role));
const formats = [
  { key: 'md', label: 'Markdown' },
  { key: 'html', label: 'HTML' },
  { key: 'docx', label: 'Word' },
  { key: 'pdf', label: '打印 / PDF' },
] as const;
const source = ref<HTMLInputElement>();
const attachment = ref<HTMLInputElement>();
const query = ref('');
const results = useDocumentPage(() => ({
  workspace: props.doc.workspace_id,
  params: { q: query.value.trim(), kind: 'content' },
  omit: props.doc.id,
}));
const backlinks = useDocumentPage(() => ({
  workspace: props.doc.workspace_id,
  params: { backlink: props.doc.id },
}));
const error = ref('');
const busy = ref(false);
async function run(action: () => Promise<void>) {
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
function pick(event: Event, attach: boolean) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  return run(async () => {
    if (attach) {
      const item = await docsApi.attach(props.doc.id, file);
      props.bridge.insertLink(item.name, `/docs/${props.doc.id}/files/${item.id}`);
    } else await importDoc(file, props.bridge, props.doc.id);
    await props.bridge.flush();
  });
}
</script>
<style scoped>
h3 {
  font-weight: 600;
}
h3:not(:first-child) {
  border-top: 1px solid var(--rule);
  padding-top: 14px;
}
.hint {
  font-size: 12px;
  color: var(--ink-3);
  line-height: 1.65;
}
</style>
