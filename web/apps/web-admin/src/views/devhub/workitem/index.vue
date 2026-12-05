<script setup lang="ts">
import type { Repo, ReqSummary } from '#/api/devhub';

import { onMounted, ref } from 'vue';

import {
  Button,
  Form,
  Input,
  message,
  Modal,
  Select,
  Space,
  Switch,
  Table,
  Tag,
} from 'ant-design-vue';

import { devhubApi } from '#/api/devhub';

const reqs = ref<ReqSummary[]>([]);
const repos = ref<Repo[]>([]);
const selectedReqId = ref<string | undefined>(undefined);
const workItems = ref<any[]>([]);
const acCoverage = ref<any[]>([]);
const codeReviews = ref<any[]>([]);

const linkModalOpen = ref(false);
const linkForm = ref({
  work_item_id: '',
  repo_id: '',
  commit_sha: '',
  ac_refs: '',
  verify_passed: true,
  note: '',
});

const itemCols = [
  { title: '需求', dataIndex: 'req_key', key: 'req_key', width: 110 },
  { title: '产物', dataIndex: 'artifact_title', key: 'artifact_title' },
  { title: '负责人', dataIndex: 'assignee_id', key: 'assignee_id', width: 130 },
  { title: '状态', dataIndex: 'state', key: 'state', width: 110 },
  { title: '已关联 Commit', dataIndex: 'commit_count', key: 'commit_count', width: 120 },
  { title: '操作', key: 'action', width: 220 },
];

const covCols = [
  { title: '验收标准 (AC)', dataIndex: 'ac_ref', key: 'ac_ref', width: 140 },
  { title: '覆盖状态', dataIndex: 'coverage_state', key: 'coverage_state', width: 130 },
  { title: 'Commit 数', dataIndex: 'commit_count', key: 'commit_count', width: 110 },
  { title: '最新 Commit', dataIndex: 'latest_commit', key: 'latest_commit' },
];

async function loadData() {
  const [reqRes, repoRes, wiRes] = await Promise.all([
    devhubApi.listReqs(),
    devhubApi.listRepos(),
    devhubApi.listWorkItems(selectedReqId.value),
  ]);
  reqs.value = reqRes.items ?? [];
  repos.value = repoRes.items ?? [];
  workItems.value = wiRes.items ?? [];

  const targetReq = selectedReqId.value || reqs.value[0]?.id;
  if (targetReq) {
    const covRes = await devhubApi.getACCoverage(targetReq);
    acCoverage.value = covRes.ac_coverage ?? [];
    codeReviews.value = covRes.code_reviews ?? [];
  }
}

async function claimItem(id: string) {
  await devhubApi.workItemAction({ action: 'claim', work_item_id: id });
  message.success('已领取工位');
  await loadData();
}

function openLinkCommit(id: string) {
  linkForm.value = {
    work_item_id: id,
    repo_id: repos.value[0]?.id ?? '',
    commit_sha: '',
    ac_refs: '',
    verify_passed: true,
    note: '',
  };
  linkModalOpen.value = true;
}

async function submitLinkCommit() {
  if (!linkForm.value.repo_id || !linkForm.value.commit_sha.trim()) {
    message.warning('请选择仓库并填写 Commit SHA');
    return;
  }
  const acs = linkForm.value.ac_refs
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);
  await devhubApi.workItemAction({
    action: 'link_commit',
    work_item_id: linkForm.value.work_item_id,
    repo_id: linkForm.value.repo_id,
    commit_sha: linkForm.value.commit_sha.trim(),
    ac_refs: acs,
    verify_passed: linkForm.value.verify_passed,
    note: linkForm.value.note,
  });
  linkModalOpen.value = false;
  message.success('已关联 commit 并自动刷新实现回执');
  await loadData();
}

async function submitItem(id: string) {
  await devhubApi.workItemAction({ action: 'submit', work_item_id: id });
  message.success('已提交评审');
  await loadData();
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between border-b border-gray-200 pb-3">
      <div>
        <h2 class="text-lg font-semibold">开发工位与 AC 实现覆盖矩阵</h2>
        <p class="text-xs text-gray-500">
          在 IDE 写代码（人工或 AI 皆可），在此领工位、关联 commit（自动物化实现回执）并查看 AC 覆盖与代码锚定评审
        </p>
      </div>
      <Select
        v-model:value="selectedReqId"
        allow-clear
        placeholder="按大需求筛选"
        style="width: 240px"
        @change="loadData"
      >
        <Select.Option v-for="r in reqs" :key="r.id" :value="r.id">
          {{ r.key }} · {{ r.title }}
        </Select.Option>
      </Select>
    </div>

    <h3 class="mb-2 text-sm font-semibold">工位队列（{{ workItems.length }}）</h3>
    <Table :columns="itemCols" :data-source="workItems" row-key="work_item_id" size="middle" :pagination="false">
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'state'">
          <Tag>{{ record.state }}</Tag>
        </template>
        <template v-else-if="column.key === 'action'">
          <Space :size="4">
            <Button v-if="record.state === 'pending'" size="small" type="link" @click="claimItem(record.work_item_id)">
              领工位
            </Button>
            <Button size="small" type="link" @click="openLinkCommit(record.work_item_id)">
              关联 Commit
            </Button>
            <Button size="small" type="link" @click="submitItem(record.work_item_id)">
              提交评审
            </Button>
          </Space>
        </template>
      </template>
    </Table>

    <div class="mt-6 grid grid-cols-12 gap-4">
      <div class="col-span-7">
        <h3 class="mb-2 text-sm font-semibold">AC 实现覆盖矩阵（还有哪条没做？）</h3>
        <Table :columns="covCols" :data-source="acCoverage" row-key="ac_ref" size="small" :pagination="false">
          <template #bodyCell="{ column, record }">
            <template v-if="column.key === 'coverage_state'">
              <Tag :color="record.coverage_state === 'reviewed' ? 'green' : record.coverage_state === 'not_started' ? 'red' : 'blue'">
                {{ record.coverage_state }}
              </Tag>
            </template>
            <template v-else-if="column.key === 'latest_commit'">
              <span class="font-mono text-xs">{{ record.latest_commit ? record.latest_commit.slice(0, 10) : '-' }}</span>
            </template>
          </template>
        </Table>
      </div>
      <div class="col-span-5">
        <h3 class="mb-2 text-sm font-semibold">代码锚定评审意见（{{ codeReviews.length }}）</h3>
        <div class="space-y-2">
          <div v-for="c in codeReviews" :key="c.comment_id" class="rounded border border-gray-200 p-2.5 text-xs">
            <div class="flex items-center justify-between">
              <span class="font-mono font-semibold text-gray-800">{{ c.code_ref }}</span>
              <Tag :color="c.resolved ? 'green' : 'orange'" class="m-0">
                {{ c.resolved ? '已解决' : '待处理' }}
              </Tag>
            </div>
            <div class="mt-1 text-gray-700">{{ c.content }}</div>
            <div class="mt-1 text-gray-400">{{ c.author_id }} · {{ c.ac_ref || '未关联 AC' }}</div>
          </div>
          <div v-if="codeReviews.length === 0" class="text-xs text-gray-400">暂无代码锚定评审意见</div>
        </div>
      </div>
    </div>

    <Modal v-model:open="linkModalOpen" title="关联实现 Commit（自动物化实现回执）" @ok="submitLinkCommit">
      <Form layout="vertical">
        <Form.Item label="所属仓库" required>
          <Select v-model:value="linkForm.repo_id">
            <Select.Option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</Select.Option>
          </Select>
        </Form.Item>
        <Form.Item label="Commit SHA" required>
          <Input v-model:value="linkForm.commit_sha" placeholder="a1b2c3d..." />
        </Form.Item>
        <Form.Item label="本次覆盖的 AC（逗号分隔）">
          <Input v-model:value="linkForm.ac_refs" placeholder="ac.1, ac.2" />
        </Form.Item>
        <Form.Item label="验证命令（verify_cmd / 测试）已通过">
          <Switch v-model:checked="linkForm.verify_passed" />
        </Form.Item>
        <Form.Item label="提交说明">
          <Input v-model:value="linkForm.note" placeholder="完成订单导出退款状态筛选" />
        </Form.Item>
      </Form>
    </Modal>
  </div>
</template>
