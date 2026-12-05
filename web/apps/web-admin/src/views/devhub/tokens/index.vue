<script setup lang="ts">
import type { PATRecord } from '#/api/devhub';

import { computed, onMounted, ref } from 'vue';

import { Alert, Button, Checkbox, Form, Input, message, Modal, Table, Tag } from 'ant-design-vue';

import { devhubApi } from '#/api/devhub';

const tokens = ref<PATRecord[]>([]);
const createOpen = ref(false);
const createdPlaintext = ref('');
const form = ref({
  name: '',
  scopes: ['read', 'comment', 'write'],
  expires_days: 90,
});

const mcpEndpoint = computed(() => `${window.location.origin}/mcp`);
const mcpConfigSnippet = computed(() =>
  JSON.stringify(
    {
      mcpServers: {
        devhub: {
          type: 'http',
          url: mcpEndpoint.value,
          headers: {
            Authorization: `Bearer ${createdPlaintext.value || '${DEVHUB_PAT}'}`,
          },
        },
      },
    },
    null,
    2,
  ),
);

const columns = [
  { title: '名称', dataIndex: 'name', key: 'name' },
  { title: 'Scopes', dataIndex: 'scopes', key: 'scopes' },
  { title: '最近使用', dataIndex: 'last_used_at', key: 'last_used_at', width: 180 },
  { title: '状态', key: 'status', width: 100 },
  { title: '操作', key: 'action', width: 100 },
];

async function loadTokens() {
  const res = await devhubApi.listMyTokens();
  tokens.value = res.items ?? [];
}

async function handleCreate() {
  if (!form.value.name.trim()) {
    message.warning('请输入令牌名称');
    return;
  }
  const res = await devhubApi.createToken(form.value);
  createdPlaintext.value = res.token;
  createOpen.value = false;
  form.value.name = '';
  message.success('PAT 令牌已签发，明文仅本次可见');
  await loadTokens();
}

async function handleRevoke(id: string) {
  await devhubApi.revokeToken(id);
  message.success('令牌已吊销');
  await loadTokens();
}

async function copySnippet() {
  await navigator.clipboard.writeText(mcpConfigSnippet.value);
  message.success('MCP 客户端配置已复制到剪贴板');
}

onMounted(loadTokens);
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between border-b border-gray-200 pb-3">
      <div>
        <h2 class="text-lg font-semibold">个人访问令牌（PAT）与 MCP 接入</h2>
        <p class="text-xs text-gray-500">
          令牌权限自动与当前账号角色取交集；AI 账号硬禁止评审与推进阶段
        </p>
      </div>
      <Button type="primary" @click="createOpen = true">创建 PAT 令牌</Button>
    </div>

    <Alert
      v-if="createdPlaintext"
      class="mb-4"
      type="success"
      show-icon
      message="新令牌已生成（明文仅展示这一次，请立即保存）"
    >
      <template #description>
        <div class="mt-1 font-mono text-xs font-semibold">{{ createdPlaintext }}</div>
      </template>
    </Alert>

    <div class="mb-5 rounded border border-gray-200 bg-gray-50 p-3">
      <div class="mb-2 flex items-center justify-between">
        <span class="text-xs font-semibold text-gray-700">
          即用 MCP 配置片段（Claude Code / Cursor / Codex / Antigravity）
        </span>
        <Button size="small" @click="copySnippet">复制配置</Button>
      </div>
      <pre class="m-0 overflow-x-auto font-mono text-xs text-gray-800">{{ mcpConfigSnippet }}</pre>
    </div>

    <Table :columns="columns" :data-source="tokens" row-key="id" size="middle" :pagination="false">
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'scopes'">
          <Tag v-for="s in record.scopes" :key="s">{{ s }}</Tag>
        </template>
        <template v-else-if="column.key === 'status'">
          <Tag :color="record.revoked_at ? 'red' : 'green'">
            {{ record.revoked_at ? '已吊销' : '有效' }}
          </Tag>
        </template>
        <template v-else-if="column.key === 'action'">
          <Button
            v-if="!record.revoked_at"
            size="small"
            type="link"
            danger
            @click="handleRevoke(record.id)"
          >
            吊销
          </Button>
        </template>
      </template>
    </Table>

    <Modal v-model:open="createOpen" title="创建个人访问令牌（PAT）" @ok="handleCreate">
      <Form layout="vertical">
        <Form.Item label="令牌名称" required>
          <Input v-model:value="form.name" placeholder="本机 Cursor / Claude Code" />
        </Form.Item>
        <Form.Item label="权限范围（始终包含 read）">
          <Checkbox.Group
            v-model:value="form.scopes"
            :options="['read', 'comment', 'write', 'review', 'advance']"
          />
        </Form.Item>
      </Form>
    </Modal>
  </div>
</template>
