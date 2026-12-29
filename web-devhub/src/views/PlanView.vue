<template>
  <div class="max-w-[1200px] w-full mx-auto px-8 py-8 flex flex-col gap-5">
    <div class="flex items-end justify-between flex-wrap gap-3 pb-3.5" style="border-bottom: 1px solid var(--rule)">
      <div>
        <h2 class="m-0 text-[20px] font-semibold tracking-tight">实施切片计划（s4_plan）与依赖波次</h2>
        <p class="mt-1 mb-0 text-[13px]" style="color: var(--ink-3)">
          按依赖层级自动分层（Wave 0 可直接并行），拆完后可一键同步到「工位看板」开始编码交付。
        </p>
      </div>
      <div class="flex items-center flex-wrap gap-2">
        <button type="button" class="dh-btn dh-btn--sm" :disabled="aiPlanning" @click="runAIPlan">
          <Sparkles :size="13" style="color: var(--accent)" />
          <span>{{ aiPlanning ? 'AI 正在拆切片…' : 'AI 一键拆切片' }}</span>
        </button>
        <button
          v-if="tasks.length"
          type="button"
          class="dh-btn dh-btn--sm"
          :disabled="syncingWI"
          @click="syncToWorkItems"
        >
          <KanbanSquare :size="13" />
          <span>{{ syncingWI ? '同步中…' : '一键同步到工位看板' }}</span>
        </button>
        <button type="button" class="dh-btn dh-btn--sm" @click="crOpen = true">
          <GitPullRequestDraft :size="13" />
          <span>变更请求</span>
        </button>
        <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="taskOpen = true">
          <Plus :size="13" />
          <span>新增切片</span>
        </button>
      </div>
    </div>

    <!-- Top Readiness Summary Bar -->
    <div v-if="readiness" class="dh-card p-4 flex flex-col gap-3">
      <div class="flex items-center justify-between flex-wrap gap-2">
        <div class="flex items-center flex-wrap gap-2">
          <span class="text-[12px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
            就绪度总览
          </span>
          <span class="dh-tag" :class="readinessStatusTagClass">
            <span class="dh-tag__dot" />{{ readinessStatusLabel }}
          </span>
          <span v-if="readiness.risk_level" class="dh-tag" :class="readiness.risk_level === 'strict' ? 'dh-tag--blocking' : ''">
            风险：{{ riskLevelLabel(readiness.risk_level) }}
          </span>
          <span class="mono text-[11px]" style="color: var(--ink-4)">
            阶段 {{ readiness.current_stage }}
          </span>
        </div>

        <div class="flex items-center gap-2">
          <router-link
            :to="`/reqs/${reqId}/clarify?tab=verifications`"
            class="dh-btn dh-btn--ghost dh-btn--sm"
          >
            查看待核实
          </router-link>
          <router-link
            :to="`/reqs/${reqId}/clarify?tab=source_coverage`"
            class="dh-btn dh-btn--ghost dh-btn--sm"
          >
            来源覆盖 ({{ readiness.source_coverage_summary?.total ?? 0 }})
          </router-link>
          <button type="button" class="dh-btn dh-btn--sm" :disabled="loadingReadiness" @click="loadReadiness">
            <RefreshCw :size="12.5" :class="{ 'animate-spin': loadingReadiness }" />
            <span>刷新</span>
          </button>
        </div>
      </div>

      <!-- Gate Alert when check_failed / pending_verification / blocked -->
      <GateResultAlert
        v-if="readiness.gate && readinessGateEffectiveStatus !== 'ready'"
        :gate="readiness.gate"
      />

      <!-- Summary Counters (NEVER show 100% when !has_eval_targets) -->
      <div
        v-if="readinessSummary && !readinessSummary.has_eval_targets"
        class="px-3.5 py-2.5 rounded-[var(--radius)] flex items-center justify-between flex-wrap gap-2 text-[12.5px]"
        style="background: var(--surface-1); border: 1px dashed var(--rule-strong); color: var(--ink-2)"
      >
        <span>
          <strong>暂无评估对象</strong> — 当前尚无可供评估的变更点或实施切片，就绪度不会按 100% 计。
        </span>
        <router-link :to="`/reqs/${reqId}/clarify`" class="dh-btn dh-btn--sm">前往澄清工作台 →</router-link>
      </div>

      <div v-else-if="readinessSummary" class="grid grid-cols-2 sm:grid-cols-5 gap-2">
        <div class="readiness-metric">
          <span class="text-[11px]" style="color: var(--ink-3)">可推进</span>
          <span class="mono text-[18px] font-semibold" style="color: var(--dot-ok)">
            {{ readinessSummary.ready_count }}
          </span>
        </div>
        <div
          class="readiness-metric"
          :class="{ 'is-danger': readinessSummary.blocked_count > 0 }"
        >
          <span class="text-[11px]" style="color: var(--ink-3)">阻塞</span>
          <span
            class="mono text-[18px] font-semibold"
            :style="{ color: readinessSummary.blocked_count > 0 ? 'var(--dot-danger)' : 'var(--ink-2)' }"
          >
            {{ readinessSummary.blocked_count }}
          </span>
        </div>
        <router-link
          :to="`/reqs/${reqId}/clarify?tab=verifications`"
          class="readiness-metric readiness-metric--link"
          :class="{ 'is-warn': readinessSummary.pending_verify_count > 0 }"
        >
          <span class="text-[11px]" style="color: var(--ink-3)">待核实</span>
          <span
            class="mono text-[18px] font-semibold"
            :style="{ color: readinessSummary.pending_verify_count > 0 ? 'var(--dot-open)' : 'var(--ink-2)' }"
          >
            {{ readinessSummary.pending_verify_count }}
          </span>
        </router-link>
        <router-link
          :to="`/reqs/${reqId}/clarify?tab=source_coverage`"
          class="readiness-metric readiness-metric--link"
          :class="{ 'is-warn': readinessSummary.unchecked_source_count > 0 }"
        >
          <span class="text-[11px]" style="color: var(--ink-3)">未检查来源</span>
          <span
            class="mono text-[18px] font-semibold"
            :style="{ color: readinessSummary.unchecked_source_count > 0 ? 'var(--dot-open)' : 'var(--ink-2)' }"
          >
            {{ readinessSummary.unchecked_source_count }}
          </span>
        </router-link>
        <div
          class="readiness-metric"
          :class="{ 'is-danger': readinessSummary.failed_check_count > 0 }"
        >
          <span class="text-[11px]" style="color: var(--ink-3)">检查失败</span>
          <span
            class="mono text-[18px] font-semibold"
            :style="{ color: readinessSummary.failed_check_count > 0 ? 'var(--dot-danger)' : 'var(--ink-2)' }"
          >
            {{ readinessSummary.failed_check_count }}
          </span>
        </div>
      </div>
    </div>

    <!-- Collapsible Traceability Matrix -->
    <div v-if="readiness" class="dh-card p-0 overflow-hidden">
      <div
        class="px-4 py-3 flex items-center justify-between flex-wrap gap-2 cursor-pointer select-none"
        style="background: var(--surface-1); border-bottom: 1px solid var(--rule)"
        @click="matrixExpanded = !matrixExpanded"
      >
        <div class="flex items-center gap-2">
          <ChevronDown v-if="matrixExpanded" :size="15" style="color: var(--ink-3)" />
          <ChevronRight v-else :size="15" style="color: var(--ink-3)" />
          <span class="text-[13px] font-semibold" style="color: var(--ink)">追踪矩阵</span>
          <span class="dh-tag mono text-[11px]">{{ traceabilityRows.length }} 变更点</span>
        </div>

        <div v-if="matrixExpanded && traceabilityRows.length" class="flex items-center gap-1 flex-wrap" @click.stop>
          <button
            v-for="f in matrixStatusFilters"
            :key="f.key"
            type="button"
            class="dh-btn dh-btn--ghost dh-btn--sm h-6 px-2 text-[11.5px]"
            :style="
              matrixFilter === f.key
                ? { background: 'var(--accent-soft)', color: 'var(--accent)', fontWeight: '600' }
                : undefined
            "
            @click="matrixFilter = f.key"
          >
            {{ f.label }} ({{ f.count }})
          </button>
        </div>
      </div>

      <div v-if="matrixExpanded">
        <div v-if="!filteredTraceabilityRows.length" class="p-6 text-center text-[13px]" style="color: var(--ink-3)">
          <span v-if="!traceabilityRows.length">
            暂无追踪矩阵记录。请先在
            <router-link :to="`/reqs/${reqId}/clarify`" class="underline" style="color: var(--accent)">
              澄清工作台
            </router-link>
            完成需求拆解与变更点识别。
          </span>
          <span v-else>当前状态下暂无匹配的变更点。</span>
        </div>

        <div v-else class="overflow-x-auto">
          <table class="w-full border-collapse text-[12.5px]">
            <thead>
              <tr style="background: var(--surface-0); border-bottom: 1px solid var(--rule); color: var(--ink-3)">
                <th class="text-left font-semibold px-3.5 py-2.5 text-[11.5px] min-w-[200px]">变更点</th>
                <th class="text-left font-semibold px-3 py-2.5 text-[11.5px] min-w-[160px]">关联澄清</th>
                <th class="text-left font-semibold px-3 py-2.5 text-[11.5px] min-w-[160px]">待核实</th>
                <th class="text-left font-semibold px-3 py-2.5 text-[11.5px] min-w-[110px]">验收 AC</th>
                <th class="text-left font-semibold px-3 py-2.5 text-[11.5px] min-w-[160px]">实施任务</th>
                <th class="text-left font-semibold px-3.5 py-2.5 text-[11.5px] min-w-[150px]">状态 / 阻塞原因</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="row in filteredTraceabilityRows"
                :key="row.cp_id || row.cp_code"
                class="matrix-row"
                :class="`is-${row.status}`"
              >
                <!-- 变更点 -->
                <td class="px-3.5 py-2.5 align-top">
                  <div class="flex items-center gap-1.5 mb-0.5">
                    <span class="mono font-semibold text-[11.5px]" style="color: var(--accent)">
                      {{ row.cp_code || row.cp_id }}
                    </span>
                    <span class="dh-tag text-[10px] h-[18px] px-1.5" :class="row.cp_type === 'conflict' ? 'dh-tag--blocking' : ''">
                      {{ cpTypeLabel(row.cp_type) }}
                    </span>
                  </div>
                  <div class="leading-snug" style="color: var(--ink)">{{ row.req_text }}</div>
                </td>

                <!-- 关联澄清 -->
                <td class="px-3 py-2.5 align-top">
                  <div v-if="row.linked_entries?.length" class="flex flex-col gap-1">
                    <router-link
                      v-for="ent in row.linked_entries"
                      :key="ent.id"
                      :to="`/reqs/${reqId}/clarify?entry=${encodeURIComponent(ent.id)}`"
                      class="matrix-link-chip"
                      :title="`${ent.code} ${ent.title} (${ent.state})`"
                    >
                      <span class="mono font-semibold shrink-0">{{ ent.code }}</span>
                      <span class="truncate">{{ ent.title }}</span>
                      <span
                        class="w-1.5 h-1.5 rounded-full shrink-0 ml-auto"
                        :style="{ background: ent.state === 'clarified' ? 'var(--dot-ok)' : 'var(--dot-open)' }"
                      />
                    </router-link>
                  </div>
                  <span v-else style="color: var(--ink-4)">-</span>
                </td>

                <!-- 待核实 -->
                <td class="px-3 py-2.5 align-top">
                  <div v-if="row.linked_verifications?.length" class="flex flex-col gap-1">
                    <router-link
                      v-for="ver in row.linked_verifications"
                      :key="ver.id"
                      :to="`/reqs/${reqId}/clarify?tab=verifications`"
                      class="matrix-link-chip"
                      :title="`${ver.code} ${ver.fact_needed} (${ver.status})`"
                    >
                      <span class="mono font-semibold shrink-0">{{ ver.code }}</span>
                      <span class="truncate">{{ ver.fact_needed }}</span>
                      <span
                        class="w-1.5 h-1.5 rounded-full shrink-0 ml-auto"
                        :style="{
                          background:
                            ver.status === 'verified' || ver.status === 'not_applicable'
                              ? 'var(--dot-ok)'
                              : ver.status === 'stale'
                                ? 'var(--dot-danger)'
                                : 'var(--dot-open)',
                        }"
                      />
                    </router-link>
                  </div>
                  <span v-else style="color: var(--ink-4)">-</span>
                </td>

                <!-- 验收 AC -->
                <td class="px-3 py-2.5 align-top">
                  <div v-if="row.ac_refs?.length" class="flex flex-wrap gap-1">
                    <router-link
                      v-for="ac in row.ac_refs"
                      :key="ac"
                      :to="`/reqs/${reqId}/artifacts`"
                      class="dh-tag dh-tag--accent mono text-[10.5px] hover:underline"
                      title="跳转到产物与评审查看验收标准"
                    >
                      {{ ac }}
                    </router-link>
                  </div>
                  <span v-else style="color: var(--ink-4)">-</span>
                </td>

                <!-- 实施任务 -->
                <td class="px-3 py-2.5 align-top">
                  <div v-if="row.tasks?.length" class="flex flex-col gap-1">
                    <div
                      v-for="tk in row.tasks"
                      :key="tk.id"
                      class="flex items-center gap-1.5 text-[12px]"
                    >
                      <span class="mono font-semibold shrink-0" style="color: var(--ink-2)">
                        {{ tk.code || tk.id || `T-${tk.seq}` }}
                      </span>
                      <span class="truncate" style="color: var(--ink)">{{ tk.title }}</span>
                      <span class="dh-tag text-[10px] h-[18px] px-1.5 shrink-0">{{ tk.state }}</span>
                    </div>
                  </div>
                  <span v-else style="color: var(--ink-4)">-</span>
                </td>

                <!-- 状态 / 阻塞原因 -->
                <td class="px-3.5 py-2.5 align-top">
                  <div class="flex flex-col gap-1 items-start">
                    <span class="dh-tag text-[11px]" :class="traceStatusTagClass(row.status)">
                      <span class="dh-tag__dot" />{{ traceStatusLabel(row.status) }}
                    </span>
                    <span v-if="row.blocker" class="text-[11.5px] leading-snug" style="color: var(--dot-danger)">
                      {{ row.blocker }}
                    </span>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <div v-if="uncovered.length" class="dh-alert dh-alert--warn">
      <strong>尚有 {{ uncovered.length }} 个非 reuse 变更点未被任何实施切片覆盖：</strong>
      <ul class="mt-1.5 mb-0 pl-5 text-[12.5px]">
        <li v-for="cp in uncovered" :key="cp.cp_id">
          <span class="mono font-semibold">{{ cp.cp_id }}</span> [{{ cp.cp_type }}] {{ cp.summary }}
        </li>
      </ul>
    </div>

    <!-- Wave Dependency Columns -->
    <div v-if="!tasks.length" class="dh-card text-center py-14 flex flex-col items-center" style="color: var(--ink-3)">
      <div class="w-11 h-11 rounded-2xl flex items-center justify-center mb-3" style="background: var(--accent-soft); color: var(--accent)">
        <Sparkles :size="20" />
      </div>
      <p class="m-0 text-[14px] font-medium" style="color: var(--ink)">暂无实施切片</p>
      <p class="mt-1 mb-4 text-[12.5px]">点击「AI 一键拆切片」自动基于最终规格生成，或手动新增切片。</p>
      <div class="flex gap-2">
        <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="runAIPlan">AI 一键拆切片</button>
        <button type="button" class="dh-btn dh-btn--sm" @click="taskOpen = true">+ 手动新增切片</button>
      </div>
    </div>

    <div v-else class="grid grid-cols-1 md:grid-cols-3 gap-4 items-start">
      <div
        v-for="wave in waves"
        :key="wave.level"
        class="dh-card dh-card--muted p-3.5 flex flex-col gap-2.5"
      >
        <div class="flex items-center justify-between pb-2" style="border-bottom: 1px solid var(--rule)">
          <span class="mono text-[12px] font-semibold">Wave {{ wave.level }}</span>
          <span class="dh-tag mono">{{ wave.items.length }} 切片</span>
        </div>

        <div v-for="t in wave.items" :key="t.id || t.code" class="dh-card p-3 flex flex-col gap-1.5">
          <div class="flex items-center justify-between gap-1">
            <span class="mono text-[12px] font-semibold" style="color: var(--accent)">
              {{ t.id || t.code || `t_${String(t.seq || 1).padStart(2, '0')}` }}
            </span>
            <div class="flex items-center gap-1">
              <span class="dh-tag">{{ t.slice_type || t.role || 'vertical' }}</span>
              <span class="dh-tag">{{ t.state || t.status || 'planned' }}</span>
            </div>
          </div>
          <div class="text-[13.5px] font-medium leading-snug">{{ t.title }}</div>
          <div v-if="parseDeps(t.depends_on).length" class="text-[11.5px] mono" style="color: var(--ink-3)">
            依赖：{{ parseDeps(t.depends_on).join(', ') }}
          </div>
          <div
            v-if="t.verify_cmd"
            class="mono text-[11px] px-2 py-1 rounded truncate"
            style="background: var(--surface-code); color: var(--ink-2)"
            :title="t.verify_cmd"
          >
            $ {{ t.verify_cmd }}
          </div>
        </div>
      </div>
    </div>

    <!-- Change Requests -->
    <div class="dh-card flex flex-col gap-2.5">
      <span class="text-[11.5px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
        冻结后变更请求 ({{ changeRequests.length }})
      </span>
      <div v-if="!changeRequests.length" class="text-[13px]" style="color: var(--ink-3)">暂无变更请求。</div>
      <div
        v-for="cr in changeRequests"
        :key="cr.id"
        class="flex items-center justify-between gap-3 p-3 border"
        style="border-color: var(--rule); border-radius: var(--radius)"
      >
        <div>
          <span class="mono text-[12px] font-semibold mr-2">{{ cr.id }}</span>
          <span class="text-[13px]">{{ cr.reason }}</span>
        </div>
        <div class="flex items-center gap-2 shrink-0">
          <span class="dh-tag">{{ cr.status }}</span>
          <button
            v-if="cr.status === 'open'"
            type="button"
            class="dh-btn dh-btn--primary dh-btn--sm"
            @click="acceptCR(cr.id)"
          >
            批准升版
          </button>
        </div>
      </div>
    </div>

    <!-- AI Plan SSE Dialog -->
    <UiDialog :open="planDialogOpen" title="AI 基于规格拆解垂直切片（SSE）" wide @update:open="planDialogOpen = $event">
      <div class="flex flex-col gap-3">
        <div
          class="p-3.5 flex flex-col gap-2 max-h-[240px] overflow-y-auto"
          style="background: var(--surface-1); border: 1px solid var(--rule); border-radius: var(--radius)"
        >
          <div v-for="(ev, i) in planEvents" :key="i" class="flex items-center gap-2 text-[12.5px]">
            <span
              class="w-2 h-2 rounded-full shrink-0"
              :style="{ background: ev.stage === 'error' ? 'var(--dot-danger)' : ev.stage === 'done' ? 'var(--dot-ok)' : 'var(--accent)' }"
            />
            <span class="flex-1">{{ ev.message }}</span>
            <span class="mono text-[10.5px]" style="color: var(--ink-4)">{{ ev.stage }}</span>
          </div>
        </div>
        <div v-if="planError" class="dh-alert dh-alert--danger flex items-center justify-between flex-wrap gap-2">
          <span>{{ planError }}</span>
          <router-link to="/tokens" class="dh-btn dh-btn--sm" @click="planDialogOpen = false">
            前往配置大模型 Key →
          </router-link>
        </div>
        <div v-if="planResult" class="dh-alert dh-alert--ok">
          <strong>{{ planResult.summary || `已生成 ${planResult.created_tasks} 个垂直切片` }}</strong>
        </div>
        <div class="flex justify-end gap-2">
          <button type="button" class="dh-btn" :disabled="aiPlanning" @click="planDialogOpen = false">关闭</button>
          <button
            v-if="planResult"
            type="button"
            class="dh-btn dh-btn--primary"
            @click="planDialogOpen = false; syncToWorkItems()"
          >
            立即同步到工位看板 →
          </button>
        </div>
      </div>
    </UiDialog>

    <!-- Add Task Dialog -->
    <UiDialog :open="taskOpen" title="新增垂直切片" @update:open="taskOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="grid grid-cols-2 gap-2.5">
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">切片编号</label>
            <input v-model="newTask.id" class="dh-input mono" placeholder="t_01" />
          </div>
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">类型</label>
            <select v-model="newTask.slice_type" class="dh-select">
              <option value="vertical">vertical（垂直切片）</option>
              <option value="horizontal">horizontal（横向基础）</option>
            </select>
          </div>
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">切片标题</label>
          <input v-model="newTask.title" class="dh-input" placeholder="如：[后端] 实现订单结算幂等扣款接口" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">前置依赖（逗号分隔，选填）</label>
          <input v-model="newTask.depsText" class="dh-input mono" placeholder="t_01,t_02" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">验证命令 (verify_cmd)</label>
          <input v-model="newTask.verify_cmd" class="dh-input mono" placeholder="go test ./internal/module/order/..." />
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="taskOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" @click="saveTask">保存切片</button>
        </div>
      </div>
    </UiDialog>

    <!-- Create CR Dialog -->
    <UiDialog :open="crOpen" title="发起冻结后变更请求" @update:open="crOpen = $event">
      <div class="flex flex-col gap-3">
        <textarea v-model="crReason" class="dh-textarea" rows="4" placeholder="说明为何需要修订已冻结基线及影响范围…" />
        <div class="flex justify-end gap-2">
          <button type="button" class="dh-btn" @click="crOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" @click="submitCR">提交</button>
        </div>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import {
  ChevronDown,
  ChevronRight,
  GitPullRequestDraft,
  KanbanSquare,
  Plus,
  RefreshCw,
  Sparkles,
} from 'lucide-vue-next';
import {
  devhubApi,
  RISK_LEVELS,
  type ChangeRequestItem,
  type GateStatus,
  type ReadinessResponse,
  type RiskLevel,
  type TraceabilityRow,
  type UncoveredCP,
} from '@/api/devhub';
import { getToken } from '@/api/client';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';
import GateResultAlert from '@/components/GateResultAlert.vue';

const route = useRoute();
const router = useRouter();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));

const tasks = ref<any[]>([]);
const uncovered = ref<UncoveredCP[]>([]);
const changeRequests = ref<ChangeRequestItem[]>([]);
const readiness = ref<ReadinessResponse | null>(null);
const loadingReadiness = ref(false);
const matrixExpanded = ref(true);
const matrixFilter = ref<'all' | 'blocked' | 'pending_verification' | 'ready' | 'reuse'>('all');
const syncingWI = ref(false);

const aiPlanning = ref(false);
const planDialogOpen = ref(false);
const planEvents = ref<Array<{ stage: string; message: string; result?: any }>>([]);
const planResult = ref<any>(null);
const planError = ref('');

const taskOpen = ref(false);
const newTask = reactive({ id: '', title: '', slice_type: 'vertical', depsText: '', verify_cmd: '' });
const crOpen = ref(false);
const crReason = ref('');

function parseDeps(raw: any): string[] {
  if (Array.isArray(raw)) return raw;
  if (typeof raw === 'string') {
    try {
      const parsed = JSON.parse(raw);
      return Array.isArray(parsed) ? parsed : [];
    } catch {
      return [];
    }
  }
  return [];
}

const waves = computed(() => {
  const levelMap = new Map<string, number>();
  const byId = new Map(tasks.value.map((t) => [t.id || t.code, t]));

  function getLevel(id: string, visited = new Set<string>()): number {
    if (levelMap.has(id)) return levelMap.get(id)!;
    if (visited.has(id)) return 0;
    visited.add(id);
    const t = byId.get(id);
    const deps = t ? parseDeps(t.depends_on) : [];
    if (!deps.length) {
      levelMap.set(id, 0);
      return 0;
    }
    const lv = Math.max(...deps.map((d) => getLevel(d, visited))) + 1;
    levelMap.set(id, lv);
    return lv;
  }

  const grouped = new Map<number, any[]>();
  for (const t of tasks.value) {
    const key = t.id || t.code || String(t.seq);
    const lv = getLevel(key);
    const list = grouped.get(lv) || [];
    list.push(t);
    grouped.set(lv, list);
  }
  return Array.from(grouped.entries())
    .sort((a, b) => a[0] - b[0])
    .map(([level, items]) => ({ level, items }));
});

const readinessSummary = computed(() => readiness.value?.gate?.summary || null);
const traceabilityRows = computed<TraceabilityRow[]>(() => readiness.value?.traceability_rows || []);

const readinessGateEffectiveStatus = computed<GateStatus>(() => {
  const g = readiness.value?.gate;
  if (!g) return 'ready';
  const passed = typeof g.passed === 'boolean' ? g.passed : g.verdict === 'pass';
  if (g.status === 'check_failed' || (g.summary?.failed_check_count ?? 0) > 0) return 'check_failed';
  if (g.status === 'blocked') return 'blocked';
  if (g.status === 'pending_verification') return 'pending_verification';
  if (g.status === 'ready') return !passed ? 'blocked' : 'ready';
  return passed ? 'ready' : 'blocked';
});

const readinessStatusLabel = computed(() => {
  if (readinessGateEffectiveStatus.value === 'check_failed') return '检查失败';
  if (readinessGateEffectiveStatus.value === 'blocked') return '阻塞';
  if (readinessGateEffectiveStatus.value === 'pending_verification') return '待核实';
  if (readinessSummary.value && !readinessSummary.value.has_eval_targets) return '暂无评估对象';
  return '可推进';
});

const readinessStatusTagClass = computed(() => {
  if (readinessGateEffectiveStatus.value === 'check_failed' || readinessGateEffectiveStatus.value === 'blocked') {
    return 'dh-tag--stale';
  }
  if (readinessGateEffectiveStatus.value === 'pending_verification') return 'dh-tag--open';
  if (readinessSummary.value && !readinessSummary.value.has_eval_targets) return '';
  return 'dh-tag--clarified';
});

const matrixStatusFilters = computed(() => {
  const rows = traceabilityRows.value;
  return [
    { key: 'all' as const, label: '全部', count: rows.length },
    { key: 'blocked' as const, label: '阻塞', count: rows.filter((r) => r.status === 'blocked').length },
    {
      key: 'pending_verification' as const,
      label: '待核实',
      count: rows.filter((r) => r.status === 'pending_verification').length,
    },
    { key: 'ready' as const, label: '可推进', count: rows.filter((r) => r.status === 'ready').length },
    { key: 'reuse' as const, label: '复用', count: rows.filter((r) => r.status === 'reuse').length },
  ];
});

const filteredTraceabilityRows = computed(() =>
  matrixFilter.value === 'all'
    ? traceabilityRows.value
    : traceabilityRows.value.filter((r) => r.status === matrixFilter.value),
);

function riskLevelLabel(level?: RiskLevel | string) {
  return RISK_LEVELS.find((l) => l.key === level)?.label || level || '标准';
}

function cpTypeLabel(t: string) {
  return ({ reuse: '复用', modify: '改造', conflict: '冲突', add: '新增' } as Record<string, string>)[t] || t;
}

function traceStatusLabel(s: TraceabilityRow['status'] | string) {
  return (
    ({
      ready: '可推进',
      blocked: '阻塞',
      pending_verification: '待核实',
      reuse: '复用',
    } as Record<string, string>)[s] || s
  );
}

function traceStatusTagClass(s: TraceabilityRow['status'] | string) {
  if (s === 'ready') return 'dh-tag--clarified';
  if (s === 'blocked') return 'dh-tag--stale';
  if (s === 'pending_verification') return 'dh-tag--open';
  return '';
}

async function loadReadiness() {
  if (!reqId.value) return;
  loadingReadiness.value = true;
  try {
    readiness.value = await devhubApi.getReadiness(reqId.value);
  } catch {
    readiness.value = null;
  } finally {
    loadingReadiness.value = false;
  }
}

async function load() {
  if (!reqId.value) return;
  const [tRes, cRes, rRes] = await Promise.all([
    devhubApi.listImplTasks(reqId.value).catch(() => ({ tasks: [], uncovered_change_points: [] })),
    devhubApi.listChangeRequests(reqId.value).catch(() => ({ items: [] })),
    devhubApi.getReadiness(reqId.value).catch(() => null),
  ]);
  tasks.value = tRes.tasks || [];
  uncovered.value = tRes.uncovered_change_points || [];
  changeRequests.value = cRes.items || [];
  readiness.value = rRes;
}

async function syncToWorkItems() {
  if (!reqId.value) return;
  syncingWI.value = true;
  try {
    const res = await devhubApi.syncImplTasksToWorkItems(reqId.value);
    app.notify(`已同步 ${res.created_count} 个新工位（跳过 ${res.skipped_count} 个已存在）`);
    router.push(`/reqs/${reqId.value}/workitems`);
  } catch (e: any) {
    app.notify(e?.message || '同步工位失败', 'danger');
  } finally {
    syncingWI.value = false;
  }
}

async function runAIPlan() {
  if (!reqId.value) return;
  aiPlanning.value = true;
  planResult.value = null;
  planError.value = '';
  planEvents.value = [{ stage: 'init', message: '正在连接服务端 AI 切片流…' }];
  planDialogOpen.value = true;
  try {
    const resp = await fetch(`/api/v1/devhub/reqs/${reqId.value}/ai-plan/stream`, {
      method: 'POST',
      headers: { Authorization: `Bearer ${getToken()}` },
    });
    if (!resp.ok || !resp.body) throw new Error(`HTTP ${resp.status}`);
    const reader = resp.body.getReader();
    const decoder = new TextDecoder('utf-8');
    let buf = '';
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += decoder.decode(value, { stream: true });
      const chunks = buf.split('\n\n');
      buf = chunks.pop() || '';
      for (const ch of chunks) {
        for (const line of ch.split('\n')) {
          if (!line.startsWith('data:')) continue;
          try {
            const ev = JSON.parse(line.slice(5).trim());
            planEvents.value.push(ev);
            if (ev.stage === 'done' && ev.result) {
              planResult.value = ev.result;
              await load();
            } else if (ev.stage === 'error') {
              planError.value = ev.message;
            }
          } catch {
            // ignore
          }
        }
      }
    }
  } catch (e: any) {
    planError.value = e?.message || 'AI 拆切片流中断';
  } finally {
    aiPlanning.value = false;
  }
}

async function saveTask() {
  if (!reqId.value || !newTask.title.trim()) return;
  try {
    const seq = tasks.value.length + 1;
    const id = newTask.id.trim() || `t_${String(seq).padStart(2, '0')}`;
    await devhubApi.upsertImplTasks(reqId.value, [
      {
        id,
        seq,
        title: newTask.title.trim(),
        slice_type: newTask.slice_type,
        depends_on: newTask.depsText
          .split(',')
          .map((s) => s.trim())
          .filter(Boolean),
        verify_cmd: newTask.verify_cmd.trim(),
        freedom: 'constrained',
        state: 'planned',
      } as any,
    ]);
    taskOpen.value = false;
    newTask.id = '';
    newTask.title = '';
    newTask.depsText = '';
    newTask.verify_cmd = '';
    app.notify('已保存实施切片');
    await load();
  } catch (e: any) {
    app.notify(e?.message || '保存失败（请检查依赖是否成环）', 'danger');
  }
}

async function submitCR() {
  if (!reqId.value || !crReason.value.trim()) return;
  try {
    await devhubApi.createChangeRequest(reqId.value, crReason.value.trim());
    crOpen.value = false;
    crReason.value = '';
    app.notify('已提交变更请求');
    await load();
  } catch (e: any) {
    app.notify(e?.message || '提交失败', 'danger');
  }
}

async function acceptCR(id: string) {
  try {
    await devhubApi.acceptChangeRequest(id);
    app.notify('已批准升版');
    await Promise.all([load(), app.refreshReqs()]);
  } catch (e: any) {
    app.notify(e?.message || '批准失败', 'danger');
  }
}

watch(reqId, load);
onMounted(load);
</script>

<style scoped>
.readiness-metric {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 9px 12px;
  border: 1px solid var(--rule);
  border-radius: var(--radius);
  background: var(--surface-1);
  transition: all var(--motion);
}
.readiness-metric--link {
  text-decoration: none;
  cursor: pointer;
}
.readiness-metric--link:hover {
  border-color: var(--rule-strong);
  background: var(--surface-2);
}
.readiness-metric.is-danger {
  background: var(--alert-danger-bg);
  border-color: color-mix(in srgb, var(--dot-danger) 28%, var(--rule));
}
.readiness-metric.is-warn {
  background: var(--alert-warn-bg);
  border-color: color-mix(in srgb, var(--dot-open) 28%, var(--rule));
}
.matrix-row {
  border-bottom: 1px solid var(--rule);
  transition: background var(--motion);
}
.matrix-row:last-child {
  border-bottom: none;
}
.matrix-row:hover {
  background: var(--surface-1);
}
.matrix-row.is-blocked {
  box-shadow: inset 3px 0 0 var(--dot-danger);
}
.matrix-row.is-pending_verification {
  box-shadow: inset 3px 0 0 var(--dot-open);
}
.matrix-link-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 220px;
  padding: 2px 7px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--rule);
  background: var(--surface-0);
  color: var(--ink-2);
  font-size: 11.5px;
  text-decoration: none;
  transition: all var(--motion);
}
.matrix-link-chip:hover {
  border-color: var(--accent);
  color: var(--accent);
  background: var(--accent-soft);
}
</style>
