<template>
  <div class="artifact-page">
    <header class="artifact-tools">
      <div class="flow-actions">
        <h2 class="text-[18px] font-semibold">产物评审</h2>
        <span class="flow-note" role="status">{{ loading ? '正在加载…' : artifacts.length + ' 份产物' }}</span>
      </div>
      <div class="flow-actions">
        <button class="dh-btn" :disabled="saving || loading" @click="ensureReqSpec">初始化需求规格</button>
        <button class="dh-btn dh-btn--primary" :disabled="saving" @click="createOpen = true"><Plus :size="14" />新建产物</button>
      </div>
    </header>
    <div v-if="error" role="alert" class="dh-alert dh-alert--danger flow-heading">
      {{ error }}<button class="dh-btn" :disabled="loading" @click="loadArtifacts()">重新加载</button>
    </div>
    <div class="artifact-layout">
      <!-- Left: Artifact Switcher + Block TOC -->
      <aside
        class="artifact-list flex flex-col min-h-0 overflow-y-auto"
        aria-label="产物与内容块目录"
        style="background: var(--surface-1); border-right: 1px solid var(--rule)"
      >
        <div class="p-2.5 text-[11px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
          产物列表
        </div>
        <div v-if="!artifacts.length" class="px-3 py-6 text-[12px]" style="color: var(--ink-3)">
          暂无产物，点击右上角创建。
        </div>
        <button
          v-for="a in artifacts"
          :key="a.id"
          type="button"
          class="artifact-choice"
          :aria-current="selected?.id === a.id"
          :disabled="saving"
          @click="openArtifact(a)"
        >
          <div class="flex items-center justify-between gap-1 mb-0.5">
            <span class="dh-tag mono">{{ a.kind }}</span>
            <span class="mono text-[10px]" style="color: var(--ink-4)">rev {{ a.rev }}</span>
          </div>
          <div class="text-[13px] font-medium truncate">{{ a.title }}</div>
          <div class="flex items-center gap-1 mt-1">
            <span class="dh-tag">{{ a.status }}</span>
            <span class="mono text-[12px]" style="color: var(--ink-3)">{{ a.version }}</span>
          </div>
        </button>

        <!-- Block TOC -->
        <div v-if="blocks.length" class="p-3 mt-2" style="border-top: 1px solid var(--rule)">
          <div class="text-[11px] font-semibold uppercase tracking-wide mb-2" style="color: var(--ink-3)">
            文档块目录 (TOC)
          </div>
          <div class="flex flex-col gap-1">
            <a
              v-for="b in blocks"
              :key="b.id"
              :href="`#block-${b.anchor}`"
              class="block-link mono px-2 rounded hover:bg-[var(--surface-2)] truncate"
              style="color: var(--ink-2)"
            >
              #{{ b.anchor }}
            </a>
          </div>
        </div>
      </aside>

      <!-- Center: Rendered Markdown Document Blocks -->
      <section ref="reader" class="artifact-reader" aria-label="产物内容" :aria-busy="loading">
        <div v-if="artifacts.length" class="narrow-picker">
          <select aria-label="选择产物" class="dh-select" :value="selected?.id" :disabled="saving" @change="chooseArtifact">
            <option v-for="a in artifacts" :key="a.id" :value="a.id">{{ a.title }} · {{ a.version }} · {{ a.kind }}</option>
          </select>
          <button v-if="selected" class="dh-btn" @click="focusReview">评审 · {{ reviews.length }}</button>
          <select v-if="blocks.length" aria-label="跳转到内容块" class="dh-select" @change="jumpBlock">
            <option value="">内容块目录 · {{ blocks.length }}</option>
            <option v-for="b in blocks" :key="b.id" :value="b.anchor">#{{ b.anchor }}</option>
          </select>
        </div>
        <div v-if="recommended.length" role="group" aria-label="视角推荐产物" class="flow-actions artifact-recommendations">
          <span class="flow-note">视角推荐</span>
          <button
            v-for="a in recommended" :key="a.id" type="button" class="dh-btn dh-btn--sm"
            :aria-current="selected?.id === a.id" :disabled="saving || loading || selected?.id === a.id"
            @click="openArtifact(a)"
          >{{ a.kind }} · {{ a.title }} · {{ a.version }}</button>
        </div>
        <p v-if="loading" role="status" class="flow-note">正在读取产物和评审记录…</p>
        <p v-else-if="!selected" class="flow-note text-center py-10">{{ error ? '请重新加载产物。' : '暂无产物。可初始化需求规格，或新建一份技术契约。' }}</p>

        <div v-else class="max-w-[820px] mx-auto flex flex-col gap-4 pb-10">
          <div class="flex items-start justify-between flex-wrap gap-2 pb-3" style="border-bottom: 1px solid var(--rule)">
            <div>
              <div class="flex items-center gap-1.5 mb-1">
                <span class="dh-tag mono">{{ selected.kind }}</span>
                <span class="dh-tag" :class="selected.status === 'frozen' ? 'dh-tag--applied' : ''">
                  <Lock v-if="selected.status === 'frozen'" :size="11" />
                  <span>{{ selected.status }}</span>
                </span>
                <span class="mono text-[12px]" style="color: var(--ink-3)">{{ selected.version }} · r{{ selected.rev }}</span>
              </div>
              <h2 class="m-0 text-[24px] font-semibold">{{ selected.title }}</h2>
            </div>
            <div class="flex items-center gap-1.5">
              <button type="button" class="dh-btn dh-btn--sm" @click="exportMd">
                <Download :size="13" />
                <span>Markdown</span>
              </button>
              <button type="button" class="dh-btn dh-btn--sm" @click="exportHtml">
                <FileCode2 :size="13" />
                <span>离线 HTML</span>
              </button>
              <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="openBlockEditor()">
                <Plus :size="13" />
                <span>新增块</span>
              </button>
            </div>
          </div>

          <div v-if="staleDeps.length" class="dh-alert dh-alert--warn" role="status">
            <strong>{{ staleDeps.length }} 个上游依赖已过期</strong>
            <p>上游基线已升版，请核对关联内容后再提交评审。</p>
            <details><summary>查看依赖记录</summary>
              <pre v-for="(s, i) in staleDeps" :key="i" class="mono text-[12px] mt-1 whitespace-pre-wrap">{{ JSON.stringify(s, null, 2) }}</pre>
            </details>
          </div>

          <div v-if="!blocks.length" class="dh-card dh-card--muted text-[13px]" style="color: var(--ink-3)">
            尚无内容块，点击右上角「+ 新增块」或通过 AI `block_apply` 写入。
          </div>

          <article
            v-for="b in blocks"
            :id="`block-${b.anchor}`"
            :key="b.id"
            class="artifact-block flex flex-col gap-3"
            tabindex="-1"
          >
            <div class="flex items-center justify-between pb-2" style="border-bottom: 1px solid var(--rule)">
              <div class="flex items-center gap-1.5">
                <span class="mono text-[12px] font-semibold" style="color: var(--accent)">#{{ b.anchor }}</span>
                <span class="dh-tag" :class="b.origin === 'ai' ? 'dh-tag--accent' : b.origin === 'confirmed' ? 'dh-tag--applied' : ''">
                  {{ b.origin === 'confirmed' ? '已确认' : b.origin === 'ai' ? 'AI 生成' : b.origin === 'human' ? '人工编辑' : b.origin }}
                </span>
                <span class="mono text-[11px]" style="color: var(--ink-4)">rev {{ b.rev }}</span>
              </div>
              <div class="flex items-center gap-1">
                <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" @click="quoteAnchor(b.anchor)">
                  <MessageSquarePlus :size="13" />
                  <span>批注</span>
                </button>
                <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" @click="openBlockEditor(b)">
                  <Pencil :size="13" />
                  <span>编辑</span>
                </button>
              </div>
            </div>
            <MarkdownView :content="b.content_md" :req-id="reqId" />
          </article>
        </div>
      </section>

      <!-- Right: Block Review & Comments Sidebar -->
      <aside
        v-if="selected && !loading"
        class="artifact-review flex flex-col min-h-0 overflow-y-auto gap-4"
        aria-label="评审结论与历史"
        style="background: var(--surface-1); border-left: 1px solid var(--rule)"
      >
        <div>
          <h3 class="text-[18px] font-semibold">提交评审结论</h3>
          <p class="flow-note mb-3">{{ selected.title }} · {{ selected.version }} · r{{ selected.rev }}</p>
          <div class="flex flex-col gap-2.5">
            <select v-model="reviewForm.verdict" class="dh-select" aria-label="评审结论">
              <option value="approve">评审通过</option>
              <option value="request_changes">需要修改</option>
              <option value="reject">驳回</option>
            </select>
            <input
              v-model="reviewForm.anchor"
              class="dh-input mono"
              aria-label="关联块锚点（选填）"
              placeholder="关联块锚点（选填，如 #api.order）"
            />
            <textarea
              v-model="reviewForm.summary"
              ref="reviewInput"
              aria-label="评审摘要或修改建议"
              class="dh-textarea text-[12.5px]"
              rows="3"
              placeholder="填写评审摘要或修改建议…"
            />
            <button
              type="button"
              class="dh-btn dh-btn--primary dh-btn--sm w-full"
              :disabled="saving || !reviewForm.summary.trim()"
              @click="submitReview"
            >
              提交评审
            </button>
          </div>
        </div>

        <div class="flex flex-col gap-2">
          <div class="text-[11px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
            评审历史 ({{ reviews.length }})
          </div>
          <div v-if="!reviews.length && !error" class="flow-note">暂无评审记录。</div>
          <div v-for="rv in reviews" :key="rv.id" class="review-record flex flex-col gap-1">
            <div class="flex items-center justify-between">
              <span class="dh-tag" :class="rv.verdict === 'approve' ? 'dh-tag--applied' : 'dh-tag--blocking'">
                {{ rv.verdict === 'approve' ? '评审通过' : rv.verdict === 'request_changes' ? '需要修改' : rv.verdict === 'reject' ? '驳回' : rv.verdict }}
              </span>
              <span class="mono text-[10px]" style="color: var(--ink-4)">{{ (rv.created_at || '').slice(0, 16).replace('T', ' ') }}</span>
            </div>
            <p class="m-0 text-[12.5px]">{{ rv.summary }}</p>
          </div>
        </div>
      </aside>
    </div>

    <!-- Create Artifact Dialog -->
    <UiDialog :open="createOpen" title="新建产物" @update:open="createOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="flex flex-col gap-1">
          <label for="art-kind" class="text-[12px] font-medium" style="color: var(--ink-2)">产物类型</label>
<select id="art-kind" v-model="newArt.kind" class="dh-select">
            <option value="req_spec">req_spec（需求规格基线）</option>
            <option value="api_contract">api_contract（接口契约）</option>
            <option value="data_contract">data_contract（数据模型契约）</option>
            <option value="ui_contract">ui_contract（交互与 UI 契约）</option>
            <option value="test_plan">test_plan（测试方案）</option>
          </select>
        </div>
        <div class="flex flex-col gap-1">
          <label for="art-title" class="text-[12px] font-medium" style="color: var(--ink-2)">产物标题</label>
<input id="art-title" v-model="newArt.title" class="dh-input" placeholder="如：订单结算 API 契约" />
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="createOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" :disabled="saving || !newArt.title.trim()" @click="createArtifact">创建</button>
        </div>
      </div>
    </UiDialog>

    <!-- Full-Screen Block Editor Overlay -->
    <DialogRoot v-model:open="blockModalOpen">
      <DialogPortal>
        <DialogContent class="block-editor" :aria-describedby="undefined">
          <div class="artifact-tools">
            <DialogTitle class="font-semibold">编辑产物块 · r{{ blockForm.expect_rev }}</DialogTitle>
            <input v-model="blockForm.anchor" aria-label="块锚点" class="dh-input mono" placeholder="块锚点，如 overview / ac.1" />
            <div class="flow-actions">
              <button class="dh-btn" @click="blockModalOpen = false">取消</button>
              <button class="dh-btn dh-btn--primary" :disabled="saving || !blockForm.anchor.trim()" @click="saveBlock">保存块</button>
            </div>
          </div>
          <div class="flex-1 flex flex-col min-h-[280px]">
            <SmartDocEditor v-model="blockForm.content_md" :req-id="reqId" :centered="true" :allow-fullscreen="false" :min-height="500" />
          </div>
        </DialogContent>
      </DialogPortal>
    </DialogRoot>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { DialogContent, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui';
import { Download, FileCode2, Lock, MessageSquarePlus, Pencil, Plus } from 'lucide-vue-next';
import { devhubApi, type ArtifactItem, type BlockItem } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import { usePerspectiveStore } from '@/stores/perspective';
import MarkdownView from '@/components/ui/MarkdownView.vue';
import SmartDocEditor from '@/components/ui/SmartDocEditor.vue';
import UiDialog from '@/components/ui/UiDialog.vue';

const route = useRoute();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));

const artifacts = ref<ArtifactItem[]>([]);
const perspective = usePerspectiveStore();
const recommended = computed(() => perspective.profile.artifacts.flatMap(kind =>
  artifacts.value.filter(a => a.kind === kind),
));
const selected = ref<ArtifactItem | null>(null);
const blocks = ref<BlockItem[]>([]);
const reviews = ref<any[]>([]);
const staleDeps = ref<any[]>([]);
const reader = ref<HTMLElement>();
const reviewInput = ref<HTMLTextAreaElement>();
const saving = ref(false);
const loading = ref(false);
const error = ref('');
let request = 0;

const createOpen = ref(false);
const newArt = reactive({ kind: 'api_contract', title: '' });

const blockModalOpen = ref(false);
const blockForm = reactive({ anchor: '', content_md: '', expect_rev: 0 });

const reviewForm = reactive({
  verdict: 'approve' as 'approve' | 'request_changes' | 'reject',
  anchor: '',
  summary: '',
});

async function loadArtifacts(keepId?: string) {
  if (!reqId.value) return;
  const token = ++request;
  loading.value = true;
  error.value = '';
  try {
    const res = await devhubApi.listArtifacts(reqId.value);
    if (token !== request) return;
    artifacts.value = res.items || [];
    const target = artifacts.value.find(a => a.id === (keepId || selected.value?.id)) || artifacts.value[0];
    if (target) await openArtifact(target);
    else {
      selected.value = null;
      blocks.value = [];
    }
  } catch (e) {
    if (token === request) error.value = e instanceof Error ? e.message : '无法读取产物列表';
  } finally {
    if (token === request) loading.value = false;
  }
}

async function openArtifact(a: ArtifactItem) {
  const token = ++request;
  loading.value = true;
  error.value = '';
  selected.value = a;
  blocks.value = [];
  try {
    const [detail, revRes, depRes] = await Promise.all([
      devhubApi.getArtifact(a.id),
      devhubApi.listReviews(a.id).catch(() => null),
      devhubApi.listDeps(a.id).catch(() => null),
    ]);
    if (token !== request) return;
    if (!revRes || !depRes) error.value = '部分数据读取失败：' + [!revRes && '评审历史', !depRes && '上游依赖'].filter(Boolean).join('、');
    selected.value = detail.artifact;
    blocks.value = detail.blocks || [];
    reviews.value = revRes?.reviews || [];
    staleDeps.value = depRes?.stale || [];
    reader.value?.scrollTo(0, 0);
  } catch (e) {
    if (token !== request) return;
    selected.value = null;
    error.value = e instanceof Error ? e.message : '无法读取产物';
  } finally {
    if (token === request) loading.value = false;
  }
}

function chooseArtifact(event: Event) {
  const target = artifacts.value.find(a => a.id === (event.target as HTMLSelectElement).value);
  if (target) void openArtifact(target);
}

function jumpBlock(event: Event) {
  const select = event.target as HTMLSelectElement;
  const block = document.getElementById('block-' + select.value);
  block?.focus();
  block?.scrollIntoView({ block: 'start' });
  select.value = '';
}

function focusReview() {
  reviewInput.value?.focus();
}

async function ensureReqSpec() {
  if (!reqId.value) return;
  saving.value = true;
  try {
    const res = await devhubApi.ensureReqSpec(reqId.value);
    app.notify('已就绪 req_spec 基线产物');
    await loadArtifacts(res.id);
  } catch (e: any) {
    app.notify(e?.message || '初始化失败', 'danger');
  } finally {
    saving.value = false;
  }
}

async function createArtifact() {
  if (!reqId.value || !newArt.title.trim()) return;
  saving.value = true;
  try {
    const created = await devhubApi.createArtifact({
      req_id: reqId.value,
      kind: newArt.kind,
      title: newArt.title.trim(),
    });
    createOpen.value = false;
    newArt.title = '';
    app.notify('已创建产物');
    await loadArtifacts(created.id);
  } catch (e: any) {
    app.notify(e?.message || '创建失败', 'danger');
  } finally {
    saving.value = false;
  }
}

function openBlockEditor(b?: BlockItem) {
  blockForm.anchor = b?.anchor || '';
  blockForm.content_md = b?.content_md || '';
  blockForm.expect_rev = b?.rev || 0;
  blockModalOpen.value = true;
}

function quoteAnchor(anchor: string) {
  reviewForm.anchor = anchor;
  focusReview();
}

async function saveBlock() {
  if (!selected.value || !blockForm.anchor.trim()) return;
  saving.value = true;
  try {
    await devhubApi.applyBlocks(selected.value.id, [
      {
        anchor: blockForm.anchor.trim(),
        content_md: blockForm.content_md,
        origin: 'human',
        expect_rev: blockForm.expect_rev,
      },
    ]);
    blockModalOpen.value = false;
    app.notify('已保存产物块');
    await loadArtifacts(selected.value.id);
  } catch (e: any) {
    app.notify(e?.message || '保存失败', 'danger');
  } finally {
    saving.value = false;
  }
}

async function submitReview() {
  if (!selected.value || !reviewForm.summary.trim()) return;
  saving.value = true;
  try {
    await devhubApi.submitReview(selected.value.id, {
      verdict: reviewForm.verdict,
      summary: reviewForm.summary.trim(),
      comments: reviewForm.anchor.trim()
        ? [{ anchor: reviewForm.anchor.trim(), content: reviewForm.summary.trim() }]
        : undefined,
    });
    reviewForm.summary = '';
    reviewForm.anchor = '';
    app.notify('已提交评审结论');
    await openArtifact(selected.value);
  } catch (e: any) {
    app.notify(e?.message || '评审提交失败', 'danger');
  } finally {
    saving.value = false;
  }
}

function downloadFile(name: string, content: string, mime: string) {
  const blob = new Blob([content], { type: mime });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  a.click();
  URL.revokeObjectURL(url);
}

async function exportMd() {
  if (!selected.value) return;
  const res = await devhubApi.exportArtifactMarkdown(selected.value.id);
  downloadFile(`${selected.value.kind}-${selected.value.version}.md`, res.markdown, 'text/markdown');
}

async function exportHtml() {
  if (!selected.value) return;
  const res = await devhubApi.exportArtifactHTML(selected.value.id);
  downloadFile(`${selected.value.kind}-${selected.value.version}.html`, res.html, 'text/html');
}

watch(reqId, () => {
  blockModalOpen.value = false;
  selected.value = null;
  artifacts.value = [];
  blocks.value = [];
  void loadArtifacts();
});
onMounted(loadArtifacts);
</script>

<style scoped src="./flow.css"></style>
<style scoped>
.artifact-page, .block-editor { display: flex; flex-direction: column; height: 100%; min-height: 0; overflow: auto; overflow-wrap: anywhere; background: var(--surface-0); }
.artifact-page { container-type: inline-size; }
.artifact-tools { flex: none; display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px; padding: 8px var(--card-pad); border-bottom: 1px solid var(--rule); }
.artifact-layout { display: grid; grid-template-columns: 216px minmax(0, 1fr) 280px; min-height: 0; flex: 1; }
.artifact-layout > * { min-width: 0; }
.artifact-reader { padding: var(--page-pad); overflow: auto; }
.artifact-recommendations { max-height: min(10rem, 30dvh); overflow-y: auto; margin-bottom: 16px; }
.artifact-recommendations button { height: auto; padding-block: 5px; white-space: normal; overflow-wrap: anywhere; text-align: start; }
.artifact-recommendations button[aria-current=true] { opacity: 1; background: var(--accent-soft); color: var(--accent); border-color: var(--accent); }
.artifact-review { padding: var(--card-pad); }
.artifact-review > *, .artifact-list > * { flex-shrink: 0; }
.artifact-choice { border-bottom: 1px solid var(--rule); text-align: left; padding: min(12px, var(--card-pad)); cursor: pointer; }
.artifact-choice:hover { background: var(--surface-2); }
.artifact-choice[aria-current=true] { background: var(--accent-soft); border-inline-start: 3px solid var(--accent); }
.artifact-layout :is(.flex.items-center, .flex.items-start) { flex-wrap: wrap; }
.artifact-layout .dh-tag { max-width: 100%; white-space: normal; height: auto; min-height: 22px; }
.artifact-block, .review-record { padding-block: min(16px, var(--card-pad)); border-bottom: 1px solid var(--rule); }
.artifact-block:target { border-inline-start: 3px solid var(--accent); padding-left: 12px; }
.artifact-block :deep(.dh-prose) { overflow-x: auto; }
.artifact-block :deep(.dh-prose :is(th,td)) { vertical-align:top; min-width:7rem; }
.artifact-block :deep(.dh-prose td:has(img)) { min-width:clamp(190px,26cqw,320px); }
.artifact-block :deep(.dh-prose td img) { display:block; max-height:420px; object-fit:contain; }
.block-link, .artifact-page summary { min-height: var(--nav-height); line-height: var(--nav-height); cursor: pointer; font-size: 13px; }
.block-editor { position: fixed; inset: 0; z-index: 101; height: 100dvh; padding-bottom: env(safe-area-inset-bottom); }
.block-editor .dh-input { flex: 1 1 200px; }
.narrow-picker { display: none; }
@container (width < 1120px) {
  .artifact-layout { grid-template-columns: minmax(0, 1fr) 272px; }
  .artifact-list { display: none; }
  .narrow-picker { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-bottom: 16px; }
  .narrow-picker select { flex: 1 1 140px; min-width: 0; }
}
@container (width < 880px) {
  .artifact-layout { display: block; flex: none; }
  .artifact-reader, .artifact-review { overflow: visible; padding: var(--card-pad); }
  .artifact-review { border-top: 1px solid var(--rule); }
}
</style>
