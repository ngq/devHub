<template>
  <div class="min-h-dvh flex flex-col" style="background: var(--surface-0); color: var(--ink)">
    <TopRail v-if="showRail" />
    <main class="flex-1 min-h-0 flex flex-col">
      <router-view />
    </main>
    <div
      v-if="app.toast"
      class="fixed right-5 bottom-5 z-[90] px-3.5 py-2.5 text-[13px] flex items-center gap-2"
      style="
        background: var(--surface-0);
        border: 1px solid var(--rule-strong);
        border-radius: var(--radius);
        box-shadow: var(--shadow-modal);
      "
      :style="{
        borderLeftWidth: '3px',
        borderLeftColor: app.toastTone === 'danger' ? 'var(--dot-danger)' : 'var(--dot-ok)',
      }"
    >
      {{ app.toast }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, watch } from 'vue';
import { useRoute } from 'vue-router';
import TopRail from '@/components/TopRail.vue';
import { useAppStore } from '@/stores/app';
import { getToken } from '@/api/client';

const route = useRoute();
const app = useAppStore();
const showRail = computed(() => !route.meta.public);

onMounted(() => {
  if (getToken()) app.bootstrap();
});

watch(
  () => route.path,
  () => {
    if (!route.meta.public && getToken() && !app.user && !app.loadingContext) {
      app.bootstrap();
    }
  },
);
</script>
