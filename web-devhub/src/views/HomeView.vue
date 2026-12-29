<template>
  <div class="max-w-[1060px] w-full mx-auto px-8 py-8 flex flex-col gap-6">
    <!-- Hero Header -->
    <div class="flex items-end justify-between flex-wrap gap-4">
      <div>
        <h1 class="m-0 text-[24px] font-semibold tracking-tight">需求与待办</h1>
        <p class="mt-1 mb-0 text-[13.5px]" style="color: var(--ink-3)">
          共 <strong class="mono" style="color: var(--ink)">{{ app.reqs.length }}</strong> 个需求 ·
          <strong class="mono" style="color: var(--ink)">{{ clarifyingCount }}</strong> 个澄清中 ·
          <strong class="mono" :style="totalResidual > 0 ? 'color: var(--dot-open)' : 'color: var(--dot-ok)'">{{ totalResidual }}</strong> 条待澄清残余
        </p>
      </div>
      <div class="flex items-center gap-2">
        <router-link to="/guide" class="dh-btn">
          <BookOpen :size="14" />
          <span>使用文档</span>
        </router-link>
        <router-link to="/workspace" class="dh-btn">
          <GitBranch :size="14" />
          <span>配置仓库</span>
        </router-link>
        <router-link to="/reqs/new" class="dh-btn dh-btn--primary">
          <Plus :size="14" />
          <span>新建需求</span>
        </router-link>
      </div>
    </div>

    <!-- Collapsible Quick Start Guide Strip on Home -->
    <div v-if="!guideHidden" class="dh-card dh-card--muted p-4 flex flex-col gap-3">
      <div class="flex items-center justify-between flex-wrap gap-2">
        <div class="flex items-center gap-2">
          <span class="dh-tag dh-tag--accent">新手引导</span>
          <span class="text-[13.5px] font-semibold">4 步跑通中大型需求协同（支持 IDE MCP 与 Web AI 实时读源码）</span>
        </div>
        <div class="flex items-center gap-2">
          <router-link to="/guide" class="dh-btn dh-btn--ghost dh-btn--sm" style="color: var(--accent)">
            <span>查看完整使用文档</span>
            <ArrowRight :size="13" />
          </router-link>
          <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" @click="hideGuide">收起</button>
        </div>
      </div>
      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2.5">
        <router-link to="/workspace" class="dh-card dh-card--interactive p-3 flex flex-col gap-1">
          <span class="mono text-[10.5px] font-semibold" style="color: var(--accent)">01 · 仓库接地</span>
          <span class="text-[13px] font-medium">登记 Git 只读镜像</span>
          <span class="text-[11.5px]" style="color: var(--ink-3)">填远程地址自动拉取全部分支</span>
        </router-link>
        <router-link to="/reqs/new" class="dh-card dh-card--interactive p-3 flex flex-col gap-1">
          <span class="mono text-[10.5px] font-semibold" style="color: var(--accent)">02 · 编写 PRD</span>
          <span class="text-[13px] font-medium">全屏智能文档建需求</span>
          <span class="text-[11.5px]" style="color: var(--ink-3)">支持 PRD 模板与 .md 导入</span>
        </router-link>
        <router-link to="/tokens" class="dh-card dh-card--interactive p-3 flex flex-col gap-1">
          <span class="mono text-[10.5px] font-semibold" style="color: var(--accent)">03 · AI 生成澄清</span>
          <span class="text-[13px] font-medium">配置方式 A 或方式 B</span>
          <span class="text-[11.5px]" style="color: var(--ink-3)">IDE MCP 或 Web 实时 SSE 审阅</span>
        </router-link>
        <router-link to="/guide" class="dh-card dh-card--interactive p-3 flex flex-col gap-1">
          <span class="mono text-[10.5px] font-semibold" style="color: var(--accent)">04 · 拍板交付</span>
          <span class="text-[13px] font-medium">澄清 → 契约 → 切片看板</span>
          <span class="text-[11.5px]" style="color: var(--ink-3)">8 阶段门禁驱动与代码防漂移</span>
        </router-link>
      </div>
    </div>

    <!-- Pending Attention Banner -->
    <div v-if="pendingReqs.length" class="dh-card dh-card--muted flex flex-col gap-2.5">
      <div class="flex items-center justify-between">
        <span class="text-[12px] font-semibold flex items-center gap-1.5">
          <AlertCircle :size="14" style="color: var(--dot-open)" />
          <span>需优先关注（有未澄清残余）</span>
        </span>
        <span class="mono text-[11px]" style="color: var(--ink-3)">{{ pendingReqs.length }} 个需求</span>
      </div>
      <div class="flex flex-wrap gap-2">
        <router-link
          v-for="r in pendingReqs"
          :key="r.id"
          :to="`/reqs/${r.id}/clarify`"
          class="dh-btn dh-btn--sm"
        >
          <span class="mono font-semibold">{{ r.key }}</span>
          <span>{{ r.title }}</span>
          <span class="dh-tag dh-tag--open">
            <span class="dh-tag__dot" />{{ r.residual_count }} 待澄清
          </span>
        </router-link>
      </div>
    </div>

    <!-- Workspace Filter + Search -->
    <div class="flex items-center justify-between flex-wrap gap-2">
      <div class="flex items-center flex-wrap gap-1.5">
        <button
          type="button"
          class="dh-btn dh-btn--sm"
          :class="wsFilter === '' ? 'dh-btn--primary' : ''"
          @click="wsFilter = ''"
        >
          全部工作区
        </button>
        <button
          v-for="w in app.workspaces"
          :key="w.id"
          type="button"
          class="dh-btn dh-btn--sm"
          :class="wsFilter === w.id ? 'dh-btn--primary' : ''"
          @click="wsFilter = w.id"
        >
          {{ w.name }}
        </button>
      </div>
      <input
        v-model="query"
        class="dh-input max-w-[260px] h-8"
        type="search"
        placeholder="搜索需求编号或标题…"
      />
    </div>

    <!-- Requirement Cards Grid -->
    <div v-if="!filteredReqs.length" class="dh-card text-center py-16 flex flex-col items-center">
      <div
        class="w-12 h-12 rounded-2xl flex items-center justify-center mb-3"
        style="background: var(--accent-soft); color: var(--accent)"
      >
        <Plus :size="22" />
      </div>
      <p class="m-0 text-[15px] font-semibold">还没有需求，开始创建一个吧</p>
      <p class="mt-1.5 mb-5 text-[13px] max-w-[360px]" style="color: var(--ink-3)">
        支持全屏智能文档编写 PRD、多角色澄清拍板、代码防漂移与 8 阶段门禁交付。
      </p>
      <router-link to="/reqs/new" class="dh-btn dh-btn--primary">
        <Plus :size="14" />
        <span>新建第一个需求</span>
      </router-link>
    </div>

    <div v-else class="grid grid-cols-1 md:grid-cols-2 gap-4">
      <div
        v-for="r in filteredReqs"
        :key="r.id"
        class="dh-card dh-card--interactive flex flex-col gap-3.5 cursor-pointer"
        @click="router.push(`/reqs/${r.id}/prd`)"
      >
        <div class="flex items-start justify-between gap-2">
          <div class="min-w-0">
            <div class="flex items-center gap-1.5 mb-1">
              <span class="mono text-[12px] font-semibold" style="color: var(--accent)">{{ r.key }}</span>
              <span class="dh-tag mono">{{ r.version || 'v0.1' }}</span>
              <span class="dh-tag dh-tag--accent">{{ stageLabel(r.current_stage) }}</span>
            </div>
            <h3 class="m-0 text-[15px] font-semibold leading-snug">{{ r.title }}</h3>
          </div>
          <ArrowRight :size="16" class="shrink-0 mt-1" style="color: var(--ink-4)" />
        </div>

        <!-- Mini 8-stage progress bar -->
        <div class="grid grid-cols-8 gap-1">
          <div
            v-for="(s, idx) in STAGES"
            :key="s.key"
            class="h-1.5 rounded-full"
            :title="s.label"
            :style="{
              background:
                idx < stageIdx(r.current_stage)
                  ? 'var(--dot-ok)'
                  : idx === stageIdx(r.current_stage)
                    ? 'var(--accent)'
                    : 'var(--surface-2)',
            }"
          />
        </div>

        <div class="flex items-center justify-between flex-wrap gap-2 text-[12px]" style="color: var(--ink-3)">
          <div class="flex items-center flex-wrap gap-1.5">
            <span v-if="r.residual_count > 0" class="dh-tag dh-tag--open">
              <span class="dh-tag__dot" />{{ r.residual_count }} 条待澄清
            </span>
            <span v-else class="dh-tag dh-tag--clarified">
              <span class="dh-tag__dot" />澄清清空
            </span>
            <router-link
              v-if="r.reaudit_hint"
              :to="`/reqs/${r.id}/clarify?tab=reaudit`"
              class="dh-tag transition-opacity hover:opacity-85"
              :class="r.reaudit_hint === '建议复审' ? 'dh-tag--open' : ''"
              :style="
                r.reaudit_hint === '建议复审'
                  ? undefined
                  : { background: 'var(--surface-2)', color: 'var(--ink-3)', borderColor: 'transparent' }
              "
              :title="reauditTooltip(r)"
              @click.stop
            >
              <span class="dh-tag__dot" />{{ r.reaudit_hint }}
            </router-link>
          </div>
          <div class="flex items-center gap-1" @click.stop>
            <router-link :to="`/reqs/${r.id}/clarify`" class="dh-btn dh-btn--ghost dh-btn--sm">澄清</router-link>
            <router-link :to="`/reqs/${r.id}/artifacts`" class="dh-btn dh-btn--ghost dh-btn--sm">规格</router-link>
            <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" @click="renameReq(r)">改名</button>
            <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm dh-btn--danger" @click="removeReq(r)">删除</button>
          </div>
        </div>
      </div>
    </div>

    <!-- Create Requirement Dialog (with Markdown Editor + Live Preview) -->
    <UiDialog :open="createOpen" title="新建中大型需求" wide @update:open="createOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="grid grid-cols-1 md:grid-cols-3 gap-2.5">
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">所属工作区</label>
            <select v-model="newReq.workspace_id" class="dh-select">
              <option v-for="w in app.workspaces" :key="w.id" :value="w.id">{{ w.name }}</option>
            </select>
            <span v-if="!app.workspaces.length" class="text-[12px]" style="color: var(--ink-3)">
              暂无工作区，请先前往
              <router-link to="/workspace" class="underline">工作区与仓库</router-link>
              创建。
            </span>
          </div>
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">需求编号 (key)</label>
            <input v-model="newReq.key" class="dh-input mono" placeholder="如 REQ-001" />
          </div>
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">需求标题</label>
            <input v-model="newReq.title" class="dh-input" placeholder="如：多租户订单结算重构" />
          </div>
        </div>

        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">
            需求文档正文（Markdown 实时渲染 · 将自动保存为 req_spec #raw_prd）
          </label>
          <MarkdownEditor
            v-model="newReq.prd_md"
            show-template
            :min-height="260"
            placeholder="可直接粘贴 PRD、点击右上角「插入 PRD 模板」或「导入 .md」文件…"
          />
        </div>

        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="createOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" :disabled="creating" @click="handleCreate">
            {{ creating ? '创建中…' : '创建并进入工作台' }}
          </button>
        </div>
      </div>
    </UiDialog>

    <!-- Rename Requirement Dialog -->
    <UiDialog :open="renameOpen" title="修改需求信息" @update:open="renameOpen = $event">
      <form class="flex flex-col gap-3.5" @submit.prevent="confirmRename">
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">需求编号 (key)</label>
          <input v-model="renameForm.key" class="dh-input mono" placeholder="如 REQ-001" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">需求名称</label>
          <input v-model="renameForm.title" class="dh-input" placeholder="输入清晰的需求标题" autofocus />
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="renameOpen = false">取消</button>
          <button type="submit" class="dh-btn dh-btn--primary" :disabled="renaming || !renameForm.title.trim()">
            {{ renaming ? '保存中…' : '保存修改' }}
          </button>
        </div>
      </form>
    </UiDialog>

    <!-- Delete Requirement Confirm Dialog -->
    <UiDialog :open="deleteOpen" title="确认删除需求" @update:open="deleteOpen = $event">
      <div class="flex flex-col gap-3.5">
        <p class="m-0 text-[13px] leading-relaxed" style="color: var(--ink-2)">
          确定要删除需求
          <strong style="color: var(--ink)">「{{ deleteTarget?.key }} · {{ deleteTarget?.title }}」</strong>
          及其关联的澄清条目、规格文档与实施计划吗？此操作不可恢复。
        </p>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="deleteOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--danger" :disabled="deleting" @click="confirmDelete">
            {{ deleting ? '删除中…' : '确认删除' }}
          </button>
        </div>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { AlertCircle, ArrowRight, BookOpen, GitBranch, Plus } from 'lucide-vue-next';
import { devhubApi, STAGES, type ReqSummary } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';
import MarkdownEditor from '@/components/ui/MarkdownEditor.vue';

const router = useRouter();
const app = useAppStore();

const wsFilter = ref('');
const query = ref('');
const guideHidden = ref(localStorage.getItem('devhub_home_guide_hidden') === '1');
function hideGuide() {
  guideHidden.value = true;
  localStorage.setItem('devhub_home_guide_hidden', '1');
}
const createOpen = ref(false);
const creating = ref(false);
const newReq = reactive({ workspace_id: app.activeWorkspaceId || '', key: '', title: '', prd_md: '' });

const renameOpen = ref(false);
const renaming = ref(false);
const renameForm = reactive({ id: '', key: '', title: '' });

const deleteOpen = ref(false);
const deleting = ref(false);
const deleteTarget = ref<{ id: string; key: string; title: string } | null>(null);

watch(
  () => app.workspaces,
  (list) => {
    if (!newReq.workspace_id && list.length) newReq.workspace_id = list[0].id;
  },
  { immediate: true },
);

const clarifyingCount = computed(() => app.reqs.filter((r) => r.current_stage === 's1_clarify').length);
const totalResidual = computed(() => app.reqs.reduce((sum, r) => sum + (r.residual_count || 0), 0));
const pendingReqs = computed(() => app.reqs.filter((r) => (r.residual_count || 0) > 0));

const filteredReqs = computed(() =>
  app.reqs.filter((r) => {
    if (wsFilter.value && r.workspace_id !== wsFilter.value) return false;
    if (query.value.trim()) {
      const q = query.value.trim().toLowerCase();
      return `${r.key} ${r.title}`.toLowerCase().includes(q);
    }
    return true;
  }),
);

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

function renameReq(r: { id: string; key: string; title: string }) {
  renameForm.id = r.id;
  renameForm.key = r.key;
  renameForm.title = r.title;
  renameOpen.value = true;
}

async function confirmRename() {
  if (!renameForm.id || !renameForm.title.trim()) return;
  renaming.value = true;
  try {
    await devhubApi.updateReq(renameForm.id, {
      key: renameForm.key.trim(),
      title: renameForm.title.trim(),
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

function removeReq(r: { id: string; key: string; title: string }) {
  deleteTarget.value = r;
  deleteOpen.value = true;
}

async function confirmDelete() {
  if (!deleteTarget.value) return;
  deleting.value = true;
  try {
    const target = deleteTarget.value;
    await devhubApi.deleteReq(target.id);
    deleteOpen.value = false;
    deleteTarget.value = null;
    app.notify(`已删除需求 ${target.key}`);
    await app.refreshReqs();
  } catch (e: any) {
    app.notify(e?.message || '删除失败', 'danger');
  } finally {
    deleting.value = false;
  }
}

async function handleCreate() {
  if (!newReq.workspace_id || !newReq.key.trim() || !newReq.title.trim()) {
    app.notify('请完整填写工作区、编号和标题', 'danger');
    return;
  }
  creating.value = true;
  try {
    const created = await devhubApi.createReq({
      workspace_id: newReq.workspace_id,
      key: newReq.key.trim(),
      title: newReq.title.trim(),
    });
    if (newReq.prd_md.trim()) {
      const spec = await devhubApi.ensureReqSpec(created.id);
      await devhubApi.applyBlocks(spec.id, [
        {
          anchor: 'raw_prd',
          content_md: newReq.prd_md,
          origin: 'human',
          expect_rev: 0,
        },
      ]);
    }
    createOpen.value = false;
    newReq.key = '';
    newReq.title = '';
    newReq.prd_md = '';
    await app.refreshReqs();
    app.notify(`已创建需求 ${created.key}`);
    router.push(`/reqs/${created.id}/clarify`);
  } catch (e: any) {
    app.notify(e?.message || '创建失败', 'danger');
  } finally {
    creating.value = false;
  }
}
</script>
