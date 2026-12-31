<template>
  <Teleport to="body" :disabled="!isFullscreen">
    <div
      class="smart-doc flex flex-col overflow-hidden"
      @keydown.esc="isFullscreen = false"
      :class="isFullscreen ? 'fixed inset-0 w-screen h-dvh z-[100]' : 'flex-1 min-h-0'"
      :style="
        isFullscreen || borderless
          ? 'background: var(--surface-0); border: none; border-radius: 0'
          : 'background: var(--surface-0); border: 1px solid var(--rule); border-radius: var(--radius)'
      "
    >
    <slot v-if="isFullscreen" name="fullscreen" />
    <div class="toolbar" :class="{ expanded: showFormats }">
      <div v-if="!sourceMode && editor" ref="formats" class="formats" role="group" aria-label="正文格式" @keydown.esc="closeFormats">
        <button
          type="button"
          class="tool-btn"
          :aria-pressed="editor.isActive('heading', { level: 1 })"
          title="一级标题 (# )"
          @click="editor.chain().focus().toggleHeading({ level: 1 }).run()"
        >
          H1
        </button>
        <button
          type="button"
          class="tool-btn"
          :aria-pressed="editor.isActive('heading', { level: 2 })"
          title="二级标题 (## )"
          @click="editor.chain().focus().toggleHeading({ level: 2 }).run()"
        >
          H2
        </button>
        <button
          type="button"
          class="tool-btn"
          :aria-pressed="editor.isActive('heading', { level: 3 })"
          title="三级标题 (### )"
          @click="editor.chain().focus().toggleHeading({ level: 3 }).run()"
        >
          H3
        </button>
        <span class="tool-sep" />
        <button
          type="button"
          class="tool-btn"
          :aria-pressed="editor.isActive('bold')"
          aria-label="加粗"
          title="加粗 (⌘B)"
          @click="editor.chain().focus().toggleBold().run()"
        >
          <Bold :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          :aria-pressed="editor.isActive('italic')"
          aria-label="斜体"
          title="斜体 (⌘I)"
          @click="editor.chain().focus().toggleItalic().run()"
        >
          <Italic :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          :aria-pressed="editor.isActive('strike')"
          aria-label="删除线"
          title="删除线"
          @click="editor.chain().focus().toggleStrike().run()"
        >
          <Strikethrough :size="14" />
        </button>
        <span class="tool-sep" />
        <button
          type="button"
          class="tool-btn"
          :aria-pressed="editor.isActive('bulletList')"
          aria-label="无序列表"
          title="无序列表 (- )"
          @click="editor.chain().focus().toggleBulletList().run()"
        >
          <List :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          :aria-pressed="editor.isActive('orderedList')"
          aria-label="有序列表"
          title="有序列表 (1. )"
          @click="editor.chain().focus().toggleOrderedList().run()"
        >
          <ListOrdered :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          :aria-pressed="editor.isActive('taskList')"
          aria-label="任务清单"
          title="任务清单 / AC 勾选 (- [ ] )"
          @click="editor.chain().focus().toggleTaskList().run()"
        >
          <ListChecks :size="14" />
        </button>
        <span class="tool-sep" />
        <button
          type="button"
          class="tool-btn"
          :aria-pressed="editor.isActive('blockquote')"
          aria-label="引用"
          title="引用 (> )"
          @click="editor.chain().focus().toggleBlockquote().run()"
        >
          <Quote :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          :aria-pressed="editor.isActive('codeBlock')"
          aria-label="代码块"
          title="代码块 (```)"
          @click="editor.chain().focus().toggleCodeBlock().run()"
        >
          <Code2 :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          title="插入 3×3 表格"
          aria-label="插入 3×3 表格"
          @click="editor.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()"
        >
          <TableIcon :size="14" />
        </button>
        <span class="tool-sep" />
        <button type="button" class="tool-btn" :disabled="!reqId || uploadingImg" aria-label="插入图片"
          :title="reqId ? '插入图片，也可直接粘贴或拖入图片' : '创建需求后可上传图片'" @click="imagePicker?.click()">
          <ImagePlus :size="14" />
        </button>
        <input ref="imagePicker" type="file" accept="image/*" multiple hidden @change="onImagePick" />
        <span class="tool-sep" />
        <button
          type="button"
          class="tool-btn"
          title="撤销 (⌘Z)"
          aria-label="撤销"
          @click="editor.chain().focus().undo().run()"
        >
          <Undo2 :size="14" />
        </button>
        <button
          type="button"
          class="tool-btn"
          title="重做 (⌘⇧Z)"
          aria-label="重做"
          @click="editor.chain().focus().redo().run()"
        >
          <Redo2 :size="14" />
        </button>
      </div>
      <div class="tools" role="group" aria-label="文档工具">
        <button v-if="!sourceMode" ref="formatToggle" type="button" class="dh-btn dh-btn--ghost dh-btn--sm format-toggle" :aria-expanded="showFormats" @click="toggleFormats">
          <Type :size="15" />格式
        </button>
        <button v-if="showTemplate" type="button" class="dh-btn dh-btn--ghost dh-btn--sm" title="插入 PRD 模板" @click="insertTemplate">
          <FilePlus2 :size="15" />模板
        </button>
        <Teleport v-if="importTarget !== null" :to="importTarget ?? 'body'" :disabled="!importTarget">
          <button type="button" class="dh-btn" :class="importTarget ? 'import-req' : 'dh-btn--ghost dh-btn--sm'"
            :disabled="importDisabled || uploadingImg || importing"
            :title="reqId || allowArchiveImport ? '导入 Word (.docx)、Markdown、TXT 或含图片的 ZIP' : '导入 Markdown 或 TXT'"
            @click="filePicker?.click()">
            <Upload :size="15" />{{ importing ? '导入中…' : importTarget ? '导入需求' : '导入' }}
          </button>
          <input ref="filePicker" type="file" :accept="reqId || allowArchiveImport ? '.md,.markdown,.txt,.zip,.docx' : '.md,.markdown,.txt'" hidden @change="onFileImport" />
        </Teleport>
        <button v-if="reqId" type="button" class="dh-btn dh-btn--ghost dh-btn--sm" :disabled="uploadingImg" aria-label="上传图片目录"
          title="批量上传图片目录，保留相对路径匹配文档内图片" @click="folderPicker?.click()">
          <FolderUp :size="15" /><span class="tool-label">图片目录</span>
        </button>
        <input v-if="reqId" ref="folderPicker" type="file" multiple webkitdirectory hidden @change="onFolderUpload" />
        <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" :aria-pressed="sourceMode" aria-label="Markdown 源码"
          :title="sourceMode ? '返回可视化编辑' : '编辑 Markdown 源码'" @click="toggleSourceMode">
          <FileCode2 :size="15" /><span class="tool-label">{{ sourceMode ? '返回正文' : '源码' }}</span>
        </button>
        <button v-if="allowFullscreen" type="button" class="dh-btn dh-btn--ghost dh-btn--sm" :title="isFullscreen ? '退出全屏' : '全屏写作'"
          :aria-label="isFullscreen ? '退出全屏' : '全屏写作'" @click="isFullscreen = !isFullscreen">
          <Minimize2 v-if="isFullscreen" :size="15" />
          <Maximize2 v-else :size="15" />
        </button>
      </div>
    </div>

    <div ref="scrollContainerRef" class="flex-1 min-h-0 overflow-y-auto">
      <textarea
        v-if="sourceMode"
        :value="modelValue"
        class="source w-full h-full mono text-[14px] leading-relaxed resize-none"
        aria-label="Markdown 源码"
        style="background: var(--surface-0); color: var(--ink); border: none"
        @input="onSourceInput"
      />
      <div
        v-else
        class="canvas mx-auto cursor-text"
        :class="centered || isFullscreen ? 'max-w-[904px]' : 'w-full'"
        :style="{ minHeight: `max(100%, ${minHeight}px)` }"
        @click="editor?.chain().focus().run()"
      >
        <EditorContent :editor="editor" />
      </div>
    </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue';
import { EditorContent, useEditor } from '@tiptap/vue-3';
import StarterKit from '@tiptap/starter-kit';
import Placeholder from '@tiptap/extension-placeholder';
import TaskList from '@tiptap/extension-task-list';
import TaskItem from '@tiptap/extension-task-item';
import { DocumentTable, DocumentBreak } from '@/components/docs/editorTable';
import TableRow from '@tiptap/extension-table-row';
import TableHeader from '@tiptap/extension-table-header';
import TableCell from '@tiptap/extension-table-cell';
import { DocumentImage } from '@/components/docs/editorLayouts';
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
  Type,
  Undo2,
  Upload,
} from 'lucide-vue-next';

const props = withDefaults(
  defineProps<{
    modelValue: string;
    reqId?: string;
    allowArchiveImport?: boolean;
    importTarget?: HTMLElement | null;
    importDisabled?: boolean;
    placeholder?: string;
    minHeight?: number;
    showTemplate?: boolean;
    centered?: boolean;
    allowFullscreen?: boolean;
    borderless?: boolean;
  }>(),
  {
    allowArchiveImport: false,
    placeholder: '输入正文，或从顶部导入文档。使用 # 添加标题，- 添加列表。',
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
const showFormats = ref(false);
const formats = ref<HTMLElement | null>(null);
const formatToggle = ref<HTMLButtonElement | null>(null);
const imagePicker = ref<HTMLInputElement | null>(null);
const filePicker = ref<HTMLInputElement | null>(null);
const importing = ref(false);
const folderPicker = ref<HTMLInputElement | null>(null);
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
  target.scrollIntoView({ behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth', block: 'start' });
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
    StarterKit.configure({ hardBreak: false }),
    DocumentBreak,
    Placeholder.configure({ placeholder: props.placeholder }),
    TaskList,
    TaskItem.configure({ nested: true }),
    DocumentTable.configure({ resizable: true }),
    TableRow,
    TableHeader,
    TableCell,
    DocumentImage,
    Markdown.configure({
      html: false,
      transformPastedText: true,
      transformCopiedText: true,
    }),
  ],
  editorProps: {
    attributes: { role: 'textbox', 'aria-multiline': 'true', 'aria-label': '文档正文' },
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

async function toggleFormats(event: MouseEvent) {
  showFormats.value = !showFormats.value;
  if (showFormats.value && event.detail === 0) {
    await nextTick();
    formats.value?.querySelector('button')?.focus();
  }
}

function closeFormats(event: KeyboardEvent) {
  if (!formatToggle.value?.offsetWidth) return;
  event.stopPropagation();
  showFormats.value = false;
  formatToggle.value.focus();
}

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
  if (!file || props.importDisabled || importing.value || uploadingImg.value) return;

  const archive = /\.(zip|docx)$/i.test(file.name);
  if (archive && !props.reqId) {
    if (props.allowArchiveImport) emit('import-archive', file);
    else app.notify('请先创建需求后再导入含图片的 ZIP 或 Word 文档', 'danger');
    return;
  }
  if (!archive && !/\.(md|markdown|txt)$/i.test(file.name)) {
    app.notify('请选择 Word (.docx)、Markdown、TXT 或 ZIP 文件', 'danger');
    return;
  }
  const before = props.modelValue;
  const reqId = props.reqId;
  importing.value = true;
  try {
    const localText = archive ? null : await file.text();
    if (localText !== null && !localText.trim()) {
      app.notify('文件中没有可导入的正文', 'danger');
      return;
    }
    if (before.trim() && !window.confirm(`导入「${file.name}」将替换当前正文${archive && props.importTarget ? '并自动保存' : ''}，未保存的修改将丢失。确认继续吗？`)) return;
    const result = archive && reqId ? await devhubApi.importReqDoc(reqId, file) : null;
    const text = result ? result.markdown : localText;
    if (!editor.value || editor.value.isDestroyed || reqId !== props.reqId) return;
    if (props.modelValue !== before || props.importDisabled) {
      app.notify('导入期间正文或操作状态已变化，未覆盖当前内容，请重新导入', 'danger');
      return;
    }
    if (!text?.trim()) {
      app.notify('文件中没有可导入的正文', 'danger');
      return;
    }
    if (!sourceMode.value) {
      editor.value.commands.setContent(rewriteMarkdownAssetUrls(text, reqId), { emitUpdate: false });
    }
    lastEmitted = text;
    emit('update:modelValue', text);
    if (result) {
      emit('assets-uploaded', result.asset_count);
      app.notify(`已导入 ${result.md_filename || file.name}（提取 ${result.asset_count} 个图片/附件）`);
    } else {
      const title = text.match(/^#\s+(.+)$/m)?.[1]?.replace(/\\([._-])/g, '$1').trim();
      emit('file-title-hint', title || file.name.replace(/\.(md|markdown|txt)$/i, '').trim());
    }
  } catch (err) {
    app.notify(err instanceof Error ? err.message : '导入文档失败', 'danger');
  } finally {
    importing.value = false;
  }
}
</script>

<style scoped>
.smart-doc { container-type: inline-size; min-width: 0; }
.import-req { color: var(--accent); border-color: var(--accent-ring); background: var(--accent-soft); }
.import-req:hover:not(:disabled) { border-color: var(--accent); }
@container (max-width: 460px) {
  .import-req { padding-inline: 7px; gap: 4px; }
}
.toolbar, .formats, .tools { display: flex; align-items: center; }
.toolbar { width: 100%; flex-shrink: 0; justify-content: center; padding: 4px; gap: 8px; border-block: 1px solid var(--rule); background: var(--surface-1); }
.formats, .tools { gap: 2px; }
.tools { flex-wrap: wrap; justify-content: center; }
.tools button { padding-inline: 8px; min-width: var(--control-height); }
.tools .format-toggle { display: none; }
.canvas, .source { padding: 16px var(--page-pad) max(32px, env(safe-area-inset-bottom)); }
.canvas :deep(.tiptap) { font-size: 16px; line-height: 1.85; overflow-wrap: anywhere; }
.canvas :deep(.tableWrapper) { max-width: 100%; overflow-x: auto; }
.canvas :deep(pre) { overflow-x: auto; }
.tool-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: max(30px, calc(var(--control-height) - 4px));
  height: max(30px, calc(var(--control-height) - 4px));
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
.tool-btn:disabled { opacity: .5; cursor: not-allowed; }
.tool-btn:hover:not(:disabled) {
  background: var(--surface-2);
  color: var(--ink);
}
.toolbar button[aria-pressed="true"] {
  background: var(--accent-soft);
  color: var(--accent);
}
.tool-sep {
  width: 1px;
  height: 14px;
  background: var(--rule);
  margin: 0 4px;
}
@container (max-width: 1100px) {
  .toolbar { flex-direction: column-reverse; gap: 0; }
  .tools .format-toggle { display: inline-flex; }
  .formats { display: none; width: 100%; overflow-x: auto; padding: 4px; justify-content: safe center; }
  .formats > * { flex-shrink: 0; }
  .expanded .formats { display: flex; }
}
@container (max-width: 520px) {
  .tools .tool-label { display: none; }
  .tools button { padding-inline: 6px; gap: 4px; }
}
@media (pointer: coarse), (max-width: 767px) {
  .tools button, .tool-btn { min-width: 44px; min-height: 44px; }
}
</style>
