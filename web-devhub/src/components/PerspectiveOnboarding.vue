<template>
  <section v-if="store.onboard" class="onboarding dh-card" aria-label="工作视角引导">
    <div class="leading">
      <ScanEye :size="19" class="text-[var(--accent)]" />
      <h2>你最常处理哪些工作？</h2>
      <button
        type="button"
        class="dh-btn dh-btn--ghost dh-btn--sm ml-auto"
        @click="store.apply({ selected: [], primary: null })"
      >
        跳过
      </button>
    </div>
    <p>可以同时选择多个岗位。只调整导航、排序和推荐，不改变权限。</p>
    <PerspectiveOptions v-model="draft" />
    <div class="controls">
      <label><input type="checkbox" v-model="fixed" />每次启动固定使用本次选择</label>
      <button type="button" class="dh-btn dh-btn--primary" @click="store.apply(draft, fixed ? 'fixed' : 'last')">
        开始使用
      </button>
    </div>
  </section>
</template>
<script setup lang="ts">
import { ref } from 'vue';
import { ScanEye } from 'lucide-vue-next';
import type { RoleSelection } from '@/perspectives';
import { usePerspectiveStore } from '@/stores/perspective';
import PerspectiveOptions from './PerspectiveOptions.vue';
const store = usePerspectiveStore();
const draft = ref<RoleSelection>({ selected: [], primary: null });
const fixed = ref(false);
</script>
<style scoped>
.onboarding {
  padding: var(--card-pad);
  margin-bottom: 18px;
  font-size: 13px;
}
.leading,
.controls,
label {
  display: flex;
  align-items: center;
  gap: 8px;
}
h2 {
  font-size: 16px;
  font-weight: 600;
}
p {
  color: var(--ink-3);
  margin: 4px 0 14px;
}
.controls {
  gap: 12px;
  flex-wrap: wrap;
  margin-top: 16px;
}
.controls button {
  margin-left: auto;
}
@media (max-width: 560px) {
  .controls button {
    width: 100%;
  }
}
</style>
