<template>
  <div class="new-req">
    <header>
      <router-link to="/" class="dh-btn dh-btn--ghost" aria-label="返回需求工作台"><ArrowLeft :size="16" /></router-link>
      <h1>新建需求</h1>
      <router-link v-if="!form.title && !form.prd_md && !archive" to="/docs" class="dh-btn dh-btn--ghost draft">协作起草</router-link>
      <span ref="importTarget" class="contents" />
      <button class="dh-btn dh-btn--primary" :disabled="saving || !workspaceId || !!app.contextError || app.loadingContext" title="保存并打开需求（Ctrl / ⌘ + S）" @click="handleCreate">
        <Save :size="15" />{{ saving ? '保存中…' : created ? '重试保存' : archive ? '创建并导入' : '创建需求' }}
      </button>
    </header>
    <p v-if="app.loadingContext" role="status" class="notice">正在加载工作区…</p>
    <div v-else-if="app.contextError" class="dh-alert dh-alert--danger" role="alert">
      {{ app.contextError }} <button class="dh-btn" @click="app.bootstrap()">重试</button>
    </div>
    <div v-else-if="!app.workspaces.length" class="notice">
      还没有工作区。<router-link to="/workspace" class="dh-btn">前往创建工作区</router-link>
    </div>
    <template v-else>
      <div v-if="created && saveError" class="dh-alert dh-alert--danger" role="alert">
        需求 {{ created.key }} 已创建，但正文未保存。{{ saveError }}
        <router-link :to="`/reqs/${created.id}/prd`" class="underline">打开需求</router-link>
      </div>
      <div class="properties" :inert="saving || !!created">
        <label>工作区
          <select v-model="workspaceId" class="dh-select">
            <option v-for="w in app.workspaces" :key="w.id" :value="w.id">{{ w.name }}</option>
          </select>
        </label>
        <label>需求编号<input v-model="form.key" class="dh-input mono" placeholder="REQ-001" /></label>
        <label>风险等级
          <select v-model="form.risk_level" class="dh-select" :title="RISK_LEVELS.find(l => l.key === form.risk_level)?.desc">
            <option v-for="lv in RISK_LEVELS" :key="lv.key" :value="lv.key">{{ lv.label }} · {{ lv.desc }}</option>
          </select>
        </label>
      </div>
      <div class="title">
        <input v-model="form.title" :disabled="saving || !!created" aria-label="需求标题" placeholder="输入需求标题" />
      </div>
      <section v-if="archive" class="import" aria-label="待导入文档">
        <FileText :size="24" />
        <strong>{{ archive.name }}</strong>
        <p>创建需求时导入正文与附件。{{ form.prd_md.trim() ? '将使用文件正文，不保存当前草稿。' : '' }}</p>
        <button class="dh-btn" :disabled="saving" @click="archive = null">取消导入，返回编辑</button>
      </section>
      <div v-show="!archive" class="editor" :inert="saving">
        <SmartDocEditor v-model="form.prd_md" allow-archive-import show-template borderless :allow-fullscreen="false"
          :import-target="importTarget" :import-disabled="saving"
          @file-title-hint="onFileTitleHint" @import-archive="selectArchive" />
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { ArrowLeft, FileText, Save } from 'lucide-vue-next';
import { devhubApi, RISK_LEVELS, type ReqSummary, type RiskLevel } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import SmartDocEditor from '@/components/ui/SmartDocEditor.vue';

const router = useRouter();
const app = useAppStore();
const workspaceId = computed({ get: () => app.activeWorkspaceId, set: id => app.setActiveWorkspace(id) });
const saving = ref(false);
const saveError = ref('');
const archive = ref<File | null>(null);
const importTarget = ref<HTMLElement | null>(null);
const created = ref<ReqSummary | null>(null);
const form = reactive({ key: '', title: '', risk_level: 'standard' as RiskLevel, prd_md: '' });

watch(() => [app.loadingContext, app.workspaces, app.reqs], () => {
  if (app.loadingContext || !workspaceId.value || form.key) return;
  let n = app.reqs.length + 1;
  do { form.key = `REQ-${String(n++).padStart(3, '0')}`; } while (app.reqs.some(r => r.key === form.key));
}, { immediate: true });

function onFileTitleHint(suggested: string) {
  if (!form.title.trim()) form.title = suggested.trim();
}
function selectArchive(file: File) {
  archive.value = file;
  onFileTitleHint(file.name.replace(/\.(zip|docx)$/i, '').trim() || form.key.trim());
}

async function handleCreate() {
  if (saving.value || app.loadingContext || app.contextError) return;
  if (!workspaceId.value || !form.key.trim() || !form.title.trim()) {
    app.notify('请填写工作区、需求编号与标题', 'danger');
    return;
  }
  saving.value = true;
  saveError.value = '';
  try {
    const req = created.value ?? await devhubApi.createReq({
      workspace_id: workspaceId.value,
      key: form.key.trim(),
      title: form.title.trim(),
      risk_level: form.risk_level,
    });
    created.value = req;
    const file = archive.value;
    const imported = file ? await devhubApi.importReqDoc(req.id, file) : null;
    const text = imported ? imported.markdown : form.prd_md;
    if (text?.trim()) {
      const spec = await devhubApi.ensureReqSpec(req.id);
      await devhubApi.applyBlocks(spec.id, [{ anchor: 'raw_prd', content_md: text, origin: 'human', expect_rev: 0 }]);
    }
    app.notify(imported ? `已创建需求 ${req.key} 并导入 ${imported.md_filename || file?.name}（提取 ${imported.asset_count} 个图片/附件）` : `已创建需求 ${req.key}`);
    await app.refreshReqs().catch(() => app.notify('需求已保存，列表刷新失败', 'danger'));
    await router.replace(`/reqs/${req.id}/prd`);
  } catch (e: any) {
    saveError.value = e?.message || '保存失败';
    app.notify(saveError.value, 'danger');
  } finally { saving.value = false; }
}

function onKeyDown(e: KeyboardEvent) {
  if (!e.isComposing && (e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
    e.preventDefault();
    if (!e.repeat) void handleCreate();
  }
}
onMounted(() => window.addEventListener('keydown', onKeyDown));
onUnmounted(() => window.removeEventListener('keydown', onKeyDown));
</script>

<style scoped>
.new-req, .editor { display: flex; flex-direction: column; flex: 1; min-height: 0; min-width: 0; }
.new-req { background: var(--surface-0); height: 100%; container-type: inline-size; }
header { display: flex; align-items: center; flex-wrap: wrap; padding: 8px 12px; gap: 8px; border-bottom: 1px solid var(--rule); }
h1 { flex: 1; font-size: 18px; font-weight: 600; margin: 0; white-space: nowrap; }
.notice, .import { text-align: center; padding: var(--page-pad); color: var(--ink-3); overflow-wrap: anywhere; }
.import { overflow-y: auto; }
.import svg { margin: 16px auto; color: var(--accent); }
.import strong { color: var(--ink); }
.import p { margin: 8px 0 16px; }
.properties, .title { width: min(100%, 904px); margin-inline: auto; padding-inline: var(--page-pad); }
.properties { display: grid; grid-template-columns: 1fr minmax(120px, .65fr) 1fr; gap: 12px; padding-top: 16px; }
.properties label { display: grid; min-width: 0; gap: 4px; color: var(--ink-3); font-size: 12px; }
.properties select, .properties input { min-width: 0; text-overflow: ellipsis; }
.title { padding-block: 20px 8px; }
.title input { background: transparent; border: 0; width: 100%; color: var(--ink); font-size: 32px; font-weight: 650; }
@container (max-width: 600px) {
  header { gap: 4px; padding: 4px 8px; }
  header .dh-btn { padding-inline: 8px; }
  h1 { font-size: 16px; }
  .properties { gap: 8px; grid-template-columns: repeat(3, minmax(0, 1fr)); padding-top: 8px; }
  .properties input, .properties select { font-size: 13px; padding-left: 8px; }
  .title { padding-block: 8px; }
  .title input { font-size: 24px; }
}
@container (max-width: 460px) {
  header .draft { order: 1; margin-left: auto; }
  header .dh-btn--primary svg { display: none; }
}
@media (max-height: 520px) {
  .new-req { overflow-y: auto; }
  .editor { min-height: 260px; }
}
</style>
