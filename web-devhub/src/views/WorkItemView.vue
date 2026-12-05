<template>
  <div class="max-w-[1320px] w-full mx-auto px-6 py-6 flex flex-col gap-5">
    <div class="flex items-center justify-between flex-wrap gap-3 pb-3.5" style="border-bottom: 1px solid var(--rule)">
      <div>
        <h2 class="m-0 text-[18px] font-semibold">研发工位看板（s5–s8）</h2>
        <p class="mt-1 mb-0 text-[13px]" style="color: var(--ink-3)">
          认领垂直切片工位、绑定 Git Commit SHA 与 AC 验收编号，提交后自动生成实施回执块。
        </p>
      </div>
      <button type="button" class="dh-btn dh-btn--primary" @click="createOpen = true">
        <Plus :size="14" />
        <span>新建工位</span>
      </button>
    </div>

    <!-- 4-Column Kanban Board -->
    <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-3.5 items-start">
      <div
        v-for="col in columns"
        :key="col.key"
        class="dh-card dh-card--muted p-3 flex flex-col gap-2.5 min-h-[240px]"
      >
        <div class="flex items-center justify-between pb-2" style="border-bottom: 1px solid var(--rule)">
          <span class="text-[12.5px] font-semibold flex items-center gap-1.5">
            <span class="w-2 h-2 rounded-full" :style="{ background: col.dot }" />
            <span>{{ col.label }}</span>
          </span>
          <span class="dh-tag mono">{{ col.items.length }}</span>
        </div>

        <div v-if="!col.items.length" class="text-center py-8 text-[12px]" style="color: var(--ink-4)">
          暂无工位
        </div>

        <div v-for="wi in col.items" :key="wi.id" class="dh-card p-3 flex flex-col gap-2">
          <div class="flex items-center justify-between gap-1">
            <span class="mono text-[11px]" style="color: var(--ink-3)">{{ wi.id }}</span>
            <span class="dh-tag">{{ wi.role }}</span>
          </div>
          <div class="text-[13.5px] font-medium leading-snug">{{ wi.title }}</div>
          <div v-if="wi.commit_sha" class="mono text-[11px] flex items-center gap-1" style="color: var(--ink-2)">
            <GitCommitHorizontal :size="13" />
            <span>{{ String(wi.commit_sha).slice(0, 10) }}</span>
          </div>
          <div class="flex items-center flex-wrap gap-1 pt-1.5" style="border-top: 1px solid var(--rule)">
            <button
              v-if="col.key === 'open'"
              type="button"
              class="dh-btn dh-btn--sm"
              @click="doAction('claim', wi.id)"
            >
              认领
            </button>
            <button type="button" class="dh-btn dh-btn--sm" @click="openLink(wi.id)">绑 Commit</button>
            <button
              v-if="col.key !== 'submitted' && col.key !== 'done'"
              type="button"
              class="dh-btn dh-btn--primary dh-btn--sm"
              @click="doAction('submit', wi.id)"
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
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">工位标题</label>
          <input v-model="newWi.title" class="dh-input" placeholder="如：后端切片 t_01 订单扣款实现" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">负责角色</label>
          <select v-model="newWi.role" class="dh-select">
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

    <!-- Link Commit Dialog -->
    <UiDialog :open="linkOpen" title="绑定 Git Commit 与 AC 验收项" @update:open="linkOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">仓库 ID</label>
          <input v-model="linkForm.repo_id" class="dh-input mono" placeholder="如 repo_xxx" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">Commit SHA</label>
          <input v-model="linkForm.commit_sha" class="dh-input mono" placeholder="如 a1b2c3d" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">覆盖 AC（逗号分隔）</label>
          <input v-model="linkForm.acs" class="dh-input mono" placeholder="ac.1,ac.2" />
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="linkOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" @click="submitLink">绑定</button>
        </div>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { GitCommitHorizontal, Plus } from 'lucide-vue-next';
import { devhubApi } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const route = useRoute();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));
const items = ref<any[]>([]);

const createOpen = ref(false);
const newWi = reactive({ title: '', role: 'be' });

const linkOpen = ref(false);
const linkForm = reactive({ work_item_id: '', repo_id: '', commit_sha: '', acs: '' });

const columns = computed(() => [
  {
    key: 'open',
    label: '待认领',
    dot: 'var(--dot-muted)',
    items: items.value.filter((i) => !i.status || i.status === 'open' || i.status === 'todo'),
  },
  {
    key: 'in_progress',
    label: '开发中',
    dot: 'var(--dot-info)',
    items: items.value.filter((i) => i.status === 'claimed' || i.status === 'in_progress'),
  },
  {
    key: 'submitted',
    label: '已提交回执',
    dot: 'var(--dot-open)',
    items: items.value.filter((i) => i.status === 'submitted' || i.status === 'in_review'),
  },
  {
    key: 'done',
    label: '已验收',
    dot: 'var(--dot-ok)',
    items: items.value.filter((i) => i.status === 'done' || i.status === 'verified'),
  },
]);

async function load() {
  if (!reqId.value) return;
  const res = await devhubApi.listWorkItems(reqId.value).catch(() => ({ items: [] }));
  items.value = res.items || [];
}

async function createWi() {
  if (!reqId.value || !newWi.title.trim()) return;
  try {
    await devhubApi.workItemAction({
      action: 'create',
      req_id: reqId.value,
      title: newWi.title.trim(),
      role: newWi.role,
    });
    createOpen.value = false;
    newWi.title = '';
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

function openLink(id: string) {
  linkForm.work_item_id = id;
  linkForm.commit_sha = '';
  linkForm.acs = '';
  linkOpen.value = true;
}

async function submitLink() {
  try {
    await devhubApi.workItemAction({
      action: 'link_commit',
      work_item_id: linkForm.work_item_id,
      repo_id: linkForm.repo_id.trim(),
      commit_sha: linkForm.commit_sha.trim(),
      ac_ids: linkForm.acs
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean),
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
