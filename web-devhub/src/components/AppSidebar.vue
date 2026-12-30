<template>
  <aside
    class="side shrink-0 h-dvh flex flex-col select-none"
    :class="{ mini: collapsed, mobile }"
    @click="onNavigate"
    style="background: var(--surface-1); border-right: 1px solid var(--rule)"
  >
    <div class="brand-row">
      <router-link
        v-if="!collapsed"
        to="/"
        class="flex items-center gap-2.5 text-[16px] font-semibold tracking-tight"
      >
        <span class="brand-mark"><Layers :size="18" /></span> DevHub
      </router-link>
      <button v-if="mobile" class="icon" aria-label="关闭导航" @click="emit('close')"><X :size="18" /></button>
      <button
        v-else
        class="icon"
        :aria-expanded="!collapsed"
        :title="collapsed ? '展开导航' : '收起导航'"
        @click="toggleCollapsed"
      >
        <PanelLeftOpen v-if="collapsed" :size="17" /><PanelLeftClose v-else :size="17" />
      </button>
    </div>
    <div v-if="!collapsed && app.workspaces.length" class="workspace-picker">
      <Layers :size="15" />
      <select aria-label="切换工作区" :value="app.activeWorkspaceId" @change="switchWorkspace">
        <option v-for="w in app.workspaces" :key="w.id" :value="w.id">{{ w.name }}</option>
      </select>
      <ChevronsUpDown :size="14" />
    </div>
    <PerspectiveSwitcher class="mx-3 mb-2" :compact="collapsed" />
    <div class="flex-1 min-h-0 overflow-y-auto px-2.5 py-1 flex flex-col gap-5">
      <nav class="flex flex-col gap-0.5" aria-label="全局导航">
        <div v-if="!collapsed" class="group-title">工作空间</div>
        <router-link
          v-for="link in navigation"
          :key="link.name"
          :to="{ name: link.name }"
          class="nav-item"
          :class="{ 'is-active': route.name === link.name }"
          :title="link.label"
        >
          <component :is="link.icon" :size="16" /><span>{{ link.label }}</span>
        </router-link>
      </nav>

      <!-- Active Requirement Stage Navigation -->
      <div v-if="activeReq" class="flex flex-col gap-1">
        <div
          v-if="!collapsed"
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
            v-for="tab in stages.visible"
            :key="tab.name"
            :to="{ name: tab.name, params: { reqId: activeReq.id } }"
            :title="tab.label"
            class="nav-item"
            active-class="is-active"
          >
            <component :is="tab.icon" :size="15" />
            <span>{{ tab.label }}</span>
          </router-link>
        </nav>

        <div class="flex flex-col gap-1 mt-1.5 pt-2" style="border-top: 1px solid var(--rule)">
          <button type="button" class="nav-item text-left" title="门禁检查与推进" @click="emit('open-gate')">
            <ShieldCheck :size="15" style="color: var(--accent)" />
            <span>门禁检查与推进</span>
          </button>
          <button type="button" class="nav-item text-left" :title="suggestedSkillCmd" @click="copySkillCmd">
            <Terminal :size="15" />
            <span class="mono text-[11.5px] truncate">{{ suggestedSkillCmd }}</span>
          </button>
        </div>
      </div>

      <nav v-if="moreLinks.length" class="flex flex-col gap-0.5" aria-label="更多功能">
        <button
          type="button"
          class="nav-item"
          title="更多功能"
          :aria-expanded="moreOpen"
          @click="moreOpen = !moreOpen"
        >
          <ChevronDown :size="16" :class="{ 'rotate-180': moreOpen }" /><span>更多功能</span>
        </button>
        <template v-if="moreOpen">
          <router-link
            v-for="link in moreLinks"
            :key="link.name"
            :to="link.to"
            :title="link.label"
            class="nav-item"
          >
            <component :is="link.icon" :size="16" /><span>{{ link.label }}</span>
          </router-link>
        </template>
      </nav>
      <router-link
        v-if="!activeReq && perspective.active !== 'all' && route.name !== 'home'"
        to="/"
        class="nav-item"
        title="选择需求"
      >
        <ListChecks :size="16" /><span>选择需求</span>
      </router-link>

      <!-- Recent Requirements Switcher -->
      <div v-if="!collapsed && recent.length" class="flex flex-col gap-1">
        <div class="group-title">最近需求</div>
        <div v-for="r in recent" :key="r.id" class="recent-req-row" :class="{ 'is-active': r.id === activeReqId }">
          <router-link :to="perspectiveTarget(perspective.active, r.id)" class="recent-req-link">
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

    <div class="account">
      <AppearanceButton :label="!collapsed" />
      <div class="flex items-center justify-between gap-1">
        <div v-if="!collapsed" class="flex items-center gap-2 min-w-0">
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
          <div class="grid grid-cols-3 p-0.5 rounded-[var(--radius)]" style="background: var(--surface-2)">
            <button
              v-for="lv in RISK_LEVELS"
              :key="lv.key"
              type="button"
              class="seg-btn"
              :class="{ 'is-on': renameForm.risk_level === lv.key }"
              :style="
                renameForm.risk_level === lv.key && lv.key === 'strict'
                  ? { color: 'var(--dot-danger)' }
                  : undefined
              "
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
          <button type="button" class="dh-btn dh-btn--danger" :disabled="deleting" @click="confirmSidebarDelete">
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
  ChevronDown,
  ChevronsUpDown,
  Layers,
  PanelLeftClose,
  PanelLeftOpen,
  X,
  Pencil,
  Settings,
  ShieldCheck,
  SquarePen,
  Terminal,
  Trash2,
} from 'lucide-vue-next';
import { devhubApi, RISK_LEVELS, STAGES, type ReqSummary, type RiskLevel } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

import AppearanceButton from './AppearanceButton.vue';
import PerspectiveSwitcher from './PerspectiveSwitcher.vue';
import { usePerspectiveStore } from '@/stores/perspective';
import { groupNavigation, moduleLabels, perspectiveTarget, type ModuleKey, type ReqRoute } from '@/perspectives';
import { readSetting, writeSetting } from '@/settings';
const props = defineProps<{ mobile?: boolean }>();
const emit = defineEmits<{ (e: 'open-gate'): void; (e: 'close'): void }>();

const route = useRoute();
const router = useRouter();
const app = useAppStore();
const perspective = usePerspectiveStore();
const moreOpen = ref(false);
const icons: Record<ModuleKey, typeof Home> = {
  documents: BookOpen,
  'req-new': SquarePen,
  workspace: GitBranch,
  tokens: KeyRound,
  'req-prd': BookOpen,
  'req-clarify': MessageSquareText,
  'req-artifacts': FileText,
  'req-plan': ListChecks,
  'req-workitems': KanbanSquare,
  'req-drift': Activity,
};
const globalLinks = (['documents', 'req-new', 'workspace', 'tokens'] as const).map((name) => ({
  name,
  icon: icons[name],
  label: moduleLabels[name],
}));
const stageLinks = (
  ['req-prd', 'req-clarify', 'req-artifacts', 'req-plan', 'req-workitems', 'req-drift'] satisfies ReqRoute[]
).map((name) => ({ name, icon: icons[name], label: moduleLabels[name] }));
const workspace = computed(() => groupNavigation(globalLinks, perspective.profile, route.name));
const stages = computed(() => groupNavigation(stageLinks, perspective.profile, route.name));
const navigation = computed(() => [
  { name: 'home', icon: Home, label: '工作台' },
  ...workspace.value.visible,
  { name: 'guide', icon: HelpCircle, label: '使用指南' },
]);
const recent = computed(() => app.reqs.filter((r) => r.workspace_id === app.activeWorkspaceId).slice(0, 6));
const collapsed = ref(
  !props.mobile && (readSetting('devhub_sidebar') ?? (innerWidth < 1024 ? 'mini' : 'full')) === 'mini',
);
function onNavigate(event: MouseEvent) {
  if (props.mobile && event.target instanceof Element && event.target.closest('a[href]')) emit('close');
}
function toggleCollapsed() {
  collapsed.value = !collapsed.value;
  writeSetting('devhub_sidebar', collapsed.value ? 'mini' : 'full');
}
async function switchWorkspace(event: Event) {
  const select = event.target as HTMLSelectElement;
  const id = select.value;
  if (route.params.reqId || route.name === 'req-new') {
    if (await router.push('/')) {
      select.value = app.activeWorkspaceId;
      return;
    }
  }
  app.setActiveWorkspace(id);
  emit('close');
}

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

const moreLinks = computed(() => [
  ...workspace.value.more.map((link) => ({ ...link, to: { name: link.name } })),
  ...(activeReq.value
    ? stages.value.more.map((link) => ({ ...link, to: { name: link.name, params: { reqId: activeReqId.value } } }))
    : []),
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
.side {
  width: var(--sidebar-width);
  transition: width 200ms ease;
  overflow-x: hidden;
}
.side.mobile {
  width: min(294px, calc(100vw - 36px));
  padding: env(safe-area-inset-top) 0 env(safe-area-inset-bottom);
}
.side.mini {
  width: 56px;
}
.brand-row,
.workspace-picker {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.brand-row {
  flex-shrink: 0;
  height: 60px;
  padding: 0 14px 0 18px;
}
.brand-mark,
.icon {
  display: inline-grid;
  place-items: center;
  height: 28px;
  width: 28px;
  border-radius: 8px;
}
.brand-mark {
  color: var(--accent-fg);
  background: var(--accent);
}
.icon {
  cursor: pointer;
  color: var(--ink-3);
}
.icon:hover {
  background: var(--surface-2);
  color: var(--ink);
}
.workspace-picker {
  margin: 0 12px 4px;
  position: relative;
  color: var(--ink-3);
}
.workspace-picker svg {
  position: absolute;
  pointer-events: none;
}
.workspace-picker svg:first-child {
  left: 10px;
}
.workspace-picker svg:last-child {
  right: 10px;
}
.workspace-picker select {
  width: 100%;
  padding: 0 32px;
  height: var(--control-height);
  font-size: 13px;
  font-weight: 500;
  color: var(--ink);
  background: var(--surface-0);
  border: 1px solid var(--rule-strong);
  border-radius: var(--radius);
  appearance: none;
  text-overflow: ellipsis;
  cursor: pointer;
}
.group-title {
  color: var(--ink-3);
  padding: 4px 10px 6px;
  font-size: 12px;
  font-weight: 500;
}
.account {
  padding: 10px 12px 12px;
  border-top: 1px solid var(--rule);
}
.account :deep(.appearance-button) {
  width: 100%;
  justify-content: flex-start;
  margin-bottom: 6px;
}
.mini .nav-item,
.mini .brand-row,
.mini .account :deep(.appearance-button) {
  justify-content: center;
  padding: 0;
}
.mini .nav-item span {
  display: none;
}
.mini .account {
  padding: 10px 4px;
}
.mini .account > div,
.mini .account > div > div {
  flex-direction: column;
}
.nav-item {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: var(--nav-height);
  padding: 0 10px;
  border-radius: var(--radius);
  font-size: 13px;
  font-weight: 500;
  color: var(--ink-2);
  background: transparent;
  border: none;
  cursor: pointer;
  width: 100%;
  transition:
    background var(--motion),
    color var(--motion);
}
.nav-item:hover {
  background: var(--surface-2);
  color: var(--ink);
}
.nav-item.is-active {
  background: var(--accent-soft);
  color: var(--accent);
  font-weight: 600;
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
  min-height: var(--nav-height);
  border-radius: var(--radius);
  color: var(--ink-2);
  transition:
    background var(--motion),
    color var(--motion);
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
  transition:
    opacity var(--motion),
    background var(--motion),
    color var(--motion);
}
@media (pointer: coarse) {
  .recent-del-btn {
    opacity: 1;
    height: 44px;
    width: 44px;
  }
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
