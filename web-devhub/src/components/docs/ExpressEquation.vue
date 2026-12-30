<script setup lang="ts">
import { watchEffect, ref } from 'vue';
import katex from 'katex';
import 'katex/dist/katex.min.css';
import { useExpress } from './expressData';
import ExpressInput from './ExpressInput.vue';

const { data, editable } = useExpress();
const output = ref<HTMLElement>();
watchEffect(() => {
  if (!output.value) return;
  katex.render((data.value.latex || '').slice(0, 2048), output.value, {
    displayMode: true, throwOnError: false, trust: false, maxSize: 10, maxExpand: 500,
  });
});
</script>
<template>
  <ExpressInput v-if="editable" class="w-full mono" field="latex" maxlength="2048" aria-label="LaTeX 公式" placeholder="输入 LaTeX 公式" />
  <div ref="output" class="overflow-x-auto" />
</template>
