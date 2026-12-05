<template>
  <div class="max-w-[1200px] w-full mx-auto px-6 py-6 flex flex-col gap-6">
    <!-- Hero Header -->
    <div
      class="flex items-center justify-between flex-wrap gap-3 pb-4"
      style="border-bottom: 1px solid var(--rule)"
    >
      <div>
        <h1 class="m-0 text-[20px] font-semibold tracking-tight">我的待办与需求总览</h1>
        <p class="mt-1 mb-0 text-[13px]" style="color: var(--ink-3)">
          选择一个中大型需求进入专属 8 阶段协同工作台；零 AI 依赖完整可用，接入 MCP 倍速提效。
        </p>
      </div>
      <div class="flex items-center gap-2">
        <router-link to="/workspace" class="dh-btn">
          <GitBranch :size="14" />
          <span>配置仓库</span>
        </router-link>
        <button type="button" class="dh-btn dh-btn--primary" @click="createOpen = true">
          <Plus :size="14" />
          <span>新建需求</span>
        </button>
      </div>
    </div>

    <!-- KPI Strip -->
    <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
      <div class="dh-card flex flex-col gap-1">
        <span class="text-[11px] font-semibold uppercase tracking-wider" style="color: var(--ink-3)">
          全部需求
        </span>
        <span class="mono text-[24px] font-semibold">{{ app.reqs.length }}</span>
      </div>
      <div class="dh-card flex flex-col gap-1">
        <span class="text-[11px] font-semibold uppercase tracking-wider" style="color: var(--ink-3)">
          澄清中 (S1)
        </span>
        <span class="mono text-[24px] font-semibold">{{ clarifyingCount }}</span>
      </div>
      <div class="dh-card flex flex-col gap-1">
        <span class="text-[11px] font-semibold uppercase tracking-wider" style="color: var(--ink-3)">
          未澄清残余总数
        </span>
        <span class="mono text-[24px] font-semibold" :style="totalResidual > 0 ? 'color: var(--dot-open)' : ''">
          {{ totalResidual }}
        </span>
      </div>
      <div class="dh-card flex flex-col gap-1">
        <span class="text-[11px] font-semibold uppercase tracking-wider" style="color: var(--ink-3)">
          工作区数
        </span>
        <span class="mono text-[24px] font-semibold">{{ app.workspaces.length }}</span>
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
    <div v-if="!filteredReqs.length" class="dh-card text-center py-14">
      <div class="mono text-[28px] font-semibold mb-1" style="color: var(--ink-4)">0</div>
      <p class="m-0 text-[14px] font-medium">暂无匹配的需求</p>
      <p class="mt-1 mb-4 text-[13px]" style="color: var(--ink-3)">
        先创建一个工作区与需求，即可开始澄清、代码接地与 8 阶段协同。
      </p>
      <button type="button" class="dh-btn dh-btn--primary" @click="createOpen = true">
        <Plus :size="14" />
        <span>新建第一个需求</span>
      </button>
    </div>

    <div v-else class="grid grid-cols-1 md:grid-cols-2 gap-3.5">
      <div
        v-for="r in filteredReqs"
        :key="r.id"
        class="dh-card flex flex-col gap-3 cursor-pointer transition-colors hover:border-[var(--rule-strong)]"
        @click="router.push(`/reqs/${r.id}/clarify`)"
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

        <div class="flex items-center justify-between text-[12px]" style="color: var(--ink-3)">
          <div class="flex items-center gap-2">
            <span v-if="r.residual_count > 0" class="dh-tag dh-tag--open">
              <span class="dh-tag__dot" />{{ r.residual_count }} 条待澄清
            </span>
            <span v-else class="dh-tag dh-tag--clarified">
              <span class="dh-tag__dot" />澄清清空
            </span>
          </div>
          <div class="flex items-center gap-1.5" @click.stop>
            <router-link :to="`/reqs/${r.id}/clarify`" class="dh-btn dh-btn--ghost dh-btn--sm">澄清</router-link>
            <router-link :to="`/reqs/${r.id}/artifacts`" class="dh-btn dh-btn--ghost dh-btn--sm">产物</router-link>
            <router-link :to="`/reqs/${r.id}/plan`" class="dh-btn dh-btn--ghost dh-btn--sm">计划</router-link>
            <router-link :to="`/reqs/${r.id}/workitems`" class="dh-btn dh-btn--ghost dh-btn--sm">看板</router-link>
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
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { AlertCircle, ArrowRight, GitBranch, Plus } from 'lucide-vue-next';
import { devhubApi, STAGES } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';
import MarkdownEditor from '@/components/ui/MarkdownEditor.vue';

const router = useRouter();
const app = useAppStore();

const wsFilter = ref('');
const query = ref('');
const createOpen = ref(false);
const creating = ref(false);
const newReq = reactive({ workspace_id: app.activeWorkspaceId || '', key: '', title: '', prd_md: '' });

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
