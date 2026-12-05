<template>
  <div v-if="!reqId" class="empty-box">
    <div class="empty-box__num">0</div>
    <p>请先选择一个需求</p>
  </div>

  <div v-else class="triage-shell">
    <div class="group-rail row--between">
      <div class="row">
        <span class="muted" style="font-size: 12px; font-weight: 600">产物与评审</span>
        <span class="mono muted" style="font-size: 11px">{{ artifacts.length }} 份产物</span>
      </div>
      <div class="row">
        <button type="button" class="btn btn--sm" @click="ensureReqSpec">初始化 req_spec</button>
        <button type="button" class="btn btn--primary btn--sm" @click="createOpen = true">+ 新建产物</button>
      </div>
    </div>

    <div class="triage-panes">
      <aside class="triage-master">
        <div class="master-list">
          <div v-if="!artifacts.length" class="empty-box">暂无产物，点击右上角创建或初始化 req_spec。</div>
          <div
            v-for="a in artifacts"
            :key="a.id"
            class="queue-item"
            :class="{ 'is-selected': selected?.id === a.id }"
            @click="openArtifact(a)"
          >
            <div class="queue-item__top">
              <span class="tag mono">{{ a.kind }}</span>
              <span class="mono muted" style="font-size: 11px">rev {{ a.rev }}</span>
            </div>
            <div class="queue-item__title">{{ a.title }}</div>
            <div class="queue-item__meta">
              <span class="tag">{{ a.status }}</span>
              <span class="tag">{{ a.owner_role || 'pm' }}</span>
              <span class="mono muted" style="font-size: 11px">{{ a.version }}</span>
            </div>
          </div>
        </div>
      </aside>

      <section class="triage-detail">
        <div v-if="!selected" class="empty-box">
          <div class="empty-box__num">0</div>
          <p>选择左侧产物查看结构化块、评审记录或导出离线快照</p>
        </div>

        <div v-else class="detail-container">
          <div class="row row--between row--wrap" style="border-bottom: 1px solid var(--rule); padding-bottom: 12px">
            <div>
              <div class="row" style="gap: 6px; margin-bottom: 4px">
                <span class="tag mono">{{ selected.kind }}</span>
                <span class="tag">{{ selected.status }}</span>
                <span class="mono muted" style="font-size: 11px">rev {{ selected.rev }}</span>
              </div>
              <h2 style="margin: 0; font-size: 20px; font-weight: 600">{{ selected.title }}</h2>
            </div>
            <div class="row">
              <button type="button" class="btn btn--sm" @click="exportMd">导出 Markdown</button>
              <button type="button" class="btn btn--sm" @click="exportHtml">导出离线 HTML</button>
              <button type="button" class="btn btn--primary btn--sm" @click="reviewOpen = true">提交评审</button>
            </div>
          </div>

          <div v-if="staleDeps.length" class="alert alert--warn">
            <strong>检测到 {{ staleDeps.length }} 个上游依赖陈旧（上游产物已升版）</strong>
            <div v-for="(s, i) in staleDeps" :key="i" class="mono" style="font-size: 12px; margin-top: 4px">
              {{ JSON.stringify(s) }}
            </div>
          </div>

          <!-- Blocks -->
          <div style="display: flex; flex-direction: column; gap: 12px">
            <div class="row row--between">
              <span class="section-label" style="margin: 0">文档块 ({{ blocks.length }})</span>
              <button type="button" class="btn btn--sm" @click="openBlockEditor()">+ 新增 / 编辑块</button>
            </div>
            <div v-if="!blocks.length" class="card card--muted muted">尚无内容块，点击右上角新增。</div>
            <div v-for="b in blocks" :key="b.id" class="card">
              <div class="row row--between" style="margin-bottom: 8px">
                <div class="row">
                  <span class="mono" style="font-weight: 600; font-size: 12px">#{{ b.anchor }}</span>
                  <span class="tag" :class="b.origin === 'ai' ? 'tag--ai' : ''">{{ b.origin }}</span>
                  <span class="mono muted" style="font-size: 11px">rev {{ b.rev }}</span>
                </div>
                <button type="button" class="btn btn--ghost btn--sm" @click="openBlockEditor(b)">编辑</button>
              </div>
              <pre class="code-box">{{ b.content_md }}</pre>
            </div>
          </div>

          <!-- Reviews -->
          <div>
            <span class="section-label">评审记录 ({{ reviews.length }})</span>
            <div v-if="!reviews.length" class="card card--muted muted" style="font-size: 13px">暂无评审记录。</div>
            <div v-else style="display: flex; flex-direction: column; gap: 8px">
              <div v-for="rv in reviews" :key="rv.id" class="card card--muted" style="padding: 12px">
                <div class="row row--between" style="margin-bottom: 4px">
                  <span class="tag" :class="rv.verdict === 'approve' ? 'tag--applied' : 'tag--sev-blocking'">
                    {{ rv.verdict }}
                  </span>
                  <span class="mono muted" style="font-size: 11px">{{ (rv.created_at || '').slice(0, 19) }}</span>
                </div>
                <div style="font-size: 13px">{{ rv.summary }}</div>
              </div>
            </div>
          </div>
        </div>
      </section>
    </div>

    <!-- Create Artifact Modal -->
    <div v-if="createOpen" class="modal-backdrop" @click.self="createOpen = false">
      <div class="modal-box">
        <div class="modal-head">
          <h3>新建产物</h3>
          <button type="button" class="btn btn--ghost btn--sm" @click="createOpen = false">×</button>
        </div>
        <div class="field">
          <label>产物类型 (kind)</label>
          <select v-model="newArt.kind" class="select">
            <option value="req_spec">req_spec（需求规格基线）</option>
            <option value="api_contract">api_contract（接口契约）</option>
            <option value="data_contract">data_contract（数据模型契约）</option>
            <option value="ui_contract">ui_contract（交互与 UI 契约）</option>
            <option value="test_plan">test_plan（测试方案）</option>
          </select>
        </div>
        <div class="field">
          <label>产物标题</label>
          <input v-model="newArt.title" class="input" placeholder="如：订单结算 API 契约" />
        </div>
        <div class="row" style="justify-content: flex-end">
          <button type="button" class="btn" @click="createOpen = false">取消</button>
          <button type="button" class="btn btn--primary" @click="createArtifact">创建</button>
        </div>
      </div>
    </div>

    <!-- Block Editor Modal -->
    <div v-if="blockModalOpen" class="modal-backdrop" @click.self="blockModalOpen = false">
      <div class="modal-box modal-box--wide">
        <div class="modal-head">
          <h3>编辑产物块（乐观锁 rev {{ blockForm.expect_rev }}）</h3>
          <button type="button" class="btn btn--ghost btn--sm" @click="blockModalOpen = false">×</button>
        </div>
        <div class="field">
          <label>块锚点 (anchor)</label>
          <input v-model="blockForm.anchor" class="input mono" placeholder="如 overview / ac.1 / api.create_order" />
        </div>
        <div class="field">
          <label>Markdown 内容</label>
          <textarea v-model="blockForm.content_md" class="textarea mono" rows="10" />
        </div>
        <div class="row" style="justify-content: flex-end">
          <button type="button" class="btn" @click="blockModalOpen = false">取消</button>
          <button type="button" class="btn btn--primary" @click="saveBlock">保存块</button>
        </div>
      </div>
    </div>

    <!-- Submit Review Modal -->
    <div v-if="reviewOpen" class="modal-backdrop" @click.self="reviewOpen = false">
      <div class="modal-box">
        <div class="modal-head">
          <h3>提交产物评审</h3>
          <button type="button" class="btn btn--ghost btn--sm" @click="reviewOpen = false">×</button>
        </div>
        <div class="field">
          <label>评审结论</label>
          <select v-model="reviewForm.verdict" class="select">
            <option value="approve">approve（通过）</option>
            <option value="request_changes">request_changes（需修改）</option>
            <option value="reject">reject（驳回）</option>
          </select>
        </div>
        <div class="field">
          <label>评审意见摘要</label>
          <textarea v-model="reviewForm.summary" class="textarea" rows="4" placeholder="说明通过理由或修改要求…" />
        </div>
        <div class="row" style="justify-content: flex-end">
          <button type="button" class="btn" @click="reviewOpen = false">取消</button>
          <button type="button" class="btn btn--primary" @click="submitReview">提交评审</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { devhubApi, type ArtifactItem, type BlockItem } from '@/api/devhub';
import { appStore } from '@/stores/app';

const reqId = computed(() => appStore.activeReqId);
const artifacts = ref<ArtifactItem[]>([]);
const selected = ref<ArtifactItem | null>(null);
const blocks = ref<BlockItem[]>([]);
const reviews = ref<any[]>([]);
const staleDeps = ref<any[]>([]);

const createOpen = ref(false);
const newArt = reactive({ kind: 'api_contract', title: '' });

const blockModalOpen = ref(false);
const blockForm = reactive({ anchor: '', content_md: '', expect_rev: 0 });

const reviewOpen = ref(false);
const reviewForm = reactive({ verdict: 'approve' as 'approve' | 'request_changes' | 'reject', summary: '' });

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
    appStore.notify('已就绪 req_spec 基线产物');
    await loadArtifacts(res.id);
  } catch (e: any) {
    appStore.notify(e?.message || '初始化失败', 'danger');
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
    appStore.notify('已创建产物');
    await loadArtifacts(created.id);
  } catch (e: any) {
    appStore.notify(e?.message || '创建失败', 'danger');
  }
}

function openBlockEditor(b?: BlockItem) {
  blockForm.anchor = b?.anchor || '';
  blockForm.content_md = b?.content_md || '';
  blockForm.expect_rev = b?.rev || 0;
  blockModalOpen.value = true;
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
    appStore.notify('已保存产物块');
    await loadArtifacts(selected.value.id);
  } catch (e: any) {
    appStore.notify(e?.message || '保存失败', 'danger');
  }
}

async function submitReview() {
  if (!selected.value || !reviewForm.summary.trim()) return;
  try {
    await devhubApi.submitReview(selected.value.id, {
      verdict: reviewForm.verdict,
      summary: reviewForm.summary.trim(),
    });
    reviewOpen.value = false;
    reviewForm.summary = '';
    appStore.notify('已提交评审');
    await openArtifact(selected.value);
  } catch (e: any) {
    appStore.notify(e?.message || '评审提交失败', 'danger');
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
