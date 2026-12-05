<template>
  <div class="max-w-[1160px] w-full mx-auto px-6 py-6 flex flex-col gap-5">
    <div class="flex items-center justify-between flex-wrap gap-3 pb-3.5" style="border-bottom: 1px solid var(--rule)">
      <div>
        <h2 class="m-0 text-[18px] font-semibold">代码漂移探针与 AC 验收覆盖</h2>
        <p class="mt-1 mb-0 text-[13px]" style="color: var(--ink-3)">
          核查本需求引用的代码符号是否发生漂移，以及每条验收标准（AC）的测试用例覆盖率。
        </p>
      </div>
      <button type="button" class="dh-btn dh-btn--primary" :disabled="probing" @click="runDrift">
        <RefreshCw :size="14" :class="{ 'animate-spin': probing }" />
        <span>{{ probing ? '探测中…' : '立即执行漂移探针' }}</span>
      </button>
    </div>

    <!-- Drift Table -->
    <div class="dh-card flex flex-col gap-3">
      <span class="text-[12px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
        仓库漂移状态 ({{ drifts.length }})
      </span>
      <div v-if="!drifts.length" class="text-[13px]" style="color: var(--ink-3)">
        暂无漂移记录（尚未探测或无接地仓库）。
      </div>
      <div
        v-for="(d, i) in drifts"
        :key="i"
        class="flex items-center justify-between flex-wrap gap-3 p-3 border"
        style="border-color: var(--rule); border-radius: var(--radius)"
      >
        <div class="flex items-center gap-2.5 flex-wrap">
          <span class="font-medium">{{ d.repo_name }}</span>
          <span class="mono text-[12px]" style="color: var(--ink-3)">
            {{ (d.baseline_commit || '').slice(0, 8) }} → {{ (d.current_head || '').slice(0, 8) }}
          </span>
          <span class="dh-tag" :class="d.drift_status === 'clean' ? 'dh-tag--applied' : 'dh-tag--blocking'">
            {{ d.drift_status }}
          </span>
        </div>
        <button
          v-if="d.code_drift_id && d.drift_status !== 'clean'"
          type="button"
          class="dh-btn dh-btn--sm"
          @click="waive(d.code_drift_id)"
        >
          登记文件豁免
        </button>
      </div>
    </div>

    <!-- AC Coverage -->
    <div class="dh-card flex flex-col gap-3">
      <span class="text-[12px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
        AC 验收覆盖矩阵 ({{ acCoverage.length }})
      </span>
      <div v-if="!acCoverage.length" class="text-[13px]" style="color: var(--ink-3)">
        暂无 AC 覆盖数据（在工位绑定 AC 或运行 `devhub test` 后自动统计）。
      </div>
      <div v-else class="grid grid-cols-1 md:grid-cols-2 gap-2.5">
        <div
          v-for="(c, i) in acCoverage"
          :key="i"
          class="p-3 border flex items-center justify-between"
          style="border-color: var(--rule); border-radius: var(--radius)"
        >
          <span class="mono text-[13px] font-medium">{{ c.ac_id || c.code || JSON.stringify(c) }}</span>
          <div class="flex items-center gap-2">
            <span class="mono text-[12px]" style="color: var(--ink-3)">用例：{{ c.case_count ?? 0 }}</span>
            <span class="dh-tag">{{ c.status || 'tracked' }}</span>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { RefreshCw } from 'lucide-vue-next';
import { devhubApi, type DriftStatus } from '@/api/devhub';
import { useAppStore } from '@/stores/app';

const route = useRoute();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));

const drifts = ref<DriftStatus[]>([]);
const acCoverage = ref<any[]>([]);
const probing = ref(false);

async function load() {
  if (!reqId.value) return;
  const [dRes, cRes] = await Promise.all([
    devhubApi.getDriftStatus(reqId.value).catch(() => ({ items: [] })),
    devhubApi.getACCoverage(reqId.value).catch(() => ({ ac_coverage: [], code_reviews: [] })),
  ]);
  drifts.value = dRes.items || [];
  acCoverage.value = cRes.ac_coverage || [];
}

async function runDrift() {
  if (!reqId.value) return;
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

async function waive(driftId: string) {
  try {
    await devhubApi.waiveFileDrift(driftId, '人工核对确认无影响');
    app.notify('已登记文件级豁免');
    await load();
  } catch (e: any) {
    app.notify(e?.message || '豁免失败', 'danger');
  }
}

watch(reqId, load);
onMounted(load);
</script>
