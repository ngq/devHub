<template>
  <div v-if="!reqId" class="empty-box">
    <div class="empty-box__num">0</div>
    <p>当前还没有选中的需求</p>
    <p class="muted" style="font-size: 13px">请先在「需求与门禁」中创建一个中大型需求，或从顶部下拉栏切换。</p>
    <router-link to="/reqs" class="btn btn--primary" style="margin-top: 8px">前往创建需求</router-link>
  </div>

  <div v-else class="triage-shell">
    <!-- Full-width Horizontal Group Rail (spec-clarify style) -->
    <nav class="group-rail" aria-label="模块分组">
      <span class="muted" style="font-size: 11px; font-weight: 600; margin-right: 4px">模块</span>
      <button
        type="button"
        class="group-pill"
        :class="{ 'is-active': selectedGroup === '' }"
        @click="selectedGroup = ''"
      >
        <span>全部</span>
        <span class="group-pill__count">{{ clarifiedCount }}/{{ entries.length }}</span>
      </button>
      <button
        v-for="g in groups"
        :key="g.key"
        type="button"
        class="group-pill"
        :class="{ 'is-active': selectedGroup === g.key }"
        @click="selectedGroup = g.key"
      >
        <span>{{ g.key }}</span>
        <span class="group-pill__count">{{ g.done }}/{{ g.total }}</span>
      </button>

      <div style="margin-left: auto" class="row">
        <div class="progress-inline" :title="`已澄清 ${clarifiedCount}/${entries.length}，待回复 ${awaitingCount}`">
          <span>已澄清</span>
          <div class="progress-track">
            <div class="progress-fill" :style="{ width: `${progressPercent}%` }" />
          </div>
          <span class="mono">{{ clarifiedCount }}/{{ entries.length }}</span>
          <span v-if="awaitingCount > 0" class="tag tag--awaiting">
            <span class="tag__dot" />{{ awaitingCount }} 待回复
          </span>
        </div>
        <button type="button" class="btn btn--sm" @click="showAssumptions = !showAssumptions">
          假设清单 ({{ unverifiedAssumptions }})
        </button>
        <button type="button" class="btn btn--primary btn--sm" @click="openCreateModal">
          + 新建澄清
        </button>
      </div>
    </nav>

    <!-- Master-Detail Split Panes -->
    <div class="triage-panes">
      <!-- Left Master Queue (368px) -->
      <aside class="triage-master">
        <div class="master-head">
          <nav class="status-tabs" aria-label="状态筛选">
            <button
              v-for="tab in statusTabs"
              :key="tab.key"
              type="button"
              class="status-tab"
              :class="{ 'is-active': statusFilter === tab.key }"
              @click="statusFilter = tab.key"
            >
              <span>{{ tab.label }}</span>
              <span class="mono" style="font-size: 11px; opacity: 0.7">{{ tab.count }}</span>
            </button>
          </nav>

          <div class="row" style="gap: 6px">
            <input
              ref="searchInputRef"
              v-model="keyword"
              class="input"
              type="search"
              placeholder="搜索编号、标题或引用（按 / 聚焦）"
              style="height: 28px; font-size: 12px"
            />
          </div>

          <div class="row" style="gap: 6px">
            <select v-model="severityFilter" class="select" style="height: 26px; padding: 0 6px; font-size: 12px">
              <option value="">全部严重度</option>
              <option value="blocking">blocking（阻断）</option>
              <option value="high">high（高）</option>
              <option value="medium">medium（中）</option>
              <option value="low">low（低）</option>
            </select>
            <select v-model="appliedFilter" class="select" style="height: 26px; padding: 0 6px; font-size: 12px">
              <option value="">全部落地状态</option>
              <option value="unapplied">未落地</option>
              <option value="applied">已落地</option>
            </select>
            <button
              v-if="hasActiveFilter"
              type="button"
              class="btn btn--ghost btn--sm"
              @click="resetFilters"
            >
              重置
            </button>
          </div>
        </div>

        <div class="master-list">
          <div v-if="loadingEntries" class="empty-box" style="padding: 28px 12px">加载中…</div>
          <div v-else-if="!filteredEntries.length" class="empty-box" style="padding: 36px 14px">
            <div class="empty-box__num">0</div>
            <p style="margin: 4px 0; font-size: 13px">当前筛选下暂无条目</p>
            <p class="muted" style="margin: 0; font-size: 12px">可切换状态或点击「+ 新建澄清」手动录入。</p>
          </div>
          <div
            v-for="item in filteredEntries"
            :key="item.entry_id"
            class="queue-item"
            :class="{ 'is-selected': selectedEntry?.entry_id === item.entry_id }"
            @click="selectEntry(item)"
          >
            <div class="queue-item__top">
              <span class="queue-item__code">{{ item.code }}</span>
              <div class="row" style="gap: 4px">
                <span class="tag" :class="`tag--sev-${item.severity}`">{{ item.severity }}</span>
                <span class="tag" :class="`tag--${item.state}`">
                  <span class="tag__dot" />{{ stateLabel(item.state) }}
                </span>
              </div>
            </div>
            <div class="queue-item__title">{{ item.title }}</div>
            <div class="queue-item__meta">
              <span class="tag">{{ item.group_key || 'general' }}</span>
              <span v-if="item.awaiting_reply" class="tag tag--awaiting">
                <span class="tag__dot" />待回复
              </span>
              <span v-if="item.applied" class="tag tag--applied">已落地</span>
              <span class="mono muted" style="font-size: 10px; margin-left: auto">rev {{ item.rev }}</span>
            </div>
          </div>
        </div>
      </aside>

      <!-- Right Detail Reading & Resolution Pane -->
      <section class="triage-detail">
        <!-- Assumptions Collapsible Strip -->
        <div v-if="showAssumptions" class="card card--muted" style="margin: 0 auto 18px; max-width: 860px">
          <div class="row row--between" style="margin-bottom: 10px">
            <span class="section-label" style="margin: 0">AI / 业务假设清单（确认或驳回）</span>
            <button type="button" class="btn btn--ghost btn--sm" @click="showAssumptions = false">收起</button>
          </div>
          <div v-if="!assumptions.length" class="muted" style="font-size: 12px">暂无假设记录。</div>
          <table v-else class="grid-table">
            <thead>
              <tr>
                <th style="width: 90px">编号</th>
                <th>假设陈述</th>
                <th style="width: 110px">状态</th>
                <th style="width: 150px">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="a in assumptions" :key="a.id">
                <td class="mono">{{ a.code }}</td>
                <td>
                  <div>{{ a.statement }}</div>
                  <div v-if="a.impact" class="muted" style="font-size: 12px">影响：{{ a.impact }}</div>
                </td>
                <td><span class="tag">{{ a.status }}</span></td>
                <td>
                  <div class="row" style="gap: 4px">
                    <button
                      type="button"
                      class="btn btn--sm"
                      :disabled="a.status === 'confirmed'"
                      @click="setAssumption(a.id, 'confirmed')"
                    >
                      确认
                    </button>
                    <button
                      type="button"
                      class="btn btn--sm btn--danger"
                      :disabled="a.status === 'rejected'"
                      @click="setAssumption(a.id, 'rejected')"
                    >
                      驳回
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div v-if="!selectedEntry" class="empty-box">
          <div class="empty-box__num">0</div>
          <p>选择左侧一条澄清项开始审阅与决议</p>
          <p class="muted" style="font-size: 12px">
            快捷键：<span class="kbd">J</span> / <span class="kbd">K</span> 切换条目 ·
            <span class="kbd">/</span> 搜索 · <span class="kbd">⌘↵</span> 提交结论
          </p>
        </div>

        <div v-else class="detail-container">
          <!-- Detail Header -->
          <div class="row row--between row--wrap" style="border-bottom: 1px solid var(--rule); padding-bottom: 14px">
            <div style="min-width: 0; flex: 1">
              <div class="row row--wrap" style="gap: 6px; margin-bottom: 6px">
                <span class="mono" style="font-size: 12px; font-weight: 600">{{ selectedEntry.code }}</span>
                <span class="tag" :class="`tag--${selectedEntry.state}`">
                  <span class="tag__dot" />{{ stateLabel(selectedEntry.state) }}
                </span>
                <span class="tag" :class="`tag--sev-${selectedEntry.severity}`">
                  {{ selectedEntry.severity }}
                </span>
                <span class="tag">{{ selectedEntry.group_key || 'general' }}</span>
                <span v-if="selectedEntry.awaiting_reply" class="tag tag--awaiting">
                  <span class="tag__dot" />待回复
                </span>
                <span v-if="selectedEntry.applied" class="tag tag--applied">已落地</span>
                <span class="mono muted" style="font-size: 11px">
                  rev {{ selectedEntry.rev }} · {{ (selectedEntry.content_hash || '').slice(0, 8) }}
                </span>
              </div>
              <h2 style="margin: 0; font-size: 20px; font-weight: 600; line-height: 1.35">
                {{ selectedEntry.title }}
              </h2>
            </div>

            <div class="row" style="gap: 6px">
              <button type="button" class="btn btn--sm" :disabled="selectedIndex <= 0" @click="stepEntry(-1)">
                ← 上一条
              </button>
              <button
                type="button"
                class="btn btn--sm"
                :disabled="selectedIndex < 0 || selectedIndex >= filteredEntries.length - 1"
                @click="stepEntry(1)"
              >
                下一条 →
              </button>
            </div>
          </div>

          <!-- Problem Body & Code Reference -->
          <div class="card">
            <div class="row row--between" style="margin-bottom: 8px">
              <span class="section-label" style="margin: 0">问题描述与上下文</span>
              <span v-if="selectedEntry.source_ref" class="mono muted" style="font-size: 12px">
                引用：{{ selectedEntry.source_ref }}
              </span>
            </div>
            <pre class="code-box" style="background: transparent; border: none; padding: 0; font-family: var(--font-sans); font-size: 14px">{{ selectedEntry.body_md || '（暂无详细正文描述，可在下方补充讨论或决议）' }}</pre>
          </div>

          <!-- 409 Side-by-Side Merge Conflict Drawer -->
          <div v-if="conflictData" class="alert alert--danger">
            <div class="row row--between" style="margin-bottom: 8px">
              <strong>并发写入冲突（409 基线已更新）</strong>
              <button type="button" class="btn btn--sm" @click="conflictData = null">关闭</button>
            </div>
            <p style="margin: 0 0 10px; font-size: 12px">
              你在编辑期间，服务端该条目已更新为新版本。请对照两侧内容后决定是否基于最新基线重新提交：
            </p>
            <div class="merge-grid">
              <div class="card">
                <div class="section-label">你的待提交内容</div>
                <pre class="code-box">{{ formConclusion }}</pre>
              </div>
              <div class="card">
                <div class="section-label">服务端最新基线</div>
                <pre class="code-box">{{ JSON.stringify(conflictData, null, 2) }}</pre>
              </div>
            </div>
            <div class="row" style="margin-top: 10px">
              <button type="button" class="btn btn--primary btn--sm" @click="reloadAndRetry">
                拉取最新基线并重试提交
              </button>
            </div>
          </div>

          <!-- Resolution & Discussion Timeline -->
          <div>
            <div class="row row--between" style="margin-bottom: 8px">
              <span class="section-label" style="margin: 0">决议与讨论记录 ({{ resolutions.length }})</span>
              <button
                v-if="selectedEntry.state === 'clarified' && !selectedEntry.applied"
                type="button"
                class="btn btn--sm"
                :disabled="submitting"
                @click="markApplied"
              >
                ✓ 人工标记已落地 (applied)
              </button>
            </div>

            <div v-if="!resolutions.length" class="card card--muted muted" style="font-size: 13px">
              尚无决议或讨论记录。在下方提交澄清结论后，条目将自动转为「已澄清」。
            </div>

            <div v-else style="display: flex; flex-direction: column; gap: 8px">
              <div v-for="res in resolutions" :key="res.id" class="card card--muted" style="padding: 12px 14px">
                <div class="row row--between" style="margin-bottom: 6px; font-size: 12px">
                  <div class="row" style="gap: 6px">
                    <span class="tag" :class="res.action === 'applied' ? 'tag--applied' : ''">
                      {{ actionLabel(res.action) }}
                    </span>
                    <span class="mono muted">base rev {{ res.base_rev }}</span>
                  </div>
                  <span class="mono muted">{{ formatTime(res.created_at) }}</span>
                </div>
                <div v-if="res.conclusion" style="white-space: pre-wrap; font-size: 13px">
                  {{ res.conclusion }}
                </div>
                <div v-if="res.evidence" class="muted" style="margin-top: 6px; font-size: 12px">
                  依据 / 备注：{{ res.evidence }}
                </div>
              </div>
            </div>
          </div>

          <!-- Action & Resolution Composer -->
          <div class="card">
            <div class="row row--wrap" style="gap: 6px; margin-bottom: 10px">
              <button
                v-for="act in composerActions"
                :key="act.key"
                type="button"
                class="btn btn--sm"
                :class="{ 'btn--primary': formAction === act.key }"
                @click="formAction = act.key"
              >
                {{ act.label }}
              </button>
            </div>

            <div class="field" style="margin-bottom: 10px">
              <textarea
                v-model="formConclusion"
                class="textarea"
                rows="4"
                :placeholder="composerPlaceholder"
                @keydown.meta.enter.prevent="submitResolution"
                @keydown.ctrl.enter.prevent="submitResolution"
              />
            </div>

            <div class="row row--between row--wrap" style="gap: 8px">
              <input
                v-model="formEvidence"
                class="input"
                style="flex: 1; min-width: 220px; height: 30px"
                placeholder="依据或文档链接（选填，如会议纪要 / PR / 规格段落）"
              />
              <div class="row" style="gap: 6px">
                <span class="muted" style="font-size: 11px"><span class="kbd">⌘↵</span> 提交并跳下一条</span>
                <button
                  type="button"
                  class="btn btn--primary"
                  :disabled="submitting || !formConclusion.trim()"
                  @click="submitResolution"
                >
                  {{ submitting ? '提交中…' : '提交' }}
                </button>
              </div>
            </div>
          </div>
        </div>
      </section>
    </div>

    <!-- Manual Create Clarify Entry Modal (Human-AI Parity) -->
    <div v-if="createModalOpen" class="modal-backdrop" @click.self="createModalOpen = false">
      <div class="modal-box">
        <div class="modal-head">
          <h3>手动新建澄清条目</h3>
          <button type="button" class="btn btn--ghost btn--sm" @click="createModalOpen = false">×</button>
        </div>
        <div class="row" style="gap: 10px">
          <div class="field" style="flex: 1">
            <label>条目编号 (code)</label>
            <input v-model="newEntry.code" class="input mono" placeholder="如 Q-001" />
          </div>
          <div class="field" style="flex: 1">
            <label>模块分组 (group_key)</label>
            <input v-model="newEntry.group_key" class="input" placeholder="如 auth / billing" />
          </div>
          <div class="field" style="width: 130px">
            <label>严重度</label>
            <select v-model="newEntry.severity" class="select">
              <option value="blocking">blocking</option>
              <option value="high">high</option>
              <option value="medium">medium</option>
              <option value="low">low</option>
            </select>
          </div>
        </div>
        <div class="field">
          <label>问题标题</label>
          <input v-model="newEntry.title" class="input" placeholder="用业务语言一句话概括待确认问题" />
        </div>
        <div class="field">
          <label>来源引用（选填）</label>
          <input v-model="newEntry.source_ref" class="input mono" placeholder="如 docs/prd.md#L42-L58" />
        </div>
        <div class="field">
          <label>详细说明（现状 / 冲突 / 选项对比）</label>
          <textarea v-model="newEntry.body_md" class="textarea" rows="5" placeholder="描述背景、影响与候选方案…" />
        </div>
        <div class="row" style="justify-content: flex-end">
          <button type="button" class="btn" @click="createModalOpen = false">取消</button>
          <button type="button" class="btn btn--primary" :disabled="creating" @click="createManualEntry">
            {{ creating ? '创建中…' : '创建条目' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { devhubApi, type Assumption, type EntryState, type Resolution } from '@/api/devhub';
import { appStore } from '@/stores/app';

const reqId = computed(() => appStore.activeReqId);
const entries = ref<EntryState[]>([]);
const assumptions = ref<Assumption[]>([]);
const resolutions = ref<Resolution[]>([]);
const loadingEntries = ref(false);
const selectedEntry = ref<EntryState | null>(null);
const showAssumptions = ref(false);

const selectedGroup = ref('');
const statusFilter = ref<'pending' | 'open' | 'stale' | 'awaiting' | 'clarified' | 'all'>('pending');
const severityFilter = ref('');
const appliedFilter = ref('');
const keyword = ref('');
const searchInputRef = ref<HTMLInputElement | null>(null);

const formAction = ref<'resolved' | 'comment' | 'ack_reply' | 'reopened'>('resolved');
const formConclusion = ref('');
const formEvidence = ref('');
const submitting = ref(false);
const conflictData = ref<any>(null);

const createModalOpen = ref(false);
const creating = ref(false);
const newEntry = reactive({
  code: '',
  group_key: 'general',
  severity: 'high' as 'blocking' | 'high' | 'medium' | 'low',
  title: '',
  source_ref: '',
  body_md: '',
});

const composerActions = [
  { key: 'resolved' as const, label: '提交澄清结论' },
  { key: 'comment' as const, label: '讨论 / 追问' },
  { key: 'ack_reply' as const, label: '回复追问' },
  { key: 'reopened' as const, label: '重新打开' },
];

const composerPlaceholder = computed(() => {
  if (formAction.value === 'resolved') return '写下明确的业务决议结论（提交后条目将变为「已澄清」）…';
  if (formAction.value === 'comment') return '提出追问或补充讨论意见…';
  if (formAction.value === 'ack_reply') return '回复追问并消除「待回复」标记…';
  return '说明为何需要重新打开该澄清项…';
});

const groups = computed(() => {
  const map = new Map<string, { key: string; total: number; done: number }>();
  for (const e of entries.value) {
    const k = e.group_key || 'general';
    const cur = map.get(k) || { key: k, total: 0, done: 0 };
    cur.total++;
    if (e.state === 'clarified') cur.done++;
    map.set(k, cur);
  }
  return Array.from(map.values());
});

const clarifiedCount = computed(() => entries.value.filter((e) => e.state === 'clarified').length);
const awaitingCount = computed(() => entries.value.filter((e) => e.awaiting_reply).length);
const progressPercent = computed(() =>
  entries.value.length ? Math.round((clarifiedCount.value / entries.value.length) * 100) : 0,
);
const unverifiedAssumptions = computed(
  () => assumptions.value.filter((a) => a.status === 'unverified').length,
);

function matchesSecondary(e: EntryState) {
  if (selectedGroup.value && (e.group_key || 'general') !== selectedGroup.value) return false;
  if (severityFilter.value && e.severity !== severityFilter.value) return false;
  if (appliedFilter.value === 'applied' && !e.applied) return false;
  if (appliedFilter.value === 'unapplied' && e.applied) return false;
  if (keyword.value.trim()) {
    const q = keyword.value.trim().toLowerCase();
    const hay = `${e.code} ${e.title} ${e.body_md || ''} ${e.source_ref || ''}`.toLowerCase();
    if (!hay.includes(q)) return false;
  }
  return true;
}

function matchesStatus(e: EntryState, tab: string) {
  if (tab === 'all') return true;
  if (tab === 'pending') return e.state !== 'clarified' || e.awaiting_reply;
  if (tab === 'open') return e.state === 'open' || e.state === 'reopened';
  if (tab === 'stale') return e.state === 'stale';
  if (tab === 'awaiting') return e.awaiting_reply;
  if (tab === 'clarified') return e.state === 'clarified';
  return true;
}

const statusTabs = computed(() => {
  const scoped = entries.value.filter(matchesSecondary);
  const count = (t: string) => scoped.filter((e) => matchesStatus(e, t)).length;
  return [
    { key: 'pending' as const, label: '待处理', count: count('pending') },
    { key: 'open' as const, label: '未澄清', count: count('open') },
    { key: 'stale' as const, label: '已过期', count: count('stale') },
    { key: 'awaiting' as const, label: '待回复', count: count('awaiting') },
    { key: 'clarified' as const, label: '已澄清', count: count('clarified') },
    { key: 'all' as const, label: '全部', count: scoped.length },
  ];
});

const filteredEntries = computed(() =>
  entries.value.filter((e) => matchesSecondary(e) && matchesStatus(e, statusFilter.value)),
);

const selectedIndex = computed(() =>
  selectedEntry.value
    ? filteredEntries.value.findIndex((e) => e.entry_id === selectedEntry.value?.entry_id)
    : -1,
);

const hasActiveFilter = computed(
  () => Boolean(selectedGroup.value || severityFilter.value || appliedFilter.value || keyword.value.trim()),
);

function resetFilters() {
  selectedGroup.value = '';
  severityFilter.value = '';
  appliedFilter.value = '';
  keyword.value = '';
}

function stateLabel(s: string) {
  const m: Record<string, string> = {
    open: '未澄清',
    clarified: '已澄清',
    stale: '已过期',
    reopened: '已重开',
  };
  return m[s] || s;
}

function actionLabel(a: string) {
  const m: Record<string, string> = {
    resolved: '澄清结论',
    comment: '讨论 / 追问',
    ack_reply: '回复追问',
    reopened: '重新打开',
    applied: '已落地回执',
  };
  return m[a] || a;
}

function formatTime(t?: string) {
  if (!t) return '';
  return t.replace('T', ' ').slice(0, 19);
}

async function loadData(keepEntryId?: string) {
  if (!reqId.value) return;
  loadingEntries.value = true;
  try {
    const [eRes, aRes] = await Promise.all([
      devhubApi.listEntries(reqId.value),
      devhubApi.listAssumptions(reqId.value).catch(() => ({ items: [] })),
    ]);
    entries.value = eRes.items || [];
    assumptions.value = aRes.items || [];

    const targetId = keepEntryId || selectedEntry.value?.entry_id;
    const found = entries.value.find((e) => e.entry_id === targetId);
    if (found) {
      await selectEntry(found);
    } else if (filteredEntries.value.length) {
      await selectEntry(filteredEntries.value[0]);
    } else if (entries.value.length) {
      statusFilter.value = 'all';
      await selectEntry(entries.value[0]);
    } else {
      selectedEntry.value = null;
      resolutions.value = [];
    }
  } finally {
    loadingEntries.value = false;
  }
}

async function selectEntry(item: EntryState) {
  selectedEntry.value = item;
  conflictData.value = null;
  try {
    const res = await devhubApi.listResolutions(item.entry_id);
    resolutions.value = res.items || [];
  } catch {
    resolutions.value = [];
  }
}

function stepEntry(delta: number) {
  const next = filteredEntries.value[selectedIndex.value + delta];
  if (next) selectEntry(next);
}

async function submitResolution() {
  if (!selectedEntry.value || !formConclusion.value.trim()) return;
  submitting.value = true;
  conflictData.value = null;
  try {
    const current = selectedEntry.value;
    const res = await devhubApi.resolveEntry(current.entry_id, {
      action: formAction.value,
      conclusion: formConclusion.value.trim(),
      evidence: formEvidence.value.trim() || undefined,
      base_rev: current.rev,
      base_hash: current.content_hash,
    });
    if (res && res.ok === false && res.conflict) {
      conflictData.value = res.conflict;
      appStore.notify('检测到并发基线冲突，请对比右侧最新内容', 'danger');
      return;
    }
    formConclusion.value = '';
    formEvidence.value = '';
    appStore.notify('已提交记录');
    const nextCandidate =
      formAction.value === 'resolved'
        ? filteredEntries.value.find((e) => e.entry_id !== current.entry_id)
        : undefined;
    await loadData(nextCandidate?.entry_id || current.entry_id);
  } catch (e: any) {
    appStore.notify(e?.message || '提交失败', 'danger');
  } finally {
    submitting.value = false;
  }
}

async function reloadAndRetry() {
  if (!selectedEntry.value) return;
  await loadData(selectedEntry.value.entry_id);
  conflictData.value = null;
  await submitResolution();
}

async function markApplied() {
  if (!selectedEntry.value) return;
  submitting.value = true;
  try {
    const current = selectedEntry.value;
    await devhubApi.resolveEntry(current.entry_id, {
      action: 'applied',
      resolution_id: current.latest_res_id,
      base_rev: current.rev,
      base_hash: current.content_hash,
      note: '人工确认已合入基线文档',
    });
    appStore.notify('已标记为「已落地」');
    await loadData(current.entry_id);
  } catch (e: any) {
    appStore.notify(e?.message || '标记失败', 'danger');
  } finally {
    submitting.value = false;
  }
}

async function setAssumption(id: string, status: Assumption['status']) {
  try {
    await devhubApi.updateAssumptionStatus(id, status);
    appStore.notify(`假设状态已更新为 ${status}`);
    await loadData(selectedEntry.value?.entry_id);
  } catch (e: any) {
    appStore.notify(e?.message || '更新失败', 'danger');
  }
}

function openCreateModal() {
  newEntry.code = `Q-${String(entries.value.length + 1).padStart(3, '0')}`;
  newEntry.group_key = selectedGroup.value || 'general';
  newEntry.severity = 'high';
  newEntry.title = '';
  newEntry.source_ref = '';
  newEntry.body_md = '';
  createModalOpen.value = true;
}

async function createManualEntry() {
  if (!reqId.value || !newEntry.code.trim() || !newEntry.title.trim()) {
    appStore.notify('请填写条目编号和标题', 'danger');
    return;
  }
  creating.value = true;
  try {
    await devhubApi.batchUpsertClarify(reqId.value, {
      entries: [
        {
          code: newEntry.code.trim(),
          group_key: newEntry.group_key.trim() || 'general',
          severity: newEntry.severity,
          title: newEntry.title.trim(),
          kind: 'question',
          source_ref: newEntry.source_ref.trim(),
          body_md: newEntry.body_md.trim(),
        },
      ],
    });
    createModalOpen.value = false;
    appStore.notify(`已创建澄清条目 ${newEntry.code}`);
    await loadData();
  } catch (e: any) {
    appStore.notify(e?.message || '创建失败', 'danger');
  } finally {
    creating.value = false;
  }
}

function onKeyDown(e: KeyboardEvent) {
  const tag = (e.target as HTMLElement)?.tagName;
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
  if (e.key === '/') {
    e.preventDefault();
    searchInputRef.value?.focus();
  } else if (e.key === 'j' || e.key === 'J') {
    stepEntry(1);
  } else if (e.key === 'k' || e.key === 'K') {
    stepEntry(-1);
  }
}

watch(reqId, () => loadData());
onMounted(() => {
  loadData();
  window.addEventListener('keydown', onKeyDown);
});
onUnmounted(() => {
  window.removeEventListener('keydown', onKeyDown);
});
</script>

<style scoped>
.merge-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}
</style>
