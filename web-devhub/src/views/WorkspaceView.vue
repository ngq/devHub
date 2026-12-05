<template>
  <div class="max-w-[1160px] w-full mx-auto px-6 py-6 flex flex-col gap-5">
    <div class="flex items-center justify-between flex-wrap gap-3 pb-3.5" style="border-bottom: 1px solid var(--rule)">
      <div>
        <h1 class="m-0 text-[20px] font-semibold">工作区与 Git 仓库</h1>
        <p class="mt-1 mb-0 text-[13px]" style="color: var(--ink-3)">
          只读挂载代码仓库以支持代码接地、符号级哈希与防漂移检测。
        </p>
      </div>
      <div class="flex items-center gap-2">
        <button type="button" class="dh-btn" @click="wsOpen = true">+ 新建工作区</button>
        <button type="button" class="dh-btn dh-btn--primary" @click="repoOpen = true">+ 登记 Git 仓库</button>
      </div>
    </div>

    <div class="dh-card flex flex-col gap-2.5">
      <span class="text-[12px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
        工作区 ({{ app.workspaces.length }})
      </span>
      <div class="flex flex-wrap gap-2">
        <button
          v-for="w in app.workspaces"
          :key="w.id"
          type="button"
          class="dh-btn dh-btn--sm"
          :class="app.activeWorkspaceId === w.id ? 'dh-btn--primary' : ''"
          @click="selectWs(w.id)"
        >
          <span>{{ w.name }}</span>
          <span class="mono text-[11px] opacity-75">{{ w.id }}</span>
        </button>
        <span v-if="!app.workspaces.length" class="text-[13px]" style="color: var(--ink-3)">
          尚无工作区，请先创建。
        </span>
      </div>
    </div>

    <div class="dh-card flex flex-col gap-3">
      <span class="text-[12px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
        已登记仓库 ({{ repos.length }})
      </span>
      <div v-if="!repos.length" class="text-[13px]" style="color: var(--ink-3)">当前工作区暂无登记仓库。</div>
      <div
        v-for="r in repos"
        :key="r.id"
        class="p-3 border flex items-center justify-between flex-wrap gap-2"
        style="border-color: var(--rule); border-radius: var(--radius)"
      >
        <div>
          <div class="font-medium text-[14px]">
            {{ r.name }} <span class="mono text-[11px]" style="color: var(--ink-3)">({{ r.id }})</span>
          </div>
          <div class="mono text-[12px] mt-0.5" style="color: var(--ink-3)">{{ r.local_path }}</div>
        </div>
        <div class="flex items-center gap-1.5">
          <span class="dh-tag mono">{{ r.default_branch }}</span>
          <span class="dh-tag mono">{{ (r.head_commit || '-').slice(0, 8) }}</span>
          <span class="dh-tag">{{ r.probe_mode }}</span>
        </div>
      </div>
    </div>

    <UiDialog :open="wsOpen" title="新建工作区" @update:open="wsOpen = $event">
      <div class="flex flex-col gap-3">
        <input v-model="wsName" class="dh-input" placeholder="如：核心交易研发组" />
        <div class="flex justify-end gap-2">
          <button type="button" class="dh-btn" @click="wsOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" @click="createWs">创建</button>
        </div>
      </div>
    </UiDialog>

    <UiDialog :open="repoOpen" title="登记只读 Git 仓库" @update:open="repoOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">仓库名称</label>
          <input v-model="repoForm.name" class="dh-input" placeholder="order-service" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">服务端本地路径</label>
          <input v-model="repoForm.local_path" class="dh-input mono" placeholder="/srv/repos/devhub" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">默认分支</label>
          <input v-model="repoForm.default_branch" class="dh-input mono" placeholder="main" />
        </div>
        <div class="flex justify-end gap-2">
          <button type="button" class="dh-btn" @click="repoOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" @click="createRepo">登记</button>
        </div>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import { devhubApi, type Repo } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const app = useAppStore();
const repos = ref<Repo[]>([]);
const wsOpen = ref(false);
const wsName = ref('');
const repoOpen = ref(false);
const repoForm = reactive({ name: '', local_path: '', default_branch: 'main' });

async function loadRepos() {
  const res = await devhubApi.listRepos(app.activeWorkspaceId || undefined);
  repos.value = res.items || [];
}

function selectWs(id: string) {
  app.setActiveWorkspace(id);
  loadRepos();
}

async function createWs() {
  if (!wsName.value.trim()) return;
  try {
    const ws = await devhubApi.createWorkspace(wsName.value.trim());
    wsOpen.value = false;
    wsName.value = '';
    await app.bootstrap();
    app.setActiveWorkspace(ws.id);
    app.notify(`已创建工作区 ${ws.name}`);
  } catch (e: any) {
    app.notify(e?.message || '创建失败', 'danger');
  }
}

async function createRepo() {
  if (!app.activeWorkspaceId || !repoForm.name.trim() || !repoForm.local_path.trim()) {
    app.notify('请先选择工作区并填写仓库名与路径', 'danger');
    return;
  }
  try {
    await devhubApi.createRepo({
      workspace_id: app.activeWorkspaceId,
      name: repoForm.name.trim(),
      local_path: repoForm.local_path.trim(),
      default_branch: repoForm.default_branch.trim() || 'main',
    });
    repoOpen.value = false;
    repoForm.name = '';
    repoForm.local_path = '';
    app.notify('已登记仓库');
    await loadRepos();
  } catch (e: any) {
    app.notify(e?.message || '登记失败', 'danger');
  }
}

onMounted(loadRepos);
</script>
