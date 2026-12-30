<template>
  <section class="dh-alert gate" :class="result.tone" aria-label="阶段门禁">
    <div class="gate-heading" role="status">
      <component :is="result.icon" :size="16" aria-hidden="true" />
      <strong>{{ result.label }}</strong>
      <span v-if="gate.missing?.length" class="mono">待处理 {{ gate.missing.length }} 项</span>
    </div>
    <div v-if="stage" class="mono">检查阶段 · {{ stage }}</div>
    <div v-if="gate.missing?.length" class="issues">
      <ul aria-label="门禁待处理项" tabindex="0">
        <li v-for="(issue, i) in gate.missing" :key="i">
          <strong>{{ issue.desc || issue.detail || issue.type || issue.code }}</strong>
          <span v-if="issue.count != null">（{{ issue.count }}）</span>
          <p v-if="issue.desc && issue.detail && issue.desc !== issue.detail">{{ issue.detail }}</p>
          <div v-if="issue.target || issue.code || issue.type" class="mono">{{ issue.target }} {{ issue.code || issue.type }}</div>
        </li>
      </ul>
    </div>
    <p v-if="gate.status === 'check_failed'">请排查检查失败的原因，重新检查后再推进。</p>
    <p v-else-if="gate.status === 'pending_verification'">请在澄清工作台核实事实并检查来源。</p>
    <details v-if="gate.warnings?.length">
      <summary>提醒 · {{ gate.warnings.length }}</summary>
      <ul aria-label="门禁提醒" tabindex="0">
        <li v-for="(issue, i) in gate.warnings" :key="i">
          {{ issue.desc || issue.detail }}<span v-if="issue.count != null">（{{ issue.count }}）</span>
          <div class="mono">{{ issue.target }} {{ issue.code || issue.type }}</div>
        </li>
      </ul>
    </details>
    <details v-if="gate.summary">
      <summary>检查统计</summary>
      <span v-if="!gate.summary.has_eval_targets">暂无评估对象</span>
      <div v-else class="counts">
        <span>可推进 {{ gate.summary.ready_count }}</span>
        <span>阻塞 {{ gate.summary.blocked_count }}</span>
        <span>待核实 {{ gate.summary.pending_verify_count }}</span>
        <span>未检查来源 {{ gate.summary.unchecked_source_count }}</span>
        <span>检查失败 {{ gate.summary.failed_check_count }}</span>
      </div>
    </details>
    <details v-if="gate.gate_run_id">
      <summary>检查记录</summary>
      <span class="mono">{{ gate.gate_run_id }}</span>
    </details>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { AlertOctagon, AlertTriangle, CheckCircle2, CircleHelp, XCircle } from 'lucide-vue-next';
import { STAGES, type GateResult } from '@/api/devhub';

const props = defineProps<{ gate: GateResult }>();
const stage = computed(() => STAGES.find(s => s.key === props.gate.stage)?.label || props.gate.stage);
// Display server verdicts only. Counts and evidence are not a substitute for a verdict.
const result = computed(() => {
  const { status, passed, verdict } = props.gate;
  if (status === 'check_failed') return { label: '门禁检查失败', icon: AlertOctagon, tone: 'dh-alert--danger' };
  if (status === 'pending_verification') return { label: '门禁待核实', icon: AlertTriangle, tone: 'dh-alert--warn' };
  if (status === 'blocked' || passed === false || verdict === 'fail') return { label: '门禁未通过', icon: XCircle, tone: 'dh-alert--danger' };
  if (passed || verdict === 'pass') return { label: '门禁通过', icon: CheckCircle2, tone: 'dh-alert--ok' };
  return { label: status === 'ready' ? '已就绪' : '暂无门禁结论', icon: CircleHelp, tone: '' };
});
</script>

<style scoped>
.gate { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; color: var(--ink-body); overflow-wrap: anywhere; }
.gate-heading, .counts { display: flex; align-items: center; flex-wrap: wrap; gap: 4px 12px; }
.gate-heading { color: var(--ink); font-size: 14px; gap: 8px; }
.gate-heading span { margin-left: auto; }
.counts, .mono { font-size: 12px; color: var(--ink-2); font-variant-numeric: tabular-nums; }
.gate ul { margin: 0; padding: 0; list-style: none; max-height: min(23dvh, 220px); overflow: auto; }
.gate li + li { border-top: 1px solid var(--rule-strong); padding-top: 8px; margin-top: 8px; }
.gate summary { cursor: pointer; min-height: var(--control-height); line-height: var(--control-height); }
.gate details { min-width: 0; }
@media (pointer: coarse) { .gate summary { min-height: 44px; line-height: 44px; } }
</style>
