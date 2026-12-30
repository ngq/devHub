<template>
  <div class="clarify-panel" style="background: var(--surface-0)">
    <!-- Filter & Action Toolbar -->
    <div
      class="shrink-0 px-5 py-2.5 flex items-center justify-between flex-wrap gap-2"
      style="background: var(--surface-1); border-bottom: 1px solid var(--rule)"
    >
      <div class="flex items-center flex-wrap gap-2">
        <select v-model="statusFilter" aria-label="核实状态" class="dh-select w-auto">
          <option value="">全部状态</option>
          <option value="open">待核实</option>
          <option value="verified">已核实</option>
          <option value="escalated">已转产品待决</option>
          <option value="not_applicable">不适用</option>
          <option value="stale">已过期</option>
        </select>

        <select v-model="roleFilter" aria-label="负责角色" class="dh-select w-auto">
          <option value="">全部负责角色</option>
          <option v-for="r in roleOptions" :key="r" :value="r">{{ roleLabel(r) }}</option>
        </select>

        <select v-model="stageFilter" aria-label="截止阶段" class="dh-select w-auto">
          <option value="">全部截止阶段</option>
          <option v-for="s in stageOptions" :key="s.key" :value="s.key">{{ s.label }}</option>
        </select>

        <input
          v-model="keyword"
            aria-label="搜索编号、核实项或佐证"
          class="dh-input h-8 text-[12px] w-[190px]"
          type="search"
          placeholder="搜索编号、核实项或佐证…"
        />

        <button v-if="hasActiveFilter" type="button" class="dh-btn dh-btn--ghost dh-btn--sm" @click="resetFilters">
          重置
        </button>
      </div>

      <div class="flex items-center gap-2">
        <span class="text-[12px] mono" style="color: var(--ink-3)">
          待核实 {{ pendingCount }} · 已核实 {{ verifiedCount }} · 共 {{ items.length }}
        </span>
        <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="openCreateDialog">
          <Plus :size="13" />
          <span>新建待核实</span>
        </button>
      </div>
    </div>

    <!-- Verification List Body -->
    <div class="flex-1 min-h-0 overflow-y-auto px-6 py-5">
      <div class="max-w-[1040px] mx-auto flex flex-col gap-3">
        <div v-if="loading" class="p-10 text-center text-[13px]" style="color: var(--ink-3)">加载中…</div>

        <div
          v-else-if="!filteredItems.length"
          class="dh-card text-center py-12 flex flex-col items-center"
          style="color: var(--ink-3)"
        >
          <div
            class="w-10 h-10 rounded-xl flex items-center justify-center mb-2.5"
            style="background: var(--surface-2); color: var(--ink-3)"
          >
            <ClipboardCheck :size="18" />
          </div>
          <p class="m-0 text-[13.5px] font-medium" style="color: var(--ink-2)">
            {{ items.length ? '当前筛选下暂无待核实条目' : '暂无待核实项' }}
          </p>
          <p class="mt-1 mb-3 text-[12px]">
            记录需要工程/运维/测试在推进前确认的客观事实，核实后可留存依据，无法拍板则一键转产品待决。
          </p>
          <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="openCreateDialog">
            <Plus :size="13" />
            <span>新建待核实项</span>
          </button>
        </div>

        <div
          v-for="item in filteredItems"
          :key="item.id"
          class="dh-card flex flex-col gap-2.5"
          :style="itemBorderStyle(item.status)"
        >
          <!-- Top Meta Row -->
          <div class="flex items-start justify-between flex-wrap gap-2">
            <div class="flex items-center flex-wrap gap-1.5">
              <span class="mono text-[12px] font-semibold" style="color: var(--accent)">{{ item.code }}</span>
              <span class="dh-tag" :class="statusTagClass(item.status)">
                <span class="dh-tag__dot" />{{ statusLabel(item.status) }}
              </span>
              <span class="dh-tag">{{ roleLabel(item.owner_role) }}</span>
              <span class="dh-tag mono text-[11px]">截止 {{ stageLabel(item.due_stage) }}</span>
              <span v-if="item.cp_id" class="dh-tag mono text-[11px]" style="color: var(--ink-2)">
                CP: {{ cpDisplay(item.cp_id) }}
              </span>
            </div>

            <div class="flex items-center flex-wrap gap-1.5">
              <button
                v-if="item.linked_entry_id"
                type="button"
                class="dh-btn dh-btn--ghost dh-btn--sm"
                @click="emit('jump-entry', item.linked_entry_id)"
              >
                <ArrowUpRight :size="13" />
                <span>查看关联澄清</span>
              </button>
              <button
                type="button"
                class="dh-btn dh-btn--sm"
                :class="item.status === 'open' || item.status === 'stale' ? 'dh-btn--primary' : ''"
                @click="openResolveDialog(item)"
              >
                <CheckCircle2 :size="13" />
                <span>{{ item.status === 'verified' ? '更新核实结果' : '标记已核实' }}</span>
              </button>
              <button
                v-if="item.status !== 'escalated'"
                type="button"
                class="dh-btn dh-btn--sm"
                title="无法仅靠技术核实拍板时，升级为业务澄清条目交由产品决策"
                @click="openEscalateDialog(item)"
              >
                <ArrowUpRight :size="13" />
                <span>转产品待决</span>
              </button>
            </div>
          </div>

          <!-- Fact Needed -->
          <div class="text-[14px] font-medium leading-relaxed" style="color: var(--ink)">
            {{ item.fact_needed }}
          </div>

          <!-- Material & Impact -->
          <div
            v-if="item.required_material || item.impact"
            class="grid grid-cols-1 md:grid-cols-2 gap-2 text-[12.5px]"
            style="color: var(--ink-2)"
          >
            <div v-if="item.required_material" class="flex items-start gap-1.5">
              <span class="shrink-0 font-medium" style="color: var(--ink-3)">所需材料：</span>
              <span class="break-words">{{ item.required_material }}</span>
            </div>
            <div v-if="item.impact" class="flex items-start gap-1.5">
              <span class="shrink-0 font-medium" style="color: var(--ink-3)">潜在影响：</span>
              <span class="break-words">{{ item.impact }}</span>
            </div>
          </div>

          <!-- Verification Result & Evidence -->
          <div
            v-if="item.result || item.evidence"
            class="px-3 py-2.5 rounded-[var(--radius)] flex flex-col gap-1 text-[12.5px]"
            style="background: var(--surface-1); border: 1px solid var(--rule)"
          >
            <div v-if="item.result" class="flex items-start gap-1.5">
              <span class="shrink-0 font-semibold" style="color: var(--dot-ok)">核实结论：</span>
              <span class="whitespace-pre-wrap break-words" style="color: var(--ink-body)">{{ item.result }}</span>
            </div>
            <div v-if="item.evidence" class="flex items-start gap-1.5">
              <span class="shrink-0 font-medium" style="color: var(--ink-3)">佐证依据：</span>
              <span class="mono text-[12px] break-all" style="color: var(--ink-2)">{{ item.evidence }}</span>
            </div>
            <div v-if="item.verified_at" class="mono text-[10.5px] mt-0.5" style="color: var(--ink-4)">
              核实时间：{{ formatTime(item.verified_at) }}
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Create Verification Dialog -->
    <UiDialog :open="createOpen" title="新建待核实项" @update:open="createOpen = $event">
      <form class="flex flex-col gap-3" @submit.prevent="submitCreate">
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
          <div class="flex flex-col gap-1">
            <label for="verify-code" class="text-[12px] font-medium" style="color: var(--ink-2)">编号（选填）</label>
<input id="verify-code" v-model="createForm.code" class="dh-input mono" placeholder="V1" />
          </div>
          <div class="flex flex-col gap-1">
            <label for="verify-role" class="text-[12px] font-medium" style="color: var(--ink-2)">负责角色</label>
<select id="verify-role" v-model="createForm.owner_role" class="dh-select">
              <option value="be">后端 (be)</option>
              <option value="fe">前端 (fe)</option>
              <option value="qa">测试 (qa)</option>
              <option value="pm">产品 (pm)</option>
              <option value="dba">DBA (dba)</option>
              <option value="ops">运维 (ops)</option>
              <option value="arch">架构 (arch)</option>
            </select>
          </div>
          <div class="flex flex-col gap-1">
            <label for="verify-due" class="text-[12px] font-medium" style="color: var(--ink-2)">截止阶段</label>
<select id="verify-due" v-model="createForm.due_stage" class="dh-select">
              <option v-for="s in STAGES" :key="s.key" :value="s.key">{{ s.label }}</option>
            </select>
          </div>
        </div>

        <div v-if="changePoints.length" class="flex flex-col gap-1">
          <label for="verify-change" class="text-[12px] font-medium" style="color: var(--ink-2)">关联变更点（选填）</label>
<select id="verify-change" v-model="createForm.cp_id" class="dh-select">
            <option value="">不关联特定变更点</option>
            <option v-for="cp in changePoints" :key="cp.id" :value="cp.id">
              {{ cp.code }} · {{ cp.req_text }}
            </option>
          </select>
        </div>

        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">待核实事实 *</label>
          <textarea
            v-model="createForm.fact_needed"
            aria-label="待核实事实"
            class="dh-textarea"
            rows="3"
            placeholder="明确描述需核实的代码逻辑、接口契约、历史数据或环境约束…"
          />
        </div>

        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">所需佐证材料（选填）</label>
          <input
            v-model="createForm.required_material"
            aria-label="所需佐证材料（选填）"
            class="dh-input"
            placeholder="如：线上表结构 DDL、第三方接口文档、压测报告"
          />
        </div>

        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">影响说明（选填）</label>
          <input
            v-model="createForm.impact"
            aria-label="影响说明（选填）"
            class="dh-input"
            placeholder="若核实结果与预期不符，将影响哪些设计或工期"
          />
        </div>

        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="createOpen = false">取消</button>
          <button
            type="submit"
            class="dh-btn dh-btn--primary"
            :disabled="submitting || !createForm.fact_needed.trim()"
          >
            {{ submitting ? '创建中…' : '创建待核实项' }}
          </button>
        </div>
      </form>
    </UiDialog>

    <!-- Resolve Verification Dialog -->
    <UiDialog :open="resolveOpen" title="标记核实结果" @update:open="resolveOpen = $event">
      <form v-if="activeItem" class="flex flex-col gap-3" @submit.prevent="submitResolve">
        <div
          class="px-3 py-2 rounded-[var(--radius)] text-[12.5px]"
          style="background: var(--surface-1); border: 1px solid var(--rule)"
        >
          <span class="mono font-semibold mr-1.5" style="color: var(--accent)">{{ activeItem.code }}</span>
          <span style="color: var(--ink)">{{ activeItem.fact_needed }}</span>
        </div>

        <div class="flex flex-col gap-1">
          <label for="verify-status" class="text-[12px] font-medium" style="color: var(--ink-2)">核实状态</label>
<select id="verify-status" v-model="resolveForm.status" class="dh-select">
            <option value="verified">已核实 (verified)</option>
            <option value="not_applicable">不适用 (not_applicable)</option>
            <option value="stale">已过期需重核 (stale)</option>
            <option value="open">重新打开 (open)</option>
          </select>
        </div>

        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">
            核实结论 {{ resolveForm.status === 'verified' ? '*' : '（选填）' }}
          </label>
          <textarea
            v-model="resolveForm.result"
            aria-label="核实结论"
            class="dh-textarea"
            rows="3"
            placeholder="写明实际查证的事实结论，供设计与实施阶段引用…"
          />
        </div>

        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">佐证依据（代码路径 / SQL / 文档链接）</label>
          <input
            v-model="resolveForm.evidence"
            aria-label="佐证依据（代码路径、SQL 或文档链接）"
            class="dh-input mono"
            placeholder="如：backend/internal/service/order.go:142 或日志链接"
          />
        </div>

        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="resolveOpen = false">取消</button>
          <button
            type="submit"
            class="dh-btn dh-btn--primary"
            :disabled="submitting || (resolveForm.status === 'verified' && !resolveForm.result.trim())"
          >
            {{ submitting ? '保存中…' : '确认提交' }}
          </button>
        </div>
      </form>
    </UiDialog>

    <!-- Escalate to Product Entry Dialog -->
    <UiDialog :open="escalateOpen" title="转产品待决（生成业务澄清条目）" @update:open="escalateOpen = $event">
      <form v-if="activeItem" class="flex flex-col gap-3" @submit.prevent="submitEscalate">
        <p class="m-0 text-[12.5px]" style="color: var(--ink-3)">
          将把待核实项 <span class="mono font-semibold" style="color: var(--ink)">{{ activeItem.code }}</span>
          升级为一条业务澄清条目并自动关联，创建后将立即跳转到该澄清条目。
        </p>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">模块分组</label>
            <input
              v-model="escalateForm.group_key"
            aria-label="模块分组"
              class="dh-input"
              list="escalate-group-options"
              placeholder="如：订单 / 权限 / general"
            />
            <datalist id="escalate-group-options">
              <option v-for="g in existingGroups" :key="g" :value="g" />
            </datalist>
          </div>
          <div class="flex flex-col gap-1">
            <label for="escalate-severity" class="text-[12px] font-medium" style="color: var(--ink-2)">严重度</label>
<select id="escalate-severity" v-model="escalateForm.severity" class="dh-select">
              <option value="blocking">阻塞 (blocking)</option>
              <option value="high">高 (high)</option>
              <option value="medium">中 (medium)</option>
              <option value="low">低 (low)</option>
            </select>
          </div>
        </div>

        <div class="flex flex-col gap-1">
          <label for="escalate-title" class="text-[12px] font-medium" style="color: var(--ink-2)">澄清问题标题 *</label>
<input id="escalate-title" v-model="escalateForm.title" class="dh-input" placeholder="用业务语言概括需产品拍板的问题" />
        </div>

        <div class="flex flex-col gap-1">
          <label for="escalate-body" class="text-[12px] font-medium" style="color: var(--ink-2)">详细上下文（Markdown）</label>
<textarea id="escalate-body" v-model="escalateForm.body_md" class="dh-textarea" rows="5" />
        </div>

        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="escalateOpen = false">取消</button>
          <button
            type="submit"
            class="dh-btn dh-btn--primary"
            :disabled="submitting || !escalateForm.title.trim()"
          >
            {{ submitting ? '升级中…' : '确认转产品待决并跳转' }}
          </button>
        </div>
      </form>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import { ArrowUpRight, CheckCircle2, ClipboardCheck, Plus } from 'lucide-vue-next';
import {
  devhubApi,
  STAGES,
  type ChangePoint,
  type VerificationItem,
  type VerificationStatus,
} from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const props = defineProps<{
  reqId: string;
  items: VerificationItem[];
  changePoints: ChangePoint[];
  existingGroups: string[];
  loading?: boolean;
}>();

const emit = defineEmits<{
  (e: 'refresh'): void;
  (e: 'jump-entry', entryId: string): void;
}>();

const app = useAppStore();

const statusFilter = ref('');
const roleFilter = ref('');
const stageFilter = ref('');
const keyword = ref('');
const submitting = ref(false);

const createOpen = ref(false);
const createForm = reactive({
  code: '',
  cp_id: '',
  fact_needed: '',
  required_material: '',
  owner_role: 'be',
  due_stage: 's2_freeze',
  impact: '',
});

const activeItem = ref<VerificationItem | null>(null);

const resolveOpen = ref(false);
const resolveForm = reactive({
  status: 'verified' as 'verified' | 'not_applicable' | 'stale' | 'open',
  result: '',
  evidence: '',
});

const escalateOpen = ref(false);
const escalateForm = reactive({
  group_key: 'general',
  severity: 'high' as 'blocking' | 'high' | 'medium' | 'low',
  title: '',
  body_md: '',
});

const roleOptions = computed(() => {
  const set = new Set<string>(['be', 'fe', 'qa', 'pm', 'dba', 'ops', 'arch']);
  for (const item of props.items) {
    if (item.owner_role) set.add(item.owner_role);
  }
  return Array.from(set);
});

const stageOptions = computed(() => {
  const known = new Map<string, string>(STAGES.map((s) => [s.key, s.label]));
  for (const item of props.items) {
    if (item.due_stage && !known.has(item.due_stage)) {
      known.set(item.due_stage, item.due_stage);
    }
  }
  return Array.from(known.entries()).map(([key, label]) => ({ key, label }));
});

const pendingCount = computed(
  () => props.items.filter((v) => v.status === 'open' || v.status === 'stale').length,
);
const verifiedCount = computed(() => props.items.filter((v) => v.status === 'verified').length);

const hasActiveFilter = computed(() =>
  Boolean(statusFilter.value || roleFilter.value || stageFilter.value || keyword.value.trim()),
);

const filteredItems = computed(() =>
  props.items.filter((item) => {
    if (statusFilter.value && item.status !== statusFilter.value) return false;
    if (roleFilter.value && item.owner_role !== roleFilter.value) return false;
    if (stageFilter.value && item.due_stage !== stageFilter.value) return false;
    if (keyword.value.trim()) {
      const q = keyword.value.trim().toLowerCase();
      const hay = `${item.code} ${item.fact_needed} ${item.required_material || ''} ${item.result || ''} ${item.evidence || ''} ${item.owner_role}`.toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  }),
);

function resetFilters() {
  statusFilter.value = '';
  roleFilter.value = '';
  stageFilter.value = '';
  keyword.value = '';
}

function statusLabel(s: VerificationStatus | string) {
  return (
    ({
      open: '待核实',
      verified: '已核实',
      escalated: '已转产品待决',
      not_applicable: '不适用',
      stale: '已过期',
    } as Record<string, string>)[s] || s
  );
}

function statusTagClass(s: VerificationStatus | string) {
  if (s === 'verified') return 'dh-tag--clarified';
  if (s === 'open') return 'dh-tag--open';
  if (s === 'stale') return 'dh-tag--stale';
  if (s === 'escalated') return 'dh-tag--awaiting';
  return '';
}

function itemBorderStyle(s: VerificationStatus | string) {
  if (s === 'stale') return { borderLeft: '3px solid var(--dot-danger)' };
  if (s === 'open') return { borderLeft: '3px solid var(--dot-open)' };
  if (s === 'verified') return { borderLeft: '3px solid var(--dot-ok)' };
  return {};
}

function roleLabel(r: string) {
  return (
    ({
      be: '后端 (be)',
      fe: '前端 (fe)',
      qa: '测试 (qa)',
      pm: '产品 (pm)',
      dba: 'DBA',
      ops: '运维 (ops)',
      arch: '架构 (arch)',
    } as Record<string, string>)[r] || r || '未指派'
  );
}

function stageLabel(key: string) {
  return STAGES.find((s) => s.key === key)?.label || key || '-';
}

function cpDisplay(cpId: string) {
  const found = props.changePoints.find((c) => c.id === cpId || c.code === cpId);
  return found ? found.code : cpId;
}

function formatTime(t?: string) {
  return t ? t.replace('T', ' ').slice(0, 19) : '';
}

function openCreateDialog() {
  createForm.code = `V${props.items.length + 1}`;
  createForm.cp_id = '';
  createForm.fact_needed = '';
  createForm.required_material = '';
  createForm.owner_role = 'be';
  createForm.due_stage = 's2_freeze';
  createForm.impact = '';
  createOpen.value = true;
}

async function submitCreate() {
  if (!props.reqId || !createForm.fact_needed.trim()) return;
  submitting.value = true;
  try {
    const res = await devhubApi.batchUpsertVerifications(props.reqId, [
      {
        code: createForm.code.trim() || undefined,
        cp_id: createForm.cp_id || undefined,
        fact_needed: createForm.fact_needed.trim(),
        required_material: createForm.required_material.trim() || undefined,
        owner_role: createForm.owner_role,
        due_stage: createForm.due_stage,
        impact: createForm.impact.trim() || undefined,
        status: 'open',
      },
    ]);
    if (res?.failed_count && !res?.ok_count) {
      const firstErr = res.results?.find((r) => !r.ok || r.message || r.error);
      const errMsg = firstErr?.message || firstErr?.error || '创建待核实项失败';
      app.notify(errMsg, 'danger');
      return;
    }
    createOpen.value = false;
    app.notify('已创建待核实项');
    emit('refresh');
  } catch (e: any) {
    app.notify(e?.message || '创建待核实项失败', 'danger');
  } finally {
    submitting.value = false;
  }
}

function openResolveDialog(item: VerificationItem) {
  activeItem.value = item;
  resolveForm.status = item.status === 'not_applicable' || item.status === 'stale' ? item.status : 'verified';
  resolveForm.result = item.result || '';
  resolveForm.evidence = item.evidence || '';
  resolveOpen.value = true;
}

async function submitResolve() {
  if (!activeItem.value) return;
  submitting.value = true;
  try {
    await devhubApi.resolveVerification(activeItem.value.id, {
      status: resolveForm.status,
      result: resolveForm.result.trim(),
      evidence: resolveForm.evidence.trim(),
    });
    resolveOpen.value = false;
    app.notify(`已更新 ${activeItem.value.code} 为「${statusLabel(resolveForm.status)}」`);
    emit('refresh');
  } catch (e: any) {
    app.notify(e?.message || '提交核实结果失败', 'danger');
  } finally {
    submitting.value = false;
  }
}

function openEscalateDialog(item: VerificationItem) {
  activeItem.value = item;
  escalateForm.group_key = props.existingGroups[0] || 'general';
  escalateForm.severity = 'high';
  escalateForm.title = item.fact_needed.slice(0, 80);
  const parts = [`来自待核实项 **${item.code}**（负责角色：${item.owner_role}，截止阶段：${stageLabel(item.due_stage)}）`];
  parts.push(`\n**待核实事实**：\n${item.fact_needed}`);
  if (item.required_material) parts.push(`\n**所需材料**：${item.required_material}`);
  if (item.impact) parts.push(`\n**影响范围**：${item.impact}`);
  if (item.result) parts.push(`\n**当前核实发现**：${item.result}`);
  escalateForm.body_md = parts.join('\n');
  escalateOpen.value = true;
}

async function submitEscalate() {
  if (!activeItem.value || !escalateForm.title.trim()) return;
  submitting.value = true;
  try {
    const res = await devhubApi.escalateVerification(activeItem.value.id, {
      group_key: escalateForm.group_key.trim() || 'general',
      severity: escalateForm.severity,
      title: escalateForm.title.trim(),
      body_md: escalateForm.body_md.trim(),
    });
    escalateOpen.value = false;
    const targetEntryId = res.entry?.entry_id || res.entry?.id || res.verification?.linked_entry_id;
    app.notify(`已将 ${activeItem.value.code} 转为产品待决澄清条目`);
    emit('refresh');
    if (targetEntryId) {
      emit('jump-entry', targetEntryId);
    }
  } catch (e: any) {
    app.notify(e?.message || '转产品待决失败', 'danger');
  } finally {
    submitting.value = false;
  }
}
</script>
