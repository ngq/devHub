<template>
  <Teleport to="body" :disabled="!isFullscreen">
    <div
      class="flex flex-col overflow-hidden"
      :class="isFullscreen ? 'fixed inset-0 w-screen h-dvh z-[100]' : 'flex-1 min-h-0'"
      :style="
        isFullscreen || borderless
          ? 'background: var(--surface-0); border: none; border-radius: 0'
          : 'background: var(--surface-0); border: 1px solid var(--rule); border-radius: var(--radius)'
      "
    >
    <!-- Smart Document Floating Pill Toolbar -->
    <div class="shrink-0 px-4 pt-3 pb-2 flex justify-center" style="background: var(--surface-0)">
      <div
        class="w-full max-w-[860px] flex items-center justify-between flex-wrap gap-1.5 px-2.5 py-1.5"
        style="
          background: var(--surface-1);
          border: 1px solid var(--rule);
          border-radius: var(--radius);
          box-shadow: var(--shadow-xs);
        "
      >
      <div v-if="!sourceMode && editor" class="flex items-center flex-wrap gap-0.5">
        <button
          type="button"
          class="tool-btn"
          :class="{ 'is-on': editor.isActive('heading', { level: 1 }) }"
          title="一级标题 (# )"
          @click="editor.chain().focus().toggleHeading({ level: 1 }).run()"
        >
          H1
        </button>
        <button
          type="button"
          class="tool-btn"
          :class="{ 'is-on': editor.isActive('heading', { level: 2 }) }"
          title="二级标题 (## )"
          @click="editor.chain().focus().toggleHeading({ level: 2 }).run()"
        >
          H2
        </button>
        <button
          type="button"
          class="tool-btn"
          :class="{ 'is-on': editor.isActive('heading', { level: 3 }) }"
          title="三级标题 (### )"
          @click="editor.chain().focus().toggleHeading({ level: 3 }).run()"
        >
          H3
        </button>
        <span class="tool-sep" />
        <button
          type="button"
          class="tool-btn"
          :class="{ 'is-on': editor.isActive('bold') }"
          title="加粗 (⌘B)"
          @click="editor.chain().focus().toggleBold().run()"
        >
          <Bold :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          :class="{ 'is-on': editor.isActive('italic') }"
          title="斜体 (⌘I)"
          @click="editor.chain().focus().toggleItalic().run()"
        >
          <Italic :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          :class="{ 'is-on': editor.isActive('strike') }"
          title="删除线"
          @click="editor.chain().focus().toggleStrike().run()"
        >
          <Strikethrough :size="14" />
        </button>
        <span class="tool-sep" />
        <button
          type="button"
          class="tool-btn"
          :class="{ 'is-on': editor.isActive('bulletList') }"
          title="无序列表 (- )"
          @click="editor.chain().focus().toggleBulletList().run()"
        >
          <List :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          :class="{ 'is-on': editor.isActive('orderedList') }"
          title="有序列表 (1. )"
          @click="editor.chain().focus().toggleOrderedList().run()"
        >
          <ListOrdered :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          :class="{ 'is-on': editor.isActive('taskList') }"
          title="任务清单 / AC 勾选 (- [ ] )"
          @click="editor.chain().focus().toggleTaskList().run()"
        >
          <ListChecks :size="14" />
        </button>
        <span class="tool-sep" />
        <button
          type="button"
          class="tool-btn"
          :class="{ 'is-on': editor.isActive('blockquote') }"
          title="引用 (> )"
          @click="editor.chain().focus().toggleBlockquote().run()"
        >
          <Quote :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          :class="{ 'is-on': editor.isActive('codeBlock') }"
          title="代码块 (```)"
          @click="editor.chain().focus().toggleCodeBlock().run()"
        >
          <Code2 :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          title="插入 3×3 表格"
          @click="editor.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()"
        >
          <TableIcon :size="14" />
        </button>
        <span class="tool-sep" />
        <button
          type="button"
          class="tool-btn"
          title="撤销 (⌘Z)"
          @click="editor.chain().focus().undo().run()"
        >
          <Undo2 :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          title="重做 (⌘⇧Z)"
          @click="editor.chain().focus().redo().run()"
        >
          <Redo2 :size="14" />
        </button>
      </div>
      <div v-else class="text-[12px] mono px-1" style="color: var(--ink-3)">
        Markdown 源码模式
      </div>

      <div class="flex items-center gap-1">
        <button
          v-if="showTemplate"
          type="button"
          class="dh-btn dh-btn--ghost dh-btn--sm"
          title="插入中大型需求 PRD 标准模板"
          @click="insertTemplate"
        >
          <FilePlus2 :size="13" />
          <span>PRD 模板</span>
        </button>
        <label class="dh-btn dh-btn--ghost dh-btn--sm cursor-pointer" title="导入本地 .md 文件">
          <Upload :size="13" />
          <span>导入 .md</span>
          <input type="file" accept=".md,.markdown,.txt" class="hidden" @change="onFileImport" />
        </label>
        <button
          type="button"
          class="dh-btn dh-btn--ghost dh-btn--sm"
          :class="{ 'is-on': sourceMode }"
          title="切换 所见即所得智能文档 / Markdown 源码"
          @click="toggleSourceMode"
        >
          <FileCode2 :size="13" />
          <span>{{ sourceMode ? '返回智能文档' : '源码' }}</span>
        </button>
        <button
          v-if="allowFullscreen"
          type="button"
          class="dh-btn dh-btn--ghost dh-btn--sm"
          :title="isFullscreen ? '退出全屏' : '全屏写作'"
          @click="isFullscreen = !isFullscreen"
        >
          <Minimize2 v-if="isFullscreen" :size="14" />
          <Maximize2 v-else :size="14" />
        </button>
      </div>
      </div>
    </div>

    <!-- Centered Smart Document Canvas (Notion / Feishu style) -->
    <div ref="scrollContainerRef" class="flex-1 min-h-0 overflow-y-auto" :style="isFullscreen ? undefined : { minHeight: `${minHeight}px` }">
      <textarea
        v-if="sourceMode"
        :value="modelValue"
        class="w-full h-full min-h-[360px] p-6 mono text-[13px] leading-relaxed outline-none resize-none"
        style="background: var(--surface-0); color: var(--ink); border: none"
        @input="onSourceInput"
      />
      <div
        v-else
        class="mx-auto px-8 py-6 cursor-text min-h-full"
        :class="centered || isFullscreen ? 'max-w-[860px]' : 'w-full'"
        @click="editor?.chain().focus().run()"
      >
        <EditorContent :editor="editor" />
      </div>
    </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue';
import { EditorContent, useEditor } from '@tiptap/vue-3';
import StarterKit from '@tiptap/starter-kit';
import Placeholder from '@tiptap/extension-placeholder';
import TaskList from '@tiptap/extension-task-list';
import TaskItem from '@tiptap/extension-task-item';
import { Table } from '@tiptap/extension-table';
import TableRow from '@tiptap/extension-table-row';
import TableHeader from '@tiptap/extension-table-header';
import TableCell from '@tiptap/extension-table-cell';
import { Markdown } from 'tiptap-markdown';
import {
  Bold,
  Code2,
  FileCode2,
  FilePlus2,
  Italic,
  List,
  ListChecks,
  ListOrdered,
  Maximize2,
  Minimize2,
  Quote,
  Redo2,
  Strikethrough,
  Table as TableIcon,
  Undo2,
  Upload,
} from 'lucide-vue-next';

const props = withDefaults(
  defineProps<{
    modelValue: string;
    placeholder?: string;
    minHeight?: number;
    showTemplate?: boolean;
    centered?: boolean;
    allowFullscreen?: boolean;
    borderless?: boolean;
  }>(),
  {
    placeholder: '像飞书文档 / Notion 一样直接输入内容，支持 # 标题、- 列表、- [ ] 验收清单、> 引用、``` 代码块…',
    minHeight: 360,
    showTemplate: false,
    centered: true,
    allowFullscreen: true,
    borderless: false,
  },
);

const emit = defineEmits<{
  (e: 'update:modelValue', v: string): void;
}>();

const sourceMode = ref(false);
const isFullscreen = ref(false);
const scrollContainerRef = ref<HTMLElement | null>(null);
let lastEmitted = props.modelValue || '';

function scrollToHeading(index: number) {
  if (sourceMode.value || !scrollContainerRef.value) return;
  const headings = scrollContainerRef.value.querySelectorAll<HTMLElement>('.tiptap h1, .tiptap h2, .tiptap h3');
  const target = headings[index];
  if (!target) return;
  target.scrollIntoView({ behavior: 'smooth', block: 'start' });
  target.style.transition = 'background-color 300ms ease';
  target.style.backgroundColor = 'var(--accent-soft)';
  setTimeout(() => {
    target.style.backgroundColor = '';
  }, 900);
}

defineExpose({ scrollToHeading });

const editor = useEditor({
  content: props.modelValue || '',
  extensions: [
    StarterKit,
    Placeholder.configure({ placeholder: props.placeholder }),
    TaskList,
    TaskItem.configure({ nested: true }),
    Table.configure({ resizable: true }),
    TableRow,
    TableHeader,
    TableCell,
    Markdown.configure({
      html: false,
      transformPastedText: true,
      transformCopiedText: true,
    }),
  ],
  onUpdate({ editor: ed }) {
    const md = (ed.storage as any).markdown?.getMarkdown?.() ?? '';
    lastEmitted = md;
    emit('update:modelValue', md);
  },
});

watch(
  () => props.modelValue,
  (val) => {
    if (val === lastEmitted) return;
    lastEmitted = val || '';
    if (editor.value && !sourceMode.value) {
      editor.value.commands.setContent(val || '', { emitUpdate: false });
    }
  },
);

onBeforeUnmount(() => {
  editor.value?.destroy();
});

function toggleSourceMode() {
  if (sourceMode.value && editor.value) {
    editor.value.commands.setContent(props.modelValue || '', { emitUpdate: false });
  }
  sourceMode.value = !sourceMode.value;
}

function onSourceInput(e: Event) {
  const val = (e.target as HTMLTextAreaElement).value;
  lastEmitted = val;
  emit('update:modelValue', val);
}

const PRD_TEMPLATE = `## 1. 背景与业务目标

- **现状痛点**：描述当前系统的核心瓶颈或业务诉求
- **本期目标**：量化交付指标（性能、准确率、上线范围）

## 2. 核心业务流程与角色

1. 角色 A 发起业务操作
2. 系统校验权限、前置条件与状态流转
3. 触发下游数据同步与通知

## 3. 功能范围与边界

| 模块 | 本期包含 | 本期不做（明确排除） |
| --- | --- | --- |
| 核心流程 | 主路径与异常补偿 | 跨期扩展能力 |
| 权限与审计 | 角色隔离与操作记录 | 第三方外部同步 |

## 4. 异常、并发与存量兼容

> 说明并发冲突、幂等重试策略以及存量数据迁移方式。

## 5. 验收标准（AC）

- [ ] **AC-1**：主流程端到端验证通过
- [ ] **AC-2**：异常与边界场景符合预期
`;

function insertTemplate() {
  const next = props.modelValue?.trim() ? `${props.modelValue}\n\n${PRD_TEMPLATE}` : PRD_TEMPLATE;
  lastEmitted = next;
  emit('update:modelValue', next);
  if (editor.value && !sourceMode.value) {
    editor.value.commands.setContent(next, { emitUpdate: false });
  }
}

async function onFileImport(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  const text = await file.text();
  lastEmitted = text;
  emit('update:modelValue', text);
  if (editor.value && !sourceMode.value) {
    editor.value.commands.setContent(text, { emitUpdate: false });
  }
  input.value = '';
}
</script>

<style scoped>
.tool-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 26px;
  height: 26px;
  padding: 0 6px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--ink-2);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: background var(--motion), color var(--motion);
}
.tool-btn:hover {
  background: var(--surface-2);
  color: var(--ink);
}
.tool-btn.is-on,
.is-on {
  background: var(--accent-soft) !important;
  color: var(--accent) !important;
}
.tool-sep {
  width: 1px;
  height: 14px;
  background: var(--rule);
  margin: 0 4px;
}
</style>
