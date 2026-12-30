<template>
  <div class="workspace-page">
    <header>
      <h1>工作区与仓库</h1>
      <button class="dh-btn" :class="{ 'dh-btn--primary': !app.workspaces.length }" @click="wsOpen = true">
        <Plus :size="16" />新建工作区
      </button>
    </header>
    <p v-if="app.loadingContext" role="status" class="empty">正在加载工作区…</p>
    <div v-else-if="app.contextError" class="dh-alert dh-alert--danger" role="alert">
      {{ app.contextError }} <button class="dh-btn" @click="app.bootstrap()">重试</button>
    </div>
    <section v-else-if="!workspace" class="dh-card empty">
      <h2>还没有工作区</h2>
      <p>新建工作区后，就可以创建需求、登记 Git 仓库。</p>
    </section>
    <template v-else>
      <div class="context">
        <label for="workspace">当前工作区</label>
        <select id="workspace" v-model="workspaceId" class="dh-select" :title="workspace.name">
          <option v-for="ws in app.workspaces" :key="ws.id" :value="ws.id">{{ ws.name }}</option>
        </select>
        <span class="mono">ID: {{ workspace.id }}</span>
        <router-link class="dh-btn dh-btn--ghost" to="/reqs/new">新建需求 <ArrowRight :size="14" /></router-link>
      </div>
      <section class="repositories">
        <header>
          <div>
            <h2>只读 Git 仓库</h2>
            <p>登记远程 HTTPS 镜像或服务端本地仓库，供 MCP 和 Web AI 审阅代码。</p>
          </div>
          <button class="dh-btn dh-btn--primary" @click="openRepo()"><Plus :size="16" />登记仓库</button>
        </header>
        <div v-if="repoError" class="dh-alert dh-alert--danger" role="alert">
          {{ repoError }} <button class="dh-btn" @click="loadRepos()">重试</button>
        </div>
        <p v-else-if="loadingRepos && !repos.length" class="empty" role="status">正在加载仓库…</p>
        <div v-else-if="!repos.length" class="empty">
          <GitBranch :size="24" aria-hidden="true" />
          <h2>尚未登记仓库</h2>
          <p>可以先创建需求，稍后再关联代码库。</p>
        </div>
        <article v-for="r in repos" :key="r.id">
          <div class="repo">
            <div class="min-w-0">
              <div class="summary">
                <strong>{{ r.name }}</strong>
                <span v-if="r.default_branch" class="dh-tag mono"><GitBranch :size="12" />{{ r.default_branch }}</span>
                <span v-if="r.sync_status" class="dh-tag" :class="{ 'dh-tag--applied': r.sync_status === 'ready', 'dh-tag--blocking': r.sync_status === 'error' }">
                  {{ syncLabels[r.sync_status] || r.sync_status }}
                </span>
                <span v-if="r.has_auth_token" class="dh-tag">已配置私有令牌</span>
              </div>
              <p class="mono">{{ r.remote_url || r.local_path }} <span v-if="r.head_commit">· HEAD {{ r.head_commit.slice(0, 8) }}</span></p>
              <p v-if="r.sync_error" class="error">同步错误：{{ r.sync_error }}</p>
            </div>
            <div class="actions">
              <button class="dh-btn dh-btn--sm" :disabled="syncing[r.id]" @click="syncRepo(r.id)">
                <RefreshCw :size="14" :class="{ 'animate-spin': syncing[r.id] }" />{{ syncing[r.id] ? '同步中…' : '拉取同步' }}
              </button>
              <button class="dh-btn dh-btn--sm" :aria-expanded="!!expandedRefs[r.id]" @click="toggleRefs(r.id)">{{ expandedRefs[r.id] ? '收起分支' : '查看分支' }}</button>
              <button class="dh-btn dh-btn--sm dh-btn--ghost" @click="openRepo(r)">编辑</button>
              <button class="dh-btn dh-btn--sm dh-btn--ghost dh-btn--danger" @click="deleteTarget = r">移除</button>
            </div>
          </div>
          <div v-if="expandedRefs[r.id]" class="refs">
            <span v-if="loadingRefs[r.id]" role="status">正在加载分支…</span>
            <span v-else-if="refErrors[r.id]" class="error" role="alert">{{ refErrors[r.id] }} <button class="dh-btn dh-btn--sm" @click="loadRefs(r.id)">重试</button></span>
            <span v-else-if="!refsMap[r.id]?.length">暂无分支信息，请先拉取同步。</span>
            <template v-else>
              <span v-for="item in refsMap[r.id]" :key="`${item.kind}:${item.name}`" class="dh-tag mono">
                {{ item.kind === 'tag' ? '标签：' : '' }}{{ item.name }} <span>{{ item.commit }}</span>
              </span>
            </template>
          </div>
        </article>
      </section>
    </template>

    <UiDialog v-model:open="wsOpen" title="新建工作区">
      <form @submit.prevent="createWs">
        <label>工作区名称<input v-model="wsName" class="dh-input" required autofocus placeholder="如：核心交易研发组" /></label>
        <div class="actions">
          <button type="button" class="dh-btn" @click="wsOpen = false">取消</button>
          <button class="dh-btn dh-btn--primary" :disabled="creatingWs || !wsName.trim()">{{ creatingWs ? '创建中…' : '创建工作区' }}</button>
        </div>
      </form>
    </UiDialog>
    <UiDialog v-model:open="repoOpen" :title="form.id ? '编辑仓库配置' : '登记只读 Git 仓库'">
      <form @submit.prevent="saveRepo">
        <p>工作区：{{ workspace?.name }}</p>
        <div v-if="!form.id" class="actions" role="group" aria-label="仓库来源">
          <button type="button" class="dh-btn flex-1" :aria-pressed="remote" @click="remote = true">远程 HTTPS</button>
          <button type="button" class="dh-btn flex-1" :aria-pressed="!remote" @click="remote = false">服务端本地目录</button>
        </div>
        <label>仓库名称<input v-model="form.name" class="dh-input" required placeholder="如：order-service" /></label>
        <template v-if="remote">
          <label>Git HTTPS 地址<input v-model="form.remote_url" class="dh-input mono" type="url" required placeholder="https://github.com/org/repo.git" /></label>
          <label>只读 Access Token（{{ form.id ? '留空保留原令牌' : '私有仓库选填' }}）
            <input v-model="form.auth_token" class="dh-input mono" type="password" autocomplete="new-password" />
          </label>
        </template>
        <label v-else>服务端本地路径<input v-model="form.local_path" class="dh-input mono" required placeholder="/srv/repos/devhub" /></label>
        <label>默认分支<input v-model="form.default_branch" class="dh-input mono" placeholder="main" /></label>
        <div class="actions">
          <button type="button" class="dh-btn" @click="repoOpen = false">取消</button>
          <button class="dh-btn dh-btn--primary" :disabled="savingRepo || !form.name.trim() || !(remote ? form.remote_url : form.local_path).trim()">
            {{ savingRepo ? '保存中…' : form.id ? '保存修改' : '登记仓库' }}
          </button>
        </div>
      </form>
    </UiDialog>
    <UiDialog :open="!!deleteTarget" title="确认移除仓库" @update:open="deleteTarget = null">
      <p>确定要移除仓库「<strong>{{ deleteTarget?.name }}</strong>」的登记记录吗？</p>
      <div class="actions">
        <button class="dh-btn" @click="deleteTarget = null">取消</button>
        <button class="dh-btn dh-btn--danger" :disabled="deletingRepo" @click="confirmRemoveRepo">{{ deletingRepo ? '移除中…' : '确认移除' }}</button>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { ArrowRight, GitBranch, Plus, RefreshCw } from 'lucide-vue-next';
import { devhubApi, type GitRef, type Repo } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const app = useAppStore();
const workspaceId = computed({ get: () => app.activeWorkspaceId, set: id => app.setActiveWorkspace(id) });
const workspace = computed(() => app.workspaces.find(w => w.id === workspaceId.value));
const repos = ref<Repo[]>([]);
const repoError = ref('');
const loadingRepos = ref(false);
const syncLabels: Record<string, string> = { ready: '已就绪', error: '同步失败', syncing: '同步中', idle: '空闲' };
const syncing = reactive<Record<string, boolean>>({});
const expandedRefs = reactive<Record<string, boolean>>({});
const refsMap = reactive<Record<string, GitRef[]>>({});
const loadingRefs = reactive<Record<string, boolean>>({});
const refErrors = reactive<Record<string, string>>({});
const wsOpen = ref(false);
const wsName = ref('');
const creatingWs = ref(false);
const repoOpen = ref(false);
const remote = ref(true);
const savingRepo = ref(false);
const form = reactive({ id: '', name: '', remote_url: '', auth_token: '', local_path: '', default_branch: 'main' });
const deletingRepo = ref(false);
const deleteTarget = ref<Repo | null>(null);

let repoRequest = 0;
watch(() => workspace.value?.id, () => {
  repos.value = [];
  void loadRepos();
}, { immediate: true });

async function loadRepos() {
  const request = ++repoRequest;
  if (!workspace.value) return;
  repoError.value = '';
  loadingRepos.value = true;
  try {
    const res = await devhubApi.listRepos(workspace.value.id);
    if (request === repoRequest) repos.value = res.items || [];
  } catch (e: any) {
    if (request === repoRequest) repoError.value = e?.message || '加载仓库失败';
  } finally {
    if (request === repoRequest) loadingRepos.value = false;
  }
}

async function createWs() {
  if (creatingWs.value || !wsName.value.trim()) return;
  creatingWs.value = true;
  try {
    const ws = await devhubApi.createWorkspace(wsName.value.trim());
    wsOpen.value = false;
    wsName.value = '';
    await app.bootstrap();
    app.setActiveWorkspace(ws.id);
    app.notify(`已创建工作区 ${ws.name}`);
  } catch (e: any) {
    app.notify(e?.message || '创建失败', 'danger');
  } finally { creatingWs.value = false; }
}

function openRepo(repo?: Repo) {
  form.id = repo?.id || '';
  form.name = repo?.name || '';
  form.remote_url = repo?.remote_url || '';
  form.auth_token = '';
  form.local_path = repo?.local_path || '';
  form.default_branch = repo?.default_branch || 'main';
  remote.value = !repo || !!repo.remote_url;
  repoOpen.value = true;
}
watch(repoOpen, open => { if (!open) form.auth_token = ''; });

async function saveRepo() {
  if (savingRepo.value || !workspace.value) return;
  savingRepo.value = true;
  const payload = {
    name: form.name.trim(),
    remote_url: remote.value ? form.remote_url.trim() : undefined,
    auth_token: remote.value ? form.auth_token.trim() : undefined,
    local_path: remote.value ? undefined : form.local_path.trim(),
    default_branch: form.default_branch.trim() || 'main',
  };
  try {
    if (form.id) await devhubApi.updateRepo(form.id, payload);
    else await devhubApi.createRepo({ workspace_id: workspace.value.id, ...payload });
    repoOpen.value = false;
    app.notify(form.id ? '仓库配置已更新' : '仓库登记成功');
    await loadRepos();
  } catch (e: any) {
    app.notify(e?.message || '保存仓库失败', 'danger');
  } finally { savingRepo.value = false; }
}

async function confirmRemoveRepo() {
  if (deletingRepo.value || !deleteTarget.value) return;
  deletingRepo.value = true;
  try {
    const target = deleteTarget.value;
    await devhubApi.deleteRepo(target.id);
    deleteTarget.value = null;
    app.notify(`已移除仓库 ${target.name}`);
    await loadRepos();
  } catch (e: any) {
    app.notify(e?.message || '移除失败', 'danger');
  } finally { deletingRepo.value = false; }
}

async function syncRepo(id: string) {
  if (syncing[id]) return;
  syncing[id] = true;
  try {
    await devhubApi.syncRepo(id);
    app.notify('仓库同步完成');
    if (expandedRefs[id]) void loadRefs(id);
  } catch (e: any) {
    app.notify(e?.message || '同步失败', 'danger');
  } finally {
    await loadRepos();
    syncing[id] = false;
  }
}

function toggleRefs(id: string) {
  expandedRefs[id] = !expandedRefs[id];
  if (expandedRefs[id]) void loadRefs(id);
}
async function loadRefs(id: string) {
  if (loadingRefs[id]) return;
  loadingRefs[id] = true;
  refErrors[id] = '';
  try {
    const res = await devhubApi.listRepoRefs(id);
    refsMap[id] = res.items || [];
  } catch (e: any) {
    refErrors[id] = e?.message || '加载分支失败';
  } finally { loadingRefs[id] = false; }
}
</script>

<style scoped>
.workspace-page { width: 100%; max-width: 1160px; margin-inline: auto; padding: var(--page-pad); }
.workspace-page, form, p, .summary .dh-tag, .refs .dh-tag { overflow-wrap: anywhere; }
header, .context, .summary, .repo, .actions, .refs { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
header, .repo { justify-content: space-between; gap: 12px; }
header { margin-bottom: 20px; }
h1, h2 { margin: 0; color: var(--ink); font-size: 24px; font-weight: 600; }
h2 { font-size: 18px; }
p, .context, .empty, .refs { font-size: 13px; color: var(--ink-3); }
p { margin: 4px 0 0; }
.context { margin-bottom: 24px; }
.context select { width: min(300px, 100%); }
.context a { margin-left: auto; color: var(--accent); }
.mono { font-size: 12px; }
.repositories { border: 1px solid var(--rule); border-radius: 10px; background: var(--surface-0); }
.repositories header, article { padding: var(--card-pad); margin: 0; }
article, .repositories .empty { border-top: 1px solid var(--rule); }
.repo > :first-child { flex: 1 1 320px; }
.refs { margin-top: 12px; }
.summary .dh-tag, .refs .dh-tag { flex-wrap: wrap; height: auto; min-height: 22px; white-space: normal; }
.refs .dh-tag span { color: var(--ink-3); }
.error { color: var(--dot-danger); }
.empty { display: grid; justify-items: center; text-align: center; gap: 8px; padding: 48px 16px; }
.actions { justify-content: flex-end; }
form, form label { display: grid; gap: 16px; }
form label { min-width: 0; gap: 4px; font-size: 13px; }
form [aria-pressed="true"] { color: var(--accent); border-color: var(--accent); background: var(--accent-soft); }
@media (max-width: 767px) {
  .context select { flex: 1 1 60%; min-width: 0; }
  .context span { max-width: 100%; }
  article .actions { gap: 4px; justify-content: start; }
  article button { padding-inline: 8px; }
}
</style>
