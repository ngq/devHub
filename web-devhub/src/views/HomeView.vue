<template>
  <div class="home">
    <header class="page-head">
      <div class="min-w-0">
        <div class="workspace truncate" :title="workspaceName">{{ workspaceName }}</div>
        <h1>需求工作台</h1>
      </div>
      <label v-if="app.workspaces.length" class="search">
        <Search :size="16" aria-hidden="true" />
        <input v-model="query" class="dh-input" type="search" placeholder="搜索需求编号或标题" aria-label="搜索需求编号或标题" />
      </label>
      <router-link v-if="app.workspaces.length" to="/reqs/new" class="dh-btn" :class="{ 'dh-btn--primary': !profile.more.includes('req-new') }">
        <Plus :size="16" /> 新建需求
      </router-link>
    </header>

    <PerspectiveOnboarding />
    <section v-if="perspective.active !== 'all'" class="overview dh-card" aria-label="工作视角">
      <div class="intro">
        <strong>{{ perspective.ordered.length > 1 ? '主视角 · ' : '' }}{{ profiles[perspective.active].label }}</strong>
        <span>{{ profile.summary }}</span>
        <span class="landing">点击标题打开{{ moduleLabels[profile.landing] }}</span>
      </div>
      <router-link v-if="profile.shortcuts.includes('documents')" class="dh-btn dh-btn--sm" :to="{ name: 'documents' }">
        <BookOpen :size="14" />{{ moduleLabels.documents }}
      </router-link>
      <router-link v-if="profile.shortcuts.includes('workspace')" class="dh-btn dh-btn--sm" :to="{ name: 'workspace' }">
        <GitBranch :size="14" />{{ moduleLabels.workspace }}
      </router-link>
      <div v-if="perspective.ordered.includes('manager') && scopedReqs.length && !app.loadingContext && !app.contextError" class="distribution" role="group" aria-label="工作区各阶段需求数">
        <span v-for="s in STAGES" :key="s.key">{{ s.label }} <b class="mono">{{ stageCounts.get(s.key) || 0 }}</b></span>
      </div>
    </section>

    <p v-if="app.loadingContext" class="state" role="status">正在加载工作区与需求…</p>
    <div v-else-if="app.contextError" role="alert" class="dh-alert dh-alert--danger flex items-center justify-between gap-2">
      <span>{{ app.contextError }}</span>
      <button class="dh-btn" @click="app.bootstrap()">重试</button>
    </div>
    <section v-else-if="!app.workspaces.length" class="state dh-card">
      <h2>还没有工作区</h2>
      <p>先创建一个工作区，再添加需求和代码仓库。</p>
      <router-link to="/workspace" class="dh-btn dh-btn--primary">前往创建工作区</router-link>
    </section>
    <template v-else>
      <div class="filters" role="group" aria-label="筛选需求">
        <div class="switches">
          <button class="dh-btn dh-btn--ghost" :aria-pressed="!pendingOnly" @click="pendingOnly = false">
            全部需求 <span class="mono">{{ scopedReqs.length }}</span>
          </button>
          <button class="dh-btn dh-btn--ghost" :aria-pressed="pendingOnly" @click="pendingOnly = true">
            有待澄清项 <span class="mono">{{ pendingCount }}</span>
          </button>
        </div>
        <button v-if="focusStages.length" class="dh-btn dh-btn--sm focus-filter" :aria-pressed="!!focus"
          :title="focusTitle" @click="focus = focus ? null : {label:profile.label,stages:profile.stages}">
          {{ focus ? `清除${focus.label}关注阶段` : '仅看关注阶段' }} · {{ focusCodes }}
          <X v-if="focus" :size="14" aria-hidden="true" />
        </button>
        <select v-model="stage" class="dh-select" aria-label="按阶段筛选需求">
          <option value="">全部阶段</option>
          <option v-for="s in STAGES" :key="s.key" :value="s.key">{{ s.label }}</option>
        </select>
        <label v-if="app.workspaces.length > 1" class="scope">
          <input v-model="allWorkspaces" type="checkbox" /> 所有工作区
        </label>
      </div>
      <section v-if="!scopedReqs.length" class="state dh-card">
        <h2>这个工作区还没有需求</h2>
        <p>使用模板起草，或导入 Markdown、Word 和包含图片的 ZIP 文件。</p>
        <router-link to="/reqs/new" class="dh-btn dh-btn--primary"><Plus :size="16" />新建第一个需求</router-link>
      </section>
      <section v-else-if="!filteredReqs.length" class="state dh-card" role="status">
        <h2>没有符合条件的需求</h2>
        <button class="dh-btn" @click="clearFilters">清除搜索与筛选</button>
      </section>
      <section v-else class="list" aria-label="需求列表">
        <div class="layout list-head" aria-hidden="true">
          <span>需求 · {{ filteredReqs.length }}</span><span>当前阶段</span><span>状态</span><span>更新时间</span><span>操作</span>
        </div>
        <article v-for="r in filteredReqs" :key="r.id" class="item">
          <div class="layout row">
            <div class="min-w-0">
              <router-link :to="perspectiveTarget(perspective.active, r.id)" class="title" :title="r.title">{{ r.title }}</router-link>
              <div class="meta">
                <span class="mono">{{ r.key }}</span>
                <span v-if="r.version" class="mono">{{ r.version }}</span>
                <span v-if="perspective.active !== 'all' && r.risk_level === 'strict'" class="dh-tag dh-tag--blocking">高风险</span>
                <span v-if="allWorkspaces" class="truncate">{{ workspaceNames.get(r.workspace_id) || r.workspace_id }}</span>
                <router-link v-if="r.residual_count > 0" class="dh-tag dh-tag--open" :to="`/reqs/${r.id}/clarify`">
                  {{ r.residual_count }} 条待澄清
                </router-link>
                <router-link v-if="r.reaudit_hint" :to="`/reqs/${r.id}/clarify?tab=reaudit`" class="dh-tag"
                  :class="{ 'dh-tag--open': r.reaudit_hint === '建议复审' }" :title="reauditTooltip(r)">
                  {{ r.reaudit_hint }}
                </router-link>
              </div>
              <div v-if="reqShortcuts.length" class="req-shortcuts">
                <template v-for="name in reqShortcuts" :key="name">
                  <router-link v-if="name !== stageActions[r.current_stage]?.name" :to="{ name, params: { reqId: r.id } }"
                    class="dh-btn dh-btn--ghost dh-btn--sm">{{ moduleLabels[name] }}</router-link>
                </template>
              </div>
            </div>
            <span class="stage dh-tag dh-tag--accent">{{ stageLabels.get(r.current_stage) || r.current_stage || '未提供阶段' }}</span>
            <span class="status">{{ statusLabels[r.status] || r.status || '—' }}</span>
            <time class="updated mono" :datetime="r.updated_at || undefined" :title="r.updated_at">{{ updatedTime(r.updated_at) }}</time>
            <div class="actions">
              <router-link class="dh-btn dh-btn--ghost dh-btn--sm next" :to="{ name: stageActions[r.current_stage]?.name || 'req-prd', params: { reqId: r.id } }">
                {{ stageActions[r.current_stage]?.label || '打开原文' }}<ArrowRight :size="14" />
              </router-link>
              <button class="dh-btn dh-btn--ghost dh-btn--sm more" :aria-label="`${r.key} 更多操作`" :aria-expanded="expanded === r.id"
                @click="expanded = expanded === r.id ? '' : r.id"><Ellipsis :size="17" /></button>
            </div>
          </div>
          <div v-if="expanded === r.id" class="extra">
            <router-link v-if="!reqShortcuts.includes('req-clarify')" :to="`/reqs/${r.id}/clarify`" class="dh-btn dh-btn--sm">澄清</router-link>
            <router-link v-if="!reqShortcuts.includes('req-artifacts')" :to="`/reqs/${r.id}/artifacts`" class="dh-btn dh-btn--sm">规格</router-link>
            <button class="dh-btn dh-btn--sm" @click="renameReq(r)">改名</button>
            <button class="dh-btn dh-btn--sm dh-btn--danger" @click="deleteTarget = r">删除</button>
          </div>
        </article>
      </section>
    </template>

    <nav class="shortcuts" aria-label="工作区快捷入口">
      <router-link v-if="!profile.shortcuts.includes('documents')" class="dh-btn dh-btn--ghost dh-btn--sm" to="/docs"><BookOpen :size="14" />文档空间</router-link>
      <router-link v-if="!profile.shortcuts.includes('workspace')" class="dh-btn dh-btn--ghost dh-btn--sm" to="/workspace"><GitBranch :size="14" />配置仓库</router-link>
      <template v-if="!guideHidden">
        <router-link class="dh-btn dh-btn--ghost dh-btn--sm" to="/tokens">配置 AI</router-link>
        <router-link class="dh-btn dh-btn--ghost dh-btn--sm" to="/guide">新手指南</router-link>
        <button class="dh-btn dh-btn--ghost dh-btn--sm" title="收起新手引导" aria-label="收起新手引导" @click="hideGuide"><X :size="14" /></button>
      </template>
    </nav>

    <UiDialog :open="renameOpen" title="修改需求信息" @update:open="renameOpen = $event">
      <form class="flex flex-col gap-4" @submit.prevent="confirmRename">
        <label>需求编号<input v-model="renameForm.key" class="dh-input mono mt-1" required /></label>
        <label>需求名称<input v-model="renameForm.title" class="dh-input mt-1" required autofocus /></label>
        <div class="flex justify-end gap-2">
          <button type="button" class="dh-btn" @click="renameOpen = false">取消</button>
          <button type="submit" class="dh-btn dh-btn--primary" :disabled="renaming || !renameForm.key.trim() || !renameForm.title.trim()">
            {{ renaming ? '保存中…' : '保存修改' }}
          </button>
        </div>
      </form>
    </UiDialog>
    <UiDialog :open="!!deleteTarget" title="确认删除需求" @update:open="deleteTarget = null">
      <p>确定要删除需求「<strong>{{ deleteTarget?.key }} · {{ deleteTarget?.title }}</strong>」及其关联的澄清条目、规格文档与实施计划吗？此操作不可恢复。</p>
      <div class="flex justify-end gap-2">
        <button class="dh-btn" @click="deleteTarget = null">取消</button>
        <button class="dh-btn dh-btn--danger" :disabled="deleting" @click="confirmDelete">{{ deleting ? '删除中…' : '确认删除' }}</button>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { ArrowRight, BookOpen, Ellipsis, GitBranch, Plus, Search, X } from 'lucide-vue-next';
import { devhubApi, STAGES, type ReqSummary } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import { usePerspectiveStore } from '@/stores/perspective';
import { moduleLabels, perspectiveTarget, prioritizeRequirements, profiles, type ReqRoute } from '@/perspectives';
import PerspectiveOnboarding from '@/components/PerspectiveOnboarding.vue';
import { readSetting, writeSetting } from '@/settings';
import UiDialog from '@/components/ui/UiDialog.vue';

const app = useAppStore();
const perspective = usePerspectiveStore();
const profile = computed(() => perspective.profile);
const reqShortcuts = computed(() => profile.value.shortcuts.filter((key): key is ReqRoute => key !== 'req-new' && key.startsWith('req-')));
// Keep an explicitly selected set of stages even when another perspective is recommended.
const focus = ref<{label:string;stages:readonly (typeof STAGES)[number]['key'][]}|null>(null);
const focusStages = computed(() => focus.value?.stages ?? profile.value.stages);
const focusTitle = computed(() => focusStages.value.map(key => stageLabels.get(key)).join('、'));
const focusCodes = computed(() => focusStages.value.map(key => key.split('_')[0].toUpperCase()).join('、'));
const query = ref('');
const stage = ref('');
const pendingOnly = ref(false);
const allWorkspaces = ref(false);
const expanded = ref('');
const workspaceNames = computed(() => new Map(app.workspaces.map(w => [w.id, w.name])));
const workspaceName = computed(() => allWorkspaces.value ? '所有工作区' : workspaceNames.value.get(app.activeWorkspaceId));
const scopedReqs = computed(() => allWorkspaces.value ? app.reqs : app.reqs.filter(r => r.workspace_id === app.activeWorkspaceId));
const pendingCount = computed(() => scopedReqs.value.reduce((count, r) => count + Number(r.residual_count > 0), 0));
const stageCounts = computed(() => {
  const counts = new Map<string, number>();
  for (const r of scopedReqs.value) counts.set(r.current_stage, (counts.get(r.current_stage) || 0) + 1);
  return counts;
});
const matches = computed(() => {
  const q = query.value.trim().toLowerCase();
  const stages: readonly string[] | null = focus.value ? focusStages.value : null;
  if (!q && !pendingOnly.value && !stage.value && !stages) return scopedReqs.value;
  return scopedReqs.value.filter(r => (!stage.value || r.current_stage === stage.value)
    && (!stages || stages.includes(r.current_stage))
    && (!pendingOnly.value || r.residual_count > 0)
    && (!q || `${r.key} ${r.title}`.toLowerCase().includes(q)));
});
const filteredReqs = computed(() => prioritizeRequirements(matches.value, perspective.ordered));
function clearFilters() {
  query.value = '';
  stage.value = '';
  pendingOnly.value = false;
  focus.value = null;
}
watch(() => app.activeWorkspaceId, () => {
  allWorkspaces.value = false;
  expanded.value = '';
  clearFilters();
});

const guideHidden = ref(readSetting('devhub_home_guide_hidden') === '1');
function hideGuide() {
  guideHidden.value = true;
  writeSetting('devhub_home_guide_hidden', '1');
}
const stageLabels = new Map<string, string>(STAGES.map(s => [s.key, s.label]));
const stageActions: Record<string, { name: ReqRoute; label: string }> = {
  s1_clarify: { name: 'req-clarify', label: '进入澄清' },
  s2_freeze: { name: 'req-artifacts', label: '查看规格' },
  s3_design: { name: 'req-artifacts', label: '查看规格' },
  s4_plan: { name: 'req-plan', label: '查看计划' },
  s5_impl_be: { name: 'req-workitems', label: '查看任务' },
  s6_impl_fe: { name: 'req-workitems', label: '查看任务' },
  s7_test: { name: 'req-workitems', label: '查看任务' },
  s8_accept: { name: 'req-drift', label: '查看验收' },
};
const statusLabels: Record<string, string> = {
  clarifying: '澄清中', confirmed: '已确认', implementing: '开发中', testing: '测试中',
  frozen: '已冻结', reopened: '已重开', accepted: '已验收', in_progress: '进行中', draft: '草稿',
};
const dateFormat = new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false });
function updatedTime(value: string) {
  const time = Date.parse(value);
  return Number.isFinite(time) ? dateFormat.format(time) : '—';
}
const REASON_LABELS: Record<string, string> = {
  prd_changed: '原文变化', skill_upgraded: '规则升级', skill_changed: '规则升级',
  code_drift: '代码依据变化', code_changed: '代码依据变化', code_drifted: '代码依据变化',
  no_baseline: '无历史基线', no_history: '无历史基线',
};
function reauditTooltip(r: ReqSummary) {
  const reasons = (r.reaudit_reasons || []).map(x => REASON_LABELS[x] || x).filter(Boolean);
  return `${r.reaudit_hint}${reasons.length ? `：${reasons.join('、')}` : ''}（点击前往复审差异）`;
}

const renameOpen = ref(false);
const renaming = ref(false);
const renameForm = reactive({ id: '', key: '', title: '' });
const deleting = ref(false);
const deleteTarget = ref<ReqSummary | null>(null);
function renameReq({ id, key, title }: ReqSummary) {
  Object.assign(renameForm, { id, key, title });
  renameOpen.value = true;
}
async function confirmRename() {
  if (renaming.value || !renameForm.key.trim() || !renameForm.title.trim()) return;
  renaming.value = true;
  try {
    await devhubApi.updateReq(renameForm.id, { key: renameForm.key.trim(), title: renameForm.title.trim() });
    renameOpen.value = false;
    app.notify('需求信息已更新');
    await app.refreshReqs();
  } catch (e: any) {
    app.notify(e?.message || '更新失败', 'danger');
  } finally { renaming.value = false; }
}
async function confirmDelete() {
  if (deleting.value || !deleteTarget.value) return;
  deleting.value = true;
  try {
    const target = deleteTarget.value;
    await devhubApi.deleteReq(target.id);
    deleteTarget.value = null;
    app.notify(`已删除需求 ${target.key}`);
    await app.refreshReqs();
  } catch (e: any) {
    app.notify(e?.message || '删除失败', 'danger');
  } finally { deleting.value = false; }
}
</script>

<style scoped>
.home { container-type: inline-size; width: 100%; max-width: 1280px; margin-inline: auto; padding: var(--page-pad); overflow-wrap: anywhere; }
.page-head, .filters, .actions, .meta, .extra, .shortcuts, .scope, .switches { display: flex; align-items: center; gap: 8px; }
.page-head { gap: 12px; margin-bottom: 24px; }
.overview, .intro, .distribution, .req-shortcuts { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; }
.overview { margin-bottom: 16px; color: var(--ink-2); font-size: 13px; }
.intro { margin-right: auto; }
.intro strong { color: var(--accent); }
.landing { color: var(--ink-3); }
.distribution { width: 100%; margin-top: 4px; padding-top: 10px; border-top: 1px solid var(--rule); justify-content: space-between; }
.distribution b { color: var(--ink); }
.req-shortcuts { margin-left: -8px; gap: 0; }
.req-shortcuts a { padding-inline: 7px; color: var(--accent); }
.workspace, .meta, .updated, .list-head { color: var(--ink-3); font-size: 12px; }
h1, h2 { margin: 0; color: var(--ink); font-size: 24px; font-weight: 600; }
h2 { font-size: 18px; }
.search { position: relative; width: min(36%, 320px); flex-shrink: 0; }
.page-head > :first-child { margin-right: auto; }
.search svg { position: absolute; top: 50%; left: 12px; transform: translateY(-50%); color: var(--ink-3); }
.search input { padding-left: 36px; }
.filters, .meta, .extra, .shortcuts { flex-wrap: wrap; }
.filters { margin-bottom: 12px; }
.switches { margin-right: auto; gap: 4px; }
.filters [aria-pressed="true"] { background: var(--accent-soft); color: var(--accent); font-weight: 600; }
.focus-filter { height: auto; min-height: var(--control-height); max-width: 100%; white-space: normal; }
.filters select { width: auto; max-width: 100%; }
.scope { min-height: var(--control-height); padding-inline: 8px; font-size: 13px; cursor: pointer; color: var(--ink-2); }
.scope input { accent-color: var(--accent); }
.list { background: var(--surface-0); border: 1px solid var(--rule); border-radius: 10px; overflow: clip; }
.layout { display: grid; grid-template-columns: minmax(0, 1fr) 112px 80px 144px 148px; align-items: center; gap: 12px; padding-inline: var(--card-pad); }
.list-head { background: var(--surface-1); min-height: var(--control-height); font-weight: 500; }
.list-head :last-child { text-align: right; padding-right: 8px; }
.item { border-top: 1px solid var(--rule); }
.item:hover { background: var(--surface-1); }
.row { min-height: var(--row-height); padding-block: calc(var(--row-height) / 4); }
.title { display: block; font-weight: 600; color: var(--ink); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.title:hover, .next { color: var(--accent); }
.meta { margin-top: 4px; gap: 4px 8px; }
.meta a:hover { text-decoration: underline; }
.stage { justify-self: start; height: auto; min-height: 22px; white-space: normal; }
.status { color: var(--ink-2); font-size: 13px; }
.actions, .extra { justify-content: flex-end; gap: 4px; }
.more { min-width: var(--control-height); padding: 0; }
.extra { padding: 0 var(--card-pad) 12px; gap: 8px; }
.shortcuts { margin-top: 16px; gap: 4px; }
.state { display: flex; flex-direction: column; align-items: center; text-align: center; padding: 48px 16px; gap: 12px; color: var(--ink-3); }
.state p { margin: 0 0 4px; }
@container (max-width: 830px) {
  .list-head { display: none; }
  .item:first-of-type { border: 0; }
  .row { display: flex; flex-wrap: wrap; gap: 8px; }
  .row > :first-child { width: 100%; }
  .actions { margin-left: auto; }
  .title { white-space: normal; }
}
@container (max-width: 590px) {
  .page-head { flex-wrap: wrap; margin-bottom: 16px; }
  .page-head > :first-child { max-width: calc(100% - 132px); }
  .search { order: 1; width: 100%; }
  .filters, .switches { gap: 4px; }
  .switches { width: 100%; }
  .switches button { padding-inline: 8px; }
  .actions { width: 100%; }
  .scope { min-height: 44px; }
  .shortcuts { gap: 0; }
}
</style>
