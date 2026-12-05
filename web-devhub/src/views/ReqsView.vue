<template>
  <div class="page-wrap">
    <div class="page-head">
      <div>
        <h1>需求总览与 8 阶段门禁</h1>
        <p class="muted" style="margin: 4px 0 0; font-size: 13px">
          中大型复杂需求从澄清到验收的全链路门禁驱动；阶段只能由人通过机器门禁推进。
        </p>
      </div>
      <button type="button" class="btn btn--primary" @click="createOpen = true">+ 新建需求</button>
    </div>

    <!-- Active Req 8-Stage Pipeline Stepper & Gate Inspector -->
    <div v-if="activeReq" class="card" style="margin-bottom: 20px">
      <div class="row row--between row--wrap" style="margin-bottom: 14px">
        <div>
          <span class="mono" style="font-size: 12px; font-weight: 600">{{ activeReq.key }}</span>
          <span style="margin: 0 8px; font-size: 16px; font-weight: 600">{{ activeReq.title }}</span>
          <span class="tag mono">{{ activeReq.version || 'v0.1' }}</span>
        </div>
        <div class="row">
          <button type="button" class="btn btn--sm" :disabled="checkingGate" @click="runGateCheck">
            {{ checkingGate ? '检查中…' : '检查下一阶段门禁' }}
          </button>
          <button
            v-if="nextStage"
            type="button"
            class="btn btn--primary btn--sm"
            :disabled="advancing"
            @click="advanceToNext"
          >
            {{ advancing ? '推进中…' : `推进至 ${nextStage.label}` }}
          </button>
        </div>
      </div>

      <div class="stage-stepper">
        <div
          v-for="(s, idx) in STAGES"
          :key="s.key"
          class="stage-step"
          :class="{
            'is-done': idx < currentStageIndex,
            'is-current': idx === currentStageIndex,
          }"
        >
          <span class="stage-step__dot" />
          <span class="stage-step__label">{{ s.label }}</span>
        </div>
      </div>

      <div v-if="gateResult" style="margin-top: 14px">
        <div class="alert" :class="gateResult.verdict === 'pass' ? 'alert--ok' : 'alert--danger'">
          <strong>门禁判定（{{ gateResult.stage }}）：{{ gateResult.verdict === 'pass' ? '通过 ✓' : '未通过 ✗' }}</strong>
          <ul v-if="gateResult.missing?.length" style="margin: 6px 0 0; padding-left: 18px">
            <li v-for="(m, i) in gateResult.missing" :key="i">
              <span class="mono">[{{ m.code }}]</span> {{ m.detail }}
            </li>
          </ul>
          <ul v-if="gateResult.warnings?.length" style="margin: 6px 0 0; padding-left: 18px; opacity: 0.85">
            <li v-for="(w, i) in gateResult.warnings" :key="i">
              <span class="mono">[WARN {{ w.code }}]</span> {{ w.detail }}
            </li>
          </ul>
        </div>
      </div>
    </div>

    <!-- All Requirements Table -->
    <div class="card" style="padding: 0; overflow: hidden">
      <table class="grid-table">
        <thead>
          <tr>
            <th style="width: 110px">编号</th>
            <th>需求标题</th>
            <th style="width: 130px">当前阶段</th>
            <th style="width: 90px">版本</th>
            <th style="width: 100px">未澄清残余</th>
            <th style="width: 240px">快捷进入</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="!appStore.reqs.length">
            <td colspan="6" class="empty-box">暂无需求，点击右上角「+ 新建需求」开始。</td>
          </tr>
          <tr
            v-for="r in appStore.reqs"
            :key="r.id"
            :style="r.id === appStore.activeReqId ? 'background: var(--surface-1)' : ''"
          >
            <td class="mono" style="font-weight: 600">{{ r.key }}</td>
            <td>{{ r.title }}</td>
            <td><span class="tag">{{ stageLabel(r.current_stage) }}</span></td>
            <td class="mono">{{ r.version || 'v0.1' }}</td>
            <td class="mono">{{ r.residual_count }}</td>
            <td>
              <div class="row" style="gap: 6px">
                <button type="button" class="btn btn--sm" @click="enter(r.id, '/clarify')">澄清</button>
                <button type="button" class="btn btn--sm" @click="enter(r.id, '/artifacts')">产物</button>
                <button type="button" class="btn btn--sm" @click="enter(r.id, '/plan')">计划</button>
                <button type="button" class="btn btn--sm" @click="enter(r.id, '/workitems')">工位</button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Create Requirement Modal -->
    <div v-if="createOpen" class="modal-backdrop" @click.self="createOpen = false">
      <div class="modal-box">
        <div class="modal-head">
          <h3>新建中大型需求</h3>
          <button type="button" class="btn btn--ghost btn--sm" @click="createOpen = false">×</button>
        </div>
        <div class="field">
          <label>所属工作区</label>
          <select v-model="newReq.workspace_id" class="select">
            <option v-for="w in appStore.workspaces" :key="w.id" :value="w.id">{{ w.name }}</option>
          </select>
          <span v-if="!appStore.workspaces.length" class="muted" style="font-size: 12px">
            还没有工作区，请先前往 <router-link to="/workspace" style="text-decoration: underline">仓库与漂移</router-link> 创建工作区。
          </span>
        </div>
        <div class="field">
          <label>需求编号 (key)</label>
          <input v-model="newReq.key" class="input mono" placeholder="如 REQ-001" />
        </div>
        <div class="field">
          <label>需求标题</label>
          <input v-model="newReq.title" class="input" placeholder="如：多租户订单结算与对账重构" />
        </div>
        <div class="row" style="justify-content: flex-end">
          <button type="button" class="btn" @click="createOpen = false">取消</button>
          <button type="button" class="btn btn--primary" :disabled="creating" @click="handleCreate">
            {{ creating ? '创建中…' : '创建需求' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { devhubApi, STAGES, type GateResult } from '@/api/devhub';
import { appStore } from '@/stores/app';

const router = useRouter();
const activeReq = computed(() => appStore.activeReq);
const currentStageIndex = computed(() =>
  STAGES.findIndex((s) => s.key === (activeReq.value?.current_stage || 's1_clarify')),
);
const nextStage = computed(() => STAGES[currentStageIndex.value + 1]);

const gateResult = ref<GateResult | null>(null);
const checkingGate = ref(false);
const advancing = ref(false);

const createOpen = ref(false);
const creating = ref(false);
const newReq = reactive({
  workspace_id: appStore.activeWorkspaceId || '',
  key: '',
  title: '',
});

watch(
  () => appStore.workspaces,
  (list) => {
    if (!newReq.workspace_id && list.length) newReq.workspace_id = list[0].id;
  },
  { immediate: true },
);

watch(
  () => appStore.activeReqId,
  () => {
    gateResult.value = null;
  },
);

function stageLabel(key: string) {
  return STAGES.find((s) => s.key === key)?.label || key;
}

function enter(id: string, path: string) {
  appStore.setActiveReq(id);
  router.push(path);
}

async function runGateCheck() {
  if (!activeReq.value) return;
  checkingGate.value = true;
  try {
    const target = nextStage.value?.key || activeReq.value.current_stage;
    gateResult.value = await devhubApi.checkGate(activeReq.value.id, target);
  } catch (e: any) {
    appStore.notify(e?.message || '门禁检查失败', 'danger');
  } finally {
    checkingGate.value = false;
  }
}

async function advanceToNext() {
  if (!activeReq.value || !nextStage.value) return;
  advancing.value = true;
  try {
    const res = await devhubApi.advanceStage(activeReq.value.id, nextStage.value.key);
    gateResult.value = res;
    if (res.verdict === 'pass') {
      appStore.notify(`已推进至 ${nextStage.value.label}`);
      await appStore.refreshReqs();
    } else {
      appStore.notify('门禁未通过，请先补齐下方缺失项', 'danger');
    }
  } catch (e: any) {
    appStore.notify(e?.message || '推进失败', 'danger');
  } finally {
    advancing.value = false;
  }
}

async function handleCreate() {
  if (!newReq.workspace_id || !newReq.key.trim() || !newReq.title.trim()) {
    appStore.notify('请完整填写工作区、编号和标题', 'danger');
    return;
  }
  creating.value = true;
  try {
    const created = await devhubApi.createReq({
      workspace_id: newReq.workspace_id,
      key: newReq.key.trim(),
      title: newReq.title.trim(),
    });
    createOpen.value = false;
    newReq.key = '';
    newReq.title = '';
    await appStore.refreshReqs();
    appStore.setActiveReq(created.id);
    appStore.notify(`已创建需求 ${created.key}`);
  } catch (e: any) {
    appStore.notify(e?.message || '创建失败', 'danger');
  } finally {
    creating.value = false;
  }
}
</script>

<style scoped>
.stage-stepper {
  display: grid;
  grid-template-columns: repeat(8, 1fr);
  gap: 6px;
}
.stage-step {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 7px 8px;
  border: 1px solid var(--rule);
  border-radius: var(--radius);
  background: var(--surface-1);
  font-size: 12px;
  color: var(--ink-3);
}
.stage-step__dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--dot-muted);
  flex-shrink: 0;
}
.stage-step.is-done {
  color: var(--ink-2);
}
.stage-step.is-done .stage-step__dot {
  background: var(--dot-ok);
}
.stage-step.is-current {
  background: var(--ink);
  border-color: var(--ink);
  color: var(--surface-0);
  font-weight: 600;
}
.stage-step.is-current .stage-step__dot {
  background: var(--surface-0);
}
</style>
