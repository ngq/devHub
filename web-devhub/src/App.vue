<template>
  <div v-if="!showShell" class="min-h-dvh" style="background: var(--canvas); color: var(--ink)">
    <router-view />
  </div>

  <div v-else class="h-dvh overflow-hidden flex flex-col md:flex-row">
    <template v-if="route.name !== 'documents'">
      <AppSidebar v-if="desktop" @open-gate="gateOpen = true" />
      <header v-else class="mobile-rail">
        <DialogRoot v-model:open="drawer">
          <DialogTrigger class="dh-btn dh-btn--ghost" aria-label="展开导航"><Menu :size="19" /></DialogTrigger>
          <DialogPortal>
            <DialogOverlay class="dh-overlay fixed inset-0 z-50 bg-black/40" />
            <DialogContent class="mobile-menu" :aria-describedby="undefined">
              <DialogTitle class="sr-only">导航菜单</DialogTitle>
              <AppSidebar
                mobile
                @close="drawer = false"
                @open-gate="
                  drawer = false;
                  gateOpen = true;
                "
              />
            </DialogContent>
          </DialogPortal>
        </DialogRoot>
        <router-link to="/" class="text-[15px] font-semibold tracking-tight">DevHub</router-link>
        <span class="text-[var(--ink-3)] truncate text-[13px] ml-2">{{ activeReq?.title || currentSpace }}</span>
        <AppearanceButton class="ml-auto" />
      </header>
    </template>
    <main class="flex-1 min-w-0 min-h-0 overflow-y-auto flex flex-col">
      <router-view />
    </main>

    <!-- Global Gate Check Dialog for Active Requirement -->
    <UiDialog :open="gateOpen" title="流水线门禁检查与阶段推进" wide @update:open="gateOpen = $event">
      <div v-if="activeReq" class="flex flex-col gap-4">
        <div class="grid grid-cols-4 md:grid-cols-8 gap-1.5">
          <div
            v-for="(s, idx) in STAGES"
            :key="s.key"
            class="px-2 py-1.5 text-[11px] text-center border"
            style="border-radius: var(--radius-sm)"
            :style="{
              borderColor: idx === currentStageIdx ? 'var(--accent)' : 'var(--rule)',
              background:
                idx === currentStageIdx
                  ? 'var(--accent)'
                  : idx < currentStageIdx
                    ? 'var(--alert-ok-bg)'
                    : 'var(--surface-1)',
              color:
                idx === currentStageIdx
                  ? 'var(--accent-fg)'
                  : idx < currentStageIdx
                    ? 'var(--dot-ok)'
                    : 'var(--ink-3)',
            }"
          >
            {{ s.label }}
          </div>
        </div>

        <div class="flex items-center justify-between flex-wrap gap-3">
          <span class="text-[13px]" style="color: var(--ink-2)">
            目标下一阶段：<strong>{{ nextStage ? nextStage.label : '已达最终阶段' }}</strong>
          </span>
          <div class="flex gap-2">
            <button type="button" class="dh-btn dh-btn--sm" :disabled="checking" @click="runGate">
              {{ checking ? '检查中…' : '重新检查门禁' }}
            </button>
            <button
              v-if="nextStage"
              type="button"
              class="dh-btn dh-btn--primary dh-btn--sm"
              :disabled="advancing || checking"
              @click="advance"
            >
              {{ advancing ? '推进中…' : `确认推进至 ${nextStage.label}` }}
            </button>
          </div>
        </div>

        <GateResultAlert v-if="gateResult" :gate="gateResult" />
      </div>
    </UiDialog>

    <div
      v-if="app.toast"
      :role="app.toastTone === 'danger' ? 'alert' : 'status'"
      class="fixed right-4 bottom-5 z-[120] max-w-[calc(100vw-32px)] wrap-anywhere px-4 py-2.5 text-[13px] flex items-center gap-2"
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
      <CircleAlert v-if="app.toastTone === 'danger'" class="shrink-0 text-[var(--dot-danger)]" :size="16" />
      <CircleCheck v-else class="shrink-0 text-[var(--dot-ok)]" :size="16" />
      {{ app.toast }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue';
import { DialogRoot, DialogContent, DialogOverlay, DialogPortal, DialogTitle, DialogTrigger } from 'reka-ui';
import { CircleAlert, CircleCheck, Menu } from 'lucide-vue-next';
import AppearanceButton from '@/components/AppearanceButton.vue';
import { useRoute } from 'vue-router';
import AppSidebar from '@/components/AppSidebar.vue';
import GateResultAlert from '@/components/GateResultAlert.vue';
import UiDialog from '@/components/ui/UiDialog.vue';
import { devhubApi, STAGES, type GateResult } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import { getToken, onAccountChange } from '@/api/client';

const route = useRoute();
const app = useAppStore();
const showShell = computed(() => !route.meta.public);
const currentSpace = computed(() => app.workspaces.find((w) => w.id === app.activeWorkspaceId)?.name);
const drawer = ref(false);
const screen = window.matchMedia('(min-width: 768px)');
const desktop = ref(screen.matches);
function screenChanged() {
  desktop.value = screen.matches;
  drawer.value = false;
}
screen.addEventListener('change', screenChanged);
onBeforeUnmount(() => screen.removeEventListener('change', screenChanged));
watch(
  () => route.fullPath,
  () => {
    drawer.value = false;
  },
);

const activeReqId = computed(() => (route.params.reqId ? String(route.params.reqId) : ''));
const activeReq = computed(() => (activeReqId.value ? app.getReqById(activeReqId.value) : undefined));
const currentStageIdx = computed(() => {
  const i = STAGES.findIndex((s) => s.key === (activeReq.value?.current_stage || 's1_clarify'));
  return i >= 0 ? i : 0;
});
const nextStage = computed(() => STAGES[currentStageIdx.value + 1]);

const gateOpen = ref(false);
const gateResult = ref<GateResult | null>(null);
const checking = ref(false);
const advancing = ref(false);

async function runGate() {
  if (!activeReqId.value) return;
  checking.value = true;
  try {
    const target = nextStage.value?.key || activeReq.value?.current_stage || 's2_freeze';
    gateResult.value = await devhubApi.checkGate(activeReqId.value, target);
  } catch (e: any) {
    app.notify(e?.message || '门禁检查失败', 'danger');
  } finally {
    checking.value = false;
  }
}

async function advance() {
  if (!activeReqId.value || !nextStage.value) return;
  advancing.value = true;
  try {
    const res = await devhubApi.advanceStage(activeReqId.value, nextStage.value.key);
    gateResult.value = res;
    const passed = typeof res.passed === 'boolean' ? res.passed : res.verdict === 'pass';
    if (res.status === 'check_failed' || (res.summary?.failed_check_count ?? 0) > 0) {
      app.notify('门禁检查执行失败，请排查下方错误项', 'danger');
    } else if (res.status === 'pending_verification') {
      app.notify('存在待核实项，请先完成核实后再推进', 'danger');
    } else if (passed && res.status !== 'blocked') {
      app.notify(`已推进至 ${nextStage.value.label}`);
      await app.refreshReqs();
    } else {
      app.notify('门禁未通过，请补齐下方缺失项', 'danger');
    }
  } catch (e: any) {
    app.notify(e?.message || '推进失败', 'danger');
  } finally {
    advancing.value = false;
  }
}

watch(gateOpen, (open) => {
  if (open) runGate();
});

onMounted(() => {
  window.addEventListener('storage', onAccountChange);
  if (getToken() && !app.user && !app.loadingContext) app.bootstrap();
});
onBeforeUnmount(() => window.removeEventListener('storage', onAccountChange));

watch(
  () => route.path,
  () => {
    if (!route.meta.public && getToken() && !app.user && !app.loadingContext) {
      app.bootstrap();
    }
  },
);
</script>
<style scoped>
.mobile-rail {
  height: 48px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  padding: 0 6px;
  background: var(--surface-0);
  border-bottom: 1px solid var(--rule);
}
.mobile-menu {
  position: fixed;
  top: 0;
  bottom: 0;
  left: 0;
  z-index: 51;
  max-width: calc(100vw - 36px);
  box-shadow: var(--shadow-modal);
  animation: slide-in 0.2s ease-out;
}
@keyframes slide-in {
  from {
    transform: translateX(-100%);
  }
}
</style>
