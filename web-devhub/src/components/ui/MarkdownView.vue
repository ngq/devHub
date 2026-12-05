<template>
  <!-- eslint-disable-next-line vue/no-v-html -->
  <div class="dh-prose" v-html="rendered" />
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { renderMarkdown } from '@/utils/markdown';

const props = defineProps<{ content?: string }>();
const rendered = computed(() => renderMarkdown(props.content));
</script>
