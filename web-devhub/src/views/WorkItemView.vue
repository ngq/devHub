<template>
  <div class="page-wrap">
    <div class="page-head">
      <div>
        <h1>工位看板与 AC 验收覆盖（s5–s8）</h1>
        <p class="muted" style="margin: 4px 0 0; font-size: 13px">
          认领垂直切片工位、绑定 Git Commit SHA 与 AC 验收项，提交后自动生成实施回执块。
        </p>
      </div>
      <button type="button" class="btn btn--primary" @click="createOpen = true">+ 新建工位</button>
    </div>

    <div class="card" style="padding: 0; overflow: hidden; margin-bottom: 20px">
      <table class="grid-table">
        <thead>
          <tr>
            <th style="width: 140px">工位 ID</th>
            <th>标题</th>
            <th style="width: 90px">角色</th>
            <th style="width: 100px">状态</th>
            <th style="width: 240px">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="!items.length">
            <td colspan="5" class="empty-box">暂无工作项工位。</td>
          </tr>
          <tr v-for="wi in items" :key="wi.id">
            <td class="mono">{{ wi.id }}</td>
            <td>{{ wi.title }}</td>
            <td><span class="tag">{{ wi.role }}</span></td>
            <td><span class="tag">{{ wi.status }}</span></td>
            <td>
              <div class="row" style="gap: 6px">
                <button type="button" class="btn btn--sm" @click="doAction('claim', wi.id)">认领</button>
                <button type="button" class="btn btn--sm" @click="openLink(wi.id)">绑 Commit</button>
                <button type="button" class="btn btn--sm btn--primary" @click="doAction('submit', wi.id)">提交回执</button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div class="card">
      <div class="section-label">AC 验收覆盖矩阵 ({{ acCoverage.length }})</div>
      <div v-if="!acCoverage.length" class="muted" style="font-size: 13px">暂无 AC 覆盖数据。</div>
      <table v-else class="grid-table">
        <thead>
          <tr>
            <th>AC 编号</th>
            <th>用例数</th>
            <th>状态</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(c, i) in acCoverage" :key="i">
            <td class="mono">{{ c.ac_id || c.code || JSON.stringify(c) }}</td>
            <td class="mono">{{ c.case_count ?? '-' }}</td>
            <td><span class="tag">{{ c.status || 'tracked' }}</span></td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Create Work Item Modal -->
    <div v-if="createOpen" class="modal-backdrop" @click.self="createOpen = false">
      <div class="modal-box">
        <div class="modal-head">
          <h3>新建工位</h3>
          <button type="button" class="btn btn--ghost btn--sm" @click="createOpen = false">×</button>
        </div>
        <div class="field">
          <label>工位标题</label>
          <input v-model="newWi.title" class="input" placeholder="如：后端切片 t_01 订单扣款实现" />
        </div>
        <div class="field">
          <label>角色</label>
          <select v-model="newWi.role" class="select">
            <option value="be">be（后端）</option>
            <option value="fe">fe（前端）</option>
            <option value="qa">qa（测试）</option>
          </select>
        </div>
        <div class="row" style="justify-content: flex-end">
          <button type="button" class="btn" @click="createOpen = false">取消</button>
          <button type="button" class="btn btn--primary" @click="createWi">创建</button>
        </div>
      </div>
    </div>

    <!-- Link Commit Modal -->
    <div v-if="linkOpen" class="modal-backdrop" @click.self="linkOpen = false">
      <div class="modal-box">
        <div class="modal-head">
          <h3>绑定 Git Commit</h3>
          <button type="button" class="btn btn--ghost btn--sm" @click="linkOpen = false">×</button>
        </div>
        <div class="field">
          <label>仓库 ID</label>
          <input v-model="linkForm.repo_id" class="input mono" placeholder="如 repo_xxx" />
        </div>
        <div class="field">
          <label>Commit SHA</label>
          <input v-model="linkForm.commit_sha" class="input mono" placeholder="如 a1b2c3d" />
        </div>
        <div class="field">
          <label>覆盖 AC（逗号分隔）</label>
          <input v-model="linkForm.acs" class="input mono" placeholder="如 ac.1,ac.2" />
        </div>
        <div class="row" style="justify-content: flex-end">
          <button type="button" class="btn" @click="linkOpen = false">取消</button>
          <button type="button" class="btn btn--primary" @click="submitLink">绑定</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { devhubApi } from '@/api/devhub';
import { appStore } from '@/stores/app';

const reqId = computed(() => appStore.activeReqId);
const items = ref<any[]>([]);
const acCoverage = ref<any[]>([]);

const createOpen = ref(false);
const newWi = reactive({ title: '', role: 'be' });

const linkOpen = ref(false);
const linkForm = reactive({ work_item_id: '', repo_id: '', commit_sha: '', acs: '' });

async function load() {
  if (!reqId.value) return;
  const [wRes, cRes] = await Promise.all([
    devhubApi.listWorkItems(reqId.value).catch(() => ({ items: [] })),
    devhubApi.getACCoverage(reqId.value).catch(() => ({ ac_coverage: [], code_reviews: [] })),
  ]);
  items.value = wRes.items || [];
  acCoverage.value = cRes.ac_coverage || [];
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
    appStore.notify('已创建工位');
    await load();
  } catch (e: any) {
    appStore.notify(e?.message || '创建失败', 'danger');
  }
}

async function doAction(action: string, workItemId: string) {
  try {
    await devhubApi.workItemAction({ action, work_item_id: workItemId });
    appStore.notify(`已执行 ${action}`);
    await load();
  } catch (e: any) {
    appStore.notify(e?.message || '操作失败', 'danger');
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
    appStore.notify('已绑定 Commit');
    await load();
  } catch (e: any) {
    appStore.notify(e?.message || '绑定失败', 'danger');
  }
}

watch(reqId, load);
onMounted(load);
</script>
