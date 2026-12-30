<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { ArrowDown, ArrowUp, GitBranch, Minus, MousePointer2, MoveRight, Pencil, Plus, Trash2 } from 'lucide-vue-next'
import { ids, messages, uid, useExpress, type Fields } from './expressData'
import ExpressInput from './ExpressInput.vue'

const { kind, editable, data, change } = useExpress()
const board = computed(() => kind.value === 'board')
const sequence = computed(() => kind.value === 'sequence')
const mind = computed(() => kind.value === 'mind')
const nodeLabel = computed(() => sequence.value ? '参与者' : board.value ? '便签' : mind.value ? '主题' : '节点')
const edgeLabel = computed(() => sequence.value ? '消息' : kind.value === 'state' ? '转换' : '连线')
const mode = ref<'select' | 'pen' | 'connect'>('select')
const selected = ref('')
const zoom = ref(1)
const preview = shallowRef<(Point & { id: string }) | null>(null)
const marker = 'arrow-' + uid()
const svg = ref<SVGSVGElement>()
const palette = ['#6366f1', '#0891b2', '#059669', '#d97706', '#e11d48']
const color = ref(palette[0])
const width = computed(() => sequence.value ? Math.max(680, nodeIds.value.length * 180) : Math.min(4000, Math.max(680, Number(data.value.width) || 0)))
const height = computed(() => sequence.value ? Math.max(240, 115 + edges.value.length * 62) : Math.min(3000, Math.max(320, Number(data.value.height) || 0)))
const nodeIds = computed(() => ids(data.value, 'node'))
const edges = computed(() => messages(data.value, nodeIds.value))
const nodes = computed(() => nodeIds.value.map((id, i) => {
  const [x, y] = (data.value[`pos:${id}`] || '').split(',').map(Number)
  const p = sequence.value ? { x: (i + .5) * width.value / nodeIds.value.length, y: 42 }
    : preview.value?.id === id ? preview.value : bounded(x || 90, y || 90)
  const text = data.value[`node:${id}`] || '未命名'
  const chars = Array.from(text)
  const lines = [chars.slice(0, 9).join('')]
  if (chars.length > 9) lines.push(chars.slice(9, 17).join('') + (chars.length > 17 ? '…' : ''))
  const tint = data.value[`color:${id}`]
  return { id, x: p.x, y: p.y, text, lines, tint: palette.includes(tint) ? tint : palette[0] }
}))
const active = computed(() => selected.value.split(':')[1])
const edgeIndex = computed(() => edges.value.findIndex(e => `edge:${e.id}` === selected.value))
const activeEdge = computed(() => edges.value[edgeIndex.value])
const activeNode = computed(() => nodes.value.find(n => `node:${n.id}` === selected.value))
watch([nodes, edges], () => {
  if (!activeNode.value && !activeEdge.value && !selected.value.startsWith('ink:')) selected.value = ''
})
const strokes = computed(() => ids(data.value, 'ink').flatMap(id => {
  const value = data.value[`ink:${id}`]
  const tint = data.value[`color:${id}`]
  return /^[\d ,]+$/.test(value) ? [{ id, points: value, color: palette.includes(tint) ? tint : palette[0] }] : []
}))

type Point = { x: number; y: number }
type Gesture = { pointer: number; id: string; before: string; offset: Point }
let gesture: Gesture | undefined
const path = ref('')
function bounded(x: number, y: number) {
  return { x: Math.round(Math.min(width.value - 76, Math.max(76, x))), y: Math.round(Math.min(height.value - 36, Math.max(36, y))) }
}
function position(e: PointerEvent) {
  const matrix = svg.value!.getScreenCTM()!
  const p = new DOMPoint(e.clientX, e.clientY).matrixTransform(matrix.inverse())
  return { x: Math.round(Math.min(width.value, Math.max(0, p.x))), y: Math.round(Math.min(height.value, Math.max(0, p.y))) }
}
function down(e: PointerEvent) {
  if (!editable.value || gesture || !e.isPrimary || e.button !== 0) return
  e.preventDefault()
  const hit = (e.target as Element).closest<SVGElement>('[data-hit]')?.dataset.hit || ''
  const id = hit.split(':')[1]
  const p = position(e)
  if (mode.value === 'pen') {
    selected.value = ''
    path.value = `${p.x},${p.y} ${p.x},${p.y}`
    gesture = { pointer: e.pointerId, id: '', before: '', offset: p }
  } else if (mode.value === 'connect' && hit.startsWith('node:')) {
    if (activeNode.value) connect(activeNode.value.id, id)
    else selected.value = hit
    return
  } else {
    selected.value = hit
    const n = activeNode.value
    if (hit.startsWith('ink:')) gesture = { pointer: e.pointerId, id: hit, before: data.value[hit], offset: p }
    else if (n && !sequence.value) gesture = { pointer: e.pointerId, id, before: data.value[`pos:${id}`] || '', offset: { x: n.x - p.x, y: n.y - p.y } }
    else return
  }
  svg.value!.setPointerCapture(e.pointerId)
}
function move(e: PointerEvent) {
  if (!gesture || gesture.pointer !== e.pointerId) return
  const p = position(e), { offset, id } = gesture
  if (id.startsWith('ink:')) preview.value = { id, x: p.x - offset.x, y: p.y - offset.y }
  else if (id) preview.value = { id, ...bounded(p.x + offset.x, p.y + offset.y) }
  else if (Math.hypot(p.x - offset.x, p.y - offset.y) >= 2) {
    path.value += ` ${p.x},${p.y}`
    gesture.offset = p
  }
}
function finish(e: PointerEvent) {
  if (!gesture || gesture.pointer !== e.pointerId) return
  const { id, before } = gesture
  gesture = undefined
  if (id && preview.value) {
    const { x, y } = preview.value
    if (id.startsWith('ink:')) {
      const moved = before.split(' ').map(pair => {
        const [a, b] = pair.split(',').map(Number)
        return `${Math.min(width.value, Math.max(0, a + x))},${Math.min(height.value, Math.max(0, b + y))}`
      }).join(' ')
      change({ [id]: moved }, { [id]: before })
    } else change({ [`pos:${id}`]: `${x},${y}` }, { [`pos:${id}`]: before })
  } else if (path.value) {
    const stroke = uid()
    change({ [`ink:${stroke}`]: path.value, [`color:${stroke}`]: color.value })
  }
  path.value = ''
  preview.value = null
}
function addNode(branch = false) {
  const parent = branch ? activeNode.value : undefined
  const id = uid(), edge = uid()
  const patch: Fields = { [`node:${id}`]: branch ? '子主题' : `新${nodeLabel.value}`, [`color:${id}`]: color.value }
  if (!sequence.value) {
    let x = parent ? parent.x + 190 : 100, y = parent ? parent.y : 68
    const occupied = (x: number, y: number) => nodes.value.some(n => Math.abs(n.x - x) < 155 && Math.abs(n.y - y) < 70)
    if (x > 3924) x = 100
    while (occupied(x, y) && y < 2870) {
      if (!branch && x + 270 < width.value) x += 180
      else { if (!branch) x = 100; y += 84 }
    }
    if (x + 90 > width.value) patch.width = String(x + 90)
    if (y + 50 > height.value) patch.height = String(y + 50)
    patch[`pos:${id}`] = `${x},${y}`
  }
  if (parent) patch[`edge:${edge}`] = `${parent.id}:${id}`
  change(patch)
  selected.value = `node:${id}`
  mode.value = 'select'
}
function connect(from: string, to: string) {
  const id = uid()
  change({ [`edge:${id}`]: `${from}:${to}`, [`order:${id}`]: String((edges.value.at(-1)?.order ?? 0) + 1) })
  selected.value = `edge:${id}`
  mode.value = 'select'
}
function shiftMessage(by: number) {
  const list = [...edges.value]
  const [entry] = list.splice(edgeIndex.value, 1)
  list.splice(edgeIndex.value + by, 0, entry)
  const patch: Fields = {}
  list.forEach(({ id }, i) => { patch[`order:${id}`] = String(i + 1) })
  change(patch)
}
function removeSelected() {
  if (selected.value) change({ [`deleted:${selected.value}`]: '1' })
  selected.value = ''
  mode.value = 'select'
}

// Clip arrows to the rectangular node boundary. Opposite directions take
// opposite arcs, while a self-transition loops back into its own node.
function boundary(a: Point, b: Point) {
  const dx = b.x - a.x, dy = b.y - a.y
  const scale = 1 / Math.max(Math.abs(dx) / 70, Math.abs(dy) / 27, .001)
  return `${a.x + dx * scale},${a.y + dy * scale}`
}
const paths = computed(() => {
  const lookup = new Map(nodes.value.map(n => [n.id, n]))
  const pairs = new Set(edges.value.map(e => `${e.from}:${e.to}`))
  return edges.value.map((e, i) => {
    const a = lookup.get(e.from)!, b = lookup.get(e.to)!
    let x = (a.x + b.x) / 2, y = (a.y + b.y) / 2, d: string
    if (sequence.value) {
      y = 114 + i * 62
      const direction = a.x + 78 < width.value ? 1 : -1
      if (a === b) x += 30 * direction
      d = a === b ? `M${a.x},${y} h${52 * direction} v20 H${a.x}` : `M${a.x},${y} H${b.x}`
    } else if (a === b) {
      const sign = y > 90 ? -1 : 1
      d = `M${x - 32},${y + sign * 27} c-42,${sign * 58} 106,${sign * 58} 64,0`
      y += sign * 70
    } else {
      const dx = b.x - a.x, dy = b.y - a.y
      const bend = pairs.has(`${e.to}:${e.from}`) ? 80 / Math.max(1, Math.hypot(dx, dy)) : 0
      const mid = { x: x - dy * bend, y: y + dx * bend }
      x = (x + mid.x) / 2
      y = (y + mid.y) / 2
      d = `M${boundary(a, mid)} Q${mid.x},${mid.y} ${boundary(b, mid)}`
    }
    return { ...e, d, x, y: y - 8 }
  })
})
</script>

<template>
  <div class="ex-row tools">
    <template v-if="editable">
      <button type="button" :class="{ on: mode === 'select' }" title="选择或移动" @click="mode = 'select'"><MousePointer2 :size="14" />选择</button>
      <button type="button" @click="addNode()"><Plus :size="14" />{{ nodeLabel }}</button>
      <button v-if="mind" type="button" :disabled="!activeNode" @click="addNode(true)"><GitBranch :size="14" />子主题</button>
      <button type="button" :class="{ on: mode === 'connect' }" :disabled="!nodes.length" @click="mode = 'connect'"><MoveRight :size="14" />{{ edgeLabel }}</button>
      <template v-if="board">
        <button type="button" :class="{ on: mode === 'pen' }" @click="mode = 'pen'"><Pencil :size="14" />画笔</button>
        <button v-for="tint in palette" :key="tint" type="button" class="swatch" :class="{ on: color === tint }" :aria-label="`颜色 ${tint}`" @click="color = tint; if ((activeNode || selected.startsWith('ink:')) && mode === 'select') change({ [`color:${active}`]: tint })"><i :style="{ background: tint }" /></button>
      </template>
      <button v-if="!sequence && height < 3000" type="button" @click="change({ height: String(Math.min(height + 180, 3000)) })">加高</button>
    </template>
    <div class="ex-row zoom">
      <button type="button" title="缩小" :disabled="zoom <= .5" @click="zoom -= .25"><Minus :size="13" /></button>
      <button type="button" title="还原缩放" @click="zoom = 1">{{ zoom * 100 }}%</button>
      <button type="button" title="放大" :disabled="zoom >= 2" @click="zoom += .25"><Plus :size="13" /></button>
    </div>
  </div>
  <div class="drawing">
    <svg ref="svg" :viewBox="`0 0 ${width} ${height}`" :style="{ width: `${zoom * 100}%`, minWidth: `${width * zoom * .74}px` }"
      :class="{ interactive: editable, pen: mode === 'pen', connecting: mode === 'connect' }"
      @pointerdown="down" @pointermove="move" @pointerup="finish" @pointercancel="finish" @lostpointercapture="finish">
      <defs>
        <marker :id="marker" markerWidth="8" markerHeight="8" refX="7" refY="4" orient="auto"><path d="M0 0L8 4L0 8Z" fill="var(--ink-2)" /></marker>
      </defs>
      <g v-if="sequence">
        <line v-for="n in nodes" :key="n.id" :x1="n.x" :x2="n.x" y1="70" :y2="height - 15" stroke="var(--ink-4)" stroke-dasharray="6 5" />
      </g>
      <g v-for="stroke in strokes" :key="stroke.id" :data-hit="`ink:${stroke.id}`" class="hit movable"
        :transform="preview?.id === `ink:${stroke.id}` ? `translate(${preview.x} ${preview.y})` : undefined">
        <polyline :points="stroke.points" fill="none" stroke="transparent" stroke-width="14" />
        <polyline :points="stroke.points" fill="none" :stroke="stroke.color" :stroke-width="selected === `ink:${stroke.id}` ? 6 : 3" stroke-linecap="round" stroke-linejoin="round" />
      </g>
      <g v-for="e in paths" :key="e.id" class="hit" :data-hit="`edge:${e.id}`">
        <title>{{ e.text }}</title>
        <path :d="e.d" fill="none" stroke="transparent" stroke-width="15" />
        <path :d="e.d" fill="none" :stroke="activeEdge?.id === e.id ? 'var(--accent)' : 'var(--ink-2)'" :stroke-width="activeEdge?.id === e.id ? 2.3 : 1.5" :marker-end="mind ? undefined : `url(#${marker})`" />
        <text :x="e.x" :y="e.y" class="edge-label">{{ e.text.length > 18 ? e.text.slice(0, 17) + '…' : e.text }}</text>
      </g>
      <g v-for="n in nodes" :key="n.id" class="hit" :class="{ movable: !sequence }" :data-hit="`node:${n.id}`" :transform="`translate(${n.x} ${n.y})`">
        <title>{{ n.text }}</title>
        <rect x="-69" y="-26" width="138" height="52" :rx="kind === 'state' || mind ? 25 : board ? 2 : 8" fill="var(--surface-0)" />
        <rect x="-69" y="-26" width="138" height="52" :rx="kind === 'state' || mind ? 25 : board ? 2 : 8" :fill="n.tint" fill-opacity=".12" :stroke="n.tint" :stroke-width="activeNode?.id === n.id ? 3.5 : 1" />
        <text v-for="(line, i) in n.lines" :key="i" :y="5 + i * 18 - (n.lines.length - 1) * 9">{{ line }}</text>
      </g>
      <polyline v-if="path" :points="path" fill="none" :stroke="color" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" />
    </svg>
  </div>
  <template v-if="editable">
    <div class="ex-row inspector">
      <select v-model="selected" aria-label="选择图形" @change="mode = 'select'">
        <option value="">选择图形</option>
        <option v-for="(n, i) in nodes" :key="n.id" :value="`node:${n.id}`">{{ nodeLabel }} {{ i + 1 }} · {{ n.text }}</option>
        <option v-for="(e, i) in edges" :key="e.id" :value="`edge:${e.id}`">{{ edgeLabel }} {{ i + 1 }} · {{ e.text || `${data[`node:${e.from}`]} → ${data[`node:${e.to}`]}` }}</option>
        <option v-for="(s, i) in strokes" :key="s.id" :value="`ink:${s.id}`">笔迹 {{ i + 1 }}</option>
      </select>
      <ExpressInput v-if="activeNode" class="fill" :field="selected" :placeholder="`${nodeLabel}名称`" />
      <template v-if="activeEdge">
        <ExpressInput class="fill" :field="`caption:${active}`" :placeholder="`${edgeLabel}说明`" />
        <template v-if="sequence">
          <button type="button" title="消息上移" :disabled="edgeIndex === 0" @click="shiftMessage(-1)"><ArrowUp :size="14" /></button>
          <button type="button" title="消息下移" :disabled="edgeIndex === edges.length - 1" @click="shiftMessage(1)"><ArrowDown :size="14" /></button>
        </template>
      </template>
      <button v-if="selected" type="button" title="移除所选图形" @click="removeSelected"><Trash2 :size="14" /></button>
    </div>
    <div v-if="activeEdge" class="ex-row">
      <select :value="activeEdge.from" aria-label="起点" @change="change({ [selected]: `${($event.target as HTMLSelectElement).value}:${activeEdge.to}` })">
        <option v-for="n in nodes" :key="n.id" :value="n.id">{{ n.text }}</option>
      </select>→
      <select :value="activeEdge.to" aria-label="终点" @change="change({ [selected]: `${activeEdge.from}:${($event.target as HTMLSelectElement).value}` })">
        <option v-for="n in nodes" :key="n.id" :value="n.id">{{ n.text }}</option>
      </select>
    </div>
    <div class="ex-hint tips">
      <template v-if="mode === 'connect'">{{ activeNode ? `起点：${activeNode.text}，点击终点生成${edgeLabel}` : '依次点击起点、终点' }}</template>
      <template v-else-if="mode === 'pen'">按住拖动绘制，自由笔画在松开时同步。切换「选择」可移除笔迹。</template>
      <template v-else>点击图形修改文字{{ sequence ? '，选择消息可调整顺序。' : `；拖动${nodeLabel}调整位置。` }}</template>
    </div>
  </template>
</template>

<style scoped>
.drawing { margin: 8px 0; overflow: auto; max-height: 520px; border: 1px solid var(--rule); border-radius: var(--radius-sm); background: radial-gradient(circle, var(--rule-strong) .8px, transparent 1px) 0 0 / 16px 16px; }
.drawing svg { display: block; max-width: none; user-select: none; }
.drawing svg.interactive { touch-action: none; }
.interactive .hit { cursor: pointer; }
.interactive .hit.movable { cursor: grab; }
.interactive.pen, .interactive.pen .hit, .interactive.connecting .hit { cursor: crosshair; }
.drawing text { text-anchor: middle; fill: var(--ink); font: 500 14px var(--font-sans); }
.drawing text.edge-label { font-size: 13px; stroke: var(--surface-0); stroke-width: 5; paint-order: stroke; }
.tools .zoom { margin-left: auto; gap: 2px; }
.tools .zoom button, .tools button.swatch { padding: 4px; }
.swatch i { width: 15px; height: 15px; border-radius: 50%; }
.inspector select { max-width: min(100%, 195px); }
.tips { margin-top: 6px; }
</style>
