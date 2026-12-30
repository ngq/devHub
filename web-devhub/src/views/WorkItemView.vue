<template>
  <div class="flow-page">
    <header class="flow-heading">
      <div>
        <h2>研发工位看板</h2>
        <p>认领工位，绑定 Git 提交与验收编号（AC），再提交实施回执。</p>
      </div>
      <div class="flow-actions">
        <button type="button" class="dh-btn dh-btn--sm" :disabled="syncing" @click="syncFromPlan">
          <RefreshCw :size="13" :class="{ 'animate-spin': syncing }" />
          <span>{{ syncing ? '同步中…' : '从实施切片同步工位' }}</span>
        </button>
        <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="createOpen = true">
          <Plus :size="13" />
          <span>新建工位</span>
        </button>
      </div>
    </header>
    <div v-if="!loading && !itemError && items.length && filterRoles.length" class="flow-actions" role="group" aria-label="按负责岗位筛选工位">
      <span class="flow-note">负责岗位</span>
      <button
        type="button" class="dh-btn dh-btn--sm" :class="{ 'dh-btn--primary': !roleFilter }"
        :aria-pressed="!roleFilter" @click="roleFilter = ''"
      >全部岗位</button>
      <button
        v-for="role in filterRoles" :key="role.id" type="button" class="dh-btn dh-btn--sm"
        :class="{ 'dh-btn--primary': roleFilter === role.id }" :aria-pressed="roleFilter === role.id"
        @click="roleFilter = role.id"
      >{{ role.name }}（{{ role.id }}）{{ recommendedRoles.has(role.id) ? ' · 推荐' : '' }}</button>
    </div>
    <p v-if="loading" role="status" class="flow-note">正在读取工位与仓库…</p>
    <div v-else-if="itemError" class="dh-alert dh-alert--danger flow-heading" role="alert">
      工位列表读取失败<button class="dh-btn" @click="load">重试</button>
    </div>
    <div v-else-if="!items.length" class="dh-card flow-heading">
      <p>暂无工位。可新建工位，或先在实施计划中拆分切片。</p>
      <RouterLink class="dh-btn" :to="`/reqs/${reqId}/plan`">查看实施计划</RouterLink>
    </div>
    <p v-else-if="!filteredItems.length" class="flow-note" role="status">该岗位暂无工位，请切换到全部岗位。</p>
    <div v-else class="flow-board">
      <div
        v-for="col in columns"
        :key="col.key"
        class="flow-column"
      >
        <h3 class="flex items-center justify-between">
          <span class="text-[12.5px] font-semibold flex items-center gap-1.5">
            <span class="w-2 h-2 rounded-full" :style="{ background: col.dot }" />
            <span>{{ col.label }}</span>
          </span>
          <span class="dh-tag mono">{{ col.items.length }}</span>
        </h3>

        <div v-if="!col.items.length" class="flow-note">
          暂无工位
        </div>

        <div v-for="wi in col.items" :key="wiId(wi)" class="dh-card p-3 flex flex-col gap-2">
          <div class="flex items-center justify-between gap-1">
            <span class="mono text-[12px]" style="color: var(--ink-3)">{{ wiId(wi) }}</span>
            <span class="dh-tag">{{ wiRole(wi) || '未指定角色' }}</span>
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
              :disabled="saving"
              @click="doAction('claim', wiId(wi))"
            >
              认领
            </button>
            <button type="button" class="dh-btn dh-btn--sm" :disabled="saving" @click="openLink(wi)">绑定提交</button>
            <button
              v-if="col.key !== 'submitted' && col.key !== 'reviewed'"
              type="button"
              class="dh-btn dh-btn--primary dh-btn--sm"
              :disabled="saving"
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
          <label for="wi-name" class="text-[12px] font-medium" style="color: var(--ink-2)">工位锚点 / 标题</label>
<input id="wi-name" v-model="newWi.slot_anchor" class="dh-input" placeholder="如：后端切片 t_01 订单扣款实现" />
        </div>
        <div class="flex flex-col gap-1">
          <label for="wi-role" class="text-[12px] font-medium" style="color: var(--ink-2)">负责角色</label>
<select id="wi-role" v-model="newWi.assignee_role" class="dh-select">
            <option v-for="role in workerRoles" :key="role.id" :value="role.id">{{ role.id }}（{{ role.name }}）</option>
          </select>
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="createOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" :disabled="saving || !newWi.slot_anchor.trim()" @click="createWi">创建</button>
        </div>
      </div>
    </UiDialog>

    <!-- Link Commit Dialog (with Repo Dropdown!) -->
    <UiDialog :open="linkOpen" title="绑定 Git Commit 与 AC 验收项" @update:open="linkOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="flex flex-col gap-1">
          <p class="mono wrap-anywhere">工位 · {{ linkForm.work_item_id }}</p>
          <p v-if="repoError" role="alert" class="dh-alert dh-alert--danger">仓库读取失败，请关闭并刷新重试。</p>
          <p v-else-if="!repos.length" class="flow-note">暂无仓库，请先登记目标仓库。</p>
          <label for="wi-repo" class="text-[12px] font-medium" style="color: var(--ink-2)">目标仓库</label>
          <select id="wi-repo" v-model="linkForm.repo_id" class="dh-select">
            <option value="">请选择已登记仓库</option>
            <option v-for="r in repos" :key="r.id" :value="r.id">
              {{ r.name }} ({{ r.default_branch }})
            </option>
          </select>
        </div>
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
          <div class="flex flex-col gap-1">
            <label for="wi-branch" class="text-[12px] font-medium" style="color: var(--ink-2)">分支名</label>
<input id="wi-branch" v-model="linkForm.branch" class="dh-input mono" placeholder="如 dev / feat/order" />
          </div>
          <div class="flex flex-col gap-1">
            <label for="wi-sha" class="text-[12px] font-medium" style="color: var(--ink-2)">Commit SHA</label>
<input id="wi-sha" v-model="linkForm.commit_sha" class="dh-input mono" placeholder="如 a1b2c3d" />
          </div>
        </div>
        <div class="flex flex-col gap-1">
          <label for="wi-ac" class="text-[12px] font-medium" style="color: var(--ink-2)">覆盖 AC（逗号分隔）</label>
<input id="wi-ac" v-model="linkForm.acs" class="dh-input mono" placeholder="ac.1,ac.2" />
        </div>
        <label class="flex items-center gap-2 text-[13px] cursor-pointer">
          <input v-model="linkForm.verify_passed" type="checkbox" />
          <span>本地验证命令（verify_cmd / 单元测试）已全部通过</span>
        </label>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="linkOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" :disabled="saving || !linkForm.repo_id || !linkForm.commit_sha.trim()" @click="submitLink">绑定 Commit</button>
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
import { profiles } from '@/perspectives';
import { usePerspectiveStore } from '@/stores/perspective';
import UiDialog from '@/components/ui/UiDialog.vue';

const route = useRoute();
const app = useAppStore();
const perspective = usePerspectiveStore();
const reqId = computed(() => String(route.params.reqId || ''));
const items = ref<any[]>([]);
const repos = ref<Repo[]>([]);
const syncing = ref(false);
const loading = ref(false);
const itemError = ref(false);
const repoError = ref(false);
const saving = ref(false);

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

function wiRole(wi: { assignee_role?: string; role?: string }) {
  return wi.assignee_role || wi.role;
}

const workerRoles = [
  { id: 'be', name: '后端' },
  { id: 'fe', name: '前端' },
  { id: 'qa', name: '测试' },
] as const;
const roleFilter = ref('');
const recommendedRoles = computed(() => {
  const roles = new Set<string>();
  for (const id of perspective.ordered) {
    const role = profiles[id].worker;
    if (role && items.value.some(wi => wiRole(wi) === role)) roles.add(role);
  }
  return roles;
});
const filterRoles = computed(() => workerRoles.filter(({ id }) => id === roleFilter.value || recommendedRoles.value.has(id)));
const filteredItems = computed(() => roleFilter.value
  ? items.value.filter(wi => wiRole(wi) === roleFilter.value)
  : items.value);

const columns = computed(() => [
  {
    key: 'pending',
    label: '待认领',
    dot: 'var(--dot-muted)',
    items: filteredItems.value.filter((i) => ['pending', 'open', 'todo'].includes(wiState(i))),
  },
  {
    key: 'claimed',
    label: '开发中',
    dot: 'var(--dot-info)',
    items: filteredItems.value.filter((i) => ['claimed', 'in_progress'].includes(wiState(i))),
  },
  {
    key: 'submitted',
    label: '已提交回执',
    dot: 'var(--dot-open)',
    items: filteredItems.value.filter((i) => ['submitted', 'in_review'].includes(wiState(i))),
  },
  {
    key: 'reviewed',
    label: '已验收',
    dot: 'var(--dot-ok)',
    items: filteredItems.value.filter((i) => ['reviewed', 'done', 'verified'].includes(wiState(i))),
  },
]);

async function load() {
  if (!reqId.value) return;
  const id = reqId.value;
  loading.value = true;
  const [wRes, rRes] = await Promise.all([
    devhubApi.listWorkItems(id).catch(() => null),
    devhubApi.listRepos().catch(() => null),
  ]);
  if (id !== reqId.value) return;
  itemError.value = !wRes;
  repoError.value = !rRes;
  items.value = wRes?.items || [];
  repos.value = rRes?.items || [];
  loading.value = false;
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
  saving.value = true;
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
  } finally {
    saving.value = false;
  }
}

async function doAction(action: string, workItemId: string) {
  saving.value = true;
  try {
    await devhubApi.workItemAction({ action, work_item_id: workItemId });
    app.notify(action === 'claim' ? '已认领工位' : '已提交实施回执');
    await load();
  } catch (e: any) {
    app.notify(e?.message || '操作失败', 'danger');
  } finally {
    saving.value = false;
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
  saving.value = true;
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
  } finally {
    saving.value = false;
  }
}

watch(reqId, () => {
  roleFilter.value = '';
  void load();
});
onMounted(load);
</script>

<style scoped src="./flow.css"></style>
