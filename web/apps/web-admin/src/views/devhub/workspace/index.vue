<script setup lang="ts">
import type { Repo, Workspace } from '#/api/devhub';

import { onMounted, ref } from 'vue';

import { Button, Form, Input, message, Modal, Select, Space, Table, Tag } from 'ant-design-vue';

import { devhubApi } from '#/api/devhub';

const workspaces = ref<Workspace[]>([]);
const repos = ref<Repo[]>([]);
const wsModal = ref(false);
const repoModal = ref(false);
const wsName = ref('');
const repoForm = ref({
  workspace_id: '',
  name: '',
  local_path: '',
  remote_url: '',
  default_branch: 'main',
  probe_mode: 'server',
});

const repoCols = [
  { title: '仓库名', dataIndex: 'name', key: 'name' },
  { title: '本地只读路径', dataIndex: 'local_path', key: 'local_path' },
  { title: '探测模式', dataIndex: 'probe_mode', key: 'probe_mode', width: 110 },
  { title: '最近 HEAD', dataIndex: 'head_commit', key: 'head_commit', width: 130 },
];

async function loadData() {
  const [wsRes, repoRes] = await Promise.all([
    devhubApi.listWorkspaces(),
    devhubApi.listRepos(),
  ]);
  workspaces.value = wsRes.items ?? [];
  repos.value = repoRes.items ?? [];
}

async function createWs() {
  if (!wsName.value.trim()) return;
  await devhubApi.createWorkspace(wsName.value.trim());
  wsName.value = '';
  wsModal.value = false;
  message.success('工作区已创建');
  await loadData();
}

async function createRepo() {
  await devhubApi.createRepo(repoForm.value);
  repoModal.value = false;
  message.success('仓库已登记');
  await loadData();
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between border-b border-gray-200 pb-3">
      <div>
        <h2 class="text-lg font-semibold">工作区与只读探测仓库</h2>
        <p class="text-xs text-gray-500">
          DevHub 仅对仓库执行白名单只读 Git 探测（rev-parse / show / diff），永不执行写操作
        </p>
      </div>
      <Space>
        <Button @click="wsModal = true">新建工作区</Button>
        <Button type="primary" @click="repoModal = true">登记仓库</Button>
      </Space>
    </div>

    <Table :columns="repoCols" :data-source="repos" row-key="id" size="middle" :pagination="false">
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'probe_mode'">
          <Tag>{{ record.probe_mode }}</Tag>
        </template>
        <template v-else-if="column.key === 'head_commit'">
          <span class="font-mono text-xs">{{ record.head_commit ? record.head_commit.slice(0, 10) : '未探测' }}</span>
        </template>
      </template>
    </Table>

    <Modal v-model:open="wsModal" title="新建工作区" @ok="createWs">
      <Form layout="vertical">
        <Form.Item label="工作区名称" required>
          <Input v-model:value="wsName" placeholder="订单与结算业务线" />
        </Form.Item>
      </Form>
    </Modal>

    <Modal v-model:open="repoModal" title="登记只读探测仓库" @ok="createRepo">
      <Form layout="vertical">
        <Form.Item label="所属工作区" required>
          <Select v-model:value="repoForm.workspace_id">
            <Select.Option v-for="ws in workspaces" :key="ws.id" :value="ws.id">
              {{ ws.name }}
            </Select.Option>
          </Select>
        </Form.Item>
        <Form.Item label="仓库名称" required>
          <Input v-model:value="repoForm.name" placeholder="order-service" />
        </Form.Item>
        <Form.Item label="本地只读检出路径" required>
          <Input v-model:value="repoForm.local_path" placeholder="/srv/repos/order-service" />
        </Form.Item>
        <Form.Item label="默认分支">
          <Input v-model:value="repoForm.default_branch" />
        </Form.Item>
      </Form>
    </Modal>
  </div>
</template>
