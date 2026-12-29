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
        <label
          v-if="!sourceMode && editor"
          class="tool-btn cursor-pointer"
          :title="uploadingImg ? '上传图片中…' : '插入图片（也支持 Ctrl+V 直接粘贴截图或拖拽图片）'"
        >
          <ImagePlus :size="14" />
          <input type="file" accept="image/*" multiple class="hidden" @change="onImagePick" />
        </label>
        <span v-if="!sourceMode && editor" class="tool-sep" />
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
        <label
          class="dh-btn dh-btn--ghost dh-btn--sm cursor-pointer"
          :title="reqId || allowArchiveImport ? '支持导入 Markdown (.md)、Word (.docx 含表格图片) 或导出压缩包 (.zip 含图片目录)' : '导入本地 .md 文件'"
        >
          <Upload :size="13" />
          <span>{{ uploadingImg ? '导入中…' : reqId || allowArchiveImport ? '导入 .md / .zip / .docx' : '导入 .md' }}</span>
          <input
            type="file"
            :accept="reqId || allowArchiveImport ? '.md,.markdown,.txt,.zip,.docx' : '.md,.markdown,.txt'"
            class="hidden"
            @change="onFileImport"
          />
        </label>
        <label
          v-if="reqId"
          class="dh-btn dh-btn--ghost dh-btn--sm cursor-pointer"
          title="批量上传本地图片文件夹（如 图片和附件/），保留相对路径自动匹配文档内图片"
        >
          <FolderUp :size="13" />
          <span>传图片目录</span>
          <input type="file" multiple webkitdirectory class="hidden" @change="onFolderUpload" />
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
import Image from '@tiptap/extension-image';
import { Markdown } from 'tiptap-markdown';
import { devhubApi } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import { rewriteMarkdownAssetUrls } from '@/utils/markdown';
import {
  Bold,
  Code2,
  FileCode2,
  FilePlus2,
  FolderUp,
  ImagePlus,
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
    reqId?: string;
    allowArchiveImport?: boolean;
    placeholder?: string;
    minHeight?: number;
    showTemplate?: boolean;
    centered?: boolean;
    allowFullscreen?: boolean;
    borderless?: boolean;
  }>(),
  {
    allowArchiveImport: false,
    placeholder: '像飞书文档 / Notion 一样直接输入内容，支持 # 标题、- 列表、- [ ] 验收清单、> 引用、Ctrl+V 粘贴截图…',
    minHeight: 360,
    showTemplate: false,
    centered: true,
    allowFullscreen: true,
    borderless: false,
  },
);

const emit = defineEmits<{
  (e: 'update:modelValue', v: string): void;
  (e: 'assets-uploaded', count: number): void;
  (e: 'import-archive', file: File): void;
  (e: 'file-title-hint', title: string): void;
}>();

const app = useAppStore();
const sourceMode = ref(false);
const isFullscreen = ref(false);
const uploadingImg = ref(false);
const scrollContainerRef = ref<HTMLElement | null>(null);
let lastEmitted = props.modelValue || '';

async function uploadAndInsertImages(files: File[]) {
  const imgs = files.filter((f) => f.type.startsWith('image/') || /\.(png|jpe?g|gif|webp|bmp|svg)$/i.test(f.name));
  if (!imgs.length) return;
  if (!props.reqId) {
    app.notify('请先保存/创建需求后再上传图片（以便绑定到该需求目录）', 'danger');
    return;
  }
  uploadingImg.value = true;
  try {
    const res = await devhubApi.uploadReqAssets(
      props.reqId,
      imgs.map((file) => ({ file })),
    );
    const items = res.items || [];
    for (const item of items) {
      if (editor.value && !sourceMode.value) {
        editor.value.chain().focus().setImage({ src: item.url, alt: item.rel_path }).run();
      } else {
        const next = `${props.modelValue || ''}\n\n![${item.rel_path}](${item.url})\n`;
        lastEmitted = next;
        emit('update:modelValue', next);
      }
    }
    emit('assets-uploaded', items.length);
    app.notify(`已上传并插入 ${items.length} 张图片`);
  } catch (e: any) {
    app.notify(e?.message || '上传图片失败', 'danger');
  } finally {
    uploadingImg.value = false;
  }
}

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
  content: rewriteMarkdownAssetUrls(props.modelValue || '', props.reqId),
  extensions: [
    StarterKit,
    Placeholder.configure({ placeholder: props.placeholder }),
    TaskList,
    TaskItem.configure({ nested: true }),
    Table.configure({ resizable: true }),
    TableRow,
    TableHeader,
    TableCell,
    Image.configure({ inline: false, allowBase64: true }),
    Markdown.configure({
      html: false,
      transformPastedText: true,
      transformCopiedText: true,
    }),
  ],
  editorProps: {
    handlePaste(_view, event) {
      const items = Array.from(event.clipboardData?.items || []);
      const files: File[] = [];
      for (const it of items) {
        if (it.kind === 'file' && it.type.startsWith('image/')) {
          const f = it.getAsFile();
          if (f) files.push(f);
        }
      }
      if (files.length > 0) {
        event.preventDefault();
        void uploadAndInsertImages(files);
        return true;
      }
      return false;
    },
    handleDrop(_view, event) {
      const files = Array.from(event.dataTransfer?.files || []).filter((f) => f.type.startsWith('image/'));
      if (files.length > 0) {
        event.preventDefault();
        void uploadAndInsertImages(files);
        return true;
      }
      return false;
    },
  },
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
      editor.value.commands.setContent(rewriteMarkdownAssetUrls(val || '', props.reqId), { emitUpdate: false });
    }
  },
);

onBeforeUnmount(() => {
  editor.value?.destroy();
});

function toggleSourceMode() {
  if (sourceMode.value && editor.value) {
    editor.value.commands.setContent(rewriteMarkdownAssetUrls(props.modelValue || '', props.reqId), {
      emitUpdate: false,
    });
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

async function onImagePick(e: Event) {
  const input = e.target as HTMLInputElement;
  const files = Array.from(input.files || []);
  input.value = '';
  if (files.length) await uploadAndInsertImages(files);
}

async function onFolderUpload(e: Event) {
  const input = e.target as HTMLInputElement;
  const files = Array.from(input.files || []);
  input.value = '';
  if (!files.length || !props.reqId) return;
  const allowed = files.filter((f) => /\.(png|jpe?g|gif|webp|bmp|svg|pdf)$/i.test(f.name));
  if (!allowed.length) {
    app.notify('所选目录中未找到图片或 PDF 附件', 'danger');
    return;
  }
  uploadingImg.value = true;
  try {
    const entries = allowed.map((file) => {
      const rel = ((file as any).webkitRelativePath as string) || file.name;
      return { file, relPath: rel };
    });
    const res = await devhubApi.uploadReqAssets(props.reqId, entries);
    const count = res.items?.length || 0;
    emit('assets-uploaded', count);
    if (editor.value && !sourceMode.value) {
      editor.value.commands.setContent(rewriteMarkdownAssetUrls(props.modelValue || '', props.reqId), {
        emitUpdate: false,
      });
    }
    app.notify(`已上传 ${count} 个图片/附件并保留相对路径`);
  } catch (e: any) {
    app.notify(e?.message || '上传图片目录失败', 'danger');
  } finally {
    uploadingImg.value = false;
  }
}

async function onFileImport(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;

  if (/\.(zip|docx)$/i.test(file.name)) {
    if (!props.reqId) {
      if (props.allowArchiveImport) {
        emit('import-archive', file);
      } else {
        app.notify('请先创建需求后再导入含图片的 .zip 或 Word (.docx) 文档', 'danger');
      }
      return;
    }
    uploadingImg.value = true;
    try {
      const res = await devhubApi.importReqDoc(props.reqId, file);
      if (res.markdown) {
        lastEmitted = res.markdown;
        emit('update:modelValue', res.markdown);
        if (editor.value && !sourceMode.value) {
          editor.value.commands.setContent(rewriteMarkdownAssetUrls(res.markdown, props.reqId), {
            emitUpdate: false,
          });
        }
      }
      emit('assets-uploaded', res.asset_count);
      app.notify(`已导入 ${res.md_filename || file.name}（提取 ${res.asset_count} 个图片/附件）`);
    } catch (err: any) {
      app.notify(err?.message || '导入文档失败', 'danger');
    } finally {
      uploadingImg.value = false;
    }
    return;
  }

  const text = await file.text();
  lastEmitted = text;
  emit('update:modelValue', text);
  const firstHeading = text.match(/^#\s+(.+)$/m)?.[1]?.replace(/\\([._-])/g, '$1').trim();
  const baseName = file.name.replace(/\.(md|markdown|txt)$/i, '').trim();
  if (firstHeading || baseName) {
    emit('file-title-hint', firstHeading || baseName);
  }
  if (editor.value && !sourceMode.value) {
    editor.value.commands.setContent(rewriteMarkdownAssetUrls(text, props.reqId), { emitUpdate: false });
  }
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
