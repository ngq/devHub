<template>
  <!-- eslint-disable-next-line vue/no-v-html -->
  <div ref="prose" class="dh-prose" v-html="rendered" @click="onProseClick" />

  <Teleport to="body">
    <div
      v-if="lightboxSrc"
      class="fixed inset-0 z-[200] flex items-center justify-center p-6 cursor-zoom-out"
      style="background: rgba(0, 0, 0, 0.78)"
      @click="lightboxSrc = ''"
    >
      <div class="max-w-[92vw] max-h-[90vh] flex flex-col items-center gap-2" @click.stop>
        <img
          :src="lightboxSrc"
          :alt="lightboxAlt"
          class="max-w-full max-h-[82vh] rounded shadow-2xl object-contain"
          style="background: #fff"
        />
        <div class="flex items-center gap-3 text-[12px] text-white/85">
          <span>{{ lightboxAlt || '图片预览' }}</span>
          <a :href="original" target="_blank" rel="noopener" class="underline text-white">新标签打开原图</a>
          <button
            type="button"
            class="px-2 py-0.5 rounded bg-white/15 hover:bg-white/25 text-white border-0 cursor-pointer"
            @click="lightboxSrc = ''"
          >
            关闭
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, ref, watchPostEffect } from 'vue';
import { displayPicture } from '@/components/docs/documentAssets';
import { renderMarkdown } from '@/utils/markdown';

const props = defineProps<{ content?: string; reqId?: string }>();
const rendered = computed(() => renderMarkdown(props.content, props.reqId));

const lightboxSrc = ref('');
const lightboxAlt = ref('');
const prose = ref<HTMLElement>();
const original = ref('');
watchPostEffect(() => {
  if (!rendered.value || !prose.value) return;
  for (const img of prose.value.querySelectorAll<HTMLImageElement>('img[data-document-src]')) {
    displayPicture(img, img.dataset.documentSrc!);
  }
});

function onProseClick(e: MouseEvent) {
  const target = e.target as HTMLElement | null;
  if (target && target.tagName === 'IMG') {
    const img = target as HTMLImageElement;
    original.value = img.dataset.documentSrc || img.src;
    lightboxSrc.value = img.src;
    lightboxAlt.value = img.alt || '';
  }
}
</script>
