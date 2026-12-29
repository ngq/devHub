<template>
  <div class="dh-alert flex flex-col gap-2" :class="alertToneClass">
    <div class="flex items-center justify-between flex-wrap gap-2">
      <div class="flex items-center gap-2 font-semibold">
        <AlertOctagon v-if="effectiveStatus === 'check_failed'" :size="15" style="color: var(--dot-danger)" />
        <XCircle v-else-if="effectiveStatus === 'blocked'" :size="15" style="color: var(--dot-danger)" />
        <AlertTriangle v-else-if="effectiveStatus === 'pending_verification'" :size="15" style="color: var(--dot-open)" />
        <CheckCircle2 v-else :size="15" style="color: var(--dot-ok)" />
        <span>
          判定结果（{{ gate.stage }}）：{{ statusHeading }}
        </span>
      </div>

      <span class="dh-tag mono text-[11px]" :class="statusTagClass">
        <span class="dh-tag__dot" />{{ statusBadgeLabel }}
      </span>
    </div>

    <p v-if="effectiveStatus === 'check_failed'" class="m-0 text-[12.5px]" style="color: var(--dot-danger)">
      门禁检查执行失败，不可视为通过。请排查下方失败项并重新检查后再推进。
    </p>
    <p v-else-if="effectiveStatus === 'pending_verification'" class="m-0 text-[12.5px]" style="color: var(--dot-open)">
      当前阶段存在待核实项或未检查来源，请先在澄清工作台完成事实核实。
    </p>

    <!-- Gate Summary Breakdown -->
    <div
      v-if="gate.summary"
      class="flex items-center flex-wrap gap-1.5 pt-1 text-[11.5px]"
    >
      <template v-if="!gate.summary.has_eval_targets">
        <span class="dh-tag">暂无评估对象</span>
      </template>
      <template v-else>
        <span class="dh-tag dh-tag--clarified">可推进 {{ gate.summary.ready_count }}</span>
        <span class="dh-tag" :class="gate.summary.blocked_count > 0 ? 'dh-tag--blocking' : ''">
          阻塞 {{ gate.summary.blocked_count }}
        </span>
        <span class="dh-tag" :class="gate.summary.pending_verify_count > 0 ? 'dh-tag--open' : ''">
          待核实 {{ gate.summary.pending_verify_count }}
        </span>
        <span class="dh-tag" :class="gate.summary.unchecked_source_count > 0 ? 'dh-tag--open' : ''">
          未检查来源 {{ gate.summary.unchecked_source_count }}
        </span>
        <span class="dh-tag" :class="gate.summary.failed_check_count > 0 ? 'dh-tag--blocking' : ''">
          检查失败 {{ gate.summary.failed_check_count }}
        </span>
      </template>
    </div>

    <ul v-if="gate.missing?.length" class="mt-0.5 mb-0 pl-5 text-[12.5px] flex flex-col gap-1">
      <li v-for="(m, i) in gate.missing" :key="i">
        <span class="mono font-semibold">[{{ m.type || m.code || 'issue' }}]</span>
        <span v-if="m.target" class="mono opacity-75"> ({{ m.target }})</span>
        {{ m.desc || m.detail }}
        <span v-if="typeof m.count === 'number'" class="mono opacity-75">({{ m.count }})</span>
      </li>
    </ul>

    <ul v-if="gate.warnings?.length" class="mt-0.5 mb-0 pl-5 text-[12.5px] opacity-85 flex flex-col gap-1">
      <li v-for="(w, i) in gate.warnings" :key="i">
        <span class="mono">[WARN {{ w.type || w.code || 'warn' }}]</span>
        <span v-if="w.target" class="mono opacity-75"> ({{ w.target }})</span>
        {{ w.desc || w.detail }}
        <span v-if="typeof w.count === 'number'" class="mono opacity-75">({{ w.count }})</span>
      </li>
    </ul>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { AlertOctagon, AlertTriangle, CheckCircle2, XCircle } from 'lucide-vue-next';
import type { GateResult, GateStatus } from '@/api/devhub';

const props = defineProps<{
  gate: GateResult;
}>();

const isGatePassed = computed(() => {
  if (typeof props.gate.passed === 'boolean') return props.gate.passed;
  return props.gate.verdict === 'pass';
});

const effectiveStatus = computed<GateStatus>(() => {
  if (props.gate.status === 'check_failed' || (props.gate.summary?.failed_check_count ?? 0) > 0) {
    return 'check_failed';
  }
  if (props.gate.status === 'blocked') return 'blocked';
  if (props.gate.status === 'pending_verification') return 'pending_verification';
  if (props.gate.status === 'ready') {
    return !isGatePassed.value ? 'blocked' : 'ready';
  }
  return isGatePassed.value ? 'ready' : 'blocked';
});

const alertToneClass = computed(() => {
  if (effectiveStatus.value === 'check_failed' || effectiveStatus.value === 'blocked') {
    return 'dh-alert--danger';
  }
  if (effectiveStatus.value === 'pending_verification') {
    return 'dh-alert--warn';
  }
  return 'dh-alert--ok';
});

const statusTagClass = computed(() => {
  if (effectiveStatus.value === 'check_failed' || effectiveStatus.value === 'blocked') {
    return 'dh-tag--stale';
  }
  if (effectiveStatus.value === 'pending_verification') {
    return 'dh-tag--open';
  }
  return 'dh-tag--clarified';
});

const statusHeading = computed(() => {
  if (effectiveStatus.value === 'check_failed') return '检查失败 ✗';
  if (effectiveStatus.value === 'blocked') return '未通过（阻塞）✗';
  if (effectiveStatus.value === 'pending_verification') return '待核实（警告）';
  if (props.gate.summary && !props.gate.summary.has_eval_targets) return '通过（暂无评估对象）';
  return '全部通过 ✓';
});

const statusBadgeLabel = computed(() => {
  if (effectiveStatus.value === 'check_failed') return 'check_failed';
  if (effectiveStatus.value === 'blocked') return 'blocked';
  if (effectiveStatus.value === 'pending_verification') return 'pending_verification';
  return 'ready';
});
</script>
