<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { ArrowDown, ArrowUp, Columns3, LayoutGrid, Plus, Rows3, Search, X } from 'lucide-vue-next'
import { cell, uid, useExpress, type Fields } from './expressData'
import { columnName, numberValue, sheet, summary } from './expressSheet'
import ExpressInput from './ExpressInput.vue'

const { data, kind, editable, change } = useExpress()
const spreadsheet = computed(() => kind.value === 'sheet')
const database = computed(() => kind.value === 'database')
const grid = computed(() => sheet(data.value, spreadsheet.value))
const view = ref('表格')
const query = ref('')
const filterCol = ref('')
const sort = ref('')
const ascending = ref(true)
const groupBy = ref('')
const statistic = ref('')
const inspecting = ref('')
const focused = ref('')
const activeCell = ref('')
const scroll = ref<HTMLDivElement>()
const error = ref('')
const modes = [{ name: '表格', icon: Rows3 }, { name: '看板', icon: Columns3 }, { name: '画廊', icon: LayoutGrid }]
const columnLabel = (id: string) => data.value[`col:${id}`] || columnName(grid.value.colIndex.get(id) ?? 0)
function name(row: string) {
  const { rowIndex, cols } = grid.value
  return data.value[cell(row, cols[0])] || `记录 ${1 + (rowIndex.get(row) ?? 0)}`
}
function link(row: string) {
  const target = data.value[`relation:${row}`]
  return target ? grid.value.rowIndex.has(target) ? name(target) : '记录已移除' : '未关联'
}
const visible = computed(() => {
  const { rows, cols, display } = grid.value
  const keyword = query.value.trim().toLocaleLowerCase()
  const search = filterCol.value ? [filterCol.value] : cols
  const result = keyword ? rows.filter(row => row === focused.value || search.some(col => display(row, col).toLocaleLowerCase().includes(keyword))) : rows
  if (!sort.value) return result
  return result.slice().sort((a, b) => {
    const first = display(a, sort.value), second = display(b, sort.value)
    const x = numberValue(first), y = numberValue(second)
    const diff = x != null && y != null ? x - y : first.localeCompare(second, 'zh-CN', { numeric: true })
    return ascending.value ? diff : -diff
  })
})
const groups = computed(() => {
  const values = new Map<string, string[]>()
  const col = groupBy.value || grid.value.cols[1]
  for (const row of visible.value) {
    const key = view.value === '看板' ? grid.value.display(row, col) || '未填写' : ''
    if (!values.has(key)) values.set(key, [])
    values.get(key)!.push(row)
  }
  return values
})
const stats = computed(() => summary(visible.value.map(row => grid.value.display(row, statistic.value || grid.value.cols.at(-1)!))))
const current = computed(() => {
  if (!spreadsheet.value || !activeCell.value) return null
  const [, r, c] = activeCell.value.split(':')
  const { rowIndex, colIndex, display } = grid.value
  if (!colIndex.has(c) || !rowIndex.has(r)) return null
  return { address: columnName(colIndex.get(c)!) + (rowIndex.get(r)! + 1), result: display(r, c) }
})
watch(grid, ({ rowIndex, colIndex }) => {
  if (inspecting.value && !rowIndex.has(inspecting.value)) inspecting.value = ''
  for (const choice of [groupBy, filterCol, sort, statistic]) if (choice.value && !colIndex.has(choice.value)) choice.value = ''
})

function addRow() {
  const id = uid()
  const patch: Fields = { [`row:${id}`]: '1' }
  if (database.value) patch[`cell:${id}:${grid.value.cols[1]}`] = '待办'
  change(patch)
  query.value = ''
  if (view.value !== '表格') inspecting.value = id
  else nextTick(() => scroll.value?.querySelector<HTMLInputElement>(`[data-row="${id}"] input`)?.focus())
}
function addColumn() {
  const id = uid()
  change({ [`col:${id}`]: '' })
  nextTick(() => scroll.value?.querySelector<HTMLInputElement>(`[data-column="${id}"] input`)?.focus())
}
function remove(type: 'row' | 'col', id: string) {
  change({ [`deleted:${type}:${id}`]: '1' })
}
function paste(event: ClipboardEvent, row: string, col: string) {
  if (!editable.value || (!spreadsheet.value && !database.value)) return
  const text = event.clipboardData?.getData('text/plain')
  if (!text || !/[\t\n]/.test(text)) return
  event.preventDefault()
  error.value = ''
  if (query.value || sort.value) {
    error.value = '请清除筛选和排序后再进行多格粘贴。'
    return
  }
  const rows = [...grid.value.rows], cols = [...grid.value.cols]
  const r = rows.indexOf(row), c = cols.indexOf(col)
  const patch: Fields = {}
  const matrix = text.replace(/\r\n?/g, '\n').replace(/\n$/, '').split('\n').map(line => line.split('\t'))
  const width = matrix.reduce((max, line) => Math.max(max, line.length), 0)
  if (Math.max(c + width, cols.length) * Math.max(r + matrix.length, rows.length) > 5000) {
    error.value = '批量粘贴后的表格不能超过 5000 个单元格。'
    return
  }
  while (rows.length < r + matrix.length) { const id = uid(); rows.push(id); patch[`row:${id}`] = '1' }
  while (cols.length < c + width) { const id = uid(); cols.push(id); patch[`col:${id}`] = '' }
  matrix.forEach((line, i) => line.forEach((value, j) => { patch[cell(rows[r + i], cols[c + j])] = value }))
  ;(event.target as HTMLInputElement).blur()
  change(patch)
}
</script>

<template>
  <div v-if="database" class="ex-row">
    <button v-for="mode in modes" :key="mode.name" type="button" :class="{ on: view === mode.name }" @click="view = mode.name">
      <component :is="mode.icon" :size="14" />{{ mode.name }}
    </button>
    <select v-if="view === '看板'" v-model="groupBy" aria-label="分组字段">
      <option value="">按第二列分组</option>
      <option v-for="id in grid.cols" :key="id" :value="id">按{{ columnLabel(id) }}分组</option>
    </select>
  </div>
  <div v-if="spreadsheet || database" class="ex-row filters">
    <Search :size="14" />
    <select v-model="filterCol" aria-label="筛选列">
      <option value="">全部列</option>
      <option v-for="id in grid.cols" :key="id" :value="id">{{ columnLabel(id) }}</option>
    </select>
    <input v-model="query" class="fill" type="search" placeholder="筛选内容" />
    <select v-model="sort" aria-label="排序列">
      <option value="">原始顺序</option>
      <option v-for="id in grid.cols" :key="id" :value="id">按{{ columnLabel(id) }}排序</option>
    </select>
    <button v-if="sort" type="button" @click="ascending = !ascending">
      <ArrowUp v-if="ascending" :size="14" /><ArrowDown v-else :size="14" />{{ ascending ? '升序' : '降序' }}
    </button>
  </div>
  <div v-if="spreadsheet" class="ex-row ex-hint formula">
    <span v-if="current" class="address">{{ current.address }}</span>
    <template v-if="current"><b>ƒx</b><ExpressInput class="fill" :field="activeCell" aria-label="公式栏" />→ {{ current.result || '空' }}</template>
    <span v-else>选中单元格输入公式，如 =SUM(B1:B3) 或 =B1*C1</span>
    <details><summary>公式帮助</summary>支持 + − * / ^、括号、SUM、AVERAGE、MIN、MAX、COUNT、ROUND。例：=ROUND(AVERAGE(B1:C2),2)。排序和筛选只改变视图，不改变行列编号或公式计算范围。可粘贴制表符分隔的数据。</details>
  </div>
  <div v-if="view === '表格'" ref="scroll" class="table-scroll">
    <table class="matrix">
      <thead><tr>
        <th class="counter">#</th>
        <th v-for="(col, j) in grid.cols" :key="col" :data-column="col">
          <div class="header-cell">
            <span v-if="spreadsheet" class="address">{{ columnName(grid.colIndex.get(col)!) }}</span>
            <ExpressInput :field="`col:${col}`" :aria-label="`列名 ${j + 1}`" placeholder="列名" />
            <button v-if="editable && grid.cols.length > (database ? 2 : 1) && !(database && j < 2)" type="button" class="remove" title="移除列" @click="remove('col', col)"><X :size="12" /></button>
          </div>
        </th>
        <th v-if="database">关联记录</th>
      </tr></thead>
      <tbody>
        <tr v-for="row in visible" :key="row" :data-row="row">
          <td class="counter">
            <div class="header-cell">
              <button v-if="database" type="button" title="查看记录" @click="inspecting = row">{{ grid.rowIndex.get(row)! + 1 }}</button>
              <span v-else>{{ grid.rowIndex.get(row)! + 1 }}</span>
              <button v-if="editable && grid.rows.length > 1" type="button" class="remove" title="移除行" @click="remove('row', row)"><X :size="12" /></button>
            </div>
          </td>
          <td v-for="(col, j) in grid.cols" :key="col" @paste="paste($event, row, col)">
            <select v-if="kind === 'permissions' && j > 0" :value="data[cell(row, col)] || ''" :disabled="!editable" :aria-label="columnLabel(col)" @change="change({ [cell(row, col)]: ($event.target as HTMLSelectElement).value })">
              <option value="">未设置</option><option>允许</option><option>拒绝</option><option>仅本人</option><option>需审批</option>
            </select>
            <ExpressInput v-else :field="cell(row, col)" :display="grid.display(row, col)" :aria-label="columnName(grid.colIndex.get(col)!) + (grid.rowIndex.get(row)! + 1)"
              :class="{ computed: spreadsheet && data[cell(row, col)]?.startsWith('=') }"
              @focus="activeCell = cell(row, col); focused = row" @blur="focused = ''" />
          </td>
          <td v-if="database"><button type="button" class="relation" @click="inspecting = row">{{ link(row) }}</button></td>
        </tr>
      </tbody>
    </table>
  </div>
  <div v-else :class="view === '看板' ? 'kanban' : 'gallery'">
    <div v-for="[label, records] in groups" :key="label" class="group">
      <strong v-if="label">{{ label }} · {{ records.length }}</strong>
      <button v-for="row in records" :key="row" type="button" class="card" @click="inspecting = row">
        <b>{{ name(row) }}</b>
        <span v-for="col in grid.cols.slice(1)" :key="col" class="ex-hint">{{ columnLabel(col) }}：{{ grid.display(row, col) || '—' }}</span>
        <span class="ex-hint">关联：{{ link(row) }}</span>
      </button>
    </div>
  </div>
  <div v-if="!visible.length" class="ex-hint">没有符合条件的记录</div>
  <div v-if="database && inspecting" class="record">
    <div class="ex-row"><b class="fill">记录详情 · {{ name(inspecting) }}</b><button type="button" aria-label="关闭记录" @click="inspecting = ''"><X :size="14" /></button></div>
    <label v-for="col in grid.cols" :key="col" class="ex-row">{{ columnLabel(col) }}<ExpressInput class="fill" :field="cell(inspecting, col)" /></label>
    <label class="ex-row">关联记录
      <select :value="data[`relation:${inspecting}`] || ''" :disabled="!editable" class="fill" @change="change({ [`relation:${inspecting}`]: ($event.target as HTMLSelectElement).value })">
        <option value="">未关联</option>
        <option v-for="other in grid.rows.filter(r => r !== inspecting)" :key="other" :value="other">{{ name(other) }}</option>
      </select>
      <button v-if="grid.rowIndex.has(data[`relation:${inspecting}`])" type="button" @click="inspecting = data[`relation:${inspecting}`]">查看关联</button>
    </label>
  </div>
  <div v-if="error" class="ex-error">{{ error }}</div>
  <div v-if="editable" class="ex-row actions">
    <button type="button" @click="addRow"><Plus :size="14" />{{ database ? '记录' : '行' }}</button>
    <button v-if="view === '表格'" type="button" @click="addColumn"><Plus :size="14" />{{ database ? '字段' : '列' }}</button>
    <span v-if="database" class="ex-hint">点击行号或卡片可编辑详情和关联记录</span>
  </div>
  <div v-if="database || spreadsheet" class="ex-row ex-hint stats">
    {{ visible.length }}/{{ grid.rows.length }} 行
    <select v-model="statistic" aria-label="统计列"><option value="">统计末列</option><option v-for="id in grid.cols" :key="id" :value="id">{{ columnLabel(id) }}</option></select>
    <span>{{ stats }}</span>
  </div>
</template>

<style scoped>
.filters select, .stats select { max-width: min(142px, 100%); }
.table-scroll, .kanban { overflow: auto; max-height: 430px; margin-top: 8px; }
.table-scroll:first-child { margin-top: 0; }
.table-scroll table.matrix { table-layout: auto; width: 100%; margin: 0; border-collapse: separate; border-spacing: 0; border: 1px solid var(--rule-strong); border-radius: var(--radius-sm); }
.matrix :is(td, th) { padding: 0; min-width: 116px; border: 0; border-right: 1px solid var(--rule); border-bottom: 1px solid var(--rule); vertical-align: middle; }
.matrix th, .matrix td.counter { background: var(--surface-1); font-size: 12px; color: var(--ink-2); }
.matrix th { position: sticky; top: 0; z-index: 1; }
.matrix .counter { width: 52px; min-width: 42px; text-align: center; }
.header-cell { display: flex; align-items: center; justify-content: center; gap: 2px; padding: 0 3px; }
.table-scroll .matrix :is(input, select, button) { border: none; background: transparent; border-radius: 0; }
.table-scroll .matrix :is(input, select) { width: 100%; min-width: 65px; padding: 6px; }
.table-scroll .matrix button { padding: 3px; }
.table-scroll .matrix button.remove { color: var(--ink-3); }
.table-scroll .matrix input.computed, .address, .table-scroll .matrix .relation { color: var(--accent-hover); }
.table-scroll .matrix td:focus-within { background: var(--accent-soft); }
.actions, .stats, .record, .gallery { margin-top: 8px; }
.stats { font-variant-numeric: tabular-nums; }
.formula summary { color: var(--accent-hover); cursor: pointer; }
.record { border-radius: var(--radius); background: var(--surface-1); padding: 10px; overflow-wrap: anywhere; }
.kanban { display: flex; gap: 8px; }
.kanban .group { flex: 1 0 174px; min-width: 0; padding: 7px; background: var(--surface-1); border-radius: var(--radius); overflow-wrap: anywhere; }
.gallery .group { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(170px, 100%), 1fr)); gap: 7px; }
.group button.card { width: 100%; text-align: left; flex-direction: column; align-items: flex-start; padding: 10px; margin: 6px 0 0; }
</style>
