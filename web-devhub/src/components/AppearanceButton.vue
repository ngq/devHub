<template>
  <button
    type="button"
    class="dh-btn dh-btn--ghost dh-btn--sm appearance-button"
    title="外观设置"
    aria-label="外观设置"
    aria-haspopup="dialog"
    :aria-expanded="open"
    @click="open = true"
  >
    <Palette :size="16" /><span v-if="label">外观设置</span>
  </button>
  <UiDialog :open="open" title="外观设置" @update:open="open = $event">
    <div class="appearance-form">
      <fieldset>
        <legend>主题配色</legend>
        <div class="swatches">
          <label v-for="item in palettes" :key="item.value" :class="{ selected: app.uiStyle === item.value }">
            <input
              type="radio"
              :name="group + 'palette'"
              :value="item.value"
              :checked="app.uiStyle === item.value"
              @change="app.setAppearance({ uiStyle: item.value })"
            />
            <span class="swatch" :data-ui-style="item.value" aria-hidden="true"><i /><i /><i /></span>
            {{ item.label }}
          </label>
        </div>
      </fieldset>
      <fieldset>
        <legend>明暗模式</legend>
        <div class="choices">
          <label v-for="s in schemes" :key="s.value" :class="{ selected: app.colorScheme === s.value }">
            <input
              type="radio"
              :name="group + 'scheme'"
              :value="s.value"
              :checked="app.colorScheme === s.value"
              @change="app.setAppearance({ colorScheme: s.value })"
            />
            <component :is="s.icon" :size="16" />{{ s.label }}
          </label>
        </div>
      </fieldset>
      <fieldset>
        <legend>界面密度</legend>
        <div class="choices">
          <label v-for="d in densities" :key="d.value" :class="{ selected: app.density === d.value }">
            <input
              type="radio"
              :name="group + 'density'"
              :value="d.value"
              :checked="app.density === d.value"
              @change="app.setAppearance({ density: d.value })"
            />
            <component :is="d.icon" :size="16" />{{ d.label }}
          </label>
        </div>
        <p>调整列表和控件间距，不改变文档正文大小。</p>
      </fieldset>
      <button type="button" class="dh-btn dh-btn--primary self-end" @click="open = false">完成</button>
    </div>
  </UiDialog>
</template>
<script setup lang="ts">
import { ref, useId } from 'vue';
import { Monitor, Sun, Moon, Palette, Rows2, Rows3 } from 'lucide-vue-next';
import UiDialog from './ui/UiDialog.vue';
import { useAppStore } from '@/stores/app';

defineProps<{ label?: boolean }>();
const group = useId();
const open = ref(false);
const app = useAppStore();
const palettes = [
  { value: 'graphite', label: '石墨靛蓝' },
  { value: 'ocean', label: '海洋蓝' },
  { value: 'forest', label: '森林绿' },
  { value: 'mono', label: '黑白灰' },
] as const;
const schemes = [
  { value: 'system', label: '跟随系统', icon: Monitor },
  { value: 'light', label: '浅色', icon: Sun },
  { value: 'dark', label: '深色', icon: Moon },
] as const;
const densities = [
  { value: 'standard', label: '标准', icon: Rows2 },
  { value: 'compact', label: '紧凑', icon: Rows3 },
] as const;
</script>
<style scoped>
.appearance-button {
  flex-shrink: 0;
}
.appearance-form {
  display: flex;
  flex-direction: column;
  gap: 22px;
  padding-top: 6px;
  font-size: 13px;
}
legend {
  margin-bottom: 10px;
  font-weight: 600;
}
.swatches,
.choices {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: 1fr;
  gap: 8px;
}
label {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  min-height: 44px;
  padding: 6px;
  color: var(--ink-2);
  border-radius: 8px;
  border: 1px solid var(--rule-strong);
  cursor: pointer;
}
label:hover {
  background: var(--surface-1);
}
.selected {
  border-color: var(--accent);
  color: var(--accent);
  background: var(--accent-soft);
  font-weight: 600;
}
label:has(:focus-visible) {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}
input {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  cursor: pointer;
}
.swatches label {
  flex-direction: column;
  padding-bottom: 10px;
}
.swatch {
  pointer-events: none;
  display: grid;
  gap: 6px;
  grid-template-columns: 28% auto;
  width: 100%;
  height: 62px;
  padding: 9px;
  background: var(--surface-0);
  border: 1px solid var(--rule);
  border-radius: 5px;
}
.swatch i {
  background: var(--surface-3);
  border-radius: 3px;
}
.swatch i:first-child {
  grid-row: span 2;
  background: var(--accent-soft);
  border-top: 6px solid var(--accent);
}
.swatch i:last-child {
  background: var(--accent);
  width: 68%;
}
p {
  margin-top: 8px;
  color: var(--ink-3);
  font-size: 12px;
}
@media (max-width: 460px) {
  .swatches {
    grid-template-columns: 1fr 1fr;
    grid-auto-flow: row;
  }
  .choices {
    font-size: 12px;
    gap: 4px;
  }
  .choices label {
    gap: 3px;
  }
}
</style>
