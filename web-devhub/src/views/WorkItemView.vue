<template>
  <div class="max-w-[1320px] w-full mx-auto px-8 py-8 flex flex-col gap-5">
    <div class="flex items-end justify-between flex-wrap gap-3 pb-3.5" style="border-bottom: 1px solid var(--rule)">
      <div>
        <h2 class="m-0 text-[20px] font-semibold tracking-tight">研发工位看板（s5–s8）</h2>
        <p class="mt-1 mb-0 text-[13px]" style="color: var(--ink-3)">
          认领垂直切片工位、绑定 Git Commit SHA 与 AC 验收编号，提交后自动生成实施回执块。
        </p>
      </div>
      <div class="flex items-center gap-2">
        <button type="button" class="dh-btn dh-btn--sm" :disabled="syncing" @click="syncFromPlan">
          <RefreshCw :size="13" :class="{ 'animate-spin': syncing }" />
          <span>{{ syncing ? '同步中…' : '从实施切片同步工位' }}</span>
        </button>
        <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="createOpen = true">
          <Plus :size="13" />
          <span>新建工位</span>
        </button>
      </div>
    </div>

    <!-- 4-Column Kanban Board -->
    <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-3.5 items-start">
      <div
        v-for="col in columns"
        :key="col.key"
        class="dh-card dh-card--muted p-3 flex flex-col gap-2.5 min-h-[260px]"
      >
        <div class="flex items-center justify-between pb-2" style="border-bottom: 1px solid var(--rule)">
          <span class="text-[12.5px] font-semibold flex items-center gap-1.5">
            <span class="w-2 h-2 rounded-full" :style="{ background: col.dot }" />
            <span>{{ col.label }}</span>
          </span>
          <span class="dh-tag mono">{{ col.items.length }}</span>
        </div>

        <div v-if="!col.items.length" class="text-center py-10 text-[12px]" style="color: var(--ink-4)">
          暂无工位
        </div>

        <div v-for="wi in col.items" :key="wiId(wi)" class="dh-card p-3 flex flex-col gap-2">
          <div class="flex items-center justify-between gap-1">
            <span class="mono text-[11px]" style="color: var(--ink-3)">{{ wiId(wi) }}</span>
            <span class="dh-tag">{{ wi.assignee_role || wi.role || 'be' }}</span>
          </div>
          <div class="text-[13.5px] font-medium leading-snug">
            {{ wi.gate_spec || wi.artifact_title || wi.title || wi.slot_anchor || '未命名工位' }}
          </div>
          <div class="flex items-center flex-wrap gap-1.5 text-[11px] mono" style="color: var(--ink-3)">
            <span v-if="wi.branch" class="dh-tag mono">{{ wi.branch }}</span>
            <span v-if="wi.commit_count > 0" class="dh-tag dh-tag--applied">
              <GitCommitHorizontal :size="12" />{{ wi.commit_count }} commits
            </span>
          </div>
          <div class="flex items-center flex-wrap gap-1 pt-1.5" style="border-top: 1px solid var(--rule)">
            <button
              v-if="col.key === 'pending'"
              type="button"
              class="dh-btn dh-btn--sm"
              @click="doAction('claim', wiId(wi))"
            >
              认领
            </button>
            <button type="button" class="dh-btn dh-btn--sm" @click="openLink(wi)">绑 Commit</button>
            <button
              v-if="col.key !== 'submitted' && col.key !== 'reviewed'"
              type="button"
              class="dh-btn dh-btn--primary dh-btn--sm"
              @click="doAction('submit', wiId(wi))"
            >
              提交回执
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- Create Work Item Dialog -->
    <UiDialog :open="createOpen" title="新建工位" @update:open="createOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">工位锚点 / 标题</label>
          <input v-model="newWi.slot_anchor" class="dh-input" placeholder="如：后端切片 t_01 订单扣款实现" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">负责角色</label>
          <select v-model="newWi.assignee_role" class="dh-select">
            <option value="be">be（后端）</option>
            <option value="fe">fe（前端）</option>
            <option value="qa">qa（测试）</option>
          </select>
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="createOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" @click="createWi">创建</button>
        </div>
      </div>
    </UiDialog>

    <!-- Link Commit Dialog (with Repo Dropdown!) -->
    <UiDialog :open="linkOpen" title="绑定 Git Commit 与 AC 验收项" @update:open="linkOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">目标仓库</label>
          <select v-model="linkForm.repo_id" class="dh-select">
            <option value="">请选择已登记仓库</option>
            <option v-for="r in repos" :key="r.id" :value="r.id">
              {{ r.name }} ({{ r.default_branch }})
            </option>
          </select>
        </div>
        <div class="grid grid-cols-2 gap-2.5">
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">分支名</label>
            <input v-model="linkForm.branch" class="dh-input mono" placeholder="如 dev / feat/order" />
          </div>
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">Commit SHA</label>
            <input v-model="linkForm.commit_sha" class="dh-input mono" placeholder="如 a1b2c3d" />
          </div>
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">覆盖 AC（逗号分隔）</label>
          <input v-model="linkForm.acs" class="dh-input mono" placeholder="ac.1,ac.2" />
        </div>
        <label class="flex items-center gap-2 text-[13px] cursor-pointer">
          <input v-model="linkForm.verify_passed" type="checkbox" />
          <span>本地验证命令（verify_cmd / 单元测试）已全部通过</span>
        </label>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="linkOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" @click="submitLink">绑定 Commit</button>
        </div>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { GitCommitHorizontal, Plus, RefreshCw } from 'lucide-vue-next';
import { devhubApi, type Repo } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const route = useRoute();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));
const items = ref<any[]>([]);
const repos = ref<Repo[]>([]);
const syncing = ref(false);

const createOpen = ref(false);
const newWi = reactive({ slot_anchor: '', assignee_role: 'be' });

const linkOpen = ref(false);
const linkForm = reactive({
  work_item_id: '',
  repo_id: '',
  branch: '',
  commit_sha: '',
  acs: '',
  verify_passed: true,
});

function wiId(wi: any): string {
  return wi.work_item_id || wi.id;
}

function wiState(wi: any): string {
  return wi.state || wi.status || 'pending';
}

const columns = computed(() => [
  {
    key: 'pending',
    label: '待认领',
    dot: 'var(--dot-muted)',
    items: items.value.filter((i) => ['pending', 'open', 'todo'].includes(wiState(i))),
  },
  {
    key: 'claimed',
    label: '开发中',
    dot: 'var(--dot-info)',
    items: items.value.filter((i) => ['claimed', 'in_progress'].includes(wiState(i))),
  },
  {
    key: 'submitted',
    label: '已提交回执',
    dot: 'var(--dot-open)',
    items: items.value.filter((i) => ['submitted', 'in_review'].includes(wiState(i))),
  },
  {
    key: 'reviewed',
    label: '已验收',
    dot: 'var(--dot-ok)',
    items: items.value.filter((i) => ['reviewed', 'done', 'verified'].includes(wiState(i))),
  },
]);

async function load() {
  if (!reqId.value) return;
  const [wRes, rRes] = await Promise.all([
    devhubApi.listWorkItems(reqId.value).catch(() => ({ items: [] })),
    devhubApi.listRepos().catch(() => ({ items: [] })),
  ]);
  items.value = wRes.items || [];
  repos.value = rRes.items || [];
}

async function syncFromPlan() {
  if (!reqId.value) return;
  syncing.value = true;
  try {
    const res = await devhubApi.syncImplTasksToWorkItems(reqId.value);
    app.notify(`已同步 ${res.created_count} 个新工位（跳过 ${res.skipped_count} 个）`);
    await load();
  } catch (e: any) {
    app.notify(e?.message || '同步失败', 'danger');
  } finally {
    syncing.value = false;
  }
}

async function createWi() {
  if (!reqId.value || !newWi.slot_anchor.trim()) return;
  try {
    const reqObj = app.getReqById(reqId.value);
    await devhubApi.workItemAction({
      action: 'create',
      req_id: reqId.value,
      slot_anchor: newWi.slot_anchor.trim(),
      assignee_role: newWi.assignee_role,
      branch: reqObj?.target_branch || undefined,
    });
    createOpen.value = false;
    newWi.slot_anchor = '';
    app.notify('已创建工位');
    await load();
  } catch (e: any) {
    app.notify(e?.message || '创建失败', 'danger');
  }
}

async function doAction(action: string, workItemId: string) {
  try {
    await devhubApi.workItemAction({ action, work_item_id: workItemId });
    app.notify(`已执行 ${action}`);
    await load();
  } catch (e: any) {
    app.notify(e?.message || '操作失败', 'danger');
  }
}

function openLink(wi: any) {
  const reqObj = app.getReqById(reqId.value);
  linkForm.work_item_id = wiId(wi);
  linkForm.repo_id = reqObj?.target_repo_id || repos.value[0]?.id || '';
  linkForm.branch = wi.branch || reqObj?.target_branch || '';
  linkForm.commit_sha = '';
  linkForm.acs = '';
  linkForm.verify_passed = true;
  linkOpen.value = true;
}

async function submitLink() {
  if (!linkForm.repo_id || !linkForm.commit_sha.trim()) {
    app.notify('请选择仓库并填写 Commit SHA', 'danger');
    return;
  }
  try {
    await devhubApi.workItemAction({
      action: 'link_commit',
      work_item_id: linkForm.work_item_id,
      repo_id: linkForm.repo_id,
      branch: linkForm.branch.trim() || undefined,
      commit_sha: linkForm.commit_sha.trim(),
      ac_refs: linkForm.acs
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean),
      verify_passed: linkForm.verify_passed,
    });
    linkOpen.value = false;
    app.notify('已绑定 Commit');
    await load();
  } catch (e: any) {
    app.notify(e?.message || '绑定失败', 'danger');
  }
}

watch(reqId, load);
onMounted(load);
</script>
