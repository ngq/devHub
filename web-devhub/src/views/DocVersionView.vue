<template>
  <main class="min-w-0 bg-[var(--surface-0)] min-h-full">
    <article class="mx-auto max-w-[920px] px-4 md:px-10 py-[var(--page-pad)]">
      <header class="flex flex-wrap items-center gap-3 mb-6 text-sm">
        <router-link class="dh-btn dh-btn--sm" :to="`/docs/${route.params.docId}`"><ArrowLeft :size="15" />打开当前文档</router-link>
        <span class="dh-tag">历史版本 · 只读</span>
        <span v-if="doc" class="text-[var(--ink-3)]">v{{ doc.rev }} · {{ new Date(doc.updated_at).toLocaleString() }}</span>
      </header>
      <template v-if="doc">
        <h1 class="text-2xl md:text-[32px] font-[650] leading-snug tracking-tight [overflow-wrap:anywhere] mb-5">{{ doc.title }}</h1>
        <DocumentSnapshot :key="route.fullPath" :doc="doc" />
      </template>
      <p v-else-if="error" role="alert" class="dh-alert dh-alert--danger">{{ error }}</p>
      <p v-else role="status" class="text-sm text-[var(--ink-3)]">正在加载指定版本…</p>
    </article>
  </main>
</template>
<script setup lang="ts">
import { ref, shallowRef, watch } from 'vue';
import { ArrowLeft } from 'lucide-vue-next';
import { useRoute } from 'vue-router';
import DocumentSnapshot from '@/components/docs/DocumentSnapshot.vue';
import { docsApi, type DocDetail } from '@/api/documents';
const route = useRoute();
const doc = shallowRef<DocDetail>();
const error = ref('');
watch(() => route.path, async (_, __, cleanup) => {
  let stale = false;
  cleanup(() => { stale = true; });
  doc.value = undefined;
  error.value = '';
  try {
    const version = await docsApi.get(String(route.params.docId), String(route.params.versionId));
    if (!stale) doc.value = version;
  } catch (e) {
    if (!stale) error.value = e instanceof Error ? e.message : '该历史版本不可用';
  }
}, { immediate: true });
</script>
