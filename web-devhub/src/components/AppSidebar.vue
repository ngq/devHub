<template>
  <aside
    class="w-[var(--sidebar-width)] shrink-0 h-dvh flex flex-col select-none"
    style="background: var(--surface-1); border-right: 1px solid var(--rule)"
  >
    <!-- Brand + Quick Create -->
    <div class="h-13 px-3.5 flex items-center justify-between gap-2 shrink-0">
      <router-link to="/" class="flex items-center gap-2.5 font-semibold text-[14.5px] tracking-tight">
        <span
          class="inline-flex items-center justify-center w-7 h-7 mono text-[11px] font-bold shadow-xs"
          style="background: var(--accent-grad); color: var(--accent-fg); border-radius: var(--radius-sm)"
        >
          DH
        </span>
        <span class="text-[15px] font-semibold tracking-tight">DevHub</span>
      </router-link>
      <router-link
        to="/reqs/new"
        class="dh-btn dh-btn--ghost dh-btn--sm px-1.5"
        title="新建需求文档"
      >
        <SquarePen :size="15" />
      </router-link>
    </div>

    <!-- Scrollable Navigation Body -->
    <div class="flex-1 min-h-0 overflow-y-auto px-2.5 py-1 flex flex-col gap-5">
      <!-- Global Navigation -->
      <nav class="flex flex-col gap-0.5" aria-label="全局导航">
        <router-link to="/" class="nav-item" :class="{ 'is-active': route.path === '/' }">
          <Home :size="15" />
          <span>需求与待办</span>
        </router-link>
        <router-link to="/workspace" class="nav-item" :class="{ 'is-active': route.path === '/workspace' }">
          <GitBranch :size="15" />
          <span>工作区与仓库</span>
        </router-link>
        <router-link to="/tokens" class="nav-item" :class="{ 'is-active': route.path === '/tokens' }">
          <KeyRound :size="15" />
          <span>PAT &amp; MCP</span>
        </router-link>
        <router-link to="/guide" class="nav-item" :class="{ 'is-active': route.path === '/guide' }">
          <HelpCircle :size="15" />
          <span>使用文档</span>
        </router-link>
      </nav>

      <!-- Active Requirement Stage Navigation -->
      <div v-if="activeReq" class="flex flex-col gap-1">
        <div
          class="px-2.5 py-2 mb-1 flex flex-col gap-1"
          style="background: var(--surface-0); border: 1px solid var(--rule); border-radius: var(--radius)"
        >
          <div class="flex items-center justify-between gap-1">
            <div class="flex items-center gap-1 min-w-0">
              <span class="mono text-[11px] font-semibold shrink-0" style="color: var(--accent)">
                {{ activeReq.key }}
              </span>
              <span
                v-if="activeReq.risk_level === 'strict'"
                class="dh-tag dh-tag--blocking text-[10px] h-[18px] px-1.5"
                title="高风险需求（严格门禁）"
              >
                高风险
              </span>
              <span
                v-else-if="activeReq.risk_level === 'light'"
                class="dh-tag text-[10px] h-[18px] px-1.5"
                title="轻量需求"
              >
                轻量
              </span>
            </div>
            <span class="dh-tag dh-tag--accent text-[10.5px] h-5 px-1.5 shrink-0">
              {{ stageLabel(activeReq.current_stage) }}
            </span>
          </div>
          <div class="flex items-center justify-between gap-1">
            <div class="text-[12.5px] font-medium truncate" :title="activeReq.title">
              {{ activeReq.title }}
            </div>
            <button
              type="button"
              class="dh-btn dh-btn--ghost px-1 h-5 shrink-0"
              title="修改需求编号与名称"
              @click="openSidebarRename"
            >
              <Pencil :size="11.5" />
            </button>
          </div>
          <div class="grid grid-cols-8 gap-0.5 mt-1">
            <span
              v-for="(s, idx) in STAGES"
              :key="s.key"
              class="h-1 rounded-full"
              :style="{
                background:
                  idx < stageIdx(activeReq.current_stage)
                    ? 'var(--dot-ok)'
                    : idx === stageIdx(activeReq.current_stage)
                      ? 'var(--accent)'
                      : 'var(--surface-2)',
              }"
            />
          </div>
          <div v-if="activeReq.reaudit_hint" class="flex items-center mt-1">
            <router-link
              :to="`/reqs/${activeReq.id}/clarify?tab=reaudit`"
              class="dh-tag text-[10.5px] h-[20px] px-1.5 transition-opacity hover:opacity-85"
              :class="activeReq.reaudit_hint === '建议复审' ? 'dh-tag--open' : ''"
              :style="
                activeReq.reaudit_hint === '建议复审'
                  ? undefined
                  : { background: 'var(--surface-2)', color: 'var(--ink-3)', borderColor: 'transparent' }
              "
              :title="reauditTooltip(activeReq)"
            >
              <span class="dh-tag__dot" />{{ activeReq.reaudit_hint }}
            </router-link>
          </div>
        </div>

        <nav class="flex flex-col gap-0.5" aria-label="需求阶段">
          <router-link
            v-for="tab in stageTabs"
            :key="tab.to"
            :to="tab.to"
            class="nav-item"
            active-class="is-active"
          >
            <component :is="tab.icon" :size="15" />
            <span>{{ tab.label }}</span>
          </router-link>
        </nav>

        <div class="flex flex-col gap-1 mt-1.5 pt-2" style="border-top: 1px solid var(--rule)">
          <button type="button" class="nav-item text-left" @click="emit('open-gate')">
            <ShieldCheck :size="15" style="color: var(--accent)" />
            <span>门禁检查与推进</span>
          </button>
          <button type="button" class="nav-item text-left" @click="copySkillCmd">
            <Terminal :size="15" />
            <span class="mono text-[11.5px] truncate">{{ suggestedSkillCmd }}</span>
          </button>
        </div>
      </div>

      <!-- Recent Requirements Switcher -->
      <div v-if="app.reqs.length" class="flex flex-col gap-1">
        <div class="px-2.5 text-[11px] font-semibold uppercase tracking-wider" style="color: var(--ink-4)">
          最近需求
        </div>
        <div
          v-for="r in app.reqs.slice(0, 6)"
          :key="r.id"
          class="recent-req-row"
          :class="{ 'is-active': r.id === activeReqId }"
        >
          <router-link :to="`/reqs/${r.id}/prd`" class="recent-req-link">
            <span
              class="w-1.5 h-1.5 rounded-full shrink-0"
              :style="{ background: (r.residual_count || 0) > 0 ? 'var(--dot-open)' : 'var(--dot-ok)' }"
            />
            <span class="mono text-[11px] shrink-0" style="color: var(--ink-3)">{{ r.key }}</span>
            <span class="truncate text-[12.5px]">{{ r.title }}</span>
          </router-link>
          <button
            type="button"
            class="recent-del-btn"
            title="删除该需求"
            @click.prevent.stop="openSidebarDelete(r)"
          >
            <Trash2 :size="12" />
          </button>
        </div>
      </div>
    </div>

    <!-- Bottom Controls & Account -->
    <div
      class="shrink-0 p-3 flex flex-col gap-2.5"
      style="border-top: 1px solid var(--rule)"
    >
      <!-- Segmented Style & Theme Bar -->
      <div class="flex items-center gap-1.5">
        <div
          class="flex-1 grid grid-cols-2 p-0.5 rounded-[var(--radius)]"
          style="background: var(--surface-2)"
        >
          <button
            type="button"
            class="seg-btn"
            :class="{ 'is-on': app.uiStyle === 'modern' }"
            @click="app.setUiStyle('modern')"
          >
            现代
          </button>
          <button
            type="button"
            class="seg-btn"
            :class="{ 'is-on': app.uiStyle === 'mono' }"
            @click="app.setUiStyle('mono')"
          >
            极简
          </button>
        </div>

        <button
          type="button"
          class="dh-btn dh-btn--ghost dh-btn--sm px-2 h-7"
          style="background: var(--surface-2)"
          :title="`明暗外观：${schemeLabel}（点击切换）`"
          @click="app.cycleColorScheme()"
        >
          <Moon v-if="app.colorScheme === 'dark'" :size="13" />
          <Sun v-else-if="app.colorScheme === 'light'" :size="13" />
          <Monitor v-else :size="13" />
        </button>
      </div>

      <div class="flex items-center justify-between px-2 py-1">
        <div class="flex items-center gap-2 min-w-0">
          <span
            class="w-6 h-6 rounded-full inline-flex items-center justify-center text-[11px] font-semibold shrink-0"
            style="background: var(--accent-soft); color: var(--accent)"
          >
            {{ (app.user?.nickname || app.user?.username || 'U').slice(0, 1).toUpperCase() }}
          </span>
          <span class="text-[12.5px] font-medium truncate">
            {{ app.user?.nickname || app.user?.username || '用户' }}
          </span>
        </div>
        <div class="flex items-center gap-0.5 shrink-0">
          <a
            :href="adminUrl"
            target="_blank"
            rel="noopener"
            class="dh-btn dh-btn--ghost dh-btn--sm px-1.5"
            title="打开独立系统管理后台 (:13001)"
          >
            <Settings :size="13" />
          </a>
          <button
            type="button"
            class="dh-btn dh-btn--ghost dh-btn--sm px-1.5"
            title="退出登录"
            @click="app.logout()"
          >
            <LogOut :size="13" />
          </button>
        </div>
      </div>
    </div>

    <UiDialog :open="renameOpen" title="修改需求信息" @update:open="renameOpen = $event">
      <form class="flex flex-col gap-3.5" @submit.prevent="confirmSidebarRename">
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">需求编号 (key)</label>
          <input v-model="renameForm.key" class="dh-input mono" placeholder="如 REQ-001" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">需求名称</label>
          <input v-model="renameForm.title" class="dh-input" placeholder="输入清晰的需求标题" autofocus />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">风险等级</label>
          <div
            class="grid grid-cols-3 p-0.5 rounded-[var(--radius)]"
            style="background: var(--surface-2)"
          >
            <button
              v-for="lv in RISK_LEVELS"
              :key="lv.key"
              type="button"
              class="seg-btn"
              :class="{ 'is-on': renameForm.risk_level === lv.key }"
              :style="renameForm.risk_level === lv.key && lv.key === 'strict' ? { color: 'var(--dot-danger)' } : undefined"
              :title="lv.desc"
              @click="renameForm.risk_level = lv.key"
            >
              {{ lv.label }}
            </button>
          </div>
          <span class="text-[11px]" style="color: var(--ink-3)">
            {{ RISK_LEVELS.find((l) => l.key === renameForm.risk_level)?.desc }}
          </span>
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="renameOpen = false">取消</button>
          <button type="submit" class="dh-btn dh-btn--primary" :disabled="renaming || !renameForm.title.trim()">
            {{ renaming ? '保存中…' : '保存修改' }}
          </button>
        </div>
      </form>
    </UiDialog>

    <UiDialog :open="Boolean(deleteTarget)" title="确认删除需求" @update:open="ifCloseDelete">
      <div class="flex flex-col gap-3.5">
        <p class="text-[13px] leading-relaxed" style="color: var(--ink-2)">
          确定要删除需求
          <span class="mono font-semibold" style="color: var(--ink)">{{ deleteTarget?.key }}</span>
          <strong style="color: var(--ink)">「{{ deleteTarget?.title }}」</strong>
          吗？该需求的文档、澄清条目、产物与关联图片将被一并移除且不可恢复。
        </p>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="deleteTarget = null">取消</button>
          <button
            type="button"
            class="dh-btn dh-btn--danger"
            :disabled="deleting"
            @click="confirmSidebarDelete"
          >
            {{ deleting ? '删除中…' : '确认删除' }}
          </button>
        </div>
      </div>
    </UiDialog>
  </aside>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import {
  Activity,
  BookOpen,
  FileText,
  GitBranch,
  HelpCircle,
  Home,
  KanbanSquare,
  KeyRound,
  ListChecks,
  LogOut,
  MessageSquareText,
  Monitor,
  Moon,
  Pencil,
  Settings,
  ShieldCheck,
  SquarePen,
  Sun,
  Terminal,
  Trash2,
} from 'lucide-vue-next';
import { devhubApi, RISK_LEVELS, STAGES, type ReqSummary, type RiskLevel } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const emit = defineEmits<{ (e: 'open-gate'): void }>();

const route = useRoute();
const router = useRouter();
const app = useAppStore();

const activeReqId = computed(() => (route.params.reqId ? String(route.params.reqId) : ''));
const activeReq = computed(() => (activeReqId.value ? app.getReqById(activeReqId.value) : undefined));

const renameOpen = ref(false);
const renaming = ref(false);
const renameForm = reactive({ key: '', title: '', risk_level: 'standard' as RiskLevel });

function openSidebarRename() {
  if (!activeReq.value) return;
  renameForm.key = activeReq.value.key;
  renameForm.title = activeReq.value.title;
  renameForm.risk_level = activeReq.value.risk_level || 'standard';
  renameOpen.value = true;
}

async function confirmSidebarRename() {
  if (!activeReq.value || !renameForm.title.trim()) return;
  renaming.value = true;
  try {
    await devhubApi.updateReq(activeReq.value.id, {
      key: renameForm.key.trim(),
      title: renameForm.title.trim(),
      risk_level: renameForm.risk_level,
    });
    renameOpen.value = false;
    app.notify('需求信息已更新');
    await app.refreshReqs();
  } catch (e: any) {
    app.notify(e?.message || '更新失败', 'danger');
  } finally {
    renaming.value = false;
  }
}

const deleteTarget = ref<ReqSummary | null>(null);
const deleting = ref(false);

function openSidebarDelete(r: ReqSummary) {
  deleteTarget.value = r;
}

function ifCloseDelete(open: boolean) {
  if (!open) deleteTarget.value = null;
}

async function confirmSidebarDelete() {
  const target = deleteTarget.value;
  if (!target) return;
  deleting.value = true;
  try {
    await devhubApi.deleteReq(target.id);
    const wasActive = activeReqId.value === target.id;
    deleteTarget.value = null;
    app.notify(`已删除需求 ${target.key}`);
    await app.refreshReqs();
    if (wasActive) {
      await router.replace('/');
    }
  } catch (e: any) {
    app.notify(e?.message || '删除失败', 'danger');
  } finally {
    deleting.value = false;
  }
}

const adminUrl = computed(() => `${window.location.protocol}//${window.location.hostname}:13001`);
const schemeLabel = computed(() =>
  app.colorScheme === 'dark' ? '深色' : app.colorScheme === 'light' ? '浅色' : '跟随系统',
);

const stageTabs = computed(() => [
  { to: `/reqs/${activeReqId.value}/prd`, label: '需求文档 (PRD)', icon: BookOpen },
  { to: `/reqs/${activeReqId.value}/clarify`, label: '澄清工作台', icon: MessageSquareText },
  { to: `/reqs/${activeReqId.value}/artifacts`, label: '产物与评审', icon: FileText },
  { to: `/reqs/${activeReqId.value}/plan`, label: '实施切片', icon: ListChecks },
  { to: `/reqs/${activeReqId.value}/workitems`, label: '工位看板', icon: KanbanSquare },
  { to: `/reqs/${activeReqId.value}/drift`, label: '漂移与验收', icon: Activity },
]);

const suggestedSkillCmd = computed(() => {
  const key = activeReq.value?.key || 'REQ';
  const st = activeReq.value?.current_stage || 's1_clarify';
  if (st === 's1_clarify') return `devhub audit ${key}`;
  if (st === 's2_freeze') return `devhub apply ${key}`;
  if (st === 's3_design') return `devhub design ${key}`;
  if (st === 's4_plan') return `devhub plan ${key}`;
  if (st === 's5_impl_be' || st === 's6_impl_fe') return `devhub impl ${key}`;
  return `devhub test ${key}`;
});

function stageIdx(key: string) {
  const i = STAGES.findIndex((s) => s.key === key);
  return i >= 0 ? i : 0;
}

function stageLabel(key: string) {
  return STAGES.find((s) => s.key === key)?.label || key;
}

const REASON_LABELS: Record<string, string> = {
  prd_changed: '原文变化',
  skill_upgraded: '规则升级',
  skill_changed: '规则升级',
  code_drift: '代码依据变化',
  code_changed: '代码依据变化',
  code_drifted: '代码依据变化',
  no_baseline: '无历史基线',
  no_history: '无历史基线',
};

function reauditTooltip(r: ReqSummary) {
  const hint = r.reaudit_hint || '';
  const reasons = (r.reaudit_reasons || []).map((x) => REASON_LABELS[x] || x).filter(Boolean);
  if (!reasons.length) return `${hint}（点击前往复审差异）`;
  return `${hint}：${reasons.join('、')}（点击前往复审差异）`;
}

function copySkillCmd() {
  navigator.clipboard?.writeText(suggestedSkillCmd.value);
  app.notify(`已复制 AI 指令：${suggestedSkillCmd.value}`);
}
</script>

<style scoped>
.nav-item {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 32px;
  padding: 0 10px;
  border-radius: var(--radius);
  font-size: 13px;
  font-weight: 500;
  color: var(--ink-2);
  background: transparent;
  border: none;
  cursor: pointer;
  width: 100%;
  transition: background var(--motion), color var(--motion);
}
.nav-item:hover {
  background: var(--surface-2);
  color: var(--ink);
}
.nav-item.is-active {
  background: var(--surface-0);
  color: var(--ink);
  font-weight: 600;
  box-shadow: var(--shadow-pill);
}
.seg-btn {
  height: 24px;
  border: none;
  border-radius: calc(var(--radius) - 2px);
  background: transparent;
  color: var(--ink-3);
  font-size: 11.5px;
  font-weight: 500;
  cursor: pointer;
  transition: all var(--motion);
}
.seg-btn.is-on {
  background: var(--surface-0);
  color: var(--ink);
  font-weight: 600;
  box-shadow: var(--shadow-pill);
}
.recent-req-row {
  display: flex;
  align-items: center;
  height: 32px;
  border-radius: var(--radius);
  color: var(--ink-2);
  transition: background var(--motion), color var(--motion);
  padding-right: 4px;
}
.recent-req-row:hover {
  background: var(--surface-2);
  color: var(--ink);
}
.recent-req-row.is-active {
  background: var(--surface-0);
  color: var(--ink);
  font-weight: 600;
  box-shadow: var(--shadow-pill);
}
.recent-req-link {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  height: 100%;
  padding: 0 6px 0 10px;
  font-size: 13px;
}
.recent-del-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border-radius: var(--radius-sm);
  border: none;
  background: transparent;
  color: var(--ink-4);
  cursor: pointer;
  opacity: 0;
  flex-shrink: 0;
  transition: opacity var(--motion), background var(--motion), color var(--motion);
}
.recent-req-row:hover .recent-del-btn,
.recent-del-btn:focus-visible {
  opacity: 1;
}
.recent-del-btn:hover {
  background: color-mix(in srgb, var(--dot-danger) 14%, transparent);
  color: var(--dot-danger);
}
</style>
