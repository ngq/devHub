import type { Editor } from '@tiptap/vue-3';
import {
  AlignCenter, AlignJustify, AlignLeft, AlignRight, Bold, Code, Code2, Heading1, Heading2, Heading3,
  Columns2, Highlighter, Italic, List, ListChecks, ListOrdered, Minus, Pilcrow, Quote, Strikethrough, Table2, Underline,
} from 'lucide-vue-next';

export const marks = [
  { label: '加粗 · Ctrl+B', name: 'bold', icon: Bold },
  { label: '斜体 · Ctrl+I', name: 'italic', icon: Italic },
  { label: '下划线 · Ctrl+U', name: 'underline', icon: Underline },
  { label: '删除线 · Ctrl+Shift+S', name: 'strike', icon: Strikethrough },
  { label: '行内代码 · Ctrl+E', name: 'code', icon: Code },
];

export const formats = [
  { label: '无序列表', name: 'bulletList', icon: List, run: (ed: Editor) => ed.chain().focus().toggleBulletList().run() },
  { label: '有序列表', name: 'orderedList', icon: ListOrdered, run: (ed: Editor) => ed.chain().focus().toggleOrderedList().run() },
  { label: '任务清单', name: 'taskList', icon: ListChecks, run: (ed: Editor) => ed.chain().focus().toggleTaskList().run() },
  { label: '引用', name: 'blockquote', icon: Quote, run: (ed: Editor) => ed.chain().focus().toggleBlockquote().run() },
  { label: '代码块', name: 'codeBlock', icon: Code2, run: (ed: Editor) => ed.chain().focus().toggleCodeBlock().run() },
];

export const basicTools = [
  { label: '正文', name: 'paragraph', icon: Pilcrow, run: (ed: Editor) => ed.chain().focus().setParagraph().run() },
  { label: '一级标题', name: 'h1 heading', icon: Heading1, run: (ed: Editor) => ed.chain().focus().setHeading({ level: 1 }).run() },
  { label: '二级标题', name: 'h2 heading', icon: Heading2, run: (ed: Editor) => ed.chain().focus().setHeading({ level: 2 }).run() },
  { label: '三级标题', name: 'h3 heading', icon: Heading3, run: (ed: Editor) => ed.chain().focus().setHeading({ level: 3 }).run() },
  ...formats,
  { label: '分栏', name: 'columns', icon: Columns2, run: (ed: Editor) => ed.chain().focus().insertContent({
    type: 'columns', content: ['左栏', '右栏'].map(text => ({
      type: 'column', content: [{ type: 'paragraph', content: [{ type: 'text', text }] }],
    })),
  }).run() },
  { label: '高亮块', name: 'callout', icon: Highlighter, run: (ed: Editor) => ed.chain().focus().toggleWrap('callout').run() },
  { label: '分隔线', name: 'divider', icon: Minus, run: (ed: Editor) => ed.chain().focus().setHorizontalRule().run() },
  { label: '表格 · 3 × 3', name: 'table', icon: Table2, run: (ed: Editor) => ed.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run() },
];

export const tableActions = [
  { label: '上方插行', run: (ed: Editor) => ed.chain().focus().addRowBefore().run() },
  { label: '下方插行', run: (ed: Editor) => ed.chain().focus().addRowAfter().run() },
  { label: '左侧插列', run: (ed: Editor) => ed.chain().focus().addColumnBefore().run() },
  { label: '右侧插列', run: (ed: Editor) => ed.chain().focus().addColumnAfter().run() },
  { label: '合并单元格', can: (ed: Editor) => ed.can().mergeCells(), run: (ed: Editor) => ed.chain().focus().mergeCells().run() },
  { label: '拆分单元格', can: (ed: Editor) => ed.can().splitCell(), run: (ed: Editor) => ed.chain().focus().splitCell().run() },
  { label: '表头行', run: (ed: Editor) => ed.chain().focus().toggleHeaderRow().run() },
  { label: '表头列', run: (ed: Editor) => ed.chain().focus().toggleHeaderColumn().run() },
  { label: '删除行', run: (ed: Editor) => ed.chain().focus().deleteRow().run() },
  { label: '删除列', run: (ed: Editor) => ed.chain().focus().deleteColumn().run() },
  { label: '删除表格', run: (ed: Editor) => ed.chain().focus().deleteTable().run() },
];

export const alignments = [
  { label: '左对齐', value: 'left', icon: AlignLeft },
  { label: '居中', value: 'center', icon: AlignCenter },
  { label: '右对齐', value: 'right', icon: AlignRight },
  { label: '两端对齐', value: 'justify', icon: AlignJustify },
];

export const fonts = [
  { label: '默认字体', value: '' },
  { label: '黑体', value: 'SimHei, sans-serif' },
  { label: '宋体', value: 'SimSun, serif' },
  { label: '楷体', value: 'KaiTi, cursive' },
  { label: '仿宋', value: 'FangSong, serif' },
  { label: '衬线', value: 'Georgia, serif' },
  { label: '等宽', value: 'monospace' },
];
