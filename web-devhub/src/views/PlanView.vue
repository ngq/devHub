<template>
  <div class="page-wrap">
    <div class="page-head">
      <div>
        <h1>实施计划切片（s4_plan）与变更请求</h1>
        <p class="muted" style="margin: 4px 0 0; font-size: 13px">
          将契约拆解为无环垂直切片，确保所有非 reuse 变更点 100% 覆盖；冻结后修订走 Change Request。
        </p>
      </div>
      <div class="row">
        <button type="button" class="btn" @click="crOpen = true">发起变更请求 (v1.0→v1.1)</button>
        <button type="button" class="btn btn--primary" @click="taskOpen = true">+ 新增垂直切片</button>
      </div>
    </div>

    <div v-if="uncovered.length" class="alert alert--warn" style="margin-bottom: 16px">
      <strong>尚有 {{ uncovered.length }} 个变更点未被任何实施切片覆盖：</strong>
      <ul style="margin: 6px 0 0; padding-left: 18px">
        <li v-for="cp in uncovered" :key="cp.cp_id">
          <span class="mono">{{ cp.cp_id }}</span> [{{ cp.cp_type }}] {{ cp.summary }}
        </li>
      </ul>
    </div>

    <div class="card" style="padding: 0; overflow: hidden; margin-bottom: 20px">
      <table class="grid-table">
        <thead>
          <tr>
            <th style="width: 90px">切片号</th>
            <th>切片标题</th>
            <th style="width: 90px">角色</th>
            <th style="width: 140px">前置依赖</th>
            <th>验证命令 (verify_cmd)</th>
            <th style="width: 100px">状态</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="!tasks.length">
            <td colspan="6" class="empty-box">暂无实施切片，点击右上角「+ 新增垂直切片」或由 AI 执行 `devhub plan` 生成。</td>
          </tr>
          <tr v-for="t in tasks" :key="t.code">
            <td class="mono" style="font-weight: 600">{{ t.code }}</td>
            <td>{{ t.title }}</td>
            <td><span class="tag">{{ t.role }}</span></td>
            <td class="mono">{{ (t.depends_on || []).join(', ') || '-' }}</td>
            <td class="mono" style="font-size: 12px">{{ t.verify_cmd || '-' }}</td>
            <td><span class="tag">{{ t.status || 'planned' }}</span></td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Change Requests -->
    <div class="card">
      <div class="section-label">冻结后变更请求 ({{ changeRequests.length }})</div>
      <div v-if="!changeRequests.length" class="muted" style="font-size: 13px">暂无变更请求。</div>
      <table v-else class="grid-table">
        <thead>
          <tr>
            <th style="width: 160px">ID</th>
            <th>变更原因</th>
            <th style="width: 100px">状态</th>
            <th style="width: 120px">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="cr in changeRequests" :key="cr.id">
            <td class="mono">{{ cr.id }}</td>
            <td>{{ cr.reason }}</td>
            <td><span class="tag">{{ cr.status }}</span></td>
            <td>
              <button
                v-if="cr.status === 'open'"
                type="button"
                class="btn btn--sm btn--primary"
                @click="acceptCR(cr.id)"
              >
                批准升版
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Add Task Modal -->
    <div v-if="taskOpen" class="modal-backdrop" @click.self="taskOpen = false">
      <div class="modal-box">
        <div class="modal-head">
          <h3>新增垂直切片</h3>
          <button type="button" class="btn btn--ghost btn--sm" @click="taskOpen = false">×</button>
        </div>
        <div class="row">
          <div class="field" style="flex: 1">
            <label>切片编号 (code)</label>
            <input v-model="newTask.code" class="input mono" placeholder="如 t_01" />
          </div>
          <div class="field" style="width: 130px">
            <label>负责角色</label>
            <select v-model="newTask.role" class="select">
              <option value="be">be（后端）</option>
              <option value="fe">fe（前端）</option>
              <option value="qa">qa（测试）</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label>切片标题</label>
          <input v-model="newTask.title" class="input" placeholder="如：实现订单结算幂等扣款接口" />
        </div>
        <div class="field">
          <label>前置依赖切片（逗号分隔，选填）</label>
          <input v-model="newTask.depsText" class="input mono" placeholder="如 t_01,t_02" />
        </div>
        <div class="field">
          <label>验证命令 (verify_cmd)</label>
          <input v-model="newTask.verify_cmd" class="input mono" placeholder="如 go test ./internal/module/order/..." />
        </div>
        <div class="row" style="justify-content: flex-end">
          <button type="button" class="btn" @click="taskOpen = false">取消</button>
          <button type="button" class="btn btn--primary" @click="saveTask">保存切片</button>
        </div>
      </div>
    </div>

    <!-- Create CR Modal -->
    <div v-if="crOpen" class="modal-backdrop" @click.self="crOpen = false">
      <div class="modal-box">
        <div class="modal-head">
          <h3>发起冻结后变更请求</h3>
          <button type="button" class="btn btn--ghost btn--sm" @click="crOpen = false">×</button>
        </div>
        <div class="field">
          <label>变更原因与影响范围</label>
          <textarea v-model="crReason" class="textarea" rows="4" placeholder="说明为何需要修订已冻结基线…" />
        </div>
        <div class="row" style="justify-content: flex-end">
          <button type="button" class="btn" @click="crOpen = false">取消</button>
          <button type="button" class="btn btn--primary" @click="submitCR">提交</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { devhubApi, type ChangeRequestItem, type ImplTaskItem, type UncoveredCP } from '@/api/devhub';
import { appStore } from '@/stores/app';

const reqId = computed(() => appStore.activeReqId);
const tasks = ref<ImplTaskItem[]>([]);
const uncovered = ref<UncoveredCP[]>([]);
const changeRequests = ref<ChangeRequestItem[]>([]);

const taskOpen = ref(false);
const newTask = reactive({ code: '', title: '', role: 'be', depsText: '', verify_cmd: '' });

const crOpen = ref(false);
const crReason = ref('');

async function load() {
  if (!reqId.value) return;
  const [tRes, cRes] = await Promise.all([
    devhubApi.listImplTasks(reqId.value).catch(() => ({ tasks: [], uncovered_change_points: [] })),
    devhubApi.listChangeRequests(reqId.value).catch(() => ({ items: [] })),
  ]);
  tasks.value = tRes.tasks || [];
  uncovered.value = tRes.uncovered_change_points || [];
  changeRequests.value = cRes.items || [];
}

async function saveTask() {
  if (!reqId.value || !newTask.code.trim() || !newTask.title.trim()) return;
  try {
    const nextList: ImplTaskItem[] = [
      ...tasks.value,
      {
        code: newTask.code.trim(),
        title: newTask.title.trim(),
        role: newTask.role,
        depends_on: newTask.depsText
          .split(',')
          .map((s) => s.trim())
          .filter(Boolean),
        verify_cmd: newTask.verify_cmd.trim(),
      },
    ];
    await devhubApi.upsertImplTasks(reqId.value, nextList);
    taskOpen.value = false;
    newTask.code = '';
    newTask.title = '';
    newTask.depsText = '';
    newTask.verify_cmd = '';
    appStore.notify('已保存实施切片');
    await load();
  } catch (e: any) {
    appStore.notify(e?.message || '保存失败（请检查是否成环）', 'danger');
  }
}

async function submitCR() {
  if (!reqId.value || !crReason.value.trim()) return;
  try {
    await devhubApi.createChangeRequest(reqId.value, crReason.value.trim());
    crOpen.value = false;
    crReason.value = '';
    appStore.notify('已提交变更请求');
    await load();
  } catch (e: any) {
    appStore.notify(e?.message || '提交失败', 'danger');
  }
}

async function acceptCR(id: string) {
  try {
    await devhubApi.acceptChangeRequest(id);
    appStore.notify('已批准升版');
    await Promise.all([load(), appStore.refreshReqs()]);
  } catch (e: any) {
    appStore.notify(e?.message || '批准失败', 'danger');
  }
}

watch(reqId, load);
onMounted(load);
</script>
