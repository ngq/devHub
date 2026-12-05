<script setup lang="ts">
import type { ArtifactItem, BlockItem } from '#/api/devhub';

import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import {
  Alert,
  Button,
  Divider,
  Form,
  Input,
  message,
  Modal,
  Select,
  Space,
  Tag,
} from 'ant-design-vue';

import { devhubApi } from '#/api/devhub';

const route = useRoute();
const router = useRouter();
const reqId = computed(() => String(route.params.id ?? ''));

const artifacts = ref<ArtifactItem[]>([]);
const activeId = ref('');
const activeArtifact = ref<ArtifactItem | null>(null);
const blocks = ref<BlockItem[]>([]);
const staleDeps = ref<any[]>([]);
const reviews = ref<any[]>([]);

const createArtOpen = ref(false);
const artForm = ref({ kind: 'api_contract', title: '接口契约 (api_contract)' });

const blockModalOpen = ref(false);
const blockForm = ref({ anchor: '', content_md: '', origin: 'human', expect_rev: 0 });

const reviewSummary = ref('');

async function loadArtifacts() {
  const res = await devhubApi.listArtifacts(reqId.value);
  artifacts.value = res.items ?? [];
  if (!activeId.value && artifacts.value.length > 0) {
    activeId.value = artifacts.value[0]!.id;
  }
}

async function loadDetail(id: string) {
  if (!id) return;
  const [detail, depRes, revRes] = await Promise.all([
    devhubApi.getArtifact(id),
    devhubApi.listDeps(id),
    devhubApi.listReviews(id),
  ]);
  activeArtifact.value = detail.artifact;
  blocks.value = detail.blocks ?? [];
  staleDeps.value = depRes.stale ?? [];
  reviews.value = revRes.reviews ?? [];
}

watch(activeId, loadDetail);

async function createArtifact() {
  const created = await devhubApi.createArtifact({
    req_id: reqId.value,
    kind: artForm.value.kind,
    title: artForm.value.title,
  });
  createArtOpen.value = false;
  message.success('产物已创建');
  await loadArtifacts();
  activeId.value = created.id;
}

function openNewBlock() {
  blockForm.value = { anchor: '', content_md: '', origin: 'human', expect_rev: 0 };
  blockModalOpen.value = true;
}

function openEditBlock(b: BlockItem) {
  blockForm.value = {
    anchor: b.anchor,
    content_md: b.content_md,
    origin: b.origin,
    expect_rev: b.rev,
  };
  blockModalOpen.value = true;
}

async function saveBlock() {
  if (!activeId.value || !blockForm.value.anchor.trim()) return;
  const resp = await devhubApi.applyBlocks(activeId.value, [blockForm.value]);
  if (resp && resp.ok === false && resp.conflict) {
    message.warning(resp.conflict.message);
    return;
  }
  blockModalOpen.value = false;
  message.success('块已保存');
  await loadDetail(activeId.value);
}

async function handleReview(verdict: 'approve' | 'request_changes' | 'reject') {
  if (!activeId.value) return;
  await devhubApi.submitReview(activeId.value, {
    verdict,
    summary: reviewSummary.value || verdict,
  });
  reviewSummary.value = '';
  message.success(`已提交评审：${verdict}`);
  await loadDetail(activeId.value);
}

async function rebaseStale(toArtifactId: string) {
  if (!activeId.value) return;
  await devhubApi.manageDep(activeId.value, toArtifactId);
  message.success('已确认并同步上游依赖哈希');
  await loadDetail(activeId.value);
}

async function exportMarkdown() {
  if (!activeId.value) return;
  const res = await devhubApi.exportArtifactMarkdown(activeId.value);
  await navigator.clipboard.writeText(res.markdown);
  message.success('Markdown 已复制到剪贴板');
}

async function downloadOfflineHTML() {
  if (!activeId.value) return;
  const res = await devhubApi.exportArtifactHTML(activeId.value);
  const blob = new Blob([res.html], { type: 'text/html;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = `${activeArtifact.value?.kind || 'artifact'}-${activeArtifact.value?.version || 'v0'}.html`;
  a.click();
  URL.revokeObjectURL(url);
  message.success('离线单 HTML 快照已下载');
}

onMounted(loadArtifacts);
</script>

<template>
  <div class="flex h-[calc(100vh-110px)] flex-col bg-white">
    <div class="flex items-center justify-between border-b border-gray-200 px-4 py-2.5">
      <Space>
        <Button size="small" @click="router.push(`/devhub/reqs/${reqId}/clarify`)">
          ← 返回澄清工作台
        </Button>
        <span class="font-semibold">产物与技术契约（四区工作台）</span>
      </Space>
      <Space>
        <Button size="small" @click="createArtOpen = true">+ 新建产物</Button>
        <Button size="small" @click="openNewBlock">+ 新建块</Button>
        <Button size="small" @click="exportMarkdown">复制 Markdown</Button>
        <Button size="small" @click="downloadOfflineHTML">下载离线快照</Button>
      </Space>
    </div>

    <div class="grid flex-1 grid-cols-12 overflow-hidden">
      <!-- 左侧产物列表 -->
      <div class="col-span-3 overflow-y-auto border-r border-gray-200 bg-gray-50/50">
        <div
          v-for="a in artifacts"
          :key="a.id"
          class="cursor-pointer border-b border-gray-200 px-3 py-2.5 text-sm hover:bg-gray-100"
          :class="a.id === activeId ? 'bg-gray-100 shadow-[inset_3px_0_0_#111]' : ''"
          @click="activeId = a.id"
        >
          <div class="flex items-center justify-between">
            <span class="font-mono text-xs font-semibold">{{ a.kind }}</span>
            <Tag class="m-0">{{ a.version }}</Tag>
          </div>
          <div class="mt-1 font-medium text-gray-800">{{ a.title }}</div>
          <div class="mt-0.5 text-xs text-gray-400">{{ a.owner_role }} · {{ a.status }}</div>
        </div>
      </div>

      <!-- 中部块级编辑器 -->
      <div class="col-span-6 overflow-y-auto p-5">
        <Alert
          v-for="st in staleDeps"
          :key="st.to_artifact_id"
          class="mb-3"
          type="warning"
          show-icon
          :message="`上游依赖已从 ${st.depended_on_version} 变更为 ${st.current_version}，当前产物已标陈旧`"
        >
          <template #action>
            <Button size="small" @click="rebaseStale(st.to_artifact_id)">
              确认无影响并同步哈希
            </Button>
          </template>
        </Alert>

        <div v-for="b in blocks" :key="b.id" class="mb-3 rounded border border-gray-200 p-3">
          <div class="mb-2 flex items-center justify-between text-xs">
            <Space>
              <span class="font-mono font-semibold">{{ b.anchor }}</span>
              <Tag :color="b.origin === 'confirmed' ? 'green' : b.origin === 'ai' ? 'blue' : 'default'">
                {{ b.origin }}
              </Tag>
              <span class="text-gray-400">rev {{ b.rev }}</span>
            </Space>
            <Button size="small" type="link" @click="openEditBlock(b)">编辑</Button>
          </div>
          <pre class="m-0 whitespace-pre-wrap font-sans text-sm text-gray-800">{{ b.content_md }}</pre>
        </div>
        <div v-if="blocks.length === 0" class="py-12 text-center text-sm text-gray-400">
          暂无内容块，点击右上角「+ 新建块」人工编写，或由 AI 通过 MCP `block_apply` 起草
        </div>
      </div>

      <!-- 右侧评审与历史 -->
      <div class="col-span-3 overflow-y-auto border-l border-gray-200 bg-gray-50/40 p-3 text-xs">
        <div class="font-semibold text-gray-700">评审操作</div>
        <Input.TextArea
          v-model:value="reviewSummary"
          :rows="3"
          class="mt-2"
          placeholder="填写评审意见（通过将把块升级为 confirmed）"
        />
        <Space class="mt-2">
          <Button size="small" type="primary" @click="handleReview('approve')">通过</Button>
          <Button size="small" @click="handleReview('request_changes')">要求修改</Button>
          <Button size="small" danger @click="handleReview('reject')">驳回</Button>
        </Space>

        <Divider class="my-3" />
        <div class="font-semibold text-gray-700">评审记录（{{ reviews.length }}）</div>
        <div class="mt-2 space-y-2">
          <div v-for="r in reviews" :key="r.id" class="rounded border border-gray-200 bg-white p-2">
            <div class="flex items-center justify-between text-gray-500">
              <span>{{ r.reviewer_id }} ({{ r.reviewer_role }})</span>
              <Tag class="m-0">{{ r.verdict }}</Tag>
            </div>
            <div class="mt-1 text-gray-800">{{ r.summary }}</div>
          </div>
        </div>
      </div>
    </div>

    <Modal v-model:open="createArtOpen" title="新建产物" @ok="createArtifact">
      <Form layout="vertical">
        <Form.Item label="产物类型">
          <Select v-model:value="artForm.kind">
            <Select.Option value="req_spec">req_spec (需求基线)</Select.Option>
            <Select.Option value="api_contract">api_contract (接口契约)</Select.Option>
            <Select.Option value="data_contract">data_contract (数据契约)</Select.Option>
            <Select.Option value="ui_spec">ui_spec (UI 规格)</Select.Option>
            <Select.Option value="impl_plan">impl_plan (实施计划)</Select.Option>
          </Select>
        </Form.Item>
        <Form.Item label="标题">
          <Input v-model:value="artForm.title" />
        </Form.Item>
      </Form>
    </Modal>

    <Modal v-model:open="blockModalOpen" title="编辑内容块" width="680px" @ok="saveBlock">
      <Form layout="vertical">
        <Form.Item label="锚点（如 rules.status / ac.1 / api.export）" required>
          <Input v-model:value="blockForm.anchor" :disabled="blockForm.expect_rev > 0" />
        </Form.Item>
        <Form.Item label="来源状态">
          <Select v-model:value="blockForm.origin">
            <Select.Option value="human">human（草稿）</Select.Option>
            <Select.Option value="confirmed">confirmed（已确认）</Select.Option>
          </Select>
        </Form.Item>
        <Form.Item label="Markdown 正文" required>
          <Input.TextArea v-model:value="blockForm.content_md" :rows="8" />
        </Form.Item>
      </Form>
    </Modal>
  </div>
</template>
