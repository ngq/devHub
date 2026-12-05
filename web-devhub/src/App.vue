<template>
  <TopRail v-if="showRail" />
  <main>
    <router-view />
  </main>
  <div v-if="appStore.toast" class="toast-float" :class="`toast-float--${appStore.toastTone}`">
    {{ appStore.toast }}
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, watch } from 'vue';
import { useRoute } from 'vue-router';
import TopRail from '@/components/TopRail.vue';
import { appStore } from '@/stores/app';
import { getToken } from '@/api/client';

const route = useRoute();
const showRail = computed(() => !route.meta.public);

onMounted(() => {
  if (getToken()) appStore.bootstrap();
});

watch(
  () => route.path,
  () => {
    if (!route.meta.public && getToken() && !appStore.user && !appStore.loadingContext) {
      appStore.bootstrap();
    }
  },
);
</script>

<style scoped>
.toast-float {
  position: fixed;
  right: 20px;
  bottom: 20px;
  z-index: 90;
  padding: 9px 14px;
  border: 1px solid var(--rule-strong);
  border-left: 3px solid var(--dot-ok);
  border-radius: var(--radius);
  background: var(--surface-0);
  color: var(--ink);
  font-size: 13px;
  box-shadow: 0 8px 24px oklch(0% 0 0 / 0.16);
}
.toast-float--danger {
  border-left-color: var(--dot-danger);
  background: var(--alert-danger-bg);
}
</style>
