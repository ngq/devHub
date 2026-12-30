<template>
  <section class="collaborative-editor flex flex-1 min-h-0 min-w-0 flex-col" aria-label="文档正文">
    <div v-if="!editor" class="empty-state" :role="loadError ? 'alert' : 'status'">
      {{ loadError || '正在打开协作文档…' }}
    </div>
    <template v-else>
      <div ref="toolbar" class="editor-bar" :class="{ collapsed: !showTools }" @mousedown="preserveSelection">
        <button type="button" class="toggle-tools" :aria-expanded="showTools" :aria-controls="toolbarId"
          :title="showTools ? '收起工具栏' : '展开工具栏'" :aria-label="showTools ? '收起工具栏' : '展开工具栏'"
          @click="toggleTools">
          <PanelTopClose v-if="showTools" :size="16" />
          <template v-else><PanelTopOpen :size="16" />展开工具栏</template>
        </button>
        <div v-show="showTools" :id="toolbarId" class="tools" role="toolbar" aria-label="文档工具栏">
        <button title="文档大纲" :class="{ active: popup === 'outline' }" @click="open('outline', $event)">
          <ListTree :size="16" /><span class="wide-label">大纲</span>
        </button>
        <template v-if="editable">
          <button class="insert" title="插入内容（输入 / 打开）" @click="open('insert', $event)">
            <Plus :size="15" />插入<ChevronDown :size="12" />
          </button>
          <span class="divider" />
          <div class="format-strip" @wheel="scrollTools">
            <button title="撤销 · Ctrl+Z" :disabled="!editor.can().undo()" @click="editor.chain().focus().undo().run()"><Undo2 :size="15" /></button>
            <button title="重做 · Ctrl+Shift+Z" :disabled="!editor.can().redo()" @click="editor.chain().focus().redo().run()"><Redo2 :size="15" /></button>
            <span class="divider" />
            <select title="段落样式" aria-label="段落样式" :value="editor.getAttributes('heading').level || 0" @change="changeFormat($event, 'heading')">
              <option value="0">正文</option>
              <option v-for="n in 6" :key="n" :value="n">标题 {{ n }}</option>
            </select>
            <select title="字体" aria-label="字体" :value="editor.getAttributes('textStyle').fontFamily || ''" @change="changeFormat($event, 'font')">
              <option v-for="item in fonts" :key="item.label" :value="item.value" :style="{ fontFamily: item.value }">{{ item.label }}</option>
            </select>
            <select title="字号" aria-label="字号" :value="editor.getAttributes('textStyle').fontSize || ''" @change="changeFormat($event, 'size')">
              <option value="">字号</option>
              <option v-for="n in [12, 14, 16, 18, 20, 24, 28, 32, 36, 40, 48, 64]" :key="n" :value="`${n}px`">{{ n }}</option>
            </select>
            <span class="divider" />
            <button v-for="mark in marks" :key="mark.name" :title="mark.label" :aria-pressed="editor.isActive(mark.name)"
              @click="editor.chain().focus().toggleMark(mark.name).run()"><component :is="mark.icon" :size="15" /></button>
            <button title="文字颜色与高亮" :class="{ active: popup === 'colors' }" @click="open('colors', $event)">
              <span class="color-a" :style="{ borderColor: editor.getAttributes('textStyle').color || 'var(--accent)', backgroundColor: editor.getAttributes('highlight').color }">A</span><ChevronDown :size="11" />
            </button>
            <button title="清除格式" @click="editor.chain().focus().unsetAllMarks().unsetTextAlign().run()"><Eraser :size="15" /></button>
            <button title="段落对齐" @click="open('align', $event)"><component :is="alignment.icon" :size="15" /><ChevronDown :size="11" /></button>
            <span class="divider" />
            <button v-for="format in formats" :key="format.name" :title="format.label" :class="{ active: editor.isActive(format.name) }"
              @click="format.run(editor)"><component :is="format.icon" :size="15" /></button>
            <span class="divider" />
            <button title="链接 · Ctrl+K" :class="{ active: editor.isActive('link') }" @click="editLink($event)"><Link2 :size="16" /></button>
            <button title="插入表格" @click="editor.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()"><Table2 :size="15" /></button>
            <button title="插入图片 · 支持粘贴和拖放，单张不超过 25 MiB" @click="imageInput?.click()"><ImagePlus :size="16" /></button>
            <button title="导入 Markdown" @click="fileInput?.click()"><Upload :size="15" /></button>
          </div>
          <span class="divider" />
          <button title="当前块操作" @click="blockMenu($event)"><GripVertical :size="16" /><ChevronDown :size="11" /></button>
        </template>
        <span v-else class="readonly">{{ doc.role === 'commenter' ? '可评论' : '只读' }}</span>
        <div v-if="peers.length" class="avatars" :title="peers.map(p => p.name).join('、') + ' 正在查看'">
          <span v-for="p in peers.slice(0, 3)" :key="p.id" :style="{ backgroundColor: p.color }">{{ p.name[0] }}</span>
          <small v-if="peers.length > 3">+{{ peers.length - 3 }}</small>
        </div>
        <button title="快捷键" aria-label="快捷键" @click="open('keys', $event)"><Keyboard :size="16" /></button>
        </div>
      </div>
      <div v-if="editable && editor.isActive('table')" class="table-tools" role="toolbar" aria-label="表格工具" @mousedown.prevent @wheel="scrollTools">
        <Table2 :size="15" />
        <button v-for="action in tableActions" :key="action.label" :disabled="action.can && !action.can(editor)"
          :class="{ danger: action.label.startsWith('删除') }" @click="action.run(editor)">{{ action.label }}</button>
      </div>
      <div v-if="editable && editor.isActive('image')" class="table-tools" role="toolbar" aria-label="图片工具" @mousedown="preserveSelection">
        <span class="text-xs px-1">图片宽度</span>
        <input aria-label="图片宽度" type="range" min="10" max="100" step="5" :value="editor.getAttributes('image').scale || 100"
          @input="editor.commands.updateAttributes('image', { scale: ($event.target as HTMLInputElement).valueAsNumber })" />
        <button @click="editor.commands.updateAttributes('image', { scale: null })">原始大小</button>
        <button v-for="item in alignments.slice(0,3)" :key="item.value" :title="item.label"
          @click="editor.commands.updateAttributes('image', { align: item.value })"><component :is="item.icon" :size="15" /></button>
        <button @click="preview = editor.getAttributes('image').src">预览</button>
      </div>
      <UiDialog v-if="preview" :open="true" wide title="图片预览" @update:open="preview = ''">
        <DocumentPicture :src="preview" :doc-id="doc.id" :file-sources="doc.file_sources" alt="图片预览" class="max-w-full max-h-[72vh] object-contain" />
      </UiDialog>
      <div class="document-scroll" @scroll.passive="onScroll" @compositionstart.capture="hideSelectionTools"
        @focusout="onEditorFocusOut">
        <div class="document-page" @click.self="focusEnd">
          <EditorContent :editor="editor" class="document-content" @click.self="focusEnd" />
          <!-- Both plugins reparent their elements. Vue needs a stable parent to
               patch when an open session gains or loses editing permission. -->
          <div v-if="editable" class="contents">
          <BubbleMenu :editor="editor" plugin-key="selectionTools" :options="selectionOptions"
            :should-show="showSelectionTools" class="selection-tools" role="group" aria-label="选区格式"
            @mousedown.prevent @keydown.esc.stop.prevent="dismissSelectionTools">
            <button v-for="mark in marks" :key="mark.name" type="button" :title="mark.label" :aria-label="mark.label"
              :aria-pressed="editor.isActive(mark.name)" @click="formatSelection(mark.name)">
              <component :is="mark.icon" :size="16" />
            </button>
            <span class="divider" />
            <button type="button" title="链接 · Ctrl+K" aria-label="编辑链接" :aria-pressed="editor.isActive('link')"
              @click="canFormatSelection(editor) && editLink($event)"><Link2 :size="16" /></button>
          </BubbleMenu>
          <DragHandle :editor="editor" :on-node-change="hoverBlock">
            <button type="button" class="drag-control" title="拖动排序 · 点击操作块" @click="blockMenu($event, hoveredId)">
              <GripVertical :size="16" />
            </button>
          </DragHandle>
          </div>
        </div>
      </div>
      <input ref="imageInput" hidden type="file" multiple accept="image/png,image/jpeg,image/webp,image/gif" @change="pickImages" />
      <input ref="fileInput" hidden type="file" accept=".md,.markdown,.txt,text/markdown" @change="pickMarkdown" />
    </template>

    <Teleport to="body">
      <div v-if="popup && editor" ref="floating" class="document-popup" :class="`popup-${popup}`" :style="position"
        tabindex="-1" @mousedown="preserveSelection" @keydown.esc="dismissPopup">
        <template v-if="popup === 'insert' || popup === 'slash'">
          <input v-if="popup === 'insert'" ref="searchInput" v-model="query" type="search" placeholder="搜索内容块、模板或工具" aria-label="搜索插入工具"
            @input="highlighted = 0" @keydown="navigateMenu" />
          <div v-else class="caption">插入内容 <span>↑ ↓ 选择 · Enter 确认</span></div>
          <div class="options" role="listbox" aria-label="插入内容">
            <button v-for="(tool, i) in filteredTools" :key="tool.label" role="option" :aria-selected="highlighted === i"
              :class="{ active: highlighted === i }" @pointermove="highlighted = i" @click="useTool(i)">
              <component :is="tool.icon" :size="16" />{{ tool.label }}
            </button>
            <div v-if="!filteredTools.length" class="hint">没有匹配的工具</div>
          </div>
        </template>
        <template v-else-if="popup === 'outline'">
          <div class="caption">文档大纲<span>{{ outline.length }} 个标题</span></div>
          <button v-for="entry in outline" :key="entry.pos" :style="{ paddingLeft: `${8 + 13 * (entry.level - 1)}px` }"
            :class="{ active: currentHeading === entry.pos }" @click="jump(entry.pos)"><span class="ellipsis">{{ entry.title }}</span></button>
          <div v-if="!outline.length" class="hint">添加标题后可在此快速跳转</div>
        </template>
        <template v-else-if="popup === 'colors'">
          <div v-for="group in palettes" :key="group.type">
            <div class="caption">{{ group.title }}<button @click="color(group.type, '')">恢复默认</button></div>
            <div class="palette">
              <button v-for="value in group.values" :key="value" :title="value" :style="{ backgroundColor: value }" @click="color(group.type, value)" />
              <label title="自定义颜色"><Palette :size="15" /><input type="color" @change="color(group.type, ($event.target as HTMLInputElement).value)" /></label>
            </div>
          </div>
        </template>
        <template v-else-if="popup === 'align'">
          <button v-for="item in alignments" :key="item.value" :class="{ active: item.value === alignment.value }"
            @click="editor.chain().focus().setTextAlign(item.value).run(); closePopup()"><component :is="item.icon" :size="15" />{{ item.label }}</button>
        </template>
        <template v-else-if="popup === 'block'">
          <button v-for="action in blockActions" :key="action.value" :class="{ danger: action.value === 'delete' }" @click="blockAction(action.value)">
            <component :is="action.icon" :size="15" />{{ action.label }}
          </button>
          <button @click="editor.commands.setMeta(foldKey, '*'); closePopup()"><ChevronsUpDown :size="15" />全部展开</button>
        </template>
        <form v-else-if="popup === 'link'" @submit.prevent="applyLink">
          <div class="caption">编辑链接<span>Ctrl + 点击打开</span></div>
          <input v-if="editor.state.selection.empty" v-model="linkLabel" aria-label="显示文字" placeholder="显示文字（可选）" />
          <input ref="urlInput" v-model="linkUrl" aria-label="链接地址" placeholder="https:// 或站内路径" required />
          <div class="form-actions">
            <button v-if="editor.isActive('link')" type="button" class="danger" @click="editor.chain().focus().unsetLink().run(); closePopup()">移除链接</button>
            <button type="button" @click="dismissPopup()">取消</button><button class="apply" type="submit">确定</button>
          </div>
        </form>
        <template v-else-if="popup === 'keys'">
          <div class="caption">快捷键<span>Mac 使用 ⌘</span></div>
          <div v-for="[label, keys] in shortcuts" :key="label" class="shortcut">{{ label }}<kbd class="dh-kbd">{{ keys }}</kbd></div>
        </template>
      </div>
    </Teleport>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, useId, watch } from 'vue';
import { Editor, EditorContent } from '@tiptap/vue-3';
import { BubbleMenu } from '@tiptap/vue-3/menus';
import type { Node } from '@tiptap/pm/model';
import Placeholder from '@tiptap/extension-placeholder';
import Collaboration from '@tiptap/extension-collaboration';
import CollaborationCaret from '@tiptap/extension-collaboration-caret';
import DragHandle from '@tiptap/extension-drag-handle-vue-3';
import {
  ArrowDown, ArrowUp, Blocks, ChevronDown, ChevronsUpDown, Copy, Eraser, FilePlus2, FolderOpen, GripVertical,
  History, ImagePlus, Keyboard, LayoutTemplate, Link2, ListTree, MessageSquare, Palette, PanelTopClose, PanelTopOpen, Plus,
  Redo2, Send, Sparkles, Table2, Trash2, Undo2, Upload,
} from 'lucide-vue-next';
import type { DocBridge, DocDetail, DocSelection } from '@/api/documents';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';
import { expressTools } from './ExpressBlock';
import { docTemplates } from './templates';
import { contentExtensions, currentSelection } from './editorContent';
import { actOnBlock, FoldBlocks, foldKey, ReadOnlyGuard, selectedBlockId, type BlockAction } from './editorBlocks';
import { insertImages, makeBridge, normalizeLink } from './editorBridge';
import { EditorSession } from './editorSession';
import DocumentPicture from './DocumentPicture.vue';
import { importDoc } from './documentIO';
import { alignments, basicTools, fonts, formats, marks, tableActions } from './editorTools';
import { canFormatSelection } from './selectionTools';
import './documentContent.css';

type Panel = 'review' | 'ai' | 'delivery' | 'versions' | 'library';
type Popup = 'insert' | 'slash' | 'outline' | 'block' | 'colors' | 'align' | 'keys' | 'link';
const props = defineProps<{ doc: DocDetail; focused?: boolean }>();
const emit = defineEmits<{
  ready: [bridge: DocBridge];
  editable: [value: boolean];
  selection: [selection: DocSelection];
  saved: [doc: DocDetail];
  status: [text: string];
  panel: [name: Panel];
}>();
const app = useAppStore();
const editor = shallowRef<Editor>();
const editable = ref(false);
const loadError = ref('');
let session: EditorSession | undefined;
let bridge: DocBridge;
const peers = shallowRef<{ id: number; name: string; color: string }[]>([]);
const toolbar = ref<HTMLElement>();
const toolbarId = useId();
const showTools = ref(!props.focused);
let restoreTools = true;
let popupTrigger: HTMLElement | null = null;
const floating = ref<HTMLElement>();
const imageInput = ref<HTMLInputElement>();
const preview = ref('');
const fileInput = ref<HTMLInputElement>();
const searchInput = ref<HTMLInputElement>();
const urlInput = ref<HTMLInputElement>();
const popup = ref<Popup>();
const query = ref('');
const highlighted = ref(0);
const position = ref({ left: '0px', top: '0px' });
const hoveredId = ref('');
let actionId = '';
let slash: { from: number; to: number } | undefined;
const linkUrl = ref('');
const linkLabel = ref('');
const alignment = computed(() => alignments.find(a => editor.value?.isActive({ textAlign: a.value })) || alignments[0]);
const palettes = [
  { title: '文字颜色', type: 'text', values: ['#171717', '#64748b', '#dc2626', '#ea580c', '#ca8a04', '#059669', '#0284c7', '#4f46e5', '#9333ea'] },
  { title: '文字高亮', type: 'highlight', values: ['#e2e8f0', '#fecdd3', '#fed7aa', '#fef08a', '#bbf7d0', '#99f6e4', '#bae6fd', '#c7d2fe', '#e9d5ff'] },
];
const blockActions = [
  { label: '下方插入空行', value: 'after', icon: FilePlus2 },
  { label: '上移', value: 'up', icon: ArrowUp },
  { label: '下移', value: 'down', icon: ArrowDown },
  { label: '创建副本', value: 'duplicate', icon: Copy },
  { label: '折叠块或章节', value: 'fold', icon: PanelTopClose },
  { label: '删除块', value: 'delete', icon: Trash2 },
] as const;
const shortcuts = [
  ['插入菜单', '/'], ['标题 1–6', 'Ctrl Alt 1–6'], ['加粗 / 斜体 / 下划线', 'Ctrl B / I / U'],
  ['链接', 'Ctrl K'], ['任务清单', 'Ctrl Shift 9'], ['移动块', 'Alt Shift ↑ / ↓'],
  ['复制块', 'Ctrl Shift D'], ['折叠块', 'Ctrl Shift Enter'], ['撤销 / 重做', 'Ctrl Z / Shift Z'], ['同步保存', 'Ctrl S'],
];

const tools = [
  ...basicTools,
  { label: '图片', name: 'image', icon: ImagePlus, run: () => imageInput.value?.click() },
  { label: '链接', name: 'link', icon: Link2, run: () => editLink() },
  ...expressTools.map(item => ({ label: item.label, name: 'express', icon: Blocks, run: item.insert })),
  ...docTemplates.map(t => ({ label: `模板 · ${t.name}`, name: 'template', icon: LayoutTemplate, run: () => bridge.insertMarkdown(t.markdown) })),
  { label: '导入 Markdown', name: 'import', icon: Upload, run: () => fileInput.value?.click() },
  { label: '文档与素材', name: 'library', icon: FolderOpen, run: () => emit('panel', 'library') },
  { label: '评论与建议', name: 'review', icon: MessageSquare, run: () => emit('panel', 'review') },
  { label: 'AI 助手', name: 'ai', icon: Sparkles, run: () => emit('panel', 'ai') },
  { label: '版本记录', name: 'versions', icon: History, run: () => emit('panel', 'versions') },
  { label: '交付', name: 'delivery', icon: Send, run: () => emit('panel', 'delivery') },
];
const filteredTools = computed(() => {
  const q = query.value.trim().toLocaleLowerCase();
  return q ? tools.filter(t => `${t.label} ${t.name}`.toLocaleLowerCase().includes(q)) : tools;
});
const outline = computed(() => {
  const result: { level: number; title: string; pos: number }[] = [];
  editor.value?.state.doc.descendants((node, pos) => {
    if (node.isAtom) return false;
    if (node.type.name === 'heading') result.push({ level: node.attrs.level, title: node.textContent || '未命名标题', pos });
  });
  return result;
});
const currentHeading = computed(() => {
  const from = editor.value?.state.selection.from || 0;
  let current = -1;
  for (const entry of outline.value) {
    if (entry.pos > from) break;
    current = entry.pos;
  }
  return current;
});

function jump(pos: number) {
  const ed = editor.value!;
  closePopup();
  ed.chain().setMeta(foldKey, '*').setTextSelection(pos + 1).focus().run();
  const target = ed.view.nodeDOM(pos);
  if (target instanceof HTMLElement) target.scrollIntoView({ block: 'start' });
}

function scrollTools(event: WheelEvent) {
  const strip = event.currentTarget as HTMLElement;
  if (event.ctrlKey || event.deltaX || strip.scrollWidth <= strip.clientWidth) return;
  event.preventDefault();
  strip.scrollLeft += event.deltaY * (event.deltaMode === WheelEvent.DOM_DELTA_LINE ? 16 : 1);
}

function preserveSelection(event: MouseEvent) {
  if ((event.target as Element).closest('button')) event.preventDefault();
}

function toggleTools() {
  closePopup();
  showTools.value = !showTools.value;
}

watch(() => props.focused, focused => {
  closePopup();
  if (focused) restoreTools = showTools.value;
  showTools.value = focused ? false : restoreTools;
});

let selectionToolsVisible = false;
let selectionDismissed = false;
const selectionOptions = {
  shift: { padding: 6 },
  onShow: () => { selectionToolsVisible = true; },
  onHide: () => { selectionToolsVisible = false; },
};

function showSelectionTools({ element }: { element: HTMLElement }) {
  const ed = editor.value;
  return !!ed && !popup.value && !selectionDismissed
    && (ed.view.hasFocus() || element.contains(document.activeElement)) && canFormatSelection(ed);
}

function hideSelectionTools() {
  if (selectionToolsVisible) editor.value?.commands.setMeta('selectionTools', 'hide');
}

function onEditorFocusOut(event: FocusEvent) {
  if (event.relatedTarget instanceof HTMLElement && (event.currentTarget as HTMLElement).contains(event.relatedTarget)) return;
  hideSelectionTools();
}

function dismissSelectionTools() {
  // Returning keyboard focus also causes BubbleMenu to evaluate the same range again.
  selectionDismissed = true;
  hideSelectionTools();
  editor.value?.view.focus();
}

function formatSelection(mark: string) {
  const ed = editor.value;
  // Use the current mapped selection, not offsets captured before a remote edit.
  if (ed && canFormatSelection(ed)) ed.chain().focus().toggleMark(mark).run();
}

function closePopup() {
  popup.value = undefined;
  popupTrigger = null;
  slash = undefined;
}

function dismissPopup(event?: KeyboardEvent) {
  if (event?.isComposing) return;
  event?.preventDefault();
  event?.stopPropagation();
  const trigger = popupTrigger;
  closePopup();
  if (trigger?.isConnected) trigger.focus();
  else editor.value?.view.focus();
}

function outside(event: PointerEvent) {
  const target = event.target as HTMLElement;
  if (!floating.value?.contains(target) && !toolbar.value?.contains(target)) closePopup();
}

function onScroll() {
  if (popup.value === 'slash') closePopup();
}

function anchorMenu(rect: { left: number; top: number; bottom: number }) {
  nextTick(() => {
    const el = floating.value;
    if (!el) return;
    const { offsetWidth: width, offsetHeight: height } = el;
    const x = Math.max(8, Math.min(rect.left, innerWidth - width - 8));
    const y = rect.bottom + height + 14 > innerHeight && rect.top > height + 8 ? rect.top - height - 5 : rect.bottom + 5;
    position.value = { left: `${x}px`, top: `${Math.max(8, Math.min(y, innerHeight - height - 8))}px` };
  });
}

function open(name: Popup, event?: Event) {
  if (popup.value === name) return closePopup();
  closePopup();
  popup.value = name;
  highlighted.value = 0;
  query.value = '';
  popupTrigger = event?.currentTarget as HTMLElement | null;
  const ed = editor.value!;
  anchorMenu(popupTrigger?.getBoundingClientRect() || ed.view.coordsAtPos(ed.state.selection.from));
  hideSelectionTools();
  nextTick(() => {
    if (popup.value !== name) return;
    const menu = floating.value;
    if (name === 'insert') searchInput.value?.focus();
    else if (name === 'link') urlInput.value?.focus();
    else (menu?.querySelector('button') || menu)?.focus({ preventScroll: true });
  });
}

function updateSlash(ed: Editor) {
  if (!ed.isEditable || !ed.isFocused || ed.view.composing || (popup.value && popup.value !== 'slash')) return;
  const { empty, $from, from } = ed.state.selection;
  const prefix = empty && $from.parent.isTextblock && !$from.parent.type.spec.code
    ? $from.parent.textBetween(Math.max(0, $from.parentOffset - 40), $from.parentOffset, '', '\uFFFC') : '';
  const match = prefix.match(/(?:^|\s)\/([^\s/]{0,32})$/);
  if (!match) {
    if (popup.value === 'slash') closePopup();
    return;
  }
  const text = match[1];
  slash = { from: from - text.length - 1, to: from };
  popup.value = 'slash';
  query.value = text;
  highlighted.value = 0;
  anchorMenu(ed.view.coordsAtPos(from));
}

function useTool(index: number) {
  const ed = editor.value!;
  const tool = filteredTools.value[index];
  if (!tool || !ed.isEditable) return;
  const trigger = slash;
  closePopup();
  if (trigger) ed.commands.deleteRange(trigger);
  tool.run(ed);
}

function navigateMenu(event: KeyboardEvent): boolean {
  const count = filteredTools.value.length;
  if (event.isComposing || !count) return false;
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    const offset = event.key === 'ArrowDown' ? 1 : -1;
    highlighted.value = (highlighted.value + count + offset) % count;
    nextTick(() => floating.value?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' }));
  } else if (event.key === 'Enter' || event.key === 'Tab') {
    useTool(highlighted.value);
  } else return false;
  event.preventDefault();
  return true;
}

function hoverBlock({ node }: { node: Node | null }) {
  hoveredId.value = node?.attrs.id || '';
}

function blockMenu(event: Event, id?: string) {
  actionId = id || selectedBlockId(editor.value!);
  open('block', event);
}

function blockAction(action: BlockAction) {
  closePopup();
  if (!actOnBlock(editor.value!, actionId, action)) app.notify('当前块无法执行该操作', 'danger');
}

function changeFormat(event: Event, kind: 'heading' | 'font' | 'size') {
  const value = (event.target as HTMLSelectElement).value;
  const chain = editor.value!.chain().focus();
  if (kind === 'heading') {
    const level = Number(value) as 1 | 2 | 3 | 4 | 5 | 6;
    if (level) chain.setHeading({ level });
    else chain.setParagraph();
  } else if (kind === 'font') {
    if (value) chain.setFontFamily(value);
    else chain.unsetFontFamily();
  } else if (value) chain.setFontSize(value);
  else chain.unsetFontSize();
  chain.run();
}

function color(type: string, value: string) {
  const chain = editor.value!.chain().focus();
  if (type === 'text') {
    if (value) chain.setColor(value);
    else chain.unsetColor();
  } else if (value) chain.setHighlight({ color: value });
  else chain.unsetHighlight();
  chain.run();
  closePopup();
}

function editLink(event?: Event) {
  const ed = editor.value!;
  if (ed.state.selection.empty && ed.isActive('link')) ed.commands.extendMarkRange('link');
  linkUrl.value = ed.getAttributes('link').href || '';
  linkLabel.value = '';
  open('link', event);
}

function applyLink() {
  const ed = editor.value!;
  const href = normalizeLink(linkUrl.value);
  if (!href) return app.notify('请输入有效的链接地址', 'danger');
  if (ed.state.selection.empty) bridge.insertLink(linkLabel.value, href);
  else ed.chain().focus().setLink({ href }).run();
  closePopup();
}

function keyDown(event: KeyboardEvent) {
  const ed = editor.value;
  if (!ed || event.isComposing || ed.view.composing) return false;
  if (event.key === 'Escape' && (popup.value || selectionToolsVisible)) {
    event.stopPropagation();
    if (popup.value) closePopup();
    else dismissSelectionTools();
    return true;
  }
  if (!ed.isEditable) return false;
  if (popup.value === 'slash' && navigateMenu(event)) return true;
  if (event.altKey && event.shiftKey && ['ArrowUp', 'ArrowDown'].includes(event.key)) {
    return actOnBlock(ed, selectedBlockId(ed), event.key === 'ArrowUp' ? 'up' : 'down');
  }
  if (!(event.ctrlKey || event.metaKey)) return false;
  const key = event.key.toLowerCase();
  if (event.shiftKey && (key === 'd' || key === 'enter')) {
    return actOnBlock(ed, selectedBlockId(ed), key === 'd' ? 'duplicate' : 'fold');
  }
  if (key === 's' && !event.shiftKey) {
    bridge.flush().catch(error => app.notify(error.message, 'danger'));
    return true;
  }
  if (key === 'k') {
    editLink();
    return true;
  }
  return false;
}

function imageFiles(files?: FileList | null, pos?: number) {
  const ed = editor.value;
  if (!ed?.isEditable || !files?.length) return false;
  const images = Array.from(files).filter(file => file.type.startsWith('image/'));
  if (!images.length) return false;
  void insertImages(ed, props.doc.id, images, pos ?? ed.state.selection.to).catch(error => app.notify(error.message, 'danger'));
  return true;
}

function pickImages(event: Event) {
  const input = event.target as HTMLInputElement;
  imageFiles(input.files);
  input.value = '';
}

async function pickMarkdown(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  try {
    await importDoc(file, bridge, props.doc.id);
  } catch (error) {
    app.notify(error instanceof Error ? error.message : '无法读取 Markdown 文件', 'danger');
  }
}

watch(() => props.doc.role, role => session?.setRole(role));

onMounted(() => {
  document.addEventListener('pointerdown', outside);
  window.addEventListener('resize', closePopup);
  try {
    const user = app.user!;
    session = new EditorSession(props.doc, {
      status: text => emit('status', text),
      saved: doc => emit('saved', doc),
      warn: message => app.notify(message, 'danger'),
      editable: value => {
        editable.value = value;
        emit('editable', value);
        if (!value) closePopup();
      },
    });
    const { provider, live } = session;
    const colors = ['#4f46e5', '#db2777', '#0d9488', '#2563eb', '#d97706', '#7c3aed'];
    provider.awareness.on('change', () => {
      const active = [];
      for (const [id, state] of provider.awareness.getStates()) {
        if (id === live.clientID || typeof state.user?.name !== 'string') continue;
        const color = /^#[0-9a-f]{6}$/i.test(state.user.color) ? state.user.color : colors[0];
        active.push({ id, name: state.user.name, color });
      }
      peers.value = active;
    });
    // The table extension installs its resize plugin only at construction.
    // Apply the actual ACL before mounting, so later permission upgrades work.
    const ed = new Editor({
      extensions: [
        ...contentExtensions(props.doc.id, props.doc.file_sources), ReadOnlyGuard, FoldBlocks,
        Placeholder.configure({ placeholder: '输入正文，或输入 / 插入表格、图片、模板等内容…' }),
        Collaboration.configure({ document: live, provider }),
        CollaborationCaret.configure({
          provider, user: { name: user.nickname || user.realName || user.username, color: colors[user.id % colors.length] },
        }),
      ],
      editorProps: {
        attributes: { 'aria-label': '文档正文', spellcheck: 'true' },
        handleKeyDown: (_view, event) => keyDown(event),
        handlePaste: (_view, event) => imageFiles(event.clipboardData?.files),
        handleDrop: (view, event, _slice, moved) => {
          if (moved || !event.dataTransfer?.files.length) return false;
          const pos = view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos;
          return imageFiles(event.dataTransfer.files, pos);
        },
        handleDoubleClick: (_view, _pos, event) => {
          if (!(event.target instanceof HTMLImageElement)) return false;
          preview.value = event.target.dataset.documentSrc || event.target.src;
          return true;
        },
        handleClick: (view, _pos, event) => {
          const link = (event.target as Element).closest('a');
          if (!link || (view.editable && !event.ctrlKey && !event.metaKey)) return false;
          event.preventDefault();
          const href = normalizeLink(link.getAttribute('href') || '');
          if (href) window.open(href, '_blank', 'noopener,noreferrer');
          return true;
        },
      },
      onSelectionUpdate() { selectionDismissed = false; },
      onTransaction({ transaction }) {
        const current = editor.value;
        if (!current || !(transaction.docChanged || transaction.selectionSet)) return;
        emit('selection', currentSelection(current, session!.epoch));
        if (transaction.docChanged || popup.value === 'slash') updateSlash(current);
      },
    });
    session.start(ed);
    editor.value = ed;
    bridge = makeBridge(ed, session);
    emit('selection', currentSelection(ed, session.epoch));
    emit('ready', bridge);
  } catch (error) {
    loadError.value = error instanceof Error ? error.message : '文档无法打开';
    emit('status', '加载失败');
  }
});

function focusEnd() {
  const ed = editor.value;
  if (!ed?.isEditable) return;
  const { doc } = ed.state;
  if (!doc.lastChild?.isTextblock) {
    ed.chain().focus().insertContentAt(doc.content.size, { type: 'paragraph' }).run();
  } else {
    ed.commands.focus('end');
  }
}

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', outside);
  window.removeEventListener('resize', closePopup);
  session?.close();
});
</script>

<style scoped>
.collaborative-editor { background: var(--surface-0); color: var(--ink-body); container-type: inline-size; }
.empty-state { margin: auto; padding: 24px; color: var(--ink-3); }
.editor-bar, .tools, .format-strip, .table-tools, .selection-tools, .avatars, .form-actions, .caption, .palette, .shortcut {
  display: flex; align-items: center; gap: 4px;
}
.editor-bar, .table-tools {
  flex: none; min-width: 0; padding: 4px 12px; border-bottom: 1px solid var(--rule);
}
.editor-bar.collapsed { padding-block: 0; border-bottom: none; }
.tools, .format-strip { flex: 1; min-width: 0; }
.format-strip, .table-tools, .selection-tools { overflow-x: auto; scrollbar-width: thin; }
.format-strip, .selection-tools { gap: 2px; }
.format-strip { scrollbar-width:none; }
.format-strip::-webkit-scrollbar { display:none; }
.selection-tools {
  width: max-content; max-width: calc(100cqw - 12px); z-index: 5; padding: 4px;
  border: 1px solid var(--rule-strong); border-radius: var(--radius); background: var(--surface-0);
  box-shadow: var(--shadow-modal);
}
.table-tools { background: var(--surface-1); }
.table-tools > * { flex: none; }
.table-tools > svg { margin-inline: 4px; color: var(--ink-3); }
.editor-bar button, .table-tools button, .selection-tools button, .drag-control, .document-popup button, .tools select {
  flex: none; display: inline-flex; justify-content: center; align-items: center; gap: 4px;
  height: var(--control-height); min-width: var(--control-height); padding: 0 6px; border-radius: var(--radius-sm); white-space: nowrap;
  font-size: 12px; font-weight: 500; color: var(--ink-2); background: transparent; cursor: pointer;
}
.editor-bar .toggle-tools { order: 1; color: var(--ink-3); margin-left: auto; }
.tools select { width: auto; max-width: 86px; text-overflow: ellipsis; border: 0; }
:is(.editor-bar, .selection-tools, .table-tools, .document-popup) :is(button, select):hover:not(:disabled),
.drag-control:hover { background: var(--surface-2); color: var(--ink); }
.tools button.active, .tools .insert, .document-popup button.active, button[aria-pressed="true"] {
  color: var(--accent); background: var(--accent-soft);
}
:is(.editor-bar, .selection-tools, .table-tools, .document-popup) :is(button, select):focus-visible {
  outline: 2px solid var(--accent); outline-offset: -2px;
}
.tools button:disabled, .table-tools button:disabled { opacity: .45; cursor: default; }
.tools .insert { padding-inline: 7px; }
.divider { flex: none; width: 1px; height: 14px; background: var(--rule-strong); margin: 0 4px; }
.color-a { min-width: 15px; height: 19px; font-weight: 650; font-size: 14px; line-height: 16px; border-bottom: 3px solid; }
.readonly { font-size: 12px; color: var(--ink-3); margin-right: auto; padding-inline: 8px; }
.avatars { margin-inline: 6px; gap: 0; }
.avatars > span { display: grid; place-items: center; width: 23px; height: 23px; border-radius: 50%; border: 1px solid var(--surface-0); color: white; font-size: 11px; margin-left: -4px; }
.avatars small { margin-left: 4px; font-size: 11px; }
.document-scroll { flex: 1; min-height: 0; overflow: auto; overscroll-behavior: contain; }
.document-page { width: min(100%, 920px); min-height: 100%; padding: 20px 40px 18dvh; margin: 0 auto; cursor: text; }
.document-content :deep(.tiptap) { min-height: 45dvh; }
.document-content :deep(.tiptap[contenteditable="true"] input[type="checkbox"]) { cursor: pointer; }
.document-content :deep(.tiptap .ProseMirror-selectednode) { outline: 2px solid var(--accent); outline-offset: 2px; }
.document-content :deep(.tiptap .selectedCell::after) { position: absolute; inset: 0; content: ''; background: var(--accent-ring); pointer-events: none; }
.document-content :deep(.column-resize-handle) { position: absolute; right: -2px; top: 0; bottom: 0; width: 4px; z-index: 2; background: var(--accent); pointer-events: none; }
.document-content :deep(.resize-cursor) { cursor: col-resize; }
.document-content :deep(.tiptap .doc-folded) { display: none !important; }
.document-content :deep(.fold-summary) { display: block; width: 100%; overflow: hidden; padding: 6px 10px; margin: 6px 0; text-align: left; white-space: nowrap; text-overflow: ellipsis; color: var(--ink-2); background: var(--surface-1); border-radius: var(--radius-sm); cursor: pointer; }
.document-content :deep(.collaboration-carets__caret) { position: relative; border-left: 2px solid; margin-left: -1px; margin-right: -1px; pointer-events: none; }
.document-content :deep(.collaboration-carets__label) { position: absolute; left: -2px; top: -1.42em; padding: 1px 5px; border-radius: 4px 4px 4px 0; font: 500 10px/1.35 var(--font-sans); color: white; white-space: nowrap; user-select: none; }
.drag-control { cursor: grab; color: var(--ink-4); min-width: 23px; padding-inline: 3px; }
.drag-control:active { cursor: grabbing; }
.document-popup { position: fixed; z-index: 200; width: min(266px, calc(100vw - 16px)); max-height: min(420px, 68dvh); overflow-y: auto; padding: 6px; border: 1px solid var(--rule-strong); border-radius: var(--radius-lg); background: var(--surface-0); box-shadow: var(--shadow-modal); color: var(--ink); font-size: 13px; }
.popup-insert, .popup-slash { display: flex; flex-direction: column; overflow: hidden; }
.options { flex: 1; min-height: 0; overflow-y: auto; overscroll-behavior: contain; }
.popup-block, .popup-align { width: min(176px, calc(100vw - 16px)); }
.document-popup > button, .options > button { justify-content: flex-start; width: 100%; gap: 10px; padding: 0 10px; font-size: 13px; }
.document-popup input:not([type="color"]) { display: block; flex: none; width: 100%; background: var(--surface-1); border: 1px solid var(--rule); outline-color: var(--accent); border-radius: var(--radius-sm); margin-bottom: 6px; padding: 7px 9px; }
.ellipsis { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.caption, .shortcut { justify-content: space-between; padding: 6px 8px; color: var(--ink-2); font-size: 12px; }
.caption > span, .hint { font-size: 11px; color: var(--ink-3); }
.hint { padding: 10px; text-align: center; }
.form-actions { justify-content: flex-end; }
.form-actions .apply { color: var(--accent-fg); background: var(--accent); padding-inline: 12px; }
.document-popup .danger, .table-tools .danger { color: var(--dot-danger); }
.palette { padding: 0 5px 8px; justify-content: space-between; }
.palette button, .palette label { position: relative; width: 20px; min-width: 20px; height: 20px; padding: 0; border-radius: 5px; border: 1px solid var(--rule); }
.palette button:hover { outline: 2px solid var(--accent); outline-offset: 1px; }
.palette input { position: absolute; inset: 0; opacity: 0; width: 100%; height: 100%; cursor: pointer; }
@media (pointer: coarse), (max-width: 767px) {
  .editor-bar button, .tools select, .table-tools button, .selection-tools button, .document-popup > button, .options > button {
    min-height: 44px; min-width: 44px;
  }
  .document-popup input:not([type="color"]) { font-size: 16px; }
  .palette { display: grid; grid-template-columns: repeat(5, 1fr); }
  .palette :is(button, label) { width: 100%; height: 40px; }
  .table-tools, .format-strip { scroll-snap-type: x proximity; }
  .format-strip > *, .table-tools > * { scroll-snap-align: start; }
}
@container (max-width: 620px) {
  .wide-label { display: none; }
  .editor-bar { gap: 4px; padding-inline: 8px; }
  .tools { gap: 2px; }
  .divider { margin-inline: 2px; }
  .document-page { padding: 16px 16px 16dvh 28px; }
  .avatars span:not(:first-child), .avatars small { display: none; }
}
@container (max-width: 480px) {
  .tools { overflow-x: auto; scrollbar-width: thin; }
  .format-strip { flex: none; overflow: visible; }
  .tools > * { flex-shrink: 0; }
  .tools { scroll-snap-type: x proximity; }
}
</style>
