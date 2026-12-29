<template>
  <div class="h-dvh flex flex-col" style="background: var(--surface-0)">
    <!-- Full-Screen Document Top Bar -->
    <div
      class="shrink-0 px-4 py-2 flex items-center justify-between flex-wrap gap-2"
      style="background: var(--surface-1); border-bottom: 1px solid var(--rule)"
    >
      <div class="flex items-center gap-2 flex-wrap">
        <router-link to="/" class="dh-btn dh-btn--ghost dh-btn--sm">
          <ArrowLeft :size="14" />
          <span>返回</span>
        </router-link>
        <span class="w-px h-4" style="background: var(--rule)" />
        <select v-model="form.workspace_id" class="dh-select h-7 py-0 px-2 text-[12px] w-auto min-w-[140px]">
          <option v-for="w in app.workspaces" :key="w.id" :value="w.id">{{ w.name }}</option>
        </select>
        <input
          v-model="form.key"
          class="dh-input mono h-7 py-0 px-2 text-[12px] w-[120px]"
          placeholder="编号 REQ-001"
        />
        <div
          class="inline-flex items-center p-0.5 rounded-[var(--radius)]"
          style="background: var(--surface-2)"
          role="group"
          aria-label="风险等级"
        >
          <button
            v-for="lv in RISK_LEVELS"
            :key="lv.key"
            type="button"
            class="risk-seg-btn"
            :class="{
              'is-on': form.risk_level === lv.key,
              'is-strict': form.risk_level === lv.key && lv.key === 'strict',
            }"
            :title="lv.desc"
            @click="form.risk_level = lv.key"
          >
            {{ lv.label }}
          </button>
        </div>
        <span v-if="!app.workspaces.length" class="text-[12px]" style="color: var(--dot-danger)">
          请先前往 <router-link to="/workspace" class="underline">工作区与仓库</router-link> 创建工作区
        </span>
      </div>

      <div class="flex items-center gap-2">
        <span class="text-[11px] hidden sm:inline" style="color: var(--ink-3)">
          支持导入 `.md` / `.zip(含图)` / Word `.docx` · <span class="dh-kbd">⌘S</span> 保存
        </span>
        <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" :disabled="saving" @click="handleCreate">
          <Save :size="13" />
          <span>{{ saving ? '创建并导入中…' : '创建并进入需求工作台' }}</span>
        </button>
      </div>
    </div>

    <!-- Centered Big Title + Full-Height WYSIWYG Smart Doc -->
    <div class="flex-1 min-h-0 flex flex-col overflow-hidden" style="background: var(--surface-0)">
      <div class="shrink-0 max-w-[820px] w-full mx-auto px-8 pt-6 pb-2">
        <input
          v-model="form.title"
          class="w-full bg-transparent border-none outline-none text-[26px] font-bold tracking-tight"
          style="color: var(--ink)"
          placeholder="请输入需求标题（如：多租户订单结算与对账重构）"
        />
      </div>

      <div class="flex-1 min-h-0 flex flex-col">
        <SmartDocEditor
          v-model="form.prd_md"
          allow-archive-import
          show-template
          borderless
          :min-height="420"
          :allow-fullscreen="false"
          @file-title-hint="onFileTitleHint"
          @import-archive="handleArchiveImport"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { ArrowLeft, Save } from 'lucide-vue-next';
import { devhubApi, RISK_LEVELS, type RiskLevel } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import SmartDocEditor from '@/components/ui/SmartDocEditor.vue';

const router = useRouter();
const app = useAppStore();
const saving = ref(false);

const form = reactive({
  workspace_id: app.activeWorkspaceId || '',
  key: `REQ-${String(app.reqs.length + 1).padStart(3, '0')}`,
  title: '',
  risk_level: 'standard' as RiskLevel,
  prd_md: '',
});

watch(
  () => app.workspaces,
  (list) => {
    if (!form.workspace_id && list.length) form.workspace_id = list[0].id;
  },
  { immediate: true },
);

function onFileTitleHint(suggested: string) {
  if (!form.title.trim() && suggested.trim()) {
    form.title = suggested.trim();
  }
}

async function handleArchiveImport(file: File) {
  if (!form.workspace_id || !form.key.trim()) {
    app.notify('请先选择工作区并填写需求编号', 'danger');
    return;
  }
  const derivedTitle = form.title.trim() || file.name.replace(/\.(zip|docx)$/i, '').trim() || form.key.trim();
  form.title = derivedTitle;
  saving.value = true;
  try {
    const created = await devhubApi.createReq({
      workspace_id: form.workspace_id,
      key: form.key.trim(),
      title: derivedTitle,
      risk_level: form.risk_level,
    });
    const imported = await devhubApi.importReqDoc(created.id, file);
    if (imported.markdown?.trim()) {
      const spec = await devhubApi.ensureReqSpec(created.id);
      await devhubApi.applyBlocks(spec.id, [
        {
          anchor: 'raw_prd',
          content_md: imported.markdown,
          origin: 'human',
          expect_rev: 0,
        },
      ]);
    }
    await app.refreshReqs();
    app.notify(`已创建需求 ${created.key} 并导入 ${imported.md_filename || file.name}（提取 ${imported.asset_count} 个图片/附件）`);
    router.replace(`/reqs/${created.id}/prd`);
  } catch (e: any) {
    app.notify(e?.message || '导入并创建需求失败', 'danger');
  } finally {
    saving.value = false;
  }
}

async function handleCreate() {
  if (!form.workspace_id || !form.key.trim() || !form.title.trim()) {
    app.notify('请填写工作区、需求编号与标题', 'danger');
    return;
  }
  saving.value = true;
  try {
    const created = await devhubApi.createReq({
      workspace_id: form.workspace_id,
      key: form.key.trim(),
      title: form.title.trim(),
      risk_level: form.risk_level,
    });
    if (form.prd_md.trim()) {
      const spec = await devhubApi.ensureReqSpec(created.id);
      await devhubApi.applyBlocks(spec.id, [
        {
          anchor: 'raw_prd',
          content_md: form.prd_md,
          origin: 'human',
          expect_rev: 0,
        },
      ]);
    }
    await app.refreshReqs();
    app.notify(`已创建需求 ${created.key}`);
    router.replace(`/reqs/${created.id}/prd`);
  } catch (e: any) {
    app.notify(e?.message || '创建失败', 'danger');
  } finally {
    saving.value = false;
  }
}

function onKeyDown(e: KeyboardEvent) {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
    e.preventDefault();
    handleCreate();
  }
}

onMounted(() => window.addEventListener('keydown', onKeyDown));
onUnmounted(() => window.removeEventListener('keydown', onKeyDown));
</script>

<style scoped>
.risk-seg-btn {
  height: 24px;
  padding: 0 9px;
  border: none;
  border-radius: calc(var(--radius) - 2px);
  background: transparent;
  color: var(--ink-3);
  font-size: 11.5px;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
  transition: all var(--motion);
}
.risk-seg-btn:hover {
  color: var(--ink);
}
.risk-seg-btn.is-on {
  background: var(--surface-0);
  color: var(--ink);
  font-weight: 600;
  box-shadow: var(--shadow-pill);
}
.risk-seg-btn.is-strict {
  color: var(--dot-danger);
}
</style>
