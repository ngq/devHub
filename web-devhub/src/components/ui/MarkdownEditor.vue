<template>
  <div class="flex flex-col border overflow-hidden" style="border-color: var(--rule); border-radius: var(--radius)">
    <!-- Editor Toolbar -->
    <div
      class="flex items-center justify-between flex-wrap gap-2 px-2.5 py-1.5"
      style="background: var(--surface-1); border-bottom: 1px solid var(--rule)"
    >
      <div class="flex items-center gap-1">
        <button
          type="button"
          class="dh-btn dh-btn--ghost dh-btn--sm"
          :class="{ 'is-tab-on': mode === 'split' }"
          @click="mode = 'split'"
        >
          <Columns2 :size="13" />
          <span>分栏预览</span>
        </button>
        <button
          type="button"
          class="dh-btn dh-btn--ghost dh-btn--sm"
          :class="{ 'is-tab-on': mode === 'edit' }"
          @click="mode = 'edit'"
        >
          <Code2 :size="13" />
          <span>编辑</span>
        </button>
        <button
          type="button"
          class="dh-btn dh-btn--ghost dh-btn--sm"
          :class="{ 'is-tab-on': mode === 'preview' }"
          @click="mode = 'preview'"
        >
          <Eye :size="13" />
          <span>纯预览</span>
        </button>
      </div>

      <div class="flex items-center gap-1.5">
        <button
          v-if="showTemplate"
          type="button"
          class="dh-btn dh-btn--ghost dh-btn--sm"
          title="插入中大型需求 PRD 标准模板"
          @click="insertTemplate"
        >
          <FilePlus2 :size="13" />
          <span>插入 PRD 模板</span>
        </button>
        <label class="dh-btn dh-btn--ghost dh-btn--sm cursor-pointer" title="从本地导入 .md 文件">
          <Upload :size="13" />
          <span>导入 .md</span>
          <input type="file" accept=".md,.markdown,.txt" class="hidden" @change="onFileImport" />
        </label>
      </div>
    </div>

    <!-- Editor + Preview Body -->
    <div
      class="grid"
      :class="mode === 'split' ? 'grid-cols-1 md:grid-cols-2' : 'grid-cols-1'"
      :style="{ minHeight: `${minHeight}px` }"
    >
      <textarea
        v-if="mode !== 'preview'"
        :value="modelValue"
        class="w-full h-full p-3 mono text-[12.5px] leading-relaxed outline-none resize-y"
        style="
          background: var(--surface-0);
          color: var(--ink);
          border: none;
        "
        :style="mode === 'split' ? 'border-right: 1px solid var(--rule); min-height: ' + minHeight + 'px' : 'min-height: ' + minHeight + 'px'"
        :placeholder="placeholder"
        @input="emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
      />

      <div
        v-if="mode !== 'edit'"
        class="p-3.5 overflow-y-auto"
        style="background: var(--surface-0)"
        :style="{ maxHeight: `${Math.max(minHeight + 120, 420)}px` }"
      >
        <MarkdownView v-if="modelValue?.trim()" :content="modelValue" :req-id="reqId" />
        <div v-else class="text-[12.5px] py-6 text-center" style="color: var(--ink-4)">
          右侧将实时渲染 Markdown 效果（支持标题、列表、表格、代码块高亮）
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { Code2, Columns2, Eye, FilePlus2, Upload } from 'lucide-vue-next';
import MarkdownView from './MarkdownView.vue';

const props = withDefaults(
  defineProps<{
    modelValue: string;
    reqId?: string;
    placeholder?: string;
    minHeight?: number;
    showTemplate?: boolean;
  }>(),
  {
    placeholder: '请输入 Markdown 格式的需求描述、业务流程或契约内容…',
    minHeight: 280,
    showTemplate: false,
  },
);

const emit = defineEmits<{
  (e: 'update:modelValue', v: string): void;
}>();

const mode = ref<'split' | 'edit' | 'preview'>('split');

const PRD_TEMPLATE = `## 1. 背景与业务目标
- **现状痛点**：描述当前系统的核心瓶颈或业务诉求
- **本期目标**：量化交付指标（如性能、准确率、上线范围）

## 2. 核心业务流程与角色
1. 角色 A 发起操作
2. 系统校验权限与状态流转
3. 触发下游同步与通知

## 3. 功能范围与边界
- **本期包含**：
  - 核心模块一
  - 核心模块二
- **本期不做**：明确排除项，避免范围蔓延

## 4. 异常处理与约束
- 并发冲突 / 幂等重试策略
- 存量数据兼容与迁移方案

## 5. 验收标准（AC）
- [ ] **AC-1**：主流程端到端验证通过
- [ ] **AC-2**：异常与边界场景符合预期
`;

function insertTemplate() {
  const next = props.modelValue?.trim() ? `${props.modelValue}\n\n${PRD_TEMPLATE}` : PRD_TEMPLATE;
  emit('update:modelValue', next);
}

async function onFileImport(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  const text = await file.text();
  emit('update:modelValue', text);
  input.value = '';
}
</script>

<style scoped>
.is-tab-on {
  background: var(--accent-soft) !important;
  color: var(--accent) !important;
  font-weight: 600;
}
</style>
