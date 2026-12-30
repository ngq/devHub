<template>
  <div class="flow-page">
    <header class="flow-heading">
      <div>
        <h2>代码漂移与验收覆盖</h2>
        <p>对比仓库基线与当前提交，核对每条验收标准（AC）的测试证据。</p>
      </div>
      <button type="button" class="dh-btn dh-btn--primary" :disabled="probing || loading" @click="runDrift">
        <RefreshCw :size="15" :class="{ 'animate-spin': probing }" />{{ probing ? '正在探测…' : '执行漂移探针' }}
      </button>
    </header>
    <p v-if="loading" class="flow-note" role="status">正在读取漂移记录与验收覆盖…</p>
    <template v-else>
      <section class="dh-card">
        <h3>仓库漂移 · {{ drifts.length }}</h3>
        <div v-if="driftError" role="alert" class="flow-row dh-alert dh-alert--danger">
          无法读取漂移记录<button class="dh-btn" @click="load">重试</button>
        </div>
        <p v-else-if="!drifts.length" class="flow-note">暂无漂移记录。请确认需求已绑定仓库，再执行漂移探针。</p>
        <article v-for="d in drifts" :key="d.code_drift_id || d.repo_id" class="flow-row">
          <div>
            <div class="flow-actions">
              <strong>{{ d.repo_name }}</strong>
              <span class="dh-tag" :class="d.drift_status === 'clean' ? 'dh-tag--applied' : 'dh-tag--blocking'">
                {{ d.drift_status === 'clean' ? '未发现漂移' : d.drift_status }}
              </span>
              <span v-if="d.severity" class="dh-tag">严重度 · {{ d.severity }}</span>
            </div>
            <p class="flow-note">基线 <code :title="d.baseline_commit">{{ d.baseline_commit?.slice(0, 8) || '—' }}</code> → 当前 <code :title="d.current_head">{{ d.current_head?.slice(0, 8) || '—' }}</code></p>
          </div>
          <button v-if="d.code_drift_id && d.drift_status !== 'clean'" class="dh-btn" @click="waiver = d">登记文件豁免</button>
        </article>
      </section>

      <section class="dh-card">
        <div class="flow-heading">
          <h3>AC 验收覆盖 · {{ acCoverage.length }}</h3>
          <RouterLink class="dh-btn dh-btn--sm" :to="`/reqs/${reqId}/workitems`">前往工位绑定 AC</RouterLink>
        </div>
        <div v-if="coverageError" role="alert" class="flow-row dh-alert dh-alert--danger">
          无法读取验收覆盖<button class="dh-btn" @click="load">重试</button>
        </div>
        <p v-else-if="!acCoverage.length" class="flow-note">暂无验收覆盖记录。可在工位绑定 AC 或运行 <code>devhub test</code>。</p>
        <article v-for="(c, i) in acCoverage" :key="c.ac_id || c.code || i" class="flow-row">
          <code>{{ c.ac_id || c.code || JSON.stringify(c) }}</code>
          <div class="flow-actions">
            <span v-if="c.case_count != null" class="mono">用例 {{ c.case_count }}</span>
            <span v-if="c.status" class="dh-tag">{{ c.status }}</span>
          </div>
        </article>
      </section>
    </template>
    <UiDialog :open="!!waiver" title="确认登记文件级豁免" @update:open="waiver = undefined">
      <div v-if="waiver" class="dh-alert dh-alert--warn wrap-anywhere">
        <strong>{{ waiver.repo_name }} · {{ waiver.drift_status }}</strong>
        <p class="mono">{{ waiver.baseline_commit || '—' }} → {{ waiver.current_head || '—' }}</p>
        <p>将以「人工核对确认无影响」登记豁免。请先核对两次提交之间的文件变化。</p>
      </div>
      <div class="flow-actions justify-end">
        <button class="dh-btn" @click="waiver = undefined">取消</button>
        <button class="dh-btn dh-btn--primary" :disabled="waiving" @click="waive">{{ waiving ? '登记中…' : '确认无影响并登记' }}</button>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { RefreshCw } from 'lucide-vue-next';
import { devhubApi, type DriftStatus } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const route = useRoute();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));
const drifts = ref<DriftStatus[]>([]);
const acCoverage = ref<any[]>([]);
const probing = ref(false);
const loading = ref(false);
const driftError = ref(false);
const coverageError = ref(false);
const waiver = ref<DriftStatus>();
const waiving = ref(false);

async function load() {
  const id = reqId.value;
  if (!id) return;
  loading.value = true;
  const [dRes, cRes] = await Promise.all([
    devhubApi.getDriftStatus(id).catch(() => null),
    devhubApi.getACCoverage(id).catch(() => null),
  ]);
  if (id !== reqId.value) return;
  driftError.value = !dRes;
  coverageError.value = !cRes;
  drifts.value = dRes?.items || [];
  acCoverage.value = cRes?.ac_coverage || [];
  loading.value = false;
}

async function runDrift() {
  if (!reqId.value || probing.value) return;
  probing.value = true;
  try {
    await devhubApi.runDriftCheck(reqId.value);
    app.notify('漂移探针执行完成');
    await load();
  } catch (e: any) {
    app.notify(e?.message || '探测失败', 'danger');
  } finally {
    probing.value = false;
  }
}

async function waive() {
  if (!waiver.value?.code_drift_id || waiving.value) return;
  waiving.value = true;
  try {
    await devhubApi.waiveFileDrift(waiver.value.code_drift_id, '人工核对确认无影响');
    waiver.value = undefined;
    app.notify('已登记文件级豁免');
    await load();
  } catch (e: any) {
    app.notify(e?.message || '豁免失败', 'danger');
  } finally {
    waiving.value = false;
  }
}

watch(reqId, () => { waiver.value = undefined; void load(); }, { immediate: true });
</script>

<style scoped src="./flow.css"></style>
