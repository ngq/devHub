<script setup lang="ts">
import type { ChangeRequestItem, GateResult, ImplTaskItem, UncoveredCP } from '#/api/devhub';

import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import {
  Alert,
  Button,
  Form,
  Input,
  message,
  Modal,
  Space,
  Table,
  Tag,
} from 'ant-design-vue';

import { devhubApi } from '#/api/devhub';

const route = useRoute();
const router = useRouter();
const reqId = computed(() => String(route.params.id ?? ''));

const tasks = ref<ImplTaskItem[]>([]);
const uncovered = ref<UncoveredCP[]>([]);
const changeReqs = ref<ChangeRequestItem[]>([]);
const gateResult = ref<GateResult | null>(null);

const taskOpen = ref(false);
const taskForm = ref({
  seq: 1,
  title: '',
  ac_refs: '',
  cp_refs: '',
  symbol_refs: '',
  verify_cmd: '',
});

const crOpen = ref(false);
const crReason = ref('');

const columns = [
  { title: '顺序', dataIndex: 'seq', key: 'seq', width: 70 },
  { title: '切片任务标题', dataIndex: 'title', key: 'title' },
  { title: '切片类型', dataIndex: 'slice_type', key: 'slice_type', width: 100 },
  { title: '验证命令 (verify_cmd)', dataIndex: 'verify_cmd', key: 'verify_cmd' },
  { title: '状态', dataIndex: 'state', key: 'state', width: 100 },
];

async function loadData() {
  const [planRes, crRes] = await Promise.all([
    devhubApi.listImplTasks(reqId.value),
    devhubApi.listChangeRequests(reqId.value),
  ]);
  tasks.value = planRes.tasks ?? [];
  uncovered.value = planRes.uncovered_change_points ?? [];
  changeReqs.value = crRes.items ?? [];
  taskForm.value.seq = tasks.value.length + 1;
}

function splitCSV(s: string) {
  return s
    .split(',')
    .map((x) => x.trim())
    .filter(Boolean);
}

async function addTask() {
  if (!taskForm.value.title.trim()) return;
  await devhubApi.upsertImplTasks(reqId.value, [
    {
      seq: taskForm.value.seq,
      title: taskForm.value.title.trim(),
      slice_type: 'vertical',
      ac_refs: splitCSV(taskForm.value.ac_refs),
      cp_refs: splitCSV(taskForm.value.cp_refs),
      symbol_refs: splitCSV(taskForm.value.symbol_refs),
      depends_on: [],
      verify_cmd: taskForm.value.verify_cmd.trim(),
      freedom: 'constrained',
    },
  ]);
  taskOpen.value = false;
  taskForm.value = {
    seq: tasks.value.length + 2,
    title: '',
    ac_refs: '',
    cp_refs: '',
    symbol_refs: '',
    verify_cmd: '',
  };
  message.success('实施切片任务已保存');
  await loadData();
}

async function checkPlanGate() {
  gateResult.value = await devhubApi.checkGate(reqId.value, 's4_plan');
}

async function submitCR() {
  if (!crReason.value.trim()) return;
  await devhubApi.createChangeRequest(reqId.value, crReason.value.trim());
  crReason.value = '';
  crOpen.value = false;
  message.success('变更请求已提交');
  await loadData();
}

async function acceptCR(id: string) {
  await devhubApi.acceptChangeRequest(id);
  message.success('已接受变更请求，需求进入修订状态（v1.0 快照保持不可变）');
  await loadData();
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between border-b border-gray-200 pb-3">
      <Space>
        <Button size="small" @click="router.push(`/devhub/reqs/${reqId}/clarify`)">
          ← 返回澄清工作台
        </Button>
        <h2 class="m-0 text-base font-semibold">实施计划（垂直切片与变更点覆盖）</h2>
      </Space>
      <Space>
        <Button size="small" @click="crOpen = true">发起冻结后变更请求</Button>
        <Button size="small" @click="checkPlanGate">检查 s4_plan 门禁</Button>
        <Button size="small" type="primary" @click="taskOpen = true">+ 新增切片任务</Button>
      </Space>
    </div>

    <Alert
      v-if="uncovered.length > 0"
      class="mb-4"
      type="error"
      show-icon
      :message="`差距表仍有 ${uncovered.length} 条非 reuse 变更点未被任务覆盖`"
    >
      <template #description>
        <div v-for="cp in uncovered" :key="cp.cp_id" class="text-xs">
          · <span class="font-mono font-semibold">{{ cp.cp_id }}</span> ({{ cp.cp_type }}): {{ cp.summary }}
        </div>
      </template>
    </Alert>

    <Alert
      v-if="gateResult"
      class="mb-4"
      :type="gateResult.passed ? 'success' : 'warning'"
      show-icon
      :message="`s4_plan 门禁：${gateResult.passed ? '通过' : `拦截 (${gateResult.missing.length} 项硬门)`}`"
    />

    <Table :columns="columns" :data-source="tasks" row-key="seq" size="middle" :pagination="false">
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'verify_cmd'">
          <span class="font-mono text-xs">{{ record.verify_cmd || '（人工任务未填）' }}</span>
        </template>
        <template v-else-if="column.key === 'state'">
          <Tag>{{ record.state }}</Tag>
        </template>
      </template>
    </Table>

    <div v-if="changeReqs.length > 0" class="mt-6">
      <h3 class="mb-2 text-sm font-semibold">冻结后变更请求（v1.0 → v1.1）</h3>
      <div
        v-for="cr in changeReqs"
        :key="cr.id"
        class="mb-2 flex items-center justify-between rounded border border-gray-200 px-3 py-2 text-xs"
      >
        <div>
          <Tag>{{ cr.status }}</Tag>
          <span class="ml-2 text-gray-800">{{ cr.reason }}</span>
        </div>
        <Button v-if="cr.status === 'open'" size="small" type="link" @click="acceptCR(cr.id)">
          接受并开启修订
        </Button>
      </div>
    </div>

    <Modal v-model:open="taskOpen" title="新增实施切片任务" @ok="addTask">
      <Form layout="vertical">
        <Form.Item label="任务标题" required>
          <Input v-model:value="taskForm.title" placeholder="切片1：最小导出通路（后端+前端+AC1）" />
        </Form.Item>
        <Form.Item label="覆盖的 AC（逗号分隔）">
          <Input v-model:value="taskForm.ac_refs" placeholder="ac.1, ac.2" />
        </Form.Item>
        <Form.Item label="覆盖的差距表变更点（逗号分隔）">
          <Input v-model:value="taskForm.cp_refs" placeholder="cp_01" />
        </Form.Item>
        <Form.Item label="代码坐标（逗号分隔，AI 任务必填）">
          <Input v-model:value="taskForm.symbol_refs" placeholder="internal/repo/order.go:42" />
        </Form.Item>
        <Form.Item label="可执行验证命令（AI 任务必填，人工任务选填）">
          <Input v-model:value="taskForm.verify_cmd" placeholder="go test ./internal/module/..." />
        </Form.Item>
      </Form>
    </Modal>

    <Modal v-model:open="crOpen" title="发起冻结后变更请求" @ok="submitCR">
      <Form layout="vertical">
        <Form.Item label="变更原因与影响范围" required>
          <Input.TextArea v-model:value="crReason" :rows="4" placeholder="说明为何需要修订已冻结基线" />
        </Form.Item>
      </Form>
    </Modal>
  </div>
</template>
