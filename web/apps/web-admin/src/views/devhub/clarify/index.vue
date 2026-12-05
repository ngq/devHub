<script setup lang="ts">
import type {
  Assumption,
  DriftStatus,
  EntryState,
  GateResult,
  ReqSummary,
  Resolution,
} from '#/api/devhub';

import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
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

const createEntryOpen = ref(false);
const entryForm = ref({
  code: '',
  group_key: 'general',
  severity: 'high',
  title: '',
  body_md: '',
});

const reqInfo = ref<ReqSummary | null>(null);
const entries = ref<EntryState[]>([]);
const activeEntryId = ref<string>('');
const resolutions = ref<Resolution[]>([]);
const assumptions = ref<Assumption[]>([]);
const drifts = ref<DriftStatus[]>([]);
const gateResult = ref<GateResult | null>(null);

const filterSeverity = ref<string | undefined>(undefined);
const filterState = ref<string | undefined>(undefined);

const conclusionDraft = ref('');
const evidenceDraft = ref('');
const conflictState = ref<any>(null);
const submitting = ref(false);

const activeEntry = computed(() =>
  entries.value.find((e) => e.entry_id === activeEntryId.value),
);

function draftKey(entryId: string) {
  return `devhub_draft_${entryId}`;
}

watch(activeEntryId, async (id) => {
  conflictState.value = null;
  if (!id) {
    resolutions.value = [];
    return;
  }
  conclusionDraft.value = localStorage.getItem(draftKey(id)) ?? '';
  evidenceDraft.value = '';
  const res = await devhubApi.listResolutions(id);
  resolutions.value = res.items ?? [];
});

watch(conclusionDraft, (val) => {
  if (activeEntryId.value) {
    if (val) localStorage.setItem(draftKey(activeEntryId.value), val);
    else localStorage.removeItem(draftKey(activeEntryId.value));
  }
});

async function loadAll() {
  if (!reqId.value) return;
  const [reqRes, entRes, asmRes, driftRes] = await Promise.all([
    devhubApi.getReq(reqId.value),
    devhubApi.listEntries(reqId.value, {
      severity: filterSeverity.value,
      state: filterState.value,
    }),
    devhubApi.listAssumptions(reqId.value),
    devhubApi.getDriftStatus(reqId.value),
  ]);
  reqInfo.value = reqRes;
  entries.value = entRes.items ?? [];
  assumptions.value = asmRes.items ?? [];
  drifts.value = driftRes.items ?? [];
  if (!activeEntryId.value && entries.value.length > 0) {
    activeEntryId.value = entries.value[0]!.entry_id;
  }
}

async function submitResolve(action: 'resolved' | 'comment' | 'ack_reply', advanceNext = false) {
  const cur = activeEntry.value;
  if (!cur) return;
  submitting.value = true;
  conflictState.value = null;
  try {
    const resp = await devhubApi.resolveEntry(cur.entry_id, {
      action,
      conclusion: conclusionDraft.value,
      evidence: evidenceDraft.value,
      base_rev: cur.rev,
      base_hash: cur.current_hash,
    });
    if (resp && resp.ok === false && resp.conflict) {
      conflictState.value = resp.conflict;
      message.warning('检测到并发更新，已保留你的草稿，请对比合并');
      return;
    }
    localStorage.removeItem(draftKey(cur.entry_id));
    conclusionDraft.value = '';
    evidenceDraft.value = '';
    message.success(action === 'resolved' ? '澄清结论已记录' : '已提交');
    await loadAll();
    const res = await devhubApi.listResolutions(cur.entry_id);
    resolutions.value = res.items ?? [];

    if (advanceNext) {
      const idx = entries.value.findIndex((e) => e.entry_id === cur.entry_id);
      if (idx >= 0 && idx + 1 < entries.value.length) {
        activeEntryId.value = entries.value[idx + 1]!.entry_id;
      }
    }
  } finally {
    submitting.value = false;
  }
}

async function keepOriginalConclusion() {
  const cur = activeEntry.value;
  const latest = [...resolutions.value].reverse().find((r) => r.action === 'resolved');
  if (!cur || !latest) return;
  conclusionDraft.value = latest.conclusion;
  evidenceDraft.value = '核对无实质变更 · 维持原结论';
  await submitResolve('resolved', true);
}

function mergeConflictToDraft(mode: 'append' | 'replace') {
  const latestText = conflictState.value?.latest_resolution?.conclusion ?? '';
  if (mode === 'replace') {
    conclusionDraft.value = latestText;
  } else if (latestText) {
    conclusionDraft.value = `${latestText}\n\n${conclusionDraft.value}`.trim();
  }
  if (conflictState.value?.current_entry && activeEntry.value) {
    activeEntry.value.rev = conflictState.value.current_entry.rev;
    activeEntry.value.current_hash = conflictState.value.current_entry.current_hash;
  }
  conflictState.value = null;
}

async function runGateCheck(stage = 's2_freeze') {
  gateResult.value = await devhubApi.checkGate(reqId.value, stage);
}

async function runDriftCheck() {
  await devhubApi.runDriftCheck(reqId.value);
  message.success('Git 两级漂移探测已完成');
  const driftRes = await devhubApi.getDriftStatus(reqId.value);
  drifts.value = driftRes.items ?? [];
}

async function handleFreeze() {
  const res = await devhubApi.advanceStage(reqId.value, 's2_freeze', '冻结需求基线');
  gateResult.value = res;
  if (res.passed) {
    message.success('门禁通过，需求基线已冻结');
    await loadAll();
  } else {
    message.warning(`冻结被拦截：还有 ${res.missing.length} 项硬门未满足`);
  }
}

async function toggleAssumption(asm: Assumption, status: Assumption['status']) {
  await devhubApi.updateAssumptionStatus(asm.id, status);
  message.success('假设状态已更新');
  const asmRes = await devhubApi.listAssumptions(reqId.value);
  assumptions.value = asmRes.items ?? [];
}

async function createManualEntry() {
  if (!entryForm.value.code.trim() || !entryForm.value.title.trim()) {
    message.warning('请填写条目编号与标题');
    return;
  }
  await devhubApi.batchUpsertClarify(reqId.value, {
    entries: [entryForm.value],
  });
  message.success('澄清条目已创建');
  createEntryOpen.value = false;
  entryForm.value = { code: '', group_key: 'general', severity: 'high', title: '', body_md: '' };
  await loadAll();
}

async function markAppliedManual() {
  const cur = activeEntry.value;
  if (!cur || !cur.latest_resolution_id) return;
  const resp = await devhubApi.resolveEntry(cur.entry_id, {
    action: 'applied',
    resolution_id: cur.latest_resolution_id,
    note: '人工在 Web 端标记已合入 req_spec 基线',
  });
  if (resp && resp.ok === false && resp.conflict) {
    message.warning(resp.conflict.message);
    return;
  }
  message.success('已标记合入基线（applied）');
  await loadAll();
}

function handleKeydown(e: KeyboardEvent) {
  const tag = (e.target as HTMLElement)?.tagName;
  if (tag === 'INPUT' || tag === 'TEXTAREA') {
    if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
      e.preventDefault();
      submitResolve('resolved', true);
    }
    return;
  }
  const idx = entries.value.findIndex((x) => x.entry_id === activeEntryId.value);
  if (e.key === 'j' && idx + 1 < entries.value.length) {
    activeEntryId.value = entries.value[idx + 1]!.entry_id;
  } else if (e.key === 'k' && idx > 0) {
    activeEntryId.value = entries.value[idx - 1]!.entry_id;
  }
}

onMounted(() => {
  loadAll();
  window.addEventListener('keydown', handleKeydown);
});
onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown);
});
</script>

<template>
  <div class="flex h-[calc(100vh-110px)] flex-col bg-white">
    <!-- 顶栏：需求状态 + 门禁灯 + 漂移探测 -->
    <div class="flex items-center justify-between border-b border-gray-200 px-4 py-2.5">
      <div class="flex items-center gap-3">
        <span class="font-mono text-sm font-semibold">{{ reqInfo?.key }}</span>
        <span class="text-sm font-medium">{{ reqInfo?.title }}</span>
        <Tag>{{ reqInfo?.current_stage }}</Tag>
        <Tag>{{ reqInfo?.version }}</Tag>
      </div>
      <Space>
        <Button size="small" @click="createEntryOpen = true">+ 新建条目</Button>
        <Button size="small" @click="router.push(`/devhub/reqs/${reqId}/artifacts`)">
          契约与产物
        </Button>
        <Button size="small" @click="router.push(`/devhub/reqs/${reqId}/plan`)">
          实施计划
        </Button>
        <Button size="small" @click="runDriftCheck">检查代码漂移</Button>
        <Button size="small" @click="runGateCheck('s2_freeze')">检查冻结门禁</Button>
        <Button size="small" type="primary" @click="handleFreeze">冻结基线</Button>
      </Space>
    </div>

    <!-- 三栏工作台 -->
    <div class="grid flex-1 grid-cols-12 overflow-hidden">
      <!-- 左栏：按严重度/状态筛选的条目队列 -->
      <div class="col-span-3 flex flex-col border-r border-gray-200 bg-gray-50/50">
        <div class="flex gap-2 border-b border-gray-200 p-2">
          <Select
            v-model:value="filterSeverity"
            allow-clear
            placeholder="严重度"
            size="small"
            class="flex-1"
            @change="loadAll"
          >
            <Select.Option value="blocking">阻塞</Select.Option>
            <Select.Option value="high">高</Select.Option>
            <Select.Option value="medium">中</Select.Option>
            <Select.Option value="low">低</Select.Option>
          </Select>
          <Select
            v-model:value="filterState"
            allow-clear
            placeholder="状态"
            size="small"
            class="flex-1"
            @change="loadAll"
          >
            <Select.Option value="open">未澄清</Select.Option>
            <Select.Option value="stale">需复核</Select.Option>
            <Select.Option value="clarified">已澄清</Select.Option>
          </Select>
        </div>
        <div class="flex-1 overflow-y-auto">
          <div
            v-for="item in entries"
            :key="item.entry_id"
            class="cursor-pointer border-b border-gray-200 px-3 py-2.5 text-sm transition-colors hover:bg-gray-100"
            :class="item.entry_id === activeEntryId ? 'bg-gray-100 shadow-[inset_3px_0_0_#111]' : ''"
            @click="activeEntryId = item.entry_id"
          >
            <div class="flex items-center justify-between">
              <span class="font-mono text-xs font-semibold">{{ item.code }}</span>
              <Space :size="4">
                <Tag v-if="item.severity === 'blocking'" color="red" class="m-0">阻塞</Tag>
                <Tag v-else-if="item.severity === 'high'" color="volcano" class="m-0">高</Tag>
                <Tag v-if="item.state === 'stale'" color="error" class="m-0">需复核</Tag>
                <Tag v-else-if="item.state === 'clarified'" color="success" class="m-0">已澄清</Tag>
                <Tag v-else class="m-0">未澄清</Tag>
              </Space>
            </div>
            <div class="mt-1 truncate font-medium text-gray-800">{{ item.title }}</div>
            <div class="mt-1 flex items-center gap-2 text-xs text-gray-400">
              <span>{{ item.group_key }}</span>
              <span v-if="item.awaiting_reply" class="font-medium text-amber-600">· 待回复</span>
              <span v-if="item.applied" class="text-green-600">· 已合入</span>
            </div>
          </div>
        </div>
      </div>

      <!-- 中栏：条目正文 + 历史 + 三段式结论提交（含 409 并排合并） -->
      <div class="col-span-6 flex flex-col overflow-y-auto p-5">
        <template v-if="activeEntry">
          <div class="mb-2 flex items-center gap-2 text-xs text-gray-500">
            <span class="font-mono border border-gray-300 px-1.5 py-0.5">{{ activeEntry.code }}</span>
            <span>分组：{{ activeEntry.group_key }}</span>
            <span>rev {{ activeEntry.rev }}</span>
          </div>
          <h3 class="text-lg font-semibold text-gray-900">{{ activeEntry.title }}</h3>

          <Alert
            v-if="activeEntry.state === 'stale'"
            class="mt-3"
            type="error"
            show-icon
            message="该条目原文在上次澄清后已变动（需复核）"
          >
            <template #action>
              <Button size="small" @click="keepOriginalConclusion">
                核对无实质变更 · 维持原结论
              </Button>
            </template>
          </Alert>

          <pre class="mt-3 whitespace-pre-wrap rounded border border-gray-200 bg-gray-50 p-3 font-sans text-sm leading-relaxed text-gray-800">{{ activeEntry.body_md || '（暂无条目正文）' }}</pre>

          <Divider class="my-4" />

          <!-- 409 并发冲突并排合并提示 -->
          <div v-if="conflictState" class="mb-4 rounded border border-red-300 bg-red-50 p-3">
            <div class="text-sm font-semibold text-red-700">{{ conflictState.message }}</div>
            <div class="mt-2 grid grid-cols-2 gap-3 text-xs">
              <div class="rounded border border-gray-200 bg-white p-2">
                <div class="mb-1 font-semibold text-gray-600">他人最新结论</div>
                <div>{{ conflictState.latest_resolution?.conclusion || '（无）' }}</div>
              </div>
              <div class="rounded border border-gray-200 bg-white p-2">
                <div class="mb-1 font-semibold text-gray-600">你的草稿（已保留）</div>
                <div>{{ conclusionDraft }}</div>
              </div>
            </div>
            <Space class="mt-2">
              <Button size="small" @click="mergeConflictToDraft('append')">追加到草稿</Button>
              <Button size="small" @click="mergeConflictToDraft('replace')">覆盖草稿</Button>
            </Space>
          </div>

          <div class="space-y-2">
            <Input.TextArea
              v-model:value="conclusionDraft"
              :rows="4"
              placeholder="输入澄清结论（Ctrl+Enter 提交并继续下一条；J/K 切换条目）"
            />
            <Input v-model:value="evidenceDraft" placeholder="依据 / 探询文档位置（选填）" />
            <div class="flex items-center justify-between pt-1">
              <Space>
                <Button
                  type="primary"
                  :loading="submitting"
                  @click="submitResolve('resolved', true)"
                >
                  提交结论并继续
                </Button>
                <Button :loading="submitting" @click="submitResolve('comment', false)">
                  发表追问评论
                </Button>
                <Button
                  v-if="activeEntry.awaiting_reply"
                  :loading="submitting"
                  @click="submitResolve('ack_reply', false)"
                >
                  标记已答复（结论不变）
                </Button>
                <Button
                  v-if="activeEntry.state === 'clarified' && !activeEntry.applied && !activeEntry.awaiting_reply"
                  :loading="submitting"
                  @click="markAppliedManual"
                >
                  标记已合入基线 (applied)
                </Button>
              </Space>
            </div>
          </div>

          <Divider class="my-4" />
          <div class="text-xs font-semibold text-gray-500">处理时间线（只追加留痕）</div>
          <div class="mt-2 space-y-2">
            <div
              v-for="r in resolutions"
              :key="r.id"
              class="rounded border border-gray-200 px-3 py-2 text-xs"
            >
              <div class="flex items-center justify-between text-gray-500">
                <span>{{ r.resolved_by }} ({{ r.actor_role }}) · {{ r.action }}</span>
                <span>{{ r.resolved_at }}</span>
              </div>
              <div class="mt-1 text-sm text-gray-800">{{ r.conclusion }}</div>
              <div v-if="r.evidence" class="mt-1 text-gray-500">依据：{{ r.evidence }}</div>
            </div>
          </div>
        </template>
        <div v-else class="flex h-full items-center justify-center text-sm text-gray-400">
          请在左侧选择条目，或点击顶部「+ 新建条目」直接录入（也可由 AI 通过 MCP 导入）
        </div>
      </div>

      <!-- 右栏：门禁缺失清单 + 漂移状态 + 假设清单 -->
      <div class="col-span-3 overflow-y-auto border-l border-gray-200 bg-gray-50/40 p-3 text-xs">
        <div class="font-semibold text-gray-700">门禁状态</div>
        <div v-if="gateResult" class="mt-2 space-y-1.5">
          <Tag :color="gateResult.passed ? 'green' : 'red'">
            {{ gateResult.stage }} · {{ gateResult.passed ? '通过' : `拦截 (${gateResult.missing.length})` }}
          </Tag>
          <div
            v-for="(m, idx) in gateResult.missing"
            :key="idx"
            class="rounded border border-red-200 bg-red-50 p-2 text-red-700"
          >
            <div class="font-mono font-semibold">{{ m.type }} · {{ m.target }}</div>
            <div>{{ m.desc }}</div>
          </div>
        </div>
        <div v-else class="mt-1 text-gray-400">点击顶部「检查冻结门禁」查看实时判据</div>

        <Divider class="my-3" />
        <div class="font-semibold text-gray-700">代码库漂移状态</div>
        <div class="mt-2 space-y-1.5">
          <div
            v-for="d in drifts"
            :key="d.grounding_id"
            class="rounded border border-gray-200 bg-white p-2"
          >
            <div class="flex items-center justify-between">
              <span class="font-mono">{{ d.base_commit.slice(0, 7) }}</span>
              <Tag
                :color="
                  d.drift_status === 'clean'
                    ? 'green'
                    : d.drift_status === 'symbol'
                      ? 'red'
                      : 'orange'
                "
              >
                {{ d.drift_status }}
              </Tag>
            </div>
            <div class="mt-1 text-gray-600">{{ d.drift_reason }}</div>
          </div>
          <div v-if="drifts.length === 0" class="text-gray-400">暂无接地记录</div>
        </div>

        <Divider class="my-3" />
        <div class="font-semibold text-gray-700">AI 假设清单（{{ assumptions.length }}）</div>
        <div class="mt-2 space-y-2">
          <div
            v-for="asm in assumptions"
            :key="asm.id"
            class="rounded border border-gray-200 bg-white p-2"
          >
            <div class="font-medium text-gray-800">{{ asm.decision }}</div>
            <div v-if="asm.trigger_cond" class="mt-1 text-gray-500">
              触发反驳：{{ asm.trigger_cond }}
            </div>
            <div class="mt-1.5 flex items-center justify-between">
              <Tag class="m-0">{{ asm.status }}</Tag>
              <Space :size="4">
                <Button size="small" type="link" @click="toggleAssumption(asm, 'accepted')">
                  采纳
                </Button>
                <Button
                  size="small"
                  type="link"
                  danger
                  @click="toggleAssumption(asm, 'rejected')"
                >
                  推翻
                </Button>
              </Space>
            </div>
          </div>
        </div>
      </div>
    </div>

    <Modal v-model:open="createEntryOpen" title="新建待澄清条目（人工录入）" @ok="createManualEntry">
      <Form layout="vertical">
        <Form.Item label="条目编号（如 L1 / R1）" required>
          <Input v-model:value="entryForm.code" placeholder="L1" />
        </Form.Item>
        <Form.Item label="模块分组">
          <Input v-model:value="entryForm.group_key" placeholder="订单导出" />
        </Form.Item>
        <Form.Item label="严重度">
          <Select v-model:value="entryForm.severity">
            <Select.Option value="blocking">阻塞</Select.Option>
            <Select.Option value="high">高</Select.Option>
            <Select.Option value="medium">中</Select.Option>
            <Select.Option value="low">低</Select.Option>
          </Select>
        </Form.Item>
        <Form.Item label="标题" required>
          <Input v-model:value="entryForm.title" placeholder="导出范围是否包含退款单" />
        </Form.Item>
        <Form.Item label="正文（建议三段式：现状 / 影响 / 待确认）">
          <Input.TextArea v-model:value="entryForm.body_md" :rows="5" />
        </Form.Item>
      </Form>
    </Modal>
  </div>
</template>
