<template>
  <div class="page-wrap">
    <div class="page-head">
      <div>
        <h1>工作区、Git 仓库与代码漂移</h1>
        <p class="muted" style="margin: 4px 0 0; font-size: 13px">
          只读挂载代码仓库以执行代码接地与符号级防漂移检测；支持对低风险文件变动登记豁免。
        </p>
      </div>
      <div class="row">
        <button type="button" class="btn" @click="wsOpen = true">+ 新建工作区</button>
        <button type="button" class="btn btn--primary" @click="repoOpen = true">+ 登记 Git 仓库</button>
      </div>
    </div>

    <div class="card" style="margin-bottom: 18px">
      <div class="row row--between" style="margin-bottom: 10px">
        <span class="section-label" style="margin: 0">工作区 ({{ appStore.workspaces.length }})</span>
      </div>
      <div class="row row--wrap" style="gap: 8px">
        <button
          v-for="w in appStore.workspaces"
          :key="w.id"
          type="button"
          class="group-pill"
          :class="{ 'is-active': appStore.activeWorkspaceId === w.id }"
          @click="selectWs(w.id)"
        >
          <span>{{ w.name }}</span>
          <span class="group-pill__count">{{ w.id }}</span>
        </button>
        <span v-if="!appStore.workspaces.length" class="muted" style="font-size: 13px">
          尚无工作区，点击右上角创建。
        </span>
      </div>
    </div>

    <div class="card" style="padding: 0; overflow: hidden; margin-bottom: 18px">
      <table class="grid-table">
        <thead>
          <tr>
            <th>仓库名</th>
            <th>本地路径</th>
            <th style="width: 110px">默认分支</th>
            <th style="width: 110px">HEAD</th>
            <th style="width: 100px">探测模式</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="!repos.length">
            <td colspan="5" class="empty-box">当前工作区暂无登记仓库。</td>
          </tr>
          <tr v-for="r in repos" :key="r.id">
            <td style="font-weight: 500">{{ r.name }} <span class="mono muted">({{ r.id }})</span></td>
            <td class="mono" style="font-size: 12px">{{ r.local_path }}</td>
            <td class="mono">{{ r.default_branch }}</td>
            <td class="mono">{{ (r.head_commit || '-').slice(0, 8) }}</td>
            <td><span class="tag">{{ r.probe_mode }}</span></td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Drift Status for Active Requirement -->
    <div v-if="appStore.activeReqId" class="card">
      <div class="row row--between" style="margin-bottom: 10px">
        <span class="section-label" style="margin: 0">
          当前需求代码漂移状态（{{ appStore.activeReq?.key }}）
        </span>
        <button type="button" class="btn btn--sm btn--primary" :disabled="probing" @click="runDrift">
          {{ probing ? '探测中…' : '立即执行漂移探针' }}
        </button>
      </div>
      <div v-if="!drifts.length" class="muted" style="font-size: 13px">暂无漂移记录（尚未探测或无接地仓库）。</div>
      <table v-else class="grid-table">
        <thead>
          <tr>
            <th>仓库</th>
            <th>基线 Commit</th>
            <th>当前 HEAD</th>
            <th>状态</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(d, i) in drifts" :key="i">
            <td>{{ d.repo_name }}</td>
            <td class="mono">{{ (d.baseline_commit || '').slice(0, 8) }}</td>
            <td class="mono">{{ (d.current_head || '').slice(0, 8) }}</td>
            <td><span class="tag">{{ d.drift_status }}</span></td>
            <td>
              <button
                v-if="d.code_drift_id && d.drift_status !== 'clean'"
                type="button"
                class="btn btn--sm"
                @click="waive(d.code_drift_id)"
              >
                登记文件豁免
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Create Workspace Modal -->
    <div v-if="wsOpen" class="modal-backdrop" @click.self="wsOpen = false">
      <div class="modal-box">
        <div class="modal-head">
          <h3>新建工作区</h3>
          <button type="button" class="btn btn--ghost btn--sm" @click="wsOpen = false">×</button>
        </div>
        <div class="field">
          <label>工作区名称</label>
          <input v-model="wsName" class="input" placeholder="如：核心交易研发组" />
        </div>
        <div class="row" style="justify-content: flex-end">
          <button type="button" class="btn" @click="wsOpen = false">取消</button>
          <button type="button" class="btn btn--primary" @click="createWs">创建</button>
        </div>
      </div>
    </div>

    <!-- Create Repo Modal -->
    <div v-if="repoOpen" class="modal-backdrop" @click.self="repoOpen = false">
      <div class="modal-box">
        <div class="modal-head">
          <h3>登记只读 Git 仓库</h3>
          <button type="button" class="btn btn--ghost btn--sm" @click="repoOpen = false">×</button>
        </div>
        <div class="field">
          <label>仓库名称</label>
          <input v-model="repoForm.name" class="input" placeholder="如：order-service" />
        </div>
        <div class="field">
          <label>服务端本地路径 (local_path)</label>
          <input v-model="repoForm.local_path" class="input mono" placeholder="如 /home/nie/project/devHub" />
        </div>
        <div class="field">
          <label>默认分支</label>
          <input v-model="repoForm.default_branch" class="input mono" placeholder="main" />
        </div>
        <div class="row" style="justify-content: flex-end">
          <button type="button" class="btn" @click="repoOpen = false">取消</button>
          <button type="button" class="btn btn--primary" @click="createRepo">登记</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue';
import { devhubApi, type DriftStatus, type Repo } from '@/api/devhub';
import { appStore } from '@/stores/app';

const repos = ref<Repo[]>([]);
const drifts = ref<DriftStatus[]>([]);
const probing = ref(false);

const wsOpen = ref(false);
const wsName = ref('');

const repoOpen = ref(false);
const repoForm = reactive({ name: '', local_path: '', default_branch: 'main' });

async function loadRepos() {
  const res = await devhubApi.listRepos(appStore.activeWorkspaceId || undefined);
  repos.value = res.items || [];
}

async function loadDrift() {
  if (!appStore.activeReqId) return;
  const res = await devhubApi.getDriftStatus(appStore.activeReqId).catch(() => ({ items: [] }));
  drifts.value = res.items || [];
}

function selectWs(id: string) {
  appStore.setActiveWorkspace(id);
  loadRepos();
}

async function createWs() {
  if (!wsName.value.trim()) return;
  try {
    const ws = await devhubApi.createWorkspace(wsName.value.trim());
    wsOpen.value = false;
    wsName.value = '';
    await appStore.bootstrap();
    appStore.setActiveWorkspace(ws.id);
    appStore.notify(`已创建工作区 ${ws.name}`);
  } catch (e: any) {
    appStore.notify(e?.message || '创建失败', 'danger');
  }
}

async function createRepo() {
  if (!appStore.activeWorkspaceId || !repoForm.name.trim() || !repoForm.local_path.trim()) {
    appStore.notify('请先选择工作区并填写仓库名与路径', 'danger');
    return;
  }
  try {
    await devhubApi.createRepo({
      workspace_id: appStore.activeWorkspaceId,
      name: repoForm.name.trim(),
      local_path: repoForm.local_path.trim(),
      default_branch: repoForm.default_branch.trim() || 'main',
    });
    repoOpen.value = false;
    repoForm.name = '';
    repoForm.local_path = '';
    appStore.notify('已登记仓库');
    await loadRepos();
  } catch (e: any) {
    appStore.notify(e?.message || '登记失败', 'danger');
  }
}

async function runDrift() {
  if (!appStore.activeReqId) return;
  probing.value = true;
  try {
    await devhubApi.runDriftCheck(appStore.activeReqId);
    appStore.notify('漂移探针执行完成');
    await loadDrift();
  } catch (e: any) {
    appStore.notify(e?.message || '探测失败', 'danger');
  } finally {
    probing.value = false;
  }
}

async function waive(driftId: string) {
  try {
    await devhubApi.waiveFileDrift(driftId, '人工核对确认无影响');
    appStore.notify('已登记文件级豁免');
    await loadDrift();
  } catch (e: any) {
    appStore.notify(e?.message || '豁免失败', 'danger');
  }
}

watch(() => appStore.activeReqId, loadDrift);
onMounted(() => {
  loadRepos();
  loadDrift();
});
</script>
