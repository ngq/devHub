<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, provide, ref, toRaw } from 'vue'
import { NodeViewContent, NodeViewWrapper, nodeViewProps } from '@tiptap/vue-3'
import { AlertTriangle, ArchiveRestore, GripVertical } from 'lucide-vue-next'
import { cell, context, ids, isGrid, labels, readFields, type Fields, type Kind } from './expressData'
import { columnName } from './expressSheet'
import ExpressInput from './ExpressInput.vue'
import ExpressCanvas from './ExpressCanvas.vue'
import ExpressGrid from './ExpressGrid.vue'
import ExpressMedia from './ExpressMedia.vue'
import DocumentPicture from './DocumentPicture.vue'
import { documentFile, inlinePicture } from './documentAssets'

const ExpressEquation = defineAsyncComponent(() => import('./ExpressEquation.vue'))
const props = defineProps(nodeViewProps)
// Tiptap's Vue renderer proxies props; compare raw immutable ProseMirror nodes.
const block = computed(() => toRaw(props.node))
const kind = computed<Kind>(() => block.value.attrs.kind)
const index = computed(() => readFields(block.value))
const data = computed(() => index.value.data)
const editable = ref(props.editor.isEditable)
// setEditable(role, false) deliberately emits no editor transaction or update.
// Follow the actual view's editability and also check it at dispatch time.
const access = new MutationObserver(() => { editable.value = props.editor.isEditable })
onMounted(() => {
  editable.value = props.editor.isEditable
  access.observe(props.view.dom, { attributes: true, attributeFilter: ['contenteditable'] })
})
onBeforeUnmount(() => access.disconnect())

function change(patch: Fields, expected: Fields = {}, resolving = false) {
  const { editor } = props
  if (!editor.isEditable || editor.isDestroyed) return
  const start = props.getPos()
  if (start == null) return
  const { doc, schema, tr } = editor.state
  const current = doc.nodeAt(start)
  if (!current || current.type !== block.value.type || current.attrs.kind !== kind.value) return
  const { data: live, entries, conflicts } = current === block.value ? index.value : readFields(current)
  const added = []
  for (const [name, value] of Object.entries(patch)) {
    if (!resolving && name === 'url' && /^\s*(?:blob|data):/i.test(value)) continue
    if (live[name] === value && !(resolving && conflicts.has(name))) continue
    const existing = entries.get(name)
    if (!existing) {
      added.push(schema.nodes.expressField.create({ name }, schema.nodes.expressA.create({ value })))
      continue
    }
    // A drag, upload or IME composition may finish against a stale projection.
    // Keep both inputs; the user, not a timestamp, decides which one to retain.
    const stale = !resolving && name in expected && (live[name] ?? '') !== expected[name]
    let target = existing[0]
    for (const entry of existing) if (entry.node.childCount) target = entry
    for (const entry of existing) {
      const { node, offset } = entry
      const from = start + 2 + offset, to = from + node.content.size
      if (entry !== target) {
        if (resolving && node.childCount) tr.delete(tr.mapping.map(from), tr.mapping.map(to))
        continue
      }
      const type = node.lastChild?.type.name === 'expressA' ? schema.nodes.expressB : schema.nodes.expressA
      const first = resolving ? from : stale ? to : to - (node.lastChild?.nodeSize ?? 0)
      tr.replaceWith(tr.mapping.map(first), tr.mapping.map(to), type.create({ value }))
    }
  }
  if (added.length) tr.insert(tr.mapping.map(start + 1 + current.content.size), added)
  if (tr.docChanged) editor.view.dispatch(tr)
}
provide(context, { data, kind, editable, change })

const deleted = computed(() => Object.keys(data.value).filter(k => k.startsWith('deleted:') && data.value[k]))
function describe(key: string) {
  const d = data.value
  const [type, id, col] = key.split(':')
  const rows = ids(d, 'row', true), cols = ids(d, 'col', true)
  switch (type) {
    case 'cell': return `${columnName(cols.indexOf(col))}${rows.indexOf(id) + 1}`
    case 'row': return `行 ${rows.indexOf(id) + 1} ${d[cell(id, cols[0])] || ''}`
    case 'col': return `列 ${d[key] || columnName(cols.indexOf(id))}`
    case 'ink': return '画笔轨迹'
    case 'pos': return `${d[`node:${id}`] || d[`pin:${id}`] || ''} 位置`
    case 'edge': case 'caption': return `连线 ${d[`caption:${id}`] || ''}`
    case 'node': case 'pin': return d[key] || '未命名'
    case 'relation': return `行 ${rows.indexOf(id) + 1} 的关联记录`
    case 'url': return '链接或图片'
    case 'title': return '标题'
    default: return key
  }
}
</script>

<template>
  <NodeViewWrapper class="express" :class="{ 'is-selected': selected }" contenteditable="false">
    <NodeViewContent hidden />
    <div class="ex-head">
      <GripVertical v-if="editable" :size="15" class="grip" data-drag-handle />
      <strong>{{ labels[kind] }}</strong>
      <ExpressInput v-if="editable || data.title" field="title" placeholder="添加标题" class="title" />
      <span v-if="!editable" class="ex-hint">只读</span>
    </div>
    <div class="body" @mousedown.stop @keydown.stop @paste.stop @copy.stop @cut.stop @drop.stop>
      <div v-if="index.conflicts.size" class="conflict">
        <div class="ex-row"><AlertTriangle :size="15" />同时修改了同一内容，已保留各版本。{{ editable ? '请选择要保留的值：' : '请编辑者确认。' }}</div>
        <div v-for="[key, values] in index.conflicts" :key="key" class="ex-row">
          {{ describe(key) }}
          <button v-for="(value, i) in values" :key="i" :disabled="!editable" type="button" @click="change({ [key]: value }, {}, true)">
            <DocumentPicture v-if="documentFile(value) || inlinePicture.test(value)" :doc-id="extension.options.docId" :file-sources="extension.options.fileSources" :src="value" alt="图片版本" />
            <template v-else>{{ value || '清空' }}</template>
          </button>
        </div>
      </div>
      <ExpressGrid v-if="isGrid(kind)" />
      <ExpressEquation v-else-if="kind === 'equation'" />
      <ExpressMedia v-else-if="kind === 'prototype' || kind === 'image'" :upload="extension.options.upload" :doc-id="extension.options.docId" :file-sources="extension.options.fileSources" />
      <ExpressCanvas v-else />
      <details v-if="editable && deleted.length" class="trash">
        <summary>已移除 {{ deleted.length }} 项</summary>
        <div class="ex-row">
          <button v-for="key in deleted" :key="key" type="button" @click="change({ [key]: '' })"><ArchiveRestore :size="13" />恢复 {{ describe(key.slice(8)) }}</button>
        </div>
      </details>
    </div>
  </NodeViewWrapper>
</template>

<style scoped>
.express { min-width: 0; max-width: 100%; margin: 14px 0; border: 1px solid var(--rule-strong); border-radius: var(--radius); overflow: hidden; color: var(--ink-body); background: var(--surface-0); font: 13px/1.55 var(--font-sans); text-align: left; }
.is-selected { border-color: var(--accent); }
.ex-head { display: flex; align-items: center; gap: 7px; padding: 7px 10px; background: var(--surface-1); border-bottom: 1px solid var(--rule); }
.ex-head strong { color: var(--ink); flex-shrink: 0; }
.grip { cursor: grab; color: var(--ink-3); }
.body { padding: 10px; }
.express :deep(.ex-row) { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; min-width: 0; }
.express :deep(.ex-row + .ex-row) { margin-top: 7px; }
.express :deep(.ex-hint), .trash { font-size: 12px; color: var(--ink-2); overflow-wrap: anywhere; }
.express :deep(:is(input:not([type=file]),select,button)) { max-width: 100%; font: inherit; color: inherit; background: var(--surface-0); border: 1px solid var(--rule-strong); border-radius: var(--radius-sm); padding: 4px 8px; line-height: 19px; min-width: 0; }
.express :deep(input.title) { background: transparent; border-color: transparent; flex: 1; }
.express :deep(.fill) { flex: 1 1 110px; }
.express :deep(button) { display: inline-flex; align-items: center; justify-content: center; gap: 4px; cursor: pointer; overflow-wrap: anywhere; }
.express :deep(button:hover:not(:disabled)), .express :deep(button.on) { color: var(--accent-hover); background: var(--accent-soft); border-color: var(--accent-ring); }
.express :deep(:is(button,select):disabled) { cursor: default; opacity: .55; }
.express :deep(:is(button,input,select):focus-visible) { outline: 2px solid var(--accent-ring); outline-offset: -1px; }
.express :deep(.ex-error) { color: var(--dot-danger); }
.conflict { background: var(--alert-warn-bg); padding: 8px; margin-bottom: 8px; border-radius: var(--radius-sm); }
.conflict button { max-height: 100px; overflow: auto; white-space: pre-wrap; }
.conflict img { max-height: 78px; }
.trash { margin-top: 8px; }
.trash summary { cursor: pointer; }
.trash .ex-row { margin-top: 6px; }
@media print { .express :deep(button), .grip, .trash { display: none; } }
</style>
