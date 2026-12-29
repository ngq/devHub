<template>
  <div class="max-w-[1160px] w-full mx-auto px-8 py-8 flex flex-col gap-6">
    <div class="flex items-end justify-between flex-wrap gap-3">
      <div>
        <h1 class="m-0 text-[24px] font-semibold tracking-tight">工作区与 Git 只读仓库</h1>
        <p class="mt-1 mb-0 text-[13.5px]" style="color: var(--ink-3)">
          支持远程 HTTPS 只读裸镜像（自动拉取全部分支，免手动挂载）与本地仓库，供方式 A（MCP）与方式 B（Web AI 审阅）共用。
        </p>
      </div>
      <div class="flex items-center gap-2">
        <button type="button" class="dh-btn" @click="wsOpen = true">+ 新建工作区</button>
        <button type="button" class="dh-btn dh-btn--primary" @click="repoOpen = true">+ 登记 Git 仓库</button>
      </div>
    </div>

    <div class="dh-card flex flex-col gap-3">
      <span class="text-[11.5px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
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
      <span class="text-[11.5px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
        已登记仓库 ({{ repos.length }})
      </span>
      <div v-if="!repos.length" class="text-[13px] py-6 text-center" style="color: var(--ink-3)">
        当前工作区暂无登记仓库，点击右上角「+ 登记 Git 仓库」接入 GitHub / GitLab / Gitee 或本地仓库。
      </div>

      <div
        v-for="r in repos"
        :key="r.id"
        class="p-4 border flex flex-col gap-2.5"
        style="border-color: var(--rule); border-radius: var(--radius)"
      >
        <div class="flex items-center justify-between flex-wrap gap-2">
          <div>
            <div class="flex items-center gap-2">
              <span class="font-semibold text-[15px]">{{ r.name }}</span>
              <span class="dh-tag mono">{{ r.default_branch }}</span>
              <span
                class="dh-tag"
                :class="r.sync_status === 'ready' ? 'dh-tag--applied' : r.sync_status === 'error' ? 'dh-tag--blocking' : ''"
              >
                {{ r.sync_status || 'idle' }}
              </span>
              <span v-if="r.has_auth_token" class="dh-tag dh-tag--accent">已配私有 Token</span>
            </div>
            <div class="mono text-[12px] mt-1" style="color: var(--ink-3)">
              {{ r.remote_url || r.local_path }}
              <span v-if="r.head_commit" class="ml-2">HEAD: {{ r.head_commit.slice(0, 8) }}</span>
            </div>
            <div v-if="r.sync_error" class="text-[12px] mt-1" style="color: var(--dot-danger)">
              同步错误：{{ r.sync_error }}
            </div>
          </div>

          <div class="flex items-center gap-1.5">
            <button type="button" class="dh-btn dh-btn--sm" @click="openEditRepo(r)">编辑</button>
            <button type="button" class="dh-btn dh-btn--sm" @click="toggleRefs(r.id)">
              <GitBranch :size="13" />
              <span>{{ expandedRefs[r.id] ? '收起分支' : '查看分支' }}</span>
            </button>
            <button
              type="button"
              class="dh-btn dh-btn--primary dh-btn--sm"
              :disabled="syncingId === r.id"
              @click="syncRepo(r.id)"
            >
              <RefreshCw :size="13" :class="{ 'animate-spin': syncingId === r.id }" />
              <span>{{ syncingId === r.id ? '同步中…' : '拉取同步' }}</span>
            </button>
            <button type="button" class="dh-btn dh-btn--sm dh-btn--danger" @click="removeRepo(r)">删除</button>
          </div>
        </div>

        <div
          v-if="expandedRefs[r.id]"
          class="pt-2.5 flex flex-wrap gap-1.5"
          style="border-top: 1px dashed var(--rule)"
        >
          <span v-if="!refsMap[r.id]?.length" class="text-[12px]" style="color: var(--ink-3)">
            暂无分支信息，请先点击「拉取同步」。
          </span>
          <span v-for="refItem in refsMap[r.id]" :key="`${refItem.kind}:${refItem.name}`" class="dh-tag mono">
            {{ refItem.kind === 'tag' ? '🏷 ' : '' }}{{ refItem.name }}
            <span class="opacity-60">{{ refItem.commit }}</span>
          </span>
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
        <div class="flex gap-1.5">
          <button
            type="button"
            class="dh-btn dh-btn--sm flex-1"
            :class="repoMode === 'remote' ? 'dh-btn--primary' : ''"
            @click="repoMode = 'remote'"
          >
            远程 HTTPS 只读拉取（推荐）
          </button>
          <button
            type="button"
            class="dh-btn dh-btn--sm flex-1"
            :class="repoMode === 'local' ? 'dh-btn--primary' : ''"
            @click="repoMode = 'local'"
          >
            服务端本地目录
          </button>
        </div>

        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">仓库名称</label>
          <input v-model="repoForm.name" class="dh-input" placeholder="如：order-service" />
        </div>

        <template v-if="repoMode === 'remote'">
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">Git HTTPS 地址</label>
            <input v-model="repoForm.remote_url" class="dh-input mono" placeholder="https://github.com/org/repo.git" />
          </div>
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">
              只读 Access Token（私有库选填，不会回传前端）
            </label>
            <input v-model="repoForm.auth_token" class="dh-input mono" type="password" placeholder="ghp_... / glpat-..." />
          </div>
        </template>

        <div v-else class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">服务端本地路径</label>
          <input v-model="repoForm.local_path" class="dh-input mono" placeholder="/srv/repos/devhub" />
        </div>

        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">默认分支</label>
          <input v-model="repoForm.default_branch" class="dh-input mono" placeholder="main" />
        </div>

        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="repoOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" :disabled="creatingRepo" @click="createRepo">
            {{ creatingRepo ? '登记并拉取中…' : '登记仓库' }}
          </button>
        </div>
      </div>
    </UiDialog>
    <!-- Edit Repo Dialog -->
    <UiDialog :open="editRepoOpen" title="编辑仓库配置（可更换私有 Token）" @update:open="editRepoOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">仓库名称</label>
          <input v-model="editForm.name" class="dh-input" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">远程 HTTPS 地址</label>
          <input v-model="editForm.remote_url" class="dh-input mono" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">新只读 Access Token（留空保持原 Token 不变）</label>
          <input v-model="editForm.auth_token" class="dh-input mono" type="password" placeholder="留空则不修改" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">默认分支</label>
          <input v-model="editForm.default_branch" class="dh-input mono" />
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="editRepoOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" @click="saveEditRepo">保存修改</button>
        </div>
      </div>
    </UiDialog>

    <!-- Confirm Remove Repo Dialog -->
    <UiDialog :open="deleteRepoOpen" title="确认移除仓库" @update:open="deleteRepoOpen = $event">
      <div class="flex flex-col gap-3.5">
        <p class="m-0 text-[13px] leading-relaxed" style="color: var(--ink-2)">
          确定要移除仓库 <strong style="color: var(--ink)">「{{ deleteRepoTarget?.name }}」</strong> 的登记记录吗？
        </p>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="deleteRepoOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--danger" :disabled="deletingRepo" @click="confirmRemoveRepo">
            {{ deletingRepo ? '移除中…' : '确认移除' }}
          </button>
        </div>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import { GitBranch, RefreshCw } from 'lucide-vue-next';
import { devhubApi, type GitRef, type Repo } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const app = useAppStore();
const repos = ref<Repo[]>([]);
const syncingId = ref('');
const expandedRefs = reactive<Record<string, boolean>>({});
const refsMap = reactive<Record<string, GitRef[]>>({});

const wsOpen = ref(false);
const wsName = ref('');
const repoOpen = ref(false);
const repoMode = ref<'remote' | 'local'>('remote');
const creatingRepo = ref(false);
const repoForm = reactive({
  name: '',
  remote_url: '',
  auth_token: '',
  local_path: '',
  default_branch: 'main',
});
const editRepoOpen = ref(false);
const editForm = reactive({ id: '', name: '', remote_url: '', auth_token: '', default_branch: '' });
const deleteRepoOpen = ref(false);
const deletingRepo = ref(false);
const deleteRepoTarget = ref<Repo | null>(null);

function openEditRepo(r: Repo) {
  editForm.id = r.id;
  editForm.name = r.name;
  editForm.remote_url = r.remote_url || '';
  editForm.auth_token = '';
  editForm.default_branch = r.default_branch || 'main';
  editRepoOpen.value = true;
}

async function saveEditRepo() {
  try {
    await devhubApi.updateRepo(editForm.id, {
      name: editForm.name,
      remote_url: editForm.remote_url,
      auth_token: editForm.auth_token,
      default_branch: editForm.default_branch,
    });
    editRepoOpen.value = false;
    app.notify('仓库配置已更新');
    await loadRepos();
  } catch (e: any) {
    app.notify(e?.message || '更新失败', 'danger');
  }
}

function removeRepo(r: Repo) {
  deleteRepoTarget.value = r;
  deleteRepoOpen.value = true;
}

async function confirmRemoveRepo() {
  if (!deleteRepoTarget.value) return;
  deletingRepo.value = true;
  try {
    const target = deleteRepoTarget.value;
    await devhubApi.deleteRepo(target.id);
    deleteRepoOpen.value = false;
    deleteRepoTarget.value = null;
    app.notify(`已移除仓库 ${target.name}`);
    await loadRepos();
  } catch (e: any) {
    app.notify(e?.message || '移除失败', 'danger');
  } finally {
    deletingRepo.value = false;
  }
}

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
  if (!app.activeWorkspaceId || !repoForm.name.trim()) {
    app.notify('请先选择工作区并填写仓库名', 'danger');
    return;
  }
  creatingRepo.value = true;
  try {
    await devhubApi.createRepo({
      workspace_id: app.activeWorkspaceId,
      name: repoForm.name.trim(),
      remote_url: repoMode.value === 'remote' ? repoForm.remote_url.trim() : undefined,
      auth_token: repoMode.value === 'remote' ? repoForm.auth_token.trim() : undefined,
      local_path: repoMode.value === 'local' ? repoForm.local_path.trim() : undefined,
      default_branch: repoForm.default_branch.trim() || 'main',
    });
    repoOpen.value = false;
    repoForm.name = '';
    repoForm.remote_url = '';
    repoForm.auth_token = '';
    repoForm.local_path = '';
    app.notify('仓库登记成功');
    await loadRepos();
  } catch (e: any) {
    app.notify(e?.message || '登记失败', 'danger');
  } finally {
    creatingRepo.value = false;
  }
}

async function syncRepo(id: string) {
  syncingId.value = id;
  try {
    await devhubApi.syncRepo(id);
    app.notify('仓库同步完成');
    await loadRepos();
    if (expandedRefs[id]) {
      const r = await devhubApi.listRepoRefs(id);
      refsMap[id] = r.items || [];
    }
  } catch (e: any) {
    app.notify(e?.message || '同步失败', 'danger');
    await loadRepos();
  } finally {
    syncingId.value = '';
  }
}

async function toggleRefs(id: string) {
  expandedRefs[id] = !expandedRefs[id];
  if (expandedRefs[id]) {
    try {
      const r = await devhubApi.listRepoRefs(id);
      refsMap[id] = r.items || [];
    } catch {
      refsMap[id] = [];
    }
  }
}

onMounted(loadRepos);
</script>
