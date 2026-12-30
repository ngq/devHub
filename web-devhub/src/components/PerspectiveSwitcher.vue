<template>
  <div class="perspective" :class="{ mini: compact }">
    <button
      type="button"
      class="switch"
      :title="description"
      :aria-label="description"
      aria-haspopup="dialog"
      :aria-expanded="open"
      @click="edit"
    >
      <ScanEye :size="16" class="accent" />
      <template v-if="!compact">
        <span class="caption">工作视角</span>
        <strong>{{ profiles[store.active].label }}</strong>
        <span v-if="store.ordered.length > 1" class="badge" :title="description"
          >+{{ store.ordered.length - 1 }}</span
        >
        <ChevronDown :size="13" />
      </template>
      <span v-if="attention" class="attention" aria-hidden="true" />
    </button>
    <button
      v-if="store.active !== 'all'"
      type="button"
      title="恢复全部视角"
      aria-label="恢复全部视角"
      class="reset"
      @click="store.apply({ selected: [], primary: null })"
    >
      <RotateCcw :size="13" />
    </button>
    <button
      v-if="statusText && !compact"
      type="button"
      class="status"
      :class="{ warning: attention }"
      @click="edit"
    >
      <span role="status">{{ statusText }}</span>
    </button>
    <UiDialog :open="open" title="工作视角" @update:open="open = $event">
      <div class="panel">
        <p>选择一个或多个岗位，合并常用功能和推荐，不改变账号权限。</p>
        <section v-if="attention" class="dh-alert" role="alert">
          <template v-if="store.status === 'conflict' && store.committed">
            <b>其他设备已更新偏好</b>
            <p>服务器：{{ labels(store.committed.selected_perspectives, store.committed.primary_perspective) }}</p>
            <p>
              启动：{{
                store.committed.startup_mode === 'fixed'
                  ? labels(store.committed.default_perspectives, store.committed.default_primary)
                  : '记住上次选择'
              }}
            </p>
            <p>本页：{{ labels(store.selection.selected, store.selection.primary) }}</p>
            <div class="actions">
              <button
                class="dh-btn dh-btn--sm"
                @click="
                  store.adopt();
                  open = false;
                "
              >
                采用已保存设置
              </button>
              <button
                class="dh-btn dh-btn--sm dh-btn--primary"
                @click="
                  store.retry();
                  open = false;
                "
              >
                使用本次选择
              </button>
            </div>
          </template>
          <template v-else>
            <b>{{ statusText }}</b>
            <p v-if="store.message">{{ store.message }}</p>
            <div class="actions">
              <button class="dh-btn dh-btn--sm" @click="reload">
                {{ store.status === 'unsaved' ? '保存本次选择' : '重新读取并核对' }}
              </button>
              <button
                v-if="store.committed && store.status === 'unsaved'"
                class="dh-btn dh-btn--sm"
                @click="
                  store.adopt();
                  open = false;
                "
              >
                采用已保存设置
              </button>
            </div>
          </template>
        </section>
        <template v-if="store.status !== 'conflict'">
          <PerspectiveOptions v-model="draft" />
          <label class="startup"
            >下次启动
            <select v-model="startup" class="dh-select" aria-label="下次启动">
              <option v-if="store.settings.startup_mode === 'fixed'" value="keep">保留原固定组合</option>
              <option value="last">记住上次选择</option>
              <option value="fixed">固定本次选择</option>
            </select>
          </label>
          <p v-if="startup === 'keep'">
            固定：{{ labels(store.settings.default_perspectives || [], store.settings.default_primary ?? null) }}
          </p>
          <p v-else-if="startup === 'fixed'">临时切换后，刷新仍回到本次选择。</p>
          <p v-else>下次打开时恢复最后保存的组合。</p>
          <div class="bottom">
            <button
              type="button"
              class="dh-btn dh-btn--ghost dh-btn--sm"
              :disabled="store.status !== 'ready'"
              @click="reload"
            >
              <RefreshCw :size="13" />重新加载偏好
            </button>
            <button type="button" class="dh-btn ml-auto" @click="open = false">取消</button>
            <button type="button" class="dh-btn dh-btn--primary" @click="apply">应用视角</button>
          </div>
        </template>
      </div>
    </UiDialog>
  </div>
</template>
<script setup lang="ts">
import { computed, ref } from 'vue';
import { ChevronDown, RefreshCw, RotateCcw, ScanEye } from 'lucide-vue-next';
import { usePerspectiveStore } from '@/stores/perspective';
import { profiles, type Role, type RoleSelection } from '@/perspectives';
import UiDialog from './ui/UiDialog.vue';
import PerspectiveOptions from './PerspectiveOptions.vue';

defineProps<{ compact?: boolean }>();
const open = ref(false);
const store = usePerspectiveStore();
const draft = ref<RoleSelection>({ selected: [], primary: null });
const startup = ref<'last' | 'fixed' | 'keep'>('last');
const attention = computed(() => ['unsaved', 'error', 'conflict'].includes(store.status));
const statusText = computed(() => {
  switch (store.status) {
    case 'loading':
      return store.pending ? '正在核对 · 仅本页生效' : '正在读取偏好…';
    case 'saving':
      return '偏好保存中…';
    case 'conflict':
      return '偏好冲突 · 点击核对';
    case 'unsaved':
    case 'error':
      return store.pending ? '仅本页生效，未保存' : '偏好读取失败 · 重试';
    case 'idle':
      return store.pending ? '仅本页生效，未保存' : '';
    default:
      return '';
  }
});
function labels(roles: Role[], primary: Role | null) {
  if (!primary) return '全部功能';
  return roles.map((id) => profiles[id].label + (id === primary && roles.length > 1 ? '（主）' : '')).join('、');
}
const description = computed(
  () => `工作视角 · ${labels(store.ordered, store.selection.primary)} · ${statusText.value || '切换视角'}`,
);
function edit() {
  // The picker replaces rather than mutates this object; closing discards it.
  draft.value = store.selection;
  startup.value = store.settings.startup_mode === 'fixed' ? 'keep' : 'last';
  open.value = true;
}
async function reload() {
  await store.retry();
  if (open.value) edit();
}
function apply() {
  // Do not change an unseen startup preference when the initial read fails.
  const mode = startup.value;
  const preserve = mode === 'keep' || (mode === 'last' && !store.committed);
  void store.apply(draft.value, preserve ? undefined : mode);
  open.value = false;
}
</script>
<style scoped>
.perspective {
  position: relative;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 2px;
  font-size: 12px;
}
.perspective button {
  color: var(--ink-3);
  cursor: pointer;
}
.switch,
.reset,
.bottom,
.actions,
.startup {
  display: flex;
  align-items: center;
  gap: 6px;
}
.switch,
.reset {
  min-height: var(--nav-height);
  border-radius: var(--radius-sm);
  padding: 0 6px;
}
.switch {
  flex: 1;
  min-width: 0;
  position: relative;
  white-space: nowrap;
}
.switch strong {
  margin-left: auto;
  color: var(--ink);
  font-size: 13px;
  font-weight: 550;
}
.switch .accent,
.switch:hover strong {
  color: var(--accent);
}
.badge {
  background: var(--accent-soft);
  color: var(--accent);
  padding: 1px 4px;
  border-radius: 5px;
  font-size: 11px;
}
.switch:hover,
.reset:hover {
  background: var(--surface-2);
}
.attention {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  position: absolute;
  right: 2px;
  top: 0;
  background: var(--dot-open);
}
.perspective .status {
  flex-basis: 100%;
  padding: 0 6px;
  text-align: left;
}
.perspective .warning {
  color: var(--dot-open);
}
.mini {
  flex-direction: column;
}
.mini .switch,
.mini .reset {
  justify-content: center;
  width: 100%;
}
.panel {
  display: grid;
  gap: 12px;
  font-size: 13px;
  min-width: 0;
}
.panel p {
  color: var(--ink-3);
  font-size: 12px;
}
.startup {
  justify-content: space-between;
  gap: 12px;
  font-weight: 500;
}
.startup select {
  max-width: 70%;
  width: 240px;
  font-weight: 400;
}
.bottom {
  position: sticky;
  bottom: -1px;
  margin-top: 3px;
  border-top: 1px solid var(--rule);
  padding: 12px 0 2px;
  background: var(--surface-0);
  flex-wrap: wrap;
}
.actions {
  margin-top: 8px;
  flex-wrap: wrap;
}
@media (max-width: 420px) {
  .bottom .dh-btn--ghost {
    font-size: 11px;
    padding: 0 4px;
  }
  .bottom .dh-btn:not(.dh-btn--ghost) {
    padding: 0 8px;
  }
}
@media (pointer: coarse) {
  .switch,
  .reset {
    min-height: 44px;
  }
}
</style>
