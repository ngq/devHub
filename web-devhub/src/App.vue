<template>
  <div v-if="!showShell" class="min-h-dvh" style="background: var(--canvas); color: var(--ink)">
    <router-view />
  </div>

  <div v-else class="h-dvh w-screen overflow-hidden flex" style="background: var(--canvas); color: var(--ink)">
    <AppSidebar @open-gate="gateOpen = true" />

    <main class="flex-1 min-w-0 h-dvh overflow-y-auto flex flex-col">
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
              background: idx === currentStageIdx ? 'var(--accent)' : idx < currentStageIdx ? 'var(--alert-ok-bg)' : 'var(--surface-1)',
              color: idx === currentStageIdx ? 'var(--accent-fg)' : idx < currentStageIdx ? 'var(--dot-ok)' : 'var(--ink-3)',
            }"
          >
            {{ s.label }}
          </div>
        </div>

        <div class="flex items-center justify-between">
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
              :disabled="advancing"
              @click="advance"
            >
              {{ advancing ? '推进中…' : `确认推进至 ${nextStage.label}` }}
            </button>
          </div>
        </div>

        <div v-if="gateResult" class="dh-alert" :class="gateResult.verdict === 'pass' ? 'dh-alert--ok' : 'dh-alert--danger'">
          <strong>
            判定结果（{{ gateResult.stage }}）：{{ gateResult.verdict === 'pass' ? '全部通过 ✓' : '未通过 ✗' }}
          </strong>
          <ul v-if="gateResult.missing?.length" class="mt-2 mb-0 pl-5 text-[12.5px]">
            <li v-for="(m, i) in gateResult.missing" :key="i">
              <span class="mono font-semibold">[{{ m.code }}]</span> {{ m.detail }}
            </li>
          </ul>
          <ul v-if="gateResult.warnings?.length" class="mt-2 mb-0 pl-5 text-[12.5px] opacity-80">
            <li v-for="(w, i) in gateResult.warnings" :key="i">
              <span class="mono">[WARN {{ w.code }}]</span> {{ w.detail }}
            </li>
          </ul>
        </div>
      </div>
    </UiDialog>

    <div
      v-if="app.toast"
      class="fixed right-5 bottom-5 z-[120] px-4 py-2.5 text-[13px] flex items-center gap-2"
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
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import AppSidebar from '@/components/AppSidebar.vue';
import UiDialog from '@/components/ui/UiDialog.vue';
import { devhubApi, STAGES, type GateResult } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import { getToken } from '@/api/client';

const route = useRoute();
const app = useAppStore();
const showShell = computed(() => !route.meta.public);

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
    if (res.verdict === 'pass') {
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
