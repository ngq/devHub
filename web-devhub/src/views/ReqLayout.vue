<template>
  <div class="flex-1 min-h-0 min-w-0 flex flex-col">
    <nav class="crumbs" aria-label="当前位置">
      <router-link to="/" class="hidden sm:flex items-center gap-1 shrink-0"
        ><Home :size="14" />工作台</router-link
      >
      <ChevronRight class="hidden sm:block" :size="13" />
      <router-link
        :to="`/reqs/${route.params.reqId}/prd`"
        :title="req?.title"
        class="inline-flex items-center gap-2 min-w-0"
      >
        <span v-if="req?.key" class="mono truncate max-w-[120px]">{{ req.key }}</span>
        <span class="truncate hidden lg:block">{{ req?.title || '需求文档' }}</span>
      </router-link>
      <ChevronRight v-if="req" :size="13" />
      <span aria-current="page" class="current">{{ pages[String(route.name)] }}</span>
      <span v-if="req?.version" class="mono ml-auto shrink-0">{{ req.version }}</span>
      <span v-if="stage" class="dh-tag dh-tag--accent" :class="{ 'ml-auto': !req?.version }">{{
        stage.label
      }}</span>
    </nav>
    <router-view />
  </div>
</template>
<script setup lang="ts">
import { computed, watch } from 'vue';
import { useRoute } from 'vue-router';
import { ChevronRight, Home } from 'lucide-vue-next';
import { useAppStore } from '@/stores/app';
import { STAGES } from '@/api/devhub';
const app = useAppStore();
const route = useRoute();
const req = computed(() => app.getReqById(String(route.params.reqId)));
const stage = computed(() => STAGES.find((s) => s.key === req.value?.current_stage));
const pages: Record<string, string> = {
  'req-prd': '需求文档',
  'req-clarify': '澄清工作台',
  'req-artifacts': '产物与评审',
  'req-plan': '实施切片',
  'req-workitems': '工位看板',
  'req-drift': '漂移与验收',
};
watch(
  () => req.value?.workspace_id,
  (id) => {
    if (id && app.activeWorkspaceId !== id) app.setActiveWorkspace(id);
  },
  { immediate: true },
);
</script>
<style scoped>
.crumbs {
  min-height: 42px;
  padding: 4px var(--page-pad);
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: 8px;
  color: var(--ink-3);
  font-size: 12px;
  background: var(--surface-0);
  border-bottom: 1px solid var(--rule);
}
.crumbs a:hover {
  color: var(--accent);
}
.crumbs svg,
.current {
  flex-shrink: 0;
}
.current {
  color: var(--ink);
  font-weight: 500;
}
</style>
