<template>
  <div class="prd">
    <div v-if="loadError" class="dh-alert dh-alert--danger" role="alert">
      {{ loadError }} <button class="dh-btn" @click="loadDoc()">重试</button>
    </div>
    <p v-else-if="!loaded" class="loading" role="status">正在加载需求原文…</p>
    <template v-else>
      <header class="doc-head">
        <div class="identity">
          <button type="button" class="dh-btn dh-btn--ghost outline-toggle" :aria-expanded="showOutline" aria-label="文档大纲" @click="showOutline = !showOutline">
            <ListTree :size="16" />
          </button>
          <strong>需求原文</strong>
          <span class="mono revision">rev {{ blockRev }}</span>
          <span class="dh-tag" :class="dirty ? 'dh-tag--open' : 'dh-tag--applied'" role="status">{{ saveStatus }}</span>
        </div>
        <div class="baseline">
          <GitBranch :size="15" aria-hidden="true" />
          <select v-model="targetRepoId" class="dh-select" aria-label="目标代码库" :disabled="updatingTarget || auditing" @change="onRepoChange">
            <option value="">不绑定代码库</option>
            <option v-if="targetRepoId && !repos.some(r => r.id === targetRepoId)" :value="targetRepoId">{{ targetRepoId }}</option>
            <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
          <select v-if="targetRepoId" v-model="targetBranch" class="dh-select mono" aria-label="目标分支或标签" :disabled="updatingTarget || auditing || !!repoError" @change="saveTargetBranch">
            <option v-if="targetBranch && !repoRefs.some(r => r.name === targetBranch)" :value="targetBranch">{{ targetBranch }}</option>
            <option v-for="rf in repoRefs" :key="`${rf.kind}:${rf.name}`" :value="rf.name">
              {{ rf.kind === 'tag' ? '标签：' : '' }}{{ rf.name }}
            </option>
          </select>
        </div>
        <div class="doc-actions">
          <span ref="importTarget" class="contents" />
          <button class="dh-btn dh-btn--ghost" :disabled="dirty || saving || openingDoc" :title="dirty ? '请先保存当前修改' : '打开协作草稿'" @click="openCollaboration">
            {{ openingDoc ? '打开中…' : '协作文档' }}
          </button>
          <button class="dh-btn" :disabled="saving || updatingTarget" title="使用 AI 分析需求与分支源码，生成澄清条目" @click="auditing ? auditDialogOpen = true : runMethodBAudit()">
            <Sparkles :size="15" />{{ auditing ? '审阅进度' : 'AI 澄清' }}
          </button>
          <button class="dh-btn dh-btn--primary" :disabled="saving" title="保存（Ctrl / ⌘ + S）" @click="saveDoc">
            <Save :size="15" />{{ saving ? '保存中…' : '保存' }}
          </button>
        </div>
      </header>
      <div v-if="repoError" class="dh-alert dh-alert--danger" role="alert">
        {{ repoError }} <button class="dh-btn dh-btn--sm" @click="loadRepos()">重试</button>
      </div>
      <div class="doc-body">
        <aside v-if="showOutline" aria-label="文档大纲">
          <h2>文档大纲</h2>
          <p v-if="!outline.length">添加一至三级标题后，章节会显示在这里。</p>
          <button v-for="(h, i) in outline" :key="i" class="heading" :title="h.text" :style="{ paddingLeft: `${8 + (h.level - 1) * 12}px` }" @click="jumpToHeading(i)">
            {{ h.text }}
          </button>
        </aside>
        <SmartDocEditor ref="docEditorRef" v-model="prdText" :req-id="reqId" show-template borderless
          :import-target="fullscreenImportTarget ?? importTarget" :import-disabled="saving || openingDoc || auditing"
          @update:model-value="dirty = true" @assets-uploaded="saveDoc">
          <template #fullscreen>
            <div class="full-actions">
              <span class="dh-tag" :class="dirty ? 'dh-tag--open' : 'dh-tag--applied'" role="status">{{ saveStatus }}</span>
              <span ref="fullscreenImportTarget" class="contents" />
              <button class="dh-btn dh-btn--primary" :disabled="saving" @click="saveDoc">保存</button>
            </div>
          </template>
        </SmartDocEditor>
      </div>
    </template>

    <UiDialog :open="auditDialogOpen" title="AI 需求与源码审阅" wide @update:open="auditDialogOpen = $event">
      <div class="flex flex-col gap-3.5">
        <!-- Live Step Timeline -->
        <div
          class="p-3 flex flex-col gap-2 max-h-[260px] overflow-y-auto"
          role="log" aria-label="审阅进度"
          style="background: var(--surface-1); border: 1px solid var(--rule); border-radius: var(--radius)"
        >
          <div
            v-for="(ev, idx) in auditEvents"
            :key="idx"
            class="flex items-start gap-2 text-[12.5px]"
          >
            <span
              class="w-2 h-2 rounded-full mt-1.5 shrink-0"
              :style="{
                background:
                  ev.stage === 'error'
                    ? 'var(--dot-danger)'
                    : ev.stage === 'done'
                      ? 'var(--dot-ok)'
                      : ev.stage === 'tool_call'
                        ? 'var(--dot-info)'
                        : 'var(--accent)',
              }"
            />
            <div class="min-w-0 flex-1">
              <div class="font-medium">{{ ev.message }}</div>
              <div v-if="ev.detail" class="mono text-[12px] break-all" style="color: var(--ink-3)">
                {{ ev.detail }}
              </div>
            </div>
            <span class="mono text-[12px]" style="color: var(--ink-3)">{{ ev.stage }}</span>
          </div>

          <div v-if="auditing" class="flex items-center gap-2 text-[12px] pt-1" style="color: var(--accent)">
            <span class="w-2 h-2 rounded-full animate-pulse" style="background: var(--accent)" />
            <span>正在实时接收服务端进度…</span>
          </div>
        </div>

        <!-- Error State with Quick Shortcut -->
        <div v-if="auditError" class="dh-alert dh-alert--danger flex items-center justify-between flex-wrap gap-2">
          <span>{{ auditError }}</span>
          <router-link to="/tokens" class="dh-btn dh-btn--sm" @click="auditDialogOpen = false">
            前往配置大模型 Key →
          </router-link>
        </div>

        <!-- Final Summary Cards -->
        <template v-if="auditResult">
          <div class="dh-alert" :class="auditResult.ok ? 'dh-alert--ok' : 'dh-alert--danger'">
            <strong>{{ auditResult.summary || (auditResult.ok ? '审阅结束' : '审阅未通过') }}</strong>
            <div class="text-[12px] mt-1" style="color: var(--ink-2)">
              模型：<span class="mono">{{ auditResult.model }}</span>
              <span v-if="auditResult.repo_name"> · 代码基准：<span class="mono">{{ auditResult.repo_name }} @ {{ auditResult.branch }}</span></span>
            </div>
          </div>
          <div class="flex flex-wrap gap-4 text-[13px]">
            <span>澄清条目 <strong class="mono">{{ auditResult.created_entries }}</strong></span>
            <span>AI 假设 <strong class="mono">{{ auditResult.created_assumptions }}</strong></span>
            <span>代码变更点 <strong class="mono">{{ auditResult.created_change_points }}</strong></span>
          </div>
        </template>

        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="auditDialogOpen = false">{{ auditing ? '收起进度' : '关闭' }}</button>
          <router-link
            v-if="auditResult"
            :to="`/reqs/${reqId}/clarify`"
            class="dh-btn dh-btn--primary"
            @click="auditDialogOpen = false"
          >
            <span>前往澄清</span>
            <ArrowRight :size="14" />
          </router-link>
        </div>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { docsApi } from '@/api/documents';
import { ArrowRight, GitBranch, ListTree, Save, Sparkles } from 'lucide-vue-next';
import { devhubApi, type AIAuditResult, type GitRef, type Repo } from '@/api/devhub';
import { getToken } from '@/api/client';
import { useAppStore } from '@/stores/app';
import SmartDocEditor from '@/components/ui/SmartDocEditor.vue';
import UiDialog from '@/components/ui/UiDialog.vue';

const route = useRoute();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));
const router = useRouter();
const openingDoc = ref(false);
async function openCollaboration() {
  openingDoc.value = true;
  try {
    const req = await devhubApi.getReq(reqId.value);
    const { items } = await docsApi.list(req.workspace_id, { req_id: req.id, limit: 1 });
    const doc = items[0] ??
      await docsApi.create({ workspace_id: req.workspace_id, title: req.title, kind: 'doc', req_id: req.id });
    await router.push(`/docs/${doc.id}`);
  } catch (e: any) {
    app.notify(e.message || '打开协作文档失败', 'danger');
  } finally { openingDoc.value = false; }
}

const artifactId = ref('');
const blockRev = ref(0);
const prdText = ref('');
const docEditorRef = ref<InstanceType<typeof SmartDocEditor> | null>(null);
const importTarget = ref<HTMLElement | null>(null);
const fullscreenImportTarget = ref<HTMLElement | null>(null);
const loaded = ref(false);
const dirty = ref(false);
const saving = ref(false);
const loadError = ref('');
const saveStatus = computed(() => saving.value ? '保存中…' : dirty.value ? '未保存' : '已同步');
const showOutline = ref(window.matchMedia('(min-width: 1280px)').matches);
const updatingTarget = ref(false);
const repoError = ref('');
let savedRepoId = '';
let savedBranch = '';

const repos = ref<Repo[]>([]);
const repoRefs = ref<GitRef[]>([]);
const targetRepoId = ref('');
const targetBranch = ref('');

interface AuditProgressEvent {
  stage: string;
  message: string;
  turn?: number;
  tool?: string;
  detail?: string;
  result?: AIAuditResult;
}

const auditing = ref(false);
const auditDialogOpen = ref(false);
const auditResult = ref<AIAuditResult | null>(null);
const auditError = ref('');
const auditEvents = ref<AuditProgressEvent[]>([]);

const outline = computed(() => {
  const list: Array<{ level: number; text: string }> = [];
  for (const line of prdText.value.split('\n')) {
    const m = line.match(/^(#{1,3})\s+(.+)$/);
    if (m) list.push({ level: m[1].length, text: m[2].replace(/\*\*/g, '').replace(/\\([._-])/g, '$1').trim() });
  }
  return list;
});

function jumpToHeading(index: number) {
  docEditorRef.value?.scrollToHeading(index);
}

async function loadRefs(repoId: string) {
  repoRefs.value = [];
  if (!repoId) return;
  try {
    const res = await devhubApi.listRepoRefs(repoId);
    if (repoId !== targetRepoId.value) return;
    repoRefs.value = res.items || [];
    if (!targetBranch.value && repoRefs.value.length) targetBranch.value = repoRefs.value[0].name;
  } catch (e: any) {
    if (repoId === targetRepoId.value) repoError.value = e?.message || '加载分支失败';
  }
}

async function loadRepos() {
  const id = reqId.value;
  repoError.value = '';
  updatingTarget.value = true;
  try {
    const res = await devhubApi.listRepos();
    if (id !== reqId.value) return;
    repos.value = res.items || [];
    await loadRefs(targetRepoId.value);
  } catch (e: any) {
    if (id === reqId.value) repoError.value = e?.message || '加载仓库失败';
  } finally {
    if (id === reqId.value) updatingTarget.value = false;
  }
}

async function onRepoChange() {
  const id = reqId.value;
  if (repos.value.length) repoError.value = '';
  updatingTarget.value = true;
  const repo = repos.value.find(r => r.id === targetRepoId.value);
  targetBranch.value = repo?.default_branch || '';
  await loadRefs(targetRepoId.value);
  if (id === reqId.value) await saveTargetBranch();
}

async function saveTargetBranch() {
  const id = reqId.value;
  updatingTarget.value = true;
  try {
    await devhubApi.updateReqTarget(id, targetRepoId.value, targetBranch.value);
    if (id !== reqId.value) return;
    savedRepoId = targetRepoId.value;
    savedBranch = targetBranch.value;
    app.notify(savedRepoId ? `已绑定代码库${savedBranch ? ` · ${savedBranch}` : ''}` : '已取消代码库绑定');
  } catch (e: any) {
    if (id !== reqId.value) return;
    targetRepoId.value = savedRepoId;
    targetBranch.value = savedBranch;
    app.notify(e?.message || '更新基准分支失败', 'danger');
    await loadRefs(savedRepoId);
  } finally {
    if (id === reqId.value) updatingTarget.value = false;
  }
}

async function loadDoc() {
  const id = reqId.value;
  if (!id) return;
  loaded.value = false;
  loadError.value = '';
  try {
    const [reqDetail, ensured] = await Promise.all([devhubApi.getReq(id), devhubApi.ensureReqSpec(id)]);
    if (id !== reqId.value) return;
    savedRepoId = targetRepoId.value = reqDetail.target_repo_id || '';
    savedBranch = targetBranch.value = reqDetail.target_branch || '';
    void loadRepos();
    const detail = await devhubApi.getArtifact(ensured.id);
    if (id !== reqId.value) return;
    artifactId.value = ensured.id;
    const rawBlock = (detail.blocks || []).find(b => b.anchor === 'raw_prd');
    prdText.value = rawBlock?.content_md || '';
    blockRev.value = rawBlock?.rev || 0;
    dirty.value = false;
    loaded.value = true;
  } catch (e: any) {
    if (id === reqId.value) loadError.value = e?.message || '加载需求文档失败';
  }
}

async function saveDoc() {
  if (!loaded.value || saving.value) return;
  const id = artifactId.value;
  const text = prdText.value;
  saving.value = true;
  try {
    await devhubApi.applyBlocks(id, [{ anchor: 'raw_prd', content_md: text, origin: 'human', expect_rev: blockRev.value }]);
    if (id !== artifactId.value) return;
    blockRev.value += 1;
    dirty.value = prdText.value !== text;
    app.notify(dirty.value ? '已保存，仍有新修改' : '需求文档已保存');
  } catch (e: any) {
    app.notify(e?.message || '保存失败', 'danger');
  } finally { saving.value = false; }
}

async function runMethodBAudit() {
  if (!loaded.value || saving.value || auditing.value) return;
  const id = reqId.value;
  if (dirty.value) await saveDoc();
  if (dirty.value || id !== reqId.value) return;
  auditing.value = true;
  auditResult.value = null;
  auditError.value = '';
  auditEvents.value = [{ stage: 'init', message: '正在连接服务端实时审阅流…' }];
  auditDialogOpen.value = true;

  try {
    const resp = await fetch(`/api/v1/devhub/reqs/${reqId.value}/ai-audit/stream`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${getToken()}`,
      },
      body: JSON.stringify({
        repo_id: targetRepoId.value || undefined,
        branch: targetBranch.value || undefined,
      }),
    });

    if (!resp.ok || !resp.body) {
      throw new Error(`流式连接失败 (HTTP ${resp.status})`);
    }

    const reader = resp.body.getReader();
    const decoder = new TextDecoder('utf-8');
    let buffer = '';

    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });
      const chunks = buffer.split('\n\n');
      buffer = chunks.pop() || '';
      for (const chunk of chunks) {
        for (const line of chunk.split('\n')) {
          if (!line.startsWith('data:')) continue;
          const raw = line.slice(5).trim();
          if (!raw) continue;
          try {
            const ev: AuditProgressEvent = JSON.parse(raw);
            auditEvents.value.push(ev);
            if (ev.stage === 'done' && ev.result) {
              auditResult.value = ev.result;
              await app.refreshReqs();
            } else if (ev.stage === 'error') {
              auditError.value = ev.message;
            }
          } catch {
            // ignore malformed frame
          }
        }
      }
    }
  } catch (e: any) {
    auditError.value = e?.message || 'AI 审阅流中断，请检查网络或模型配置';
  } finally {
    auditing.value = false;
  }
}

function onKeyDown(e: KeyboardEvent) {
  if (!e.isComposing && (e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
    e.preventDefault();
    if (!e.repeat) void saveDoc();
  }
}

watch(reqId, loadDoc);
onMounted(() => {
  loadDoc();
  window.addEventListener('keydown', onKeyDown);
});
onUnmounted(() => window.removeEventListener('keydown', onKeyDown));
</script>

<style scoped>
.prd, .doc-body { flex: 1; display: flex; min-height: 0; min-width: 0; }
.prd { container-type: inline-size; flex-direction: column; background: var(--surface-0); }
.loading { color: var(--ink-3); padding: var(--page-pad); }
.doc-head, .identity, .doc-actions, .full-actions, .baseline { display: flex; align-items: center; gap: 8px; }
.doc-head { padding: 8px 16px; flex-wrap: wrap; justify-content: space-between; }
.identity { white-space: nowrap; }
.revision, .baseline { font-size: 12px; color: var(--ink-3); }
.outline-toggle { padding: 0; min-width: var(--control-height); }
.outline-toggle[aria-expanded="true"] { color: var(--accent); background: var(--accent-soft); }
.baseline { flex: 1; min-width: 168px; }
.baseline select { width: min(160px, 100%); min-width: 0; text-overflow: ellipsis; }
.baseline svg { flex: none; }
.full-actions { padding: 8px 16px; justify-content: flex-end; }
aside { width: 216px; flex: none; background: var(--surface-1); border: 1px solid var(--rule); border-width: 1px 1px 0 0; padding: 12px; overflow-y: auto; }
h2, aside p { margin: 4px 8px 12px; font-size: 13px; color: var(--ink-3); }
h2 { font-weight: 600; }
.heading { width: 100%; min-height: var(--nav-height); font-size: 13px; text-align: left; border-radius: 6px; cursor: pointer; white-space: nowrap; text-overflow: ellipsis; overflow: hidden; color: var(--ink-2); }
.heading:hover { background: var(--surface-2); color: var(--ink); }
@container (max-width: 900px) {
  .doc-body { flex-direction: column; }
  aside { width: 100%; max-height: 32%; padding: 4px 8px; border-right: 0; }
  aside h2 { margin-bottom: 4px; }
  .doc-head { padding: 4px 8px; gap: 4px; }
  .baseline { order: 1; flex-basis: 100%; }
  .baseline select { width: auto; flex: 1; max-width: 280px; }
}
@container (max-width: 675px) {
  .identity, .doc-actions { gap: 4px; }
  .baseline { order: 0; flex: 1; min-width: 120px; }
  .doc-actions { width: 100%; justify-content: flex-end; flex-wrap: wrap; }
  .doc-actions button { padding-inline: 8px; }
}
@container (max-width: 460px) {
  .doc-actions { justify-content: space-between; }
  .doc-actions svg, .revision { display: none; }
  .doc-actions button { padding-inline: 5px; }
}
@media (max-height: 520px) {
  .prd { overflow-y: auto; }
  .doc-body { min-height: 260px; }
}
</style>
