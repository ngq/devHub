<template>
  <div class="clarify-panel" style="background: var(--surface-0)">
    <!-- Filter & Action Toolbar -->
    <div
      class="shrink-0 px-5 py-2.5 flex items-center justify-between flex-wrap gap-2"
      style="background: var(--surface-1); border-bottom: 1px solid var(--rule)"
    >
      <div class="flex items-center flex-wrap gap-2">
        <select v-model="statusFilter" aria-label="覆盖状态" class="dh-select w-auto">
          <option value="">全部覆盖状态</option>
          <option value="linked">已关联 (linked)</option>
          <option value="background">背景信息 (background)</option>
          <option value="duplicate">重复内容 (duplicate)</option>
          <option value="excluded">已排除 (excluded)</option>
          <option value="unreadable">无法读取 (unreadable)</option>
          <option value="unchecked">未检查 (unchecked)</option>
        </select>

        <select v-model="kindFilter" aria-label="来源类型" class="dh-select w-auto">
          <option value="">全部来源类型</option>
          <option value="section">文档章节</option>
          <option value="attachment">附件</option>
          <option value="diagram">图表/原型</option>
          <option value="table">表格</option>
        </select>

        <input
          v-model="keyword"
            aria-label="搜索来源标识、变更点或备注"
          class="dh-input h-8 text-[12px] w-[200px]"
          type="search"
          placeholder="搜索来源标识、变更点或备注…"
        />

        <button v-if="hasActiveFilter" type="button" class="dh-btn dh-btn--ghost dh-btn--sm" @click="resetFilters">
          重置
        </button>
      </div>

      <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="openEditDialog()">
        <Plus :size="13" />
        <span>新增来源覆盖</span>
      </button>
    </div>

    <div class="flex-1 min-h-0 overflow-y-auto px-6 py-5">
      <div class="max-w-[1120px] mx-auto flex flex-col gap-4">
        <!-- Status Summary Strip -->
        <div class="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-7 gap-2">
          <button
            v-for="stat in summaryCards"
            :key="stat.key"
            type="button"
            class="summary-tile"
            :aria-pressed="statusFilter === stat.filterValue"
            :class="{ 'is-active': statusFilter === stat.filterValue }"
            @click="statusFilter = statusFilter === stat.filterValue ? '' : stat.filterValue"
          >
            <span class="text-[11px]" style="color: var(--ink-3)">{{ stat.label }}</span>
            <span class="mono text-[18px] font-semibold leading-tight" :style="{ color: stat.color }">
              {{ stat.count }}
            </span>
          </button>
        </div>

        <!-- Warning Banner for unreadable / unchecked -->
        <div
          v-if="counts.unreadable > 0 || counts.unchecked > 0"
          class="dh-alert flex items-center justify-between flex-wrap gap-2"
          :class="counts.unreadable > 0 ? 'dh-alert--danger' : 'dh-alert--warn'"
        >
          <div class="flex items-center gap-2 text-[13px]">
            <AlertTriangle
              :size="15"
              :style="{ color: counts.unreadable > 0 ? 'var(--dot-danger)' : 'var(--dot-open)' }"
            />
            <span>
              <strong v-if="counts.unreadable > 0">存在 {{ counts.unreadable }} 处无法读取的来源素材</strong>
              <span v-if="counts.unreadable > 0 && counts.unchecked > 0">，且 </span>
              <strong v-if="counts.unchecked > 0">存在 {{ counts.unchecked }} 处尚未检查的来源</strong>
              <span> — 请补全可读版本或完成检查确认，避免门禁阻塞。</span>
            </span>
          </div>
          <button
            type="button"
            class="dh-btn dh-btn--sm"
            @click="statusFilter = counts.unreadable > 0 ? 'unreadable' : 'unchecked'"
          >
            仅看异常项
          </button>
        </div>

        <!-- Table -->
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
            <Layers :size="18" />
          </div>
          <p class="m-0 text-[13.5px] font-medium" style="color: var(--ink-2)">
            {{ items.length ? '当前筛选下暂无来源覆盖记录' : '暂无来源覆盖记录' }}
          </p>
          <p class="mt-1 mb-3 text-[12px]">
            追踪 PRD 章节、原型图、附件表格的审阅覆盖状态，确保无遗漏或不可读素材。
          </p>
          <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="openEditDialog()">
            <Plus :size="13" />
            <span>新增来源覆盖</span>
          </button>
        </div>

        <div
          v-else
          class="rounded-[var(--radius-lg)] overflow-hidden"
          style="border: 1px solid var(--rule); background: var(--surface-0); box-shadow: var(--shadow-card)"
        >
          <div class="overflow-x-auto" role="region" aria-label="来源覆盖表，可横向滚动" tabindex="0">
            <table class="w-full min-w-[860px] border-collapse text-[13px]">
              <caption class="sr-only">来源覆盖、关联变更点与检查状态</caption>
              <thead>
                <tr style="background: var(--surface-1); border-bottom: 1px solid var(--rule); color: var(--ink-3)">
                  <th class="text-left font-semibold px-3.5 py-2.5 text-[11.5px]">来源标识</th>
                  <th class="text-left font-semibold px-3 py-2.5 text-[11.5px] w-[96px]">类型</th>
                  <th class="text-left font-semibold px-3 py-2.5 text-[11.5px] w-[124px]">状态</th>
                  <th class="text-left font-semibold px-3 py-2.5 text-[11.5px]">关联变更点</th>
                  <th class="text-left font-semibold px-3 py-2.5 text-[11.5px]">说明</th>
                  <th class="text-left font-semibold px-3 py-2.5 text-[11.5px] w-[138px]">更新时间</th>
                  <th class="text-right font-semibold px-3.5 py-2.5 text-[11.5px] w-[72px]">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="row in filteredItems"
                  :key="row.id || row.source_key"
                  class="sc-row"
                  :class="{
                    'is-unreadable': row.status === 'unreadable',
                    'is-unchecked': row.status === 'unchecked',
                  }"
                >
                  <td class="px-3.5 py-2.5 align-top">
                    <div class="flex items-center gap-1.5">
                      <AlertTriangle
                        v-if="row.status === 'unreadable' || row.status === 'unchecked'"
                        :size="13"
                        class="shrink-0"
                        :style="{ color: row.status === 'unreadable' ? 'var(--dot-danger)' : 'var(--dot-open)' }"
                      />
                      <span class="mono text-[12.5px] font-medium break-all" style="color: var(--ink)">
                        {{ row.source_key }}
                      </span>
                    </div>
                  </td>
                  <td class="px-3 py-2.5 align-top">
                    <span class="dh-tag text-[11px]">{{ kindLabel(row.source_kind) }}</span>
                  </td>
                  <td class="px-3 py-2.5 align-top">
                    <span class="dh-tag text-[11px]" :class="statusTagClass(row.status)">
                      <span class="dh-tag__dot" />{{ statusLabel(row.status) }}
                    </span>
                  </td>
                  <td class="px-3 py-2.5 align-top">
                    <div v-if="row.cp_refs?.length" class="flex flex-wrap gap-1">
                      <span v-for="cp in row.cp_refs" :key="cp" class="dh-tag dh-tag--accent mono text-[10.5px]">
                        {{ cp }}
                      </span>
                    </div>
                    <span v-else style="color: var(--ink-4)">-</span>
                  </td>
                  <td class="px-3 py-2.5 align-top text-[12.5px] max-w-[280px]" style="color: var(--ink-2)">
                    <span class="break-words">{{ row.note || '-' }}</span>
                  </td>
                  <td class="px-3 py-2.5 align-top mono text-[11.5px]" style="color: var(--ink-4)">
                    {{ formatTime(row.updated_at) }}
                  </td>
                  <td class="px-3.5 py-2.5 align-top text-right">
                    <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm px-2" @click="openEditDialog(row)">
                      <Pencil :size="12" />
                      <span>编辑</span>
                    </button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>

    <!-- Add / Update Source Coverage Dialog -->
    <UiDialog
      :open="dialogOpen"
      :title="editingExisting ? '更新来源覆盖' : '新增来源覆盖'"
      @update:open="dialogOpen = $event"
    >
      <form class="flex flex-col gap-3" @submit.prevent="submitForm">
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">来源标识 (source_key) *</label>
          <input
            v-model="form.source_key"
            aria-label="来源标识"
            class="dh-input mono"
            placeholder="如：PRD §3.2 订单状态机 或 assets/flow.png"
          />
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
          <div class="flex flex-col gap-1">
            <label for="coverage-kind" class="text-[12px] font-medium" style="color: var(--ink-2)">来源类型</label>
<select id="coverage-kind" v-model="form.source_kind" class="dh-select">
              <option value="section">文档章节 (section)</option>
              <option value="attachment">附件 (attachment)</option>
              <option value="diagram">图表/原型 (diagram)</option>
              <option value="table">表格 (table)</option>
            </select>
          </div>

          <div class="flex flex-col gap-1">
            <label for="coverage-status" class="text-[12px] font-medium" style="color: var(--ink-2)">覆盖状态</label>
<select id="coverage-status" v-model="form.status" class="dh-select">
              <option value="linked">已关联变更点 (linked)</option>
              <option value="background">纯背景信息 (background)</option>
              <option value="duplicate">与其他段落重复 (duplicate)</option>
              <option value="excluded">明确排除范围外 (excluded)</option>
              <option value="unreadable">无法读取/缺图 (unreadable)</option>
              <option value="unchecked">尚未检查 (unchecked)</option>
            </select>
          </div>
        </div>

        <div class="flex flex-col gap-1">
          <label for="coverage-cps" class="text-[12px] font-medium" style="color: var(--ink-2)">关联变更点编号（逗号分隔，选填）</label>
<input id="coverage-cps" v-model="form.cpRefsText" class="dh-input mono" placeholder="如：CP-01, CP-02" />
          <div v-if="changePoints.length" class="flex flex-wrap gap-1 mt-1">
            <button
              v-for="cp in changePoints.slice(0, 12)"
              :key="cp.id"
              type="button"
              class="dh-tag mono text-[10.5px] cursor-pointer"
              :class="parsedCpRefs.includes(cp.code) ? 'dh-tag--accent' : ''"
              :aria-pressed="parsedCpRefs.includes(cp.code)"
              @click="toggleCpRef(cp.code)"
            >
              {{ cp.code }}
            </button>
          </div>
        </div>

        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">备注说明（选填）</label>
          <textarea
            v-model="form.note"
            aria-label="备注说明（选填）"
            class="dh-textarea"
            rows="3"
            placeholder="说明为何排除、背景摘要或不可读原因…"
          />
        </div>

        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="dialogOpen = false">取消</button>
          <button
            type="submit"
            class="dh-btn dh-btn--primary"
            :disabled="submitting || !form.source_key.trim()"
          >
            {{ submitting ? '保存中…' : '保存' }}
          </button>
        </div>
      </form>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import { AlertTriangle, Layers, Pencil, Plus } from 'lucide-vue-next';
import {
  devhubApi,
  type ChangePoint,
  type SourceCoverageItem,
  type SourceCoverageKind,
  type SourceCoverageStatus,
} from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const props = defineProps<{
  reqId: string;
  items: SourceCoverageItem[];
  changePoints: ChangePoint[];
  loading?: boolean;
}>();

const emit = defineEmits<{ (e: 'refresh'): void }>();

const app = useAppStore();

const statusFilter = ref('');
const kindFilter = ref('');
const keyword = ref('');
const submitting = ref(false);
const dialogOpen = ref(false);
const editingExisting = ref(false);

const form = reactive({
  id: '' as string | undefined,
  source_key: '',
  source_kind: 'section' as SourceCoverageKind,
  status: 'linked' as SourceCoverageStatus,
  cpRefsText: '',
  note: '',
});

const counts = computed(() => {
  const c = {
    total: props.items.length,
    linked: 0,
    background: 0,
    duplicate: 0,
    excluded: 0,
    unreadable: 0,
    unchecked: 0,
  };
  for (const item of props.items) {
    if (item.status in c) {
      c[item.status as keyof typeof c]++;
    }
  }
  return c;
});

const summaryCards = computed(() => [
  { key: 'total', label: '总来源', count: counts.value.total, filterValue: '', color: 'var(--ink)' },
  { key: 'linked', label: '已关联', count: counts.value.linked, filterValue: 'linked', color: 'var(--dot-ok)' },
  { key: 'background', label: '背景信息', count: counts.value.background, filterValue: 'background', color: 'var(--ink-2)' },
  { key: 'duplicate', label: '重复内容', count: counts.value.duplicate, filterValue: 'duplicate', color: 'var(--ink-2)' },
  { key: 'excluded', label: '已排除', count: counts.value.excluded, filterValue: 'excluded', color: 'var(--ink-2)' },
  {
    key: 'unreadable',
    label: '无法读取',
    count: counts.value.unreadable,
    filterValue: 'unreadable',
    color: counts.value.unreadable > 0 ? 'var(--dot-danger)' : 'var(--ink-3)',
  },
  {
    key: 'unchecked',
    label: '未检查',
    count: counts.value.unchecked,
    filterValue: 'unchecked',
    color: counts.value.unchecked > 0 ? 'var(--dot-open)' : 'var(--ink-3)',
  },
]);

const hasActiveFilter = computed(() => Boolean(statusFilter.value || kindFilter.value || keyword.value.trim()));

const filteredItems = computed(() =>
  props.items.filter((item) => {
    if (statusFilter.value && item.status !== statusFilter.value) return false;
    if (kindFilter.value && item.source_kind !== kindFilter.value) return false;
    if (keyword.value.trim()) {
      const q = keyword.value.trim().toLowerCase();
      const hay = `${item.source_key} ${item.note || ''} ${(item.cp_refs || []).join(' ')}`.toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  }),
);

const parsedCpRefs = computed(() =>
  form.cpRefsText
    .split(/[,，\s]+/)
    .map((s) => s.trim())
    .filter(Boolean),
);

function resetFilters() {
  statusFilter.value = '';
  kindFilter.value = '';
  keyword.value = '';
}

function kindLabel(k: SourceCoverageKind | string) {
  return (
    ({
      section: '文档章节',
      attachment: '附件',
      diagram: '图表/原型',
      table: '表格',
    } as Record<string, string>)[k] || k
  );
}

function statusLabel(s: SourceCoverageStatus | string) {
  return (
    ({
      linked: '已关联',
      background: '背景信息',
      duplicate: '重复内容',
      excluded: '已排除',
      unreadable: '无法读取',
      unchecked: '未检查',
    } as Record<string, string>)[s] || s
  );
}

function statusTagClass(s: SourceCoverageStatus | string) {
  if (s === 'linked') return 'dh-tag--clarified';
  if (s === 'unreadable') return 'dh-tag--stale';
  if (s === 'unchecked') return 'dh-tag--open';
  return '';
}

function formatTime(t?: string) {
  return t ? t.replace('T', ' ').slice(0, 16) : '-';
}

function openEditDialog(row?: SourceCoverageItem) {
  if (row) {
    editingExisting.value = true;
    form.id = row.id;
    form.source_key = row.source_key;
    form.source_kind = row.source_kind || 'section';
    form.status = row.status || 'unchecked';
    form.cpRefsText = (row.cp_refs || []).join(', ');
    form.note = row.note || '';
  } else {
    editingExisting.value = false;
    form.id = undefined;
    form.source_key = '';
    form.source_kind = 'section';
    form.status = 'linked';
    form.cpRefsText = '';
    form.note = '';
  }
  dialogOpen.value = true;
}

function toggleCpRef(code: string) {
  const cur = new Set(parsedCpRefs.value);
  if (cur.has(code)) cur.delete(code);
  else cur.add(code);
  form.cpRefsText = Array.from(cur).join(', ');
}

async function submitForm() {
  if (!props.reqId || !form.source_key.trim()) return;
  submitting.value = true;
  try {
    const res = await devhubApi.batchUpsertSourceCoverage(props.reqId, [
      {
        id: form.id || undefined,
        source_key: form.source_key.trim(),
        source_kind: form.source_kind,
        status: form.status,
        cp_refs: parsedCpRefs.value,
        note: form.note.trim() || undefined,
      },
    ]);
    if (res?.failed_count && !res?.ok_count) {
      const firstErr = res.results?.find((r) => !r.ok || r.message || r.error);
      const errMsg = firstErr?.message || firstErr?.error || '保存来源覆盖失败';
      app.notify(errMsg, 'danger');
      return;
    }
    dialogOpen.value = false;
    app.notify(editingExisting.value ? '已更新来源覆盖记录' : '已新增来源覆盖记录');
    emit('refresh');
  } catch (e: any) {
    app.notify(e?.message || '保存来源覆盖失败', 'danger');
  } finally {
    submitting.value = false;
  }
}
</script>

<style scoped>
.summary-tile {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  padding: 9px 12px;
  border: 1px solid var(--rule);
  border-radius: var(--radius);
  background: var(--surface-0);
  cursor: pointer;
  text-align: left;
  transition: background var(--motion), border-color var(--motion);
}
.summary-tile:hover {
  border-color: var(--rule-strong);
  background: var(--surface-1);
}
.summary-tile.is-active {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.sc-row td { padding-block: calc((var(--row-height) - 24px) / 2); }
.sc-row { height: var(--row-height); }
.sc-row {
  border-bottom: 1px solid var(--rule);
  transition: background var(--motion);
}
.sc-row:last-child {
  border-bottom: none;
}
.sc-row:hover {
  background: var(--surface-1);
}
.sc-row.is-unreadable {
  background: var(--alert-danger-bg);
  box-shadow: inset 3px 0 0 var(--dot-danger);
}
.sc-row.is-unchecked {
  background: var(--alert-warn-bg);
  box-shadow: inset 3px 0 0 var(--dot-open);
}
</style>
