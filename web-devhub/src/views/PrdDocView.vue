<template>
  <div class="h-dvh flex flex-col overflow-hidden" style="background: var(--surface-0)">
    <!-- Document Action Strip -->
    <div
      class="shrink-0 px-4 py-1.5 flex items-center justify-between flex-wrap gap-2"
      style="background: var(--surface-1); border-bottom: 1px solid var(--rule)"
    >
      <div class="flex items-center gap-2 text-[12px]">
        <span class="font-semibold">原始需求智能文档（req_spec #raw_prd）</span>
        <span class="mono" style="color: var(--ink-3)">rev {{ blockRev }}</span>
        <span v-if="dirty" class="dh-tag dh-tag--open"><span class="dh-tag__dot" />未保存</span>
        <span v-else-if="loaded" class="dh-tag dh-tag--applied">已同步</span>
      </div>

      <div class="flex items-center gap-1.5">
        <router-link :to="`/reqs/${reqId}/clarify`" class="dh-btn dh-btn--sm">
          <span>前往澄清工作台</span>
          <ArrowRight :size="13" />
        </router-link>
        <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" :disabled="saving" @click="saveDoc">
          <Save :size="13" />
          <span>{{ saving ? '保存中…' : '保存文档 (⌘S)' }}</span>
        </button>
      </div>
    </div>

    <!-- Outline Sidebar + Full-Height WYSIWYG Smart Doc -->
    <div class="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-[230px_minmax(0,1fr)] overflow-hidden">
      <aside
        class="hidden lg:flex flex-col min-h-0 overflow-y-auto p-3.5"
        style="background: var(--surface-1); border-right: 1px solid var(--rule)"
      >
        <div class="text-[11px] font-semibold uppercase tracking-wide mb-2.5" style="color: var(--ink-3)">
          文档大纲 (Outline)
        </div>
        <div v-if="!outline.length" class="text-[12px]" style="color: var(--ink-4)">
          使用 `#` / `##` / `###` 标题后将自动生成大纲目录。
        </div>
        <div v-else class="flex flex-col gap-0.5">
          <button
            v-for="(h, i) in outline"
            :key="i"
            type="button"
            class="text-left text-[12.5px] py-1.5 px-2 rounded truncate border-none bg-transparent cursor-pointer transition-colors hover:bg-[var(--surface-2)]"
            :style="{
              paddingLeft: `${8 + (h.level - 1) * 12}px`,
              color: h.level === 1 ? 'var(--ink)' : 'var(--ink-2)',
              fontWeight: h.level <= 2 ? 500 : 400,
            }"
            @click="jumpToHeading(i)"
          >
            {{ h.text }}
          </button>
        </div>
      </aside>

      <div class="flex-1 min-h-0 flex flex-col overflow-hidden">
        <SmartDocEditor
          ref="docEditorRef"
          v-model="prdText"
          show-template
          borderless
          :min-height="460"
          @update:model-value="dirty = true"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { ArrowRight, Save } from 'lucide-vue-next';
import { devhubApi } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import SmartDocEditor from '@/components/ui/SmartDocEditor.vue';

const route = useRoute();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));

const artifactId = ref('');
const blockRev = ref(0);
const prdText = ref('');
const docEditorRef = ref<InstanceType<typeof SmartDocEditor> | null>(null);
const loaded = ref(false);
const dirty = ref(false);
const saving = ref(false);

function jumpToHeading(index: number) {
  docEditorRef.value?.scrollToHeading(index);
}

const outline = computed(() => {
  const list: Array<{ level: number; text: string }> = [];
  for (const line of prdText.value.split('\n')) {
    const m = line.match(/^(#{1,3})\s+(.+)$/);
    if (m) list.push({ level: m[1].length, text: m[2].replace(/\*\*/g, '').trim() });
  }
  return list;
});

async function loadDoc() {
  if (!reqId.value) return;
  loaded.value = false;
  try {
    const ensured = await devhubApi.ensureReqSpec(reqId.value);
    artifactId.value = ensured.id;
    const detail = await devhubApi.getArtifact(ensured.id);
    const rawBlock = (detail.blocks || []).find((b) => b.anchor === 'raw_prd');
    prdText.value = rawBlock?.content_md || '';
    blockRev.value = rawBlock?.rev || 0;
    dirty.value = false;
    loaded.value = true;
  } catch (e: any) {
    app.notify(e?.message || '加载需求文档失败', 'danger');
  }
}

async function saveDoc() {
  if (!artifactId.value) return;
  saving.value = true;
  try {
    await devhubApi.applyBlocks(artifactId.value, [
      {
        anchor: 'raw_prd',
        content_md: prdText.value,
        origin: 'human',
        expect_rev: blockRev.value,
      },
    ]);
    blockRev.value += 1;
    dirty.value = false;
    app.notify('需求文档已保存');
  } catch (e: any) {
    app.notify(e?.message || '保存失败', 'danger');
  } finally {
    saving.value = false;
  }
}

function onKeyDown(e: KeyboardEvent) {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
    e.preventDefault();
    saveDoc();
  }
}

watch(reqId, loadDoc);
onMounted(() => {
  loadDoc();
  window.addEventListener('keydown', onKeyDown);
});
onUnmounted(() => window.removeEventListener('keydown', onKeyDown));
</script>
