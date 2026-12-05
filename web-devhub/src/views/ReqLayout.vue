<template>
  <div class="flex-1 min-h-0 flex flex-col">
    <!-- Requirement Context Sub-Header -->
    <div
      class="px-4 py-2 flex items-center justify-between flex-wrap gap-2"
      style="background: var(--surface-1); border-bottom: 1px solid var(--rule)"
    >
      <div class="flex items-center gap-2.5 min-w-0">
        <router-link to="/" class="dh-btn dh-btn--ghost dh-btn--sm" title="返回全部需求">
          <ArrowLeft :size="14" />
          <span>全部需求</span>
        </router-link>
        <span class="w-px h-4" style="background: var(--rule)" />
        <template v-if="req">
          <span class="mono text-[12px] font-semibold" style="color: var(--accent)">{{ req.key }}</span>
          <span class="font-semibold text-[14px] truncate max-w-[320px]">{{ req.title }}</span>
          <span class="dh-tag mono">{{ req.version || 'v0.1' }}</span>
          <span class="dh-tag dh-tag--accent">{{ stageLabel(req.current_stage) }}</span>
        </template>
      </div>

      <div class="flex items-center gap-2">
        <!-- Compact 8-Stage Visual Dots -->
        <div class="hidden lg:flex items-center gap-1 mr-1" title="8 阶段流水线进度">
          <span
            v-for="(s, idx) in STAGES"
            :key="s.key"
            class="px-1.5 py-0.5 text-[10px] mono rounded-[2px]"
            :style="{
              background:
                idx === currentStageIdx
                  ? 'var(--accent)'
                  : idx < currentStageIdx
                    ? 'var(--alert-ok-bg)'
                    : 'var(--surface-2)',
              color:
                idx === currentStageIdx
                  ? 'var(--accent-fg)'
                  : idx < currentStageIdx
                    ? 'var(--dot-ok)'
                    : 'var(--ink-3)',
            }"
          >
            S{{ idx + 1 }}
          </span>
        </div>

        <button
          type="button"
          class="dh-btn dh-btn--sm"
          title="复制当前阶段对应的 AI Skill 协作指令"
          @click="copySkillCmd"
        >
          <Terminal :size="13" />
          <span class="mono text-[11px]">{{ suggestedSkillCmd }}</span>
        </button>

        <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="openGateDialog">
          <ShieldCheck :size="14" />
          <span>门禁与推进</span>
        </button>
      </div>
    </div>

    <!-- Stage-Ordered Sub-Navigation Tabs -->
    <nav
      class="px-4 flex items-center gap-1 overflow-x-auto shrink-0"
      style="background: var(--surface-0); border-bottom: 1px solid var(--rule)"
      aria-label="需求阶段导航"
    >
      <router-link
        v-for="tab in stageTabs"
        :key="tab.to"
        :to="tab.to"
        class="stage-tab"
        active-class="is-active"
      >
        <component :is="tab.icon" :size="14" />
        <span>{{ tab.label }}</span>
      </router-link>
    </nav>

    <!-- Child Stage View -->
    <div class="flex-1 min-h-0 flex flex-col">
      <router-view />
    </div>

    <!-- Gate Check & Stage Advance Dialog -->
    <UiDialog :open="gateOpen" title="流水线门禁检查与阶段推进" wide @update:open="gateOpen = $event">
      <div v-if="req" class="flex flex-col gap-4">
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
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import {
  Activity,
  ArrowLeft,
  BookOpen,
  FileText,
  KanbanSquare,
  ListChecks,
  MessageSquareText,
  ShieldCheck,
  Terminal,
} from 'lucide-vue-next';
import { devhubApi, STAGES, type GateResult } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const route = useRoute();
const app = useAppStore();

const reqId = computed(() => String(route.params.reqId || ''));
const req = computed(() => app.getReqById(reqId.value));
const currentStageIdx = computed(() => {
  const i = STAGES.findIndex((s) => s.key === (req.value?.current_stage || 's1_clarify'));
  return i >= 0 ? i : 0;
});
const nextStage = computed(() => STAGES[currentStageIdx.value + 1]);

const stageTabs = computed(() => [
  { to: `/reqs/${reqId.value}/prd`, label: '① 需求文档 (PRD)', icon: BookOpen },
  { to: `/reqs/${reqId.value}/clarify`, label: '② 澄清工作台', icon: MessageSquareText },
  { to: `/reqs/${reqId.value}/artifacts`, label: '③ 产物与评审', icon: FileText },
  { to: `/reqs/${reqId.value}/plan`, label: '④ 实施切片', icon: ListChecks },
  { to: `/reqs/${reqId.value}/workitems`, label: '⑤ 工位看板', icon: KanbanSquare },
  { to: `/reqs/${reqId.value}/drift`, label: '⑥ 漂移与验收', icon: Activity },
]);

const suggestedSkillCmd = computed(() => {
  const key = req.value?.key || 'REQ';
  const st = req.value?.current_stage || 's1_clarify';
  if (st === 's1_clarify') return `devhub audit ${key}`;
  if (st === 's2_freeze') return `devhub apply ${key}`;
  if (st === 's3_design') return `devhub design ${key}`;
  if (st === 's4_plan') return `devhub plan ${key}`;
  if (st === 's5_impl_be' || st === 's6_impl_fe') return `devhub impl ${key}`;
  return `devhub test ${key}`;
});

const gateOpen = ref(false);
const gateResult = ref<GateResult | null>(null);
const checking = ref(false);
const advancing = ref(false);

function stageLabel(key: string) {
  return STAGES.find((s) => s.key === key)?.label || key;
}

function copySkillCmd() {
  navigator.clipboard?.writeText(suggestedSkillCmd.value);
  app.notify(`已复制 AI 指令：${suggestedSkillCmd.value}`);
}

async function openGateDialog() {
  gateOpen.value = true;
  await runGate();
}

async function runGate() {
  if (!reqId.value) return;
  checking.value = true;
  try {
    const target = nextStage.value?.key || req.value?.current_stage || 's2_freeze';
    gateResult.value = await devhubApi.checkGate(reqId.value, target);
  } catch (e: any) {
    app.notify(e?.message || '门禁检查失败', 'danger');
  } finally {
    checking.value = false;
  }
}

async function advance() {
  if (!reqId.value || !nextStage.value) return;
  advancing.value = true;
  try {
    const res = await devhubApi.advanceStage(reqId.value, nextStage.value.key);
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

watch(reqId, () => {
  gateResult.value = null;
});
</script>

<style scoped>
.stage-tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 38px;
  padding: 0 12px;
  font-size: 13px;
  font-weight: 500;
  color: var(--ink-3);
  border-bottom: 2px solid transparent;
  white-space: nowrap;
  transition: color var(--motion), border-color var(--motion);
}
.stage-tab:hover {
  color: var(--ink);
}
.stage-tab.is-active {
  color: var(--accent);
  border-bottom-color: var(--accent);
  font-weight: 600;
}
</style>
