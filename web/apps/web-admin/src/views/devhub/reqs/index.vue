<script setup lang="ts">
import type { ReqSummary, Workspace } from '#/api/devhub';

import { onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';

import {
  Button,
  Form,
  Input,
  message,
  Modal,
  Select,
  Space,
  Table,
  Tag,
} from 'ant-design-vue';

import { devhubApi } from '#/api/devhub';

const router = useRouter();
const loading = ref(false);
const reqs = ref<ReqSummary[]>([]);
const workspaces = ref<Workspace[]>([]);
const selectedWorkspace = ref<string | undefined>(undefined);

const createOpen = ref(false);
const createForm = ref({ workspace_id: '', key: '', title: '' });

const columns = [
  { title: '需求编号', dataIndex: 'key', key: 'key', width: 120 },
  { title: '需求标题', dataIndex: 'title', key: 'title' },
  { title: '当前阶段', dataIndex: 'current_stage', key: 'current_stage', width: 140 },
  { title: '状态', dataIndex: 'status', key: 'status', width: 110 },
  { title: '版本', dataIndex: 'version', key: 'version', width: 90 },
  { title: '决策残余量', dataIndex: 'residual_count', key: 'residual_count', width: 110 },
  { title: '操作', key: 'action', width: 180 },
];

async function loadData() {
  loading.value = true;
  try {
    const [wsRes, reqRes] = await Promise.all([
      devhubApi.listWorkspaces(),
      devhubApi.listReqs(selectedWorkspace.value),
    ]);
    workspaces.value = wsRes.items ?? [];
    reqs.value = reqRes.items ?? [];
  } finally {
    loading.value = false;
  }
}

async function handleCreate() {
  if (!createForm.value.workspace_id || !createForm.value.key || !createForm.value.title) {
    message.warning('请完整填写工作区、需求编号与标题');
    return;
  }
  await devhubApi.createReq(createForm.value);
  message.success('大需求已创建');
  createOpen.value = false;
  createForm.value = { workspace_id: selectedWorkspace.value ?? '', key: '', title: '' };
  await loadData();
}

function openClarify(req: ReqSummary) {
  router.push(`/devhub/reqs/${req.id}/clarify`);
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between border-b border-gray-200 pb-3">
      <div>
        <h2 class="text-lg font-semibold">大需求列表（DevHub）</h2>
        <p class="text-xs text-gray-500">
          仅面向中大型复杂需求：代码库接地 → 分组/分级澄清 → 门禁冻结基线 → 多角色接力
        </p>
      </div>
      <Space>
        <Select
          v-model:value="selectedWorkspace"
          allow-clear
          placeholder="全部工作区"
          style="width: 200px"
          @change="loadData"
        >
          <Select.Option v-for="ws in workspaces" :key="ws.id" :value="ws.id">
            {{ ws.name }}
          </Select.Option>
        </Select>
        <Button type="primary" @click="createOpen = true">新建大需求</Button>
      </Space>
    </div>

    <Table
      :columns="columns"
      :data-source="reqs"
      :loading="loading"
      row-key="id"
      size="middle"
      :pagination="false"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'key'">
          <span class="font-mono font-semibold">{{ record.key }}</span>
        </template>
        <template v-else-if="column.key === 'current_stage'">
          <Tag>{{ record.current_stage }}</Tag>
        </template>
        <template v-else-if="column.key === 'residual_count'">
          <Tag :color="record.residual_count === 0 ? 'green' : 'red'">
            {{ record.residual_count }}
          </Tag>
        </template>
        <template v-else-if="column.key === 'action'">
          <Button size="small" type="link" @click="openClarify(record as ReqSummary)">
            进入澄清工作台
          </Button>
        </template>
      </template>
    </Table>

    <Modal v-model:open="createOpen" title="新建大需求" @ok="handleCreate">
      <Form layout="vertical">
        <Form.Item label="所属工作区" required>
          <Select v-model:value="createForm.workspace_id" placeholder="选择工作区">
            <Select.Option v-for="ws in workspaces" :key="ws.id" :value="ws.id">
              {{ ws.name }}
            </Select.Option>
          </Select>
        </Form.Item>
        <Form.Item label="需求编号（如 REQ-ORDER-EXPORT）" required>
          <Input v-model:value="createForm.key" placeholder="REQ-001" />
        </Form.Item>
        <Form.Item label="需求标题" required>
          <Input v-model:value="createForm.title" placeholder="订单导出与财务对账增强" />
        </Form.Item>
      </Form>
    </Modal>
  </div>
</template>
