<template>
  <div class="flex-1 min-h-0 flex flex-col overflow-hidden" style="height: calc(100dvh - 134px)">
    <!-- Toolbar -->
    <div
      class="shrink-0 px-4 py-1.5 flex items-center justify-between gap-2"
      style="background: var(--surface-1); border-bottom: 1px solid var(--rule)"
    >
      <div class="flex items-center gap-2">
        <span class="text-[12px] font-semibold">规格与技术契约评审</span>
        <span class="mono text-[11px]" style="color: var(--ink-3)">{{ artifacts.length }} 份产物</span>
      </div>
      <div class="flex items-center gap-1.5">
        <button type="button" class="dh-btn dh-btn--sm" @click="ensureReqSpec">初始化 req_spec</button>
        <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="createOpen = true">
          <Plus :size="13" />
          <span>新建产物</span>
        </button>
      </div>
    </div>

    <!-- 3-Pane Review Layout: Left (List + TOC) | Center (Rendered Markdown Blocks) | Right (Review Panel) -->
    <div class="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-[260px_minmax(0,1fr)_310px] overflow-hidden">
      <!-- Left: Artifact Switcher + Block TOC -->
      <aside
        class="flex flex-col min-h-0 overflow-y-auto"
        style="background: var(--surface-1); border-right: 1px solid var(--rule)"
      >
        <div class="p-2.5 text-[11px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
          产物列表
        </div>
        <div v-if="!artifacts.length" class="px-3 py-6 text-[12px]" style="color: var(--ink-3)">
          暂无产物，点击右上角创建。
        </div>
        <div
          v-for="a in artifacts"
          :key="a.id"
          class="px-3 py-2.5 cursor-pointer border-b transition-colors"
          style="border-color: var(--rule)"
          :style="selected?.id === a.id ? 'background: var(--surface-0); box-shadow: inset 3px 0 0 var(--accent)' : ''"
          @click="openArtifact(a)"
        >
          <div class="flex items-center justify-between gap-1 mb-0.5">
            <span class="dh-tag mono">{{ a.kind }}</span>
            <span class="mono text-[10px]" style="color: var(--ink-4)">rev {{ a.rev }}</span>
          </div>
          <div class="text-[13px] font-medium truncate">{{ a.title }}</div>
          <div class="flex items-center gap-1 mt-1">
            <span class="dh-tag">{{ a.status }}</span>
            <span class="mono text-[10px]" style="color: var(--ink-3)">{{ a.version }}</span>
          </div>
        </div>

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
              class="text-[12px] mono px-2 py-1 rounded hover:bg-[var(--surface-2)] truncate"
              style="color: var(--ink-2)"
            >
              #{{ b.anchor }}
            </a>
          </div>
        </div>
      </aside>

      <!-- Center: Rendered Markdown Document Blocks -->
      <section class="overflow-y-auto px-7 py-6" style="background: var(--surface-0)">
        <div v-if="!selected" class="text-center py-20" style="color: var(--ink-3)">
          <div class="mono text-[28px] font-semibold mb-1" style="color: var(--ink-4)">0</div>
          <p class="m-0">选择左侧产物开始阅读与块级评审</p>
        </div>

        <div v-else class="max-w-[820px] mx-auto flex flex-col gap-4 pb-10">
          <div class="flex items-start justify-between flex-wrap gap-2 pb-3" style="border-bottom: 1px solid var(--rule)">
            <div>
              <div class="flex items-center gap-1.5 mb-1">
                <span class="dh-tag mono">{{ selected.kind }}</span>
                <span class="dh-tag" :class="selected.status === 'frozen' ? 'dh-tag--applied' : ''">
                  <Lock v-if="selected.status === 'frozen'" :size="11" />
                  <span>{{ selected.status }}</span>
                </span>
                <span class="mono text-[11px]" style="color: var(--ink-4)">rev {{ selected.rev }}</span>
              </div>
              <h2 class="m-0 text-[20px] font-semibold">{{ selected.title }}</h2>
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

          <div v-if="staleDeps.length" class="dh-alert dh-alert--warn">
            <strong>检测到 {{ staleDeps.length }} 个上游依赖陈旧（上游基线已升版）</strong>
            <div v-for="(s, i) in staleDeps" :key="i" class="mono text-[12px] mt-1">
              {{ JSON.stringify(s) }}
            </div>
          </div>

          <div v-if="!blocks.length" class="dh-card dh-card--muted text-[13px]" style="color: var(--ink-3)">
            尚无内容块，点击右上角「+ 新增块」或通过 AI `block_apply` 写入。
          </div>

          <article
            v-for="b in blocks"
            :id="`block-${b.anchor}`"
            :key="b.id"
            class="dh-card flex flex-col gap-2.5"
          >
            <div class="flex items-center justify-between pb-2" style="border-bottom: 1px solid var(--rule)">
              <div class="flex items-center gap-1.5">
                <span class="mono text-[12px] font-semibold" style="color: var(--accent)">#{{ b.anchor }}</span>
                <span class="dh-tag" :class="b.origin === 'ai' ? 'dh-tag--accent' : b.origin === 'confirmed' ? 'dh-tag--applied' : ''">
                  {{ b.origin }}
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
            <MarkdownView :content="b.content_md" />
          </article>
        </div>
      </section>

      <!-- Right: Block Review & Comments Sidebar -->
      <aside
        class="flex flex-col min-h-0 overflow-y-auto p-4 gap-4"
        style="background: var(--surface-1); border-left: 1px solid var(--rule)"
      >
        <div>
          <div class="text-[11px] font-semibold uppercase tracking-wide mb-2" style="color: var(--ink-3)">
            提交评审结论
          </div>
          <div class="dh-card p-3 flex flex-col gap-2.5">
            <select v-model="reviewForm.verdict" class="dh-select h-8 py-0 text-[12px]">
              <option value="approve">approve（评审通过）</option>
              <option value="request_changes">request_changes（需修改）</option>
              <option value="reject">reject（驳回）</option>
            </select>
            <input
              v-model="reviewForm.anchor"
              class="dh-input mono h-8 text-[12px]"
              placeholder="关联块锚点（选填，如 #api.order）"
            />
            <textarea
              v-model="reviewForm.summary"
              class="dh-textarea text-[12.5px]"
              rows="3"
              placeholder="填写评审摘要或修改建议…"
            />
            <button
              type="button"
              class="dh-btn dh-btn--primary dh-btn--sm w-full"
              :disabled="!selected || !reviewForm.summary.trim()"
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
          <div v-if="!reviews.length" class="text-[12px]" style="color: var(--ink-3)">暂无评审记录。</div>
          <div v-for="rv in reviews" :key="rv.id" class="dh-card p-3 flex flex-col gap-1">
            <div class="flex items-center justify-between">
              <span class="dh-tag" :class="rv.verdict === 'approve' ? 'dh-tag--applied' : 'dh-tag--blocking'">
                {{ rv.verdict }}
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
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">产物类型</label>
          <select v-model="newArt.kind" class="dh-select">
            <option value="req_spec">req_spec（需求规格基线）</option>
            <option value="api_contract">api_contract（接口契约）</option>
            <option value="data_contract">data_contract（数据模型契约）</option>
            <option value="ui_contract">ui_contract（交互与 UI 契约）</option>
            <option value="test_plan">test_plan（测试方案）</option>
          </select>
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">产物标题</label>
          <input v-model="newArt.title" class="dh-input" placeholder="如：订单结算 API 契约" />
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="createOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" @click="createArtifact">创建</button>
        </div>
      </div>
    </UiDialog>

    <!-- Full-Screen Block Editor Overlay -->
    <Teleport to="body">
      <div
        v-if="blockModalOpen"
        class="fixed inset-0 z-[80] w-screen h-dvh flex flex-col"
        style="background: var(--surface-0)"
      >
        <div
          class="shrink-0 px-5 py-2.5 flex items-center justify-between gap-3"
          style="background: var(--surface-1); border-bottom: 1px solid var(--rule)"
        >
          <div class="flex items-center gap-2.5">
            <span class="font-semibold text-[14px]">编辑产物块</span>
            <span class="mono text-[12px]" style="color: var(--ink-3)">乐观锁 rev {{ blockForm.expect_rev }}</span>
            <input
              v-model="blockForm.anchor"
              class="dh-input mono h-7 py-0 px-2 text-[12px] w-[220px]"
              placeholder="块锚点，如 overview / ac.1"
            />
          </div>
          <div class="flex items-center gap-2">
            <button type="button" class="dh-btn dh-btn--sm" @click="blockModalOpen = false">取消</button>
            <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="saveBlock">保存块</button>
          </div>
        </div>
        <div class="flex-1 min-h-0 flex flex-col overflow-hidden">
          <SmartDocEditor
            v-model="blockForm.content_md"
            :centered="true"
            :allow-fullscreen="false"
            :min-height="500"
          />
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { Download, FileCode2, Lock, MessageSquarePlus, Pencil, Plus } from 'lucide-vue-next';
import { devhubApi, type ArtifactItem, type BlockItem } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import MarkdownView from '@/components/ui/MarkdownView.vue';
import SmartDocEditor from '@/components/ui/SmartDocEditor.vue';
import UiDialog from '@/components/ui/UiDialog.vue';

const route = useRoute();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));

const artifacts = ref<ArtifactItem[]>([]);
const selected = ref<ArtifactItem | null>(null);
const blocks = ref<BlockItem[]>([]);
const reviews = ref<any[]>([]);
const staleDeps = ref<any[]>([]);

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
  const res = await devhubApi.listArtifacts(reqId.value);
  artifacts.value = res.items || [];
  const target = artifacts.value.find((a) => a.id === (keepId || selected.value?.id)) || artifacts.value[0];
  if (target) await openArtifact(target);
  else {
    selected.value = null;
    blocks.value = [];
  }
}

async function openArtifact(a: ArtifactItem) {
  selected.value = a;
  const [detail, revRes, depRes] = await Promise.all([
    devhubApi.getArtifact(a.id),
    devhubApi.listReviews(a.id).catch(() => ({ reviews: [], comments: [] })),
    devhubApi.listDeps(a.id).catch(() => ({ dependencies: [], stale: [] })),
  ]);
  selected.value = detail.artifact;
  blocks.value = detail.blocks || [];
  reviews.value = revRes.reviews || [];
  staleDeps.value = depRes.stale || [];
}

async function ensureReqSpec() {
  if (!reqId.value) return;
  try {
    const res = await devhubApi.ensureReqSpec(reqId.value);
    app.notify('已就绪 req_spec 基线产物');
    await loadArtifacts(res.id);
  } catch (e: any) {
    app.notify(e?.message || '初始化失败', 'danger');
  }
}

async function createArtifact() {
  if (!reqId.value || !newArt.title.trim()) return;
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
}

async function saveBlock() {
  if (!selected.value || !blockForm.anchor.trim()) return;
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
  }
}

async function submitReview() {
  if (!selected.value || !reviewForm.summary.trim()) return;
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

watch(reqId, () => loadArtifacts());
onMounted(loadArtifacts);
</script>
