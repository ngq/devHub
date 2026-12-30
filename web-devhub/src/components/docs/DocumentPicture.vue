<script setup lang="ts">
import { ref, watch } from 'vue';
import { documentFileUrl, pictureSource } from './documentAssets';

const props = defineProps<{ src: string; docId?: string; fileSources?: string[]; alt?: string }>();
const source = ref('');
const error = ref('');
watch(
  () => documentFileUrl(props.src, props.docId, props.fileSources),
  async (url, _, cleanup) => {
    let active = true;
    cleanup(() => { active = false; });
    source.value = error.value = '';
    try {
      const data = await pictureSource(url);
      if (active) source.value = data;
    } catch (e) {
      if (active) error.value = e instanceof Error ? e.message : '图片读取失败';
    }
  },
  { immediate: true },
);
</script>

<template>
  <img
    :src="source || undefined"
    :alt="error || alt || '图片'"
    :title="error || undefined"
    :data-document-src="src"
    :aria-busy="!source && !error"
    referrerpolicy="no-referrer"
  />
</template>
