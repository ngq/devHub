<template>
  <div class="h-dvh flex flex-col overflow-hidden" style="background: var(--surface-0)">
    <!-- Document Action Strip + GitHub-Style Branch Picker + Method B AI Audit -->
    <div
      class="shrink-0 px-4 py-2 flex items-center justify-between flex-wrap gap-2"
      style="background: var(--surface-1); border-bottom: 1px solid var(--rule)"
    >
      <div class="flex items-center flex-wrap gap-2 text-[12px]">
        <span class="font-semibold">原始需求智能文档</span>
        <span class="mono" style="color: var(--ink-3)">rev {{ blockRev }}</span>
        <span v-if="dirty" class="dh-tag dh-tag--open"><span class="dh-tag__dot" />未保存</span>
        <span v-else-if="loaded" class="dh-tag dh-tag--applied">已同步</span>

        <span class="w-px h-4 mx-1" style="background: var(--rule)" />

        <!-- GitHub-style Repo + Branch Target Selector -->
        <div class="flex items-center gap-1.5">
          <GitBranch :size="13" style="color: var(--ink-3)" />
          <select
            v-model="targetRepoId"
            class="dh-select h-7 text-[12px] w-auto min-w-[130px]"
            title="选择代码接地目标仓库"
            @change="onRepoChange"
          >
            <option value="">不绑定代码库</option>
            <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
          <select
            v-if="targetRepoId"
            v-model="targetBranch"
            class="dh-select mono h-7 text-[12px] w-auto min-w-[110px]"
            title="选择目标代码分支（如 dev / main / release）"
            @change="saveTargetBranch"
          >
            <option v-if="!repoRefs.length" :value="targetBranch || 'main'">{{ targetBranch || 'main' }}</option>
            <option v-for="rf in repoRefs" :key="`${rf.kind}:${rf.name}`" :value="rf.name">
              {{ rf.kind === 'tag' ? '🏷 ' : '' }}{{ rf.name }}
            </option>
          </select>
        </div>
      </div>

      <div class="flex items-center gap-1.5">
        <button
          type="button"
          class="dh-btn dh-btn--sm"
          :disabled="auditing"
          title="方式 B：由服务端 AI 读取当前 PRD 与所选分支源码自动生成澄清疑点"
          @click="runMethodBAudit"
        >
          <Sparkles :size="13" style="color: var(--accent)" />
          <span>{{ auditing ? 'AI 正在分析源码…' : 'AI 分析生成澄清' }}</span>
        </button>
        <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" :disabled="saving" @click="saveDoc">
          <Save :size="13" />
          <span>{{ saving ? '保存中…' : '保存 (⌘S)' }}</span>
        </button>
      </div>
    </div>

    <!-- Outline Sidebar + Full-Height WYSIWYG Smart Doc -->
    <div class="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-[230px_minmax(0,1fr)] overflow-hidden">
      <aside
        class="hidden lg:flex flex-col min-h-0 overflow-y-auto p-3.5"
        style="background: var(--surface-1); border-right: 1px solid var(--rule)"
      >
        <div class="text-[11px] font-semibold uppercase tracking-wide mb-2.5" style="color: var(--ink-3)">
          文档大纲 (Outline)
        </div>
        <div v-if="!outline.length" class="text-[12px]" style="color: var(--ink-4)">
          使用 `#` / `##` / `###` 标题后将自动生成大纲目录。
        </div>
        <div v-else class="flex flex-col gap-0.5">
          <button
            v-for="(h, i) in outline"
            :key="i"
            type="button"
            class="text-left text-[12.5px] py-1.5 px-2 rounded truncate border-none bg-transparent cursor-pointer transition-colors hover:bg-[var(--surface-2)]"
            :style="{
              paddingLeft: `${8 + (h.level - 1) * 12}px`,
              color: h.level === 1 ? 'var(--ink)' : 'var(--ink-2)',
              fontWeight: h.level <= 2 ? 500 : 400,
            }"
            @click="jumpToHeading(i)"
          >
            {{ h.text }}
          </button>
        </div>
      </aside>

      <div class="flex-1 min-h-0 flex flex-col overflow-hidden">
        <SmartDocEditor
          ref="docEditorRef"
          v-model="prdText"
          :req-id="reqId"
          show-template
          borderless
          :min-height="460"
          @update:model-value="dirty = true"
          @assets-uploaded="saveDoc"
        />
      </div>
    </div>

    <!-- Method B Live SSE AI Audit Progress & Result Dialog -->
    <UiDialog :open="auditDialogOpen" title="AI 需求与源码实时审阅（SSE）" wide @update:open="auditDialogOpen = $event">
      <div class="flex flex-col gap-3.5">
        <!-- Live Step Timeline -->
        <div
          class="p-3.5 flex flex-col gap-2 max-h-[260px] overflow-y-auto"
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
              <div v-if="ev.detail" class="mono text-[11px] truncate" style="color: var(--ink-3)">
                {{ ev.detail }}
              </div>
            </div>
            <span class="mono text-[10.5px] shrink-0" style="color: var(--ink-4)">{{ ev.stage }}</span>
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
          <div class="dh-alert dh-alert--ok">
            <strong>{{ auditResult.summary || '已完成需求与源码分析，澄清条目已落库' }}</strong>
            <div class="text-[12px] mt-1" style="color: var(--ink-2)">
              模型：<span class="mono">{{ auditResult.model }}</span>
              <span v-if="auditResult.repo_name"> · 代码基准：<span class="mono">{{ auditResult.repo_name }} @ {{ auditResult.branch }}</span></span>
            </div>
          </div>
          <div class="grid grid-cols-3 gap-2.5 text-center">
            <div class="dh-card p-3">
              <div class="mono text-[20px] font-semibold">{{ auditResult.created_entries }}</div>
              <div class="text-[11.5px]" style="color: var(--ink-3)">澄清条目</div>
            </div>
            <div class="dh-card p-3">
              <div class="mono text-[20px] font-semibold">{{ auditResult.created_assumptions }}</div>
              <div class="text-[11.5px]" style="color: var(--ink-3)">AI 假设</div>
            </div>
            <div class="dh-card p-3">
              <div class="mono text-[20px] font-semibold">{{ auditResult.created_change_points }}</div>
              <div class="text-[11.5px]" style="color: var(--ink-3)">代码变更点</div>
            </div>
          </div>
        </template>

        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" :disabled="auditing" @click="auditDialogOpen = false">关闭</button>
          <router-link
            v-if="auditResult"
            :to="`/reqs/${reqId}/clarify`"
            class="dh-btn dh-btn--primary"
            @click="auditDialogOpen = false"
          >
            <span>前往澄清工作台拍板</span>
            <ArrowRight :size="14" />
          </router-link>
        </div>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { ArrowRight, GitBranch, Save, Sparkles } from 'lucide-vue-next';
import { devhubApi, type AIAuditResult, type GitRef, type Repo } from '@/api/devhub';
import { getToken } from '@/api/client';
import { useAppStore } from '@/stores/app';
import SmartDocEditor from '@/components/ui/SmartDocEditor.vue';
import UiDialog from '@/components/ui/UiDialog.vue';

const route = useRoute();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));

const artifactId = ref('');
const blockRev = ref(0);
const prdText = ref('');
const docEditorRef = ref<InstanceType<typeof SmartDocEditor> | null>(null);
const loaded = ref(false);
const dirty = ref(false);
const saving = ref(false);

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
  if (!repoId) {
    repoRefs.value = [];
    return;
  }
  try {
    const res = await devhubApi.listRepoRefs(repoId);
    repoRefs.value = res.items || [];
    if (!targetBranch.value && repoRefs.value.length) {
      targetBranch.value = repoRefs.value[0].name;
    }
  } catch {
    repoRefs.value = [];
  }
}

async function onRepoChange() {
  const r = repos.value.find((x) => x.id === targetRepoId.value);
  targetBranch.value = r?.default_branch || 'main';
  await loadRefs(targetRepoId.value);
  await saveTargetBranch();
}

async function saveTargetBranch() {
  if (!reqId.value) return;
  try {
    await devhubApi.updateReqTarget(reqId.value, targetRepoId.value, targetBranch.value);
    app.notify(targetRepoId.value ? `已指向分支 ${targetBranch.value}` : '已取消代码库绑定');
  } catch (e: any) {
    app.notify(e?.message || '更新基准分支失败', 'danger');
  }
}

async function loadDoc() {
  if (!reqId.value) return;
  loaded.value = false;
  try {
    const [reqDetail, ensured, repoRes] = await Promise.all([
      devhubApi.getReq(reqId.value),
      devhubApi.ensureReqSpec(reqId.value),
      devhubApi.listRepos().catch(() => ({ items: [] })),
    ]);
    repos.value = repoRes.items || [];
    targetRepoId.value = reqDetail.target_repo_id || '';
    targetBranch.value = reqDetail.target_branch || '';
    if (targetRepoId.value) await loadRefs(targetRepoId.value);

    artifactId.value = ensured.id;
    const detail = await devhubApi.getArtifact(ensured.id);
    const rawBlock = (detail.blocks || []).find((b) => b.anchor === 'raw_prd');
    prdText.value = rawBlock?.content_md || '';
    blockRev.value = rawBlock?.rev || 0;
    dirty.value = false;
    loaded.value = true;
  } catch (e: any) {
    app.notify(e?.message || '加载需求文档失败', 'danger');
  }
}

async function saveDoc() {
  if (!artifactId.value) return;
  saving.value = true;
  try {
    await devhubApi.applyBlocks(artifactId.value, [
      {
        anchor: 'raw_prd',
        content_md: prdText.value,
        origin: 'human',
        expect_rev: blockRev.value,
      },
    ]);
    blockRev.value += 1;
    dirty.value = false;
    app.notify('需求文档已保存');
  } catch (e: any) {
    app.notify(e?.message || '保存失败', 'danger');
  } finally {
    saving.value = false;
  }
}

async function runMethodBAudit() {
  if (!reqId.value) return;
  if (dirty.value) await saveDoc();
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
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
    e.preventDefault();
    saveDoc();
  }
}

watch(reqId, loadDoc);
onMounted(() => {
  loadDoc();
  window.addEventListener('keydown', onKeyDown);
});
onUnmounted(() => window.removeEventListener('keydown', onKeyDown));
</script>
