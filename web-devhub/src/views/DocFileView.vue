<template>
  <main class="w-full max-w-[920px] min-w-0 mx-auto p-[var(--page-pad)]">
    <header class="flex items-center flex-wrap gap-3 mb-5">
      <router-link class="dh-btn dh-btn--sm" :to="`/docs/${route.params.docId}`"><ArrowLeft :size="15" />返回来源文档</router-link>
      <span class="dh-tag">文档附件</span>
      <button v-if="file" class="dh-btn dh-btn--primary ml-auto" @click="download"><Download :size="15" />下载附件</button>
    </header>
    <p v-if="error" class="dh-alert dh-alert--danger" role="alert">{{ error }}</p>
    <p v-else-if="!file" role="status" class="text-sm text-[var(--ink-3)]">正在读取附件…</p>
    <template v-else>
      <h1 class="text-2xl font-semibold [overflow-wrap:anywhere]">{{ file.name }}</h1>
      <img v-if="rasterType.test(file.content_type)" :src="`data:${file.content_type};base64,${file.content}`" :alt="file.name" class="mt-5 mx-auto max-w-full max-h-[65dvh] object-contain" />
      <p v-else class="mt-3 text-sm text-[var(--ink-3)]">此类型的附件不支持在线预览，请下载后查看。</p>
    </template>
  </main>
</template>
<script setup lang="ts">
import { ref, watch } from 'vue';
import { ArrowLeft, Download } from 'lucide-vue-next';
import { useRoute } from 'vue-router';
import { docsApi } from '@/api/documents';
import { rasterType } from '@/components/docs/documentAssets';
import { decode } from '@/components/docs/editorEncoding';
const route = useRoute();
const file = ref<Awaited<ReturnType<typeof docsApi.file>>>();
const error = ref('');
watch(
  () => route.path,
  async (_, __, cleanup) => {
    let current = true;
    cleanup(() => {
      current = false;
    });
    file.value = undefined;
    error.value = '';
    try {
      const item = await docsApi.file(String(route.params.docId), String(route.params.fileId));
      if (current) file.value = item;
    } catch (e: any) {
      if (current) error.value = e.message;
    }
  },
  { immediate: true },
);
function download() {
  if (!file.value) return;
  const a = document.createElement('a');
  a.download = file.value.name;
  a.href = URL.createObjectURL(
    new Blob([decode(file.value.content) as Uint8Array<ArrayBuffer>], {
      type: 'application/octet-stream',
    }),
  );
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 60000);
}
</script>
