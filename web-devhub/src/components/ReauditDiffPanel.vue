<template>
  <div class="clarify-panel" style="background: var(--surface-0)">
    <!-- Top Summary & Baseline Bar -->
    <div
      class="shrink-0 px-5 py-3 flex flex-col gap-2.5"
      style="background: var(--surface-1); border-bottom: 1px solid var(--rule)"
    >
      <!-- Row 1: Baseline Info + Batch Switcher + Refresh -->
      <div class="flex items-center justify-between flex-wrap gap-2">
        <div class="flex items-center flex-wrap gap-2 text-[12px]">
          <span class="font-semibold" style="color: var(--ink)">基线快照</span>
          <span
            class="dh-tag mono text-[11px]"
            :title="`PRD 哈希：${baselinePrdHash || '无'}`"
          >
            PRD {{ shortHash(baselinePrdHash) }}
          </span>
          <span
            class="dh-tag mono text-[11px]"
            :title="`Skill 规则版本：${baselineSkillVersion || '无'}`"
          >
            Skill {{ baselineSkillVersion || '—' }}
          </span>
          <span
            class="dh-tag mono text-[11px]"
            :title="`代码基线 Commit：${baselineCodeCommit || '无'}`"
          >
            Code {{ shortHash(baselineCodeCommit) }}
          </span>
          <span
            v-if="activeBatch?.reviewed_at"
            class="mono text-[11px]"
            style="color: var(--ink-3)"
          >
            复审于 {{ formatTime(activeBatch.reviewed_at) }}
          </span>
          <span
            v-if="activeBatch"
            class="dh-tag text-[11px]"
            :class="batchStatusClass(activeBatch.status)"
          >
            <span class="dh-tag__dot" />{{ batchStatusLabel(activeBatch.status) }}
          </span>
        </div>

        <div class="flex items-center flex-wrap gap-2">
          <select
            v-if="batches.length"
            v-model="selectedBatchId"
            class="dh-select h-8 py-0 px-2.5 text-[12px] w-auto min-w-[220px]"
            aria-label="历史复审批次"
          >
            <option v-for="b in batches" :key="b.id" :value="b.id">
              {{ formatBatchOption(b) }}
            </option>
          </select>
          <button
            type="button"
            class="dh-btn dh-btn--sm"
            :disabled="loadingPreview || loadingBatch"
            @click="refreshAll"
          >
            <RefreshCw :size="13" :class="{ 'animate-spin': loadingPreview || loadingBatch }" />
            <span>刷新基线检测</span>
          </button>
        </div>
      </div>

      <!-- Row 2: Trigger Reasons + Mutually-Exclusive Counts -->
      <div class="flex items-center justify-between flex-wrap gap-2">
        <div class="flex items-center flex-wrap gap-1.5">
          <span class="text-[11.5px] font-medium" style="color: var(--ink-3)">触发原因</span>
          <template v-if="displayTriggerReasons.length">
            <span
              v-for="reason in displayTriggerReasons"
              :key="reason"
              class="dh-tag text-[11px]"
              :class="isNeutralTrigger(reason) ? '' : 'dh-tag--open'"
            >
              <span class="dh-tag__dot" />{{ triggerLabel(reason) }}
            </span>
          </template>
          <span v-else class="dh-tag dh-tag--clarified text-[11px]">
            <span class="dh-tag__dot" />基线无变化
          </span>
        </div>

        <div v-if="activeBatch" class="flex items-center flex-wrap gap-1.5 text-[11.5px]">
          <span
            v-if="batchStats && batchStats.original_total > 0"
            class="mono text-[11px] mr-1"
            style="color: var(--ink-3)"
          >
            原基线 {{ batchStats.original_total }}
          </span>
          <button
            type="button"
            class="count-chip"
            :aria-pressed="actionFilter === 'add'"
            :class="{ 'is-active': actionFilter === 'add' }"
            @click="actionFilter = 'add'"
          >
            <span class="count-dot" style="background: var(--dot-ok)" />
            <span>新增</span>
            <strong class="mono">{{ exclusiveCounts.add }}</strong>
          </button>
          <button
            type="button"
            class="count-chip"
            :aria-pressed="actionFilter === 'revise'"
            :class="{ 'is-active': actionFilter === 'revise' }"
            @click="actionFilter = 'revise'"
          >
            <span class="count-dot" style="background: var(--dot-info)" />
            <span>修订</span>
            <strong class="mono">{{ exclusiveCounts.revise }}</strong>
          </button>
          <button
            type="button"
            class="count-chip"
            :aria-pressed="actionFilter === 'dismiss'"
            :class="{ 'is-active': actionFilter === 'dismiss' }"
            @click="actionFilter = 'dismiss'"
          >
            <span class="count-dot" style="background: var(--dot-danger)" />
            <span>撤回</span>
            <strong class="mono">{{ exclusiveCounts.dismiss }}</strong>
          </button>
          <button
            type="button"
            class="count-chip"
            :aria-pressed="actionFilter === 'review_needed'"
            :class="{ 'is-active': actionFilter === 'review_needed' }"
            @click="actionFilter = 'review_needed'"
          >
            <span class="count-dot" style="background: var(--dot-open)" />
            <span>需复核</span>
            <strong class="mono">{{ exclusiveCounts.review_needed }}</strong>
          </button>
          <button
            type="button"
            class="count-chip"
            :aria-pressed="actionFilter === 'keep'"
            :class="{ 'is-active': actionFilter === 'keep' }"
            @click="actionFilter = 'keep'"
          >
            <span class="count-dot" style="background: var(--dot-muted)" />
            <span>保留</span>
            <strong class="mono">{{ exclusiveCounts.keep }}</strong>
          </button>
        </div>
      </div>

      <!-- Unchecked Sources Warning Banner -->
      <div
        v-if="uncheckedSources.length"
        class="dh-alert dh-alert--warn py-2 px-3 flex items-start gap-2 text-[12px]"
      >
        <AlertTriangle :size="14" class="shrink-0 mt-0.5" style="color: var(--dot-open)" />
        <div class="min-w-0">
          <strong style="color: var(--ink)">存在 {{ uncheckedSources.length }} 处未核查来源：</strong>
          <span class="mono" style="color: var(--ink-2)">{{ uncheckedSources.join('、') }}</span>
        </div>
      </div>
    </div>

    <!-- Loading Initial State -->
    <div
      v-if="loadingPreview && !preview"
      class="flex-1 flex items-center justify-center text-[13px]"
      style="color: var(--ink-3)"
    >
      正在检测复审基线与历史批次…
    </div>

    <!-- Empty State: No Reaudit Batch Yet -->
    <div
      v-else-if="!batches.length && !activeBatch"
      class="flex-1 overflow-y-auto px-6 py-10"
    >
      <div class="max-w-[680px] mx-auto dh-card flex flex-col gap-4">
        <div class="flex items-start gap-3">
          <div
            class="w-10 h-10 rounded-xl flex items-center justify-center shrink-0"
            style="background: var(--accent-soft); color: var(--accent)"
          >
            <GitCompare :size="19" />
          </div>
          <div class="min-w-0 flex-1">
            <h3 class="m-0 text-[15.5px] font-semibold" style="color: var(--ink)">
              尚无增量复审批次
            </h3>
            <p class="mt-1 mb-0 text-[13px] leading-relaxed" style="color: var(--ink-2)">
              增量复审由 AI 基于最新 PRD 原文、规则版本与目标仓库代码对照已有条目生成差异候选，不会直接覆盖人工记录；执行后将在此以三栏对照呈现，供团队逐项勾选合并。
            </p>
          </div>
        </div>

        <!-- Current Existing Baseline Status -->
        <div
          class="p-3.5 rounded-[var(--radius)] flex flex-col gap-2 text-[12.5px]"
          style="background: var(--surface-1); border: 1px solid var(--rule)"
        >
          <div class="flex items-center justify-between flex-wrap gap-2">
            <span class="font-medium" style="color: var(--ink-2)">当前需求基线状态</span>
            <span
              v-if="preview?.recommended_hint"
              class="dh-tag"
              :class="preview.recommended_hint === '建议复审' ? 'dh-tag--open' : ''"
            >
              <span class="dh-tag__dot" />{{ preview.recommended_hint }}
            </span>
          </div>
          <div class="flex items-center flex-wrap gap-1.5">
            <span class="dh-tag mono text-[11px]">
              阶段 {{ stageLabel(preview?.current_stage || '') }}
            </span>
            <span v-if="preview?.frozen" class="dh-tag dh-tag--open text-[11px]">
              <span class="dh-tag__dot" />已冻结
            </span>
            <span
              v-for="[k, v] in existingCountEntries"
              :key="k"
              class="dh-tag text-[11px]"
            >
              {{ existingCountLabel(k) }} <strong class="mono">{{ v }}</strong>
            </span>
          </div>
        </div>

        <!-- One-Click Copy Command -->
        <div
          class="p-3.5 rounded-[var(--radius)] flex items-center justify-between flex-wrap gap-3"
          style="background: var(--surface-code); border: 1px solid var(--rule-strong)"
        >
          <div class="flex items-center gap-2 min-w-0">
            <Terminal :size="15" class="shrink-0" style="color: var(--accent)" />
            <code class="mono text-[13px] font-semibold truncate" style="color: var(--ink)">
              {{ reauditCommand }}
            </code>
          </div>
          <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="copyReauditCommand">
            <Check v-if="copiedCmd" :size="13" />
            <Copy v-else :size="13" />
            <span>{{ copiedCmd ? '已复制指令' : '复制复审指令' }}</span>
          </button>
        </div>
      </div>
    </div>

    <!-- Main Diff Workspace when a Batch Exists -->
    <template v-else>
      <!-- Filter Bar -->
      <div
        class="shrink-0 px-5 py-2 flex items-center justify-between flex-wrap gap-2"
        style="background: var(--surface-0); border-bottom: 1px solid var(--rule)"
      >
        <div class="flex items-center flex-wrap gap-1" role="group" aria-label="差异动作筛选">
          <button
            v-for="tab in actionTabs"
            :key="tab.key"
            type="button"
            :aria-pressed="actionFilter === tab.key"
            class="filter-tab"
            :class="{ 'is-active': actionFilter === tab.key }"
            @click="actionFilter = tab.key"
          >
            <span>{{ tab.label }}</span>
            <span class="mono text-[11px] opacity-75">{{ tab.count }}</span>
          </button>
        </div>

        <div class="flex items-center flex-wrap gap-2.5">
          <select
            v-model="targetTypeFilter"
            class="dh-select h-8 py-0 px-2.5 text-[12px] w-auto min-w-[126px]"
            aria-label="按目标类型筛选"
          >
            <option value="">全部类型</option>
            <option value="entry">业务澄清</option>
            <option value="verification">待核实</option>
            <option value="source_coverage">来源覆盖</option>
            <option value="change_point">变更点</option>
            <option value="acceptance">验收标准</option>
            <option value="assumption">风险假设</option>
          </select>

          <label
            class="inline-flex items-center gap-1.5 text-[12px] select-none cursor-pointer px-2 py-1 rounded-[var(--radius-sm)]"
            :class="selectableVisibleIds.length ? '' : 'opacity-50 cursor-not-allowed'"
            style="background: var(--surface-1); border: 1px solid var(--rule); color: var(--ink-2)"
          >
            <input
              type="checkbox"
              :checked="allVisibleSelected"
              :indeterminate="someVisibleSelected && !allVisibleSelected"
              :disabled="!selectableVisibleIds.length"
              @change="toggleSelectAllVisible"
            />
            <span>
              全选可合并项
              <span class="mono text-[11px]" style="color: var(--ink-3)">
                ({{ selectedVisibleCount }}/{{ selectableVisibleIds.length }})
              </span>
            </span>
          </label>
        </div>
      </div>

      <!-- 3-Column Diff Table/List Body -->
      <div class="flex-1 min-h-0 overflow-y-auto px-5 py-4">
        <div v-if="loadingBatch" class="p-10 text-center text-[13px]" style="color: var(--ink-3)">
          正在加载批次差异候选…
        </div>

        <div
          v-else-if="!filteredCandidates.length"
          class="dh-card text-center py-12 max-w-[640px] mx-auto my-6 flex flex-col items-center"
          style="color: var(--ink-3)"
        >
          <p class="m-0 text-[13.5px] font-medium" style="color: var(--ink-2)">当前筛选下暂无差异候选</p>
          <p class="mt-1 mb-3 text-[12px]">可切换上方动作标签或对象类型查看其它条目。</p>
          <button
            v-if="actionFilter !== 'all' || targetTypeFilter !== ''"
            type="button"
            class="dh-btn dh-btn--sm"
            @click="resetDiffFilters"
          >
            查看全部候选 ({{ candidates.length }})
          </button>
        </div>

        <div
          v-else
          class="rounded-[var(--radius-lg)] overflow-hidden"
          style="border: 1px solid var(--rule); background: var(--surface-0)"
        >
          <!-- Desktop 3-Column Header -->
          <div
            class="hidden lg:grid lg:grid-cols-[minmax(0,1fr)_minmax(0,1.55fr)_minmax(0,0.85fr)] px-4 py-2.5 text-[11.5px] font-semibold uppercase tracking-wide"
            style="background: var(--surface-1); border-bottom: 1px solid var(--rule); color: var(--ink-3)"
          >
            <div>原有记录</div>
            <div>依据与差异</div>
            <div>处理结果</div>
          </div>

          <!-- Candidate Rows -->
          <div
            v-for="cand in filteredCandidates"
            :key="cand.id"
            class="diff-row grid grid-cols-1 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.55fr)_minmax(0,0.85fr)] gap-4 px-4 py-3.5"
            :class="{
              'is-selected': selectedIdSet.has(cand.id),
              'is-muted': cand.action === 'keep' || cand.merge_status === 'merged' || cand.merge_status === 'skipped',
            }"
          >
            <!-- Column 1: 原有记录 -->
            <div class="min-w-0 flex flex-col gap-1.5">
              <div class="lg:hidden text-[10.5px] font-semibold uppercase" style="color: var(--ink-3)">
                原有记录
              </div>
              <div class="flex items-center flex-wrap gap-1.5">
                <span class="dh-tag text-[11px]">{{ targetTypeLabel(cand.target_type) }}</span>
                <span
                  v-if="cand.target_code"
                  class="mono text-[11.5px] font-semibold"
                  style="color: var(--accent)"
                >
                  {{ cand.target_code }}
                </span>
                <span
                  v-if="cand.expect_rev > 0"
                  class="mono text-[10.5px]"
                  style="color: var(--ink-3)"
                >
                  rev {{ cand.expect_rev }}
                </span>
              </div>

              <div
                v-if="cand.action === 'add' || !hasContent(cand.before_snapshot)"
                class="text-[12px] italic px-2.5 py-2 rounded-[var(--radius-sm)]"
                style="background: var(--surface-1); color: var(--ink-3); border: 1px dashed var(--rule)"
              >
                暂无记录
              </div>
              <div
                v-else
                class="px-2.5 py-2 rounded-[var(--radius-sm)] flex flex-col gap-1 text-[12px]"
                style="background: var(--surface-1); border: 1px solid var(--rule); color: var(--ink-2)"
              >
                <div
                  v-for="(line, idx) in summarizeObject(cand.before_snapshot)"
                  :key="idx"
                  class="leading-snug break-words"
                >
                  <span v-if="line.label" class="font-medium" style="color: var(--ink-3)">{{ line.label }}：</span>
                  <span :style="line.strong ? { color: 'var(--ink)', fontWeight: 500 } : undefined">
                    {{ line.value }}
                  </span>
                </div>
              </div>
            </div>

            <!-- Column 2: 依据与差异 -->
            <div class="min-w-0 flex flex-col gap-2">
              <div class="lg:hidden text-[10.5px] font-semibold uppercase" style="color: var(--ink-3)">
                依据与差异
              </div>
              <div class="text-[13.5px] font-semibold leading-snug" style="color: var(--ink)">
                {{ cand.title }}
              </div>

              <div v-if="cand.reason" class="text-[12.5px] leading-relaxed" style="color: var(--ink-body)">
                <span class="font-medium" style="color: var(--ink-3)">变更理由：</span>{{ cand.reason }}
              </div>

              <div v-if="cand.evidence" class="text-[12px] leading-relaxed break-all" style="color: var(--ink-2)">
                <span class="font-medium" style="color: var(--ink-3)">核查依据：</span>
                <span class="mono text-[11.5px]">{{ cand.evidence }}</span>
              </div>

              <div v-if="cand.impact_summary" class="text-[12px] leading-relaxed" style="color: var(--ink-2)">
                <span class="font-medium" style="color: var(--ink-3)">影响范围：</span>{{ cand.impact_summary }}
              </div>

              <!-- Concise Preview of after_payload -->
              <div
                v-if="hasContent(cand.after_payload)"
                class="px-2.5 py-2 rounded-[var(--radius-sm)] flex flex-col gap-1 text-[12px]"
                :style="afterPayloadStyle(cand.action)"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="text-[11px] font-semibold" style="color: var(--ink-3)">
                    {{ cand.action === 'dismiss' ? '− 撤回内容' : cand.action === 'add' ? '＋ 新增内容' : '目标内容预览' }}
                  </span>
                  <button
                    type="button"
                    class="text-[11px] border-0 bg-transparent cursor-pointer p-0 underline"
                    style="color: var(--ink-3)"
                    :aria-expanded="expandedRawIds.has(cand.id)"
                    @click="toggleRawJson(cand.id)"
                  >
                    {{ expandedRawIds.has(cand.id) ? '收起 JSON' : '查看原始字段' }}
                  </button>
                </div>

                <pre
                  v-if="expandedRawIds.has(cand.id)"
                  class="mono text-[11px] m-0 p-2 rounded overflow-x-auto max-h-[200px]"
                  style="background: var(--surface-code); border: 1px solid var(--rule); color: var(--ink-body)"
                >{{ formatJson(cand.after_payload) }}</pre>
                <template v-else>
                  <div
                    v-for="(line, idx) in summarizeObject(cand.after_payload)"
                    :key="idx"
                    class="leading-snug break-words"
                    style="color: var(--ink-body)"
                  >
                    <span v-if="line.label" class="font-medium" style="color: var(--ink-3)">{{ line.label }}：</span>
                    <span>{{ line.value }}</span>
                  </div>
                </template>
              </div>

              <!-- Inline Status / Conflict / Failure / Merged Banner -->
              <div
                v-if="cand.merge_status === 'conflict'"
                class="dh-alert dh-alert--danger py-1.5 px-2.5 text-[12px] flex items-start gap-1.5"
              >
                <ShieldAlert :size="14" class="shrink-0 mt-0.5" style="color: var(--dot-danger)" />
                <span>
                  <strong>基线冲突：</strong>{{ cand.merge_message || '目标记录已被修改或已有人工新决议，请重新复审或手动处理。' }}
                </span>
              </div>
              <div
                v-else-if="cand.merge_status === 'failed'"
                class="dh-alert dh-alert--danger py-1.5 px-2.5 text-[12px] flex items-start gap-1.5"
              >
                <XCircle :size="14" class="shrink-0 mt-0.5" style="color: var(--dot-danger)" />
                <span>
                  <strong>合并失败：</strong>{{ cand.merge_message || '写入目标记录失败，请检查数据状态后重试。' }}
                </span>
              </div>
              <div
                v-else-if="cand.merge_status === 'merged'"
                class="dh-alert dh-alert--ok py-1.5 px-2.5 text-[12px] flex items-start gap-1.5"
              >
                <CheckCircle2 :size="14" class="shrink-0 mt-0.5" style="color: var(--dot-ok)" />
                <span>
                  <strong>已合并</strong>
                  <span v-if="cand.merge_message"> · {{ cand.merge_message }}</span>
                  <span v-if="cand.merged_target_id" class="mono text-[11px] opacity-75 ml-1">
                    ({{ cand.merged_target_id.slice(0, 8) }})
                  </span>
                </span>
              </div>
              <div
                v-else-if="cand.merge_status === 'skipped'"
                class="dh-alert py-1.5 px-2.5 text-[12px] flex items-start gap-1.5"
                style="border-left-color: var(--dot-muted); background: var(--surface-1); color: var(--ink-2)"
              >
                <span>
                  <strong>已跳过</strong>
                  <span v-if="cand.merge_message"> · {{ cand.merge_message }}</span>
                </span>
              </div>
            </div>

            <!-- Column 3: 处理结果 -->
            <div class="min-w-0 flex flex-col gap-2 lg:items-end">
              <div class="lg:hidden text-[10.5px] font-semibold uppercase" style="color: var(--ink-3)">
                处理结果
              </div>
              <div class="flex items-center flex-wrap gap-2 lg:justify-end">
                <label
                  class="inline-flex items-center gap-1.5 text-[12px] select-none"
                  :class="isSelectable(cand) ? 'cursor-pointer' : 'opacity-50 cursor-not-allowed'"
                  :title="selectionDisabledReason(cand)"
                >
                  <input
                    type="checkbox"
                    :aria-label="'选择合并：' + cand.title"
                    :checked="selectedIdSet.has(cand.id)"
                    :disabled="!isSelectable(cand)"
                    @change="toggleSelect(cand.id)"
                  />
                  <span style="color: var(--ink-2)">
                    {{ isSelectable(cand) ? '选择合并' : disabledLabel(cand) }}
                  </span>
                </label>

                <span class="dh-tag" :class="actionTagClass(cand.action)">
                  <span class="dh-tag__dot" />{{ actionLabel(cand.action) }}
                </span>
              </div>

              <div class="flex items-center flex-wrap gap-1.5 lg:justify-end">
                <span v-if="cand.owner_role" class="dh-tag text-[11px]">
                  {{ roleLabel(cand.owner_role) }}
                </span>
                <span v-if="cand.due_stage" class="dh-tag mono text-[10.5px]">
                  {{ stageLabel(cand.due_stage) }}
                </span>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Sticky Bottom Merge Bar -->
      <div
        class="shrink-0 px-5 py-3 flex items-center justify-between flex-wrap gap-3"
        style="background: var(--surface-0); border-top: 1px solid var(--rule)"
      >
        <div class="flex items-center flex-wrap gap-2.5 text-[12.5px]">
          <span role="status" style="color: var(--ink-2)">
            已选 <strong class="mono text-[13.5px]" style="color: var(--ink)">{{ selectedCandidates.length }}</strong> 项
          </span>
          <span class="mono text-[12px]" style="color: var(--ink-3)">
            新增 {{ selectedBreakdown.add }} · 修订 {{ selectedBreakdown.revise }} · 撤回 {{ selectedBreakdown.dismiss }} · 需复核 {{ selectedBreakdown.review_needed }}
          </span>
          <span
            v-if="preview?.frozen"
            class="dh-tag dh-tag--open text-[11px]"
            :title="`需求当前处于 ${stageLabel(preview.current_stage)}（已冻结阶段），合并后请同步评估下游规格与任务`"
          >
            <span class="dh-tag__dot" />需求已冻结（{{ stageLabel(preview.current_stage) }}），请审慎合并
          </span>
        </div>

        <div class="flex items-center gap-2">
          <button
            v-if="selectedCandidates.length"
            type="button"
            class="dh-btn dh-btn--ghost dh-btn--sm"
            :disabled="merging"
            @click="selectedIds = []"
          >
            清空选择
          </button>
          <button
            type="button"
            class="dh-btn dh-btn--primary"
            :disabled="!selectedCandidates.length || merging"
            @click="openMergeDialog"
          >
            <CheckCheck :size="14" />
            <span>合并选中项 ({{ selectedCandidates.length }})</span>
          </button>
        </div>
      </div>
    </template>

    <!-- Pre-Merge Impact Preview & Post-Merge Result Dialog -->
    <UiDialog
      :open="mergeDialogOpen"
      :title="mergeResponse ? '复审差异合并结果' : '合并前影响确认'"
      wide
      @update:open="handleMergeDialogOpen"
    >
      <!-- Phase 1: Impact Preview Confirmation -->
      <div v-if="!mergeResponse" class="flex flex-col gap-3.5">
        <div
          v-if="preview?.frozen"
          class="dh-alert dh-alert--warn text-[12.5px] flex items-start gap-2"
        >
          <AlertTriangle :size="15" class="shrink-0 mt-0.5" style="color: var(--dot-open)" />
          <span>
            当前需求处于 <strong>{{ stageLabel(preview.current_stage) }}</strong>（已冻结阶段）。合并所选变更后，请留意同步刷新规格基线与实施计划。
          </span>
        </div>

        <div class="flex items-center flex-wrap gap-2 text-[12.5px]" style="color: var(--ink-2)">
          <span>即将把以下 <strong class="mono" style="color: var(--ink)">{{ selectedCandidates.length }}</strong> 项候选变更正式合并到需求工作区：</span>
          <span class="dh-tag dh-tag--clarified">新增 {{ selectedBreakdown.add }}</span>
          <span class="dh-tag dh-tag--awaiting">修订 {{ selectedBreakdown.revise }}</span>
          <span class="dh-tag dh-tag--stale">撤回 {{ selectedBreakdown.dismiss }}</span>
          <span class="dh-tag dh-tag--open">需复核 {{ selectedBreakdown.review_needed }}</span>
        </div>

        <div
          class="max-h-[340px] overflow-y-auto rounded-[var(--radius)] divide-y"
          style="border: 1px solid var(--rule); border-color: var(--rule)"
        >
          <div
            v-for="cand in selectedCandidates"
            :key="cand.id"
            class="p-3 flex flex-col gap-1 text-[12.5px]"
            style="border-color: var(--rule)"
          >
            <div class="flex items-center flex-wrap gap-1.5">
              <span class="dh-tag" :class="actionTagClass(cand.action)">
                <span class="dh-tag__dot" />{{ actionLabel(cand.action) }}
              </span>
              <span class="dh-tag text-[11px]">{{ targetTypeLabel(cand.target_type) }}</span>
              <span v-if="cand.target_code" class="mono text-[11.5px] font-semibold" style="color: var(--accent)">
                {{ cand.target_code }}
              </span>
              <span class="font-medium" style="color: var(--ink)">{{ cand.title }}</span>
            </div>
            <div v-if="cand.impact_summary || cand.reason" class="text-[12px]" style="color: var(--ink-3)">
              {{ cand.impact_summary || cand.reason }}
            </div>
          </div>
        </div>

        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" :disabled="merging" @click="mergeDialogOpen = false">
            取消
          </button>
          <button
            type="button"
            class="dh-btn dh-btn--primary"
            :disabled="merging || !selectedCandidates.length"
            @click="confirmMerge"
          >
            {{ merging ? '正在合并…' : `确认合并 (${selectedCandidates.length} 项)` }}
          </button>
        </div>
      </div>

      <!-- Phase 2: Post-Merge Per-Item Result Summary -->
      <div v-else class="flex flex-col gap-3.5">
        <div class="flex items-center flex-wrap gap-2 text-[12.5px]">
          <span class="dh-tag dh-tag--clarified">
            <span class="dh-tag__dot" />成功合并 {{ mergeResultStats.merged }}
          </span>
          <span v-if="mergeResultStats.conflict > 0" class="dh-tag dh-tag--stale">
            <span class="dh-tag__dot" />冲突 {{ mergeResultStats.conflict }}
          </span>
          <span v-if="mergeResultStats.failed > 0" class="dh-tag dh-tag--stale">
            <span class="dh-tag__dot" />失败 {{ mergeResultStats.failed }}
          </span>
          <span v-if="mergeResultStats.skipped > 0" class="dh-tag">
            跳过 {{ mergeResultStats.skipped }}
          </span>
        </div>

        <div
          class="max-h-[360px] overflow-y-auto rounded-[var(--radius)] divide-y"
          style="border: 1px solid var(--rule)"
        >
          <div
            v-for="item in mergeResponse.results"
            :key="item.candidate_id"
            class="p-3 flex items-start justify-between gap-3 text-[12.5px]"
            style="border-color: var(--rule)"
          >
            <div class="min-w-0 flex flex-col gap-1">
              <div class="flex items-center flex-wrap gap-1.5">
                <span class="dh-tag" :class="mergeStatusClass(item.status)">
                  <span class="dh-tag__dot" />{{ mergeStatusLabel(item.status) }}
                </span>
                <span class="dh-tag text-[11px]">{{ targetTypeLabel(item.target_type) }}</span>
                <span class="dh-tag text-[11px]" :class="actionTagClass(item.action)">
                  {{ actionLabel(item.action) }}
                </span>
                <span class="font-medium" style="color: var(--ink)">
                  {{ candidateTitleById(item.candidate_id) }}
                </span>
              </div>
              <div v-if="item.message" class="text-[12px]" style="color: var(--ink-2)">
                {{ item.message }}
              </div>
            </div>
            <span v-if="item.target_id" class="mono text-[11px] shrink-0" style="color: var(--ink-3)">
              {{ item.target_id.slice(0, 8) }}
            </span>
          </div>
        </div>

        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn dh-btn--primary" @click="closeMergeDialog">
            完成
          </button>
        </div>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import {
  AlertTriangle,
  Check,
  CheckCheck,
  CheckCircle2,
  Copy,
  GitCompare,
  RefreshCw,
  ShieldAlert,
  Terminal,
  XCircle,
} from 'lucide-vue-next';
import {
  devhubApi,
  STAGES,
  type ReauditPreview,
  type ReviewBatch,
  type ReviewBatchStats,
  type ReviewCandidate,
  type ReviewMergeResponse,
} from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const props = defineProps<{
  reqId: string;
  reqKey?: string;
}>();

const emit = defineEmits<{
  (e: 'merged'): void;
  (e: 'pending-count', count: number): void;
}>();

const app = useAppStore();

const loadingPreview = ref(false);
const loadingBatch = ref(false);
const preview = ref<ReauditPreview | null>(null);
const batches = ref<ReviewBatch[]>([]);
const selectedBatchId = ref('');
const activeBatch = ref<ReviewBatch | null>(null);
const candidates = ref<ReviewCandidate[]>([]);
const batchStats = ref<ReviewBatchStats | null>(null);

type ActionFilterKey = 'actionable' | 'add' | 'revise' | 'dismiss' | 'review_needed' | 'keep' | 'all';
const actionFilter = ref<ActionFilterKey>('actionable');
const targetTypeFilter = ref('');
const selectedIds = ref<string[]>([]);
const expandedRawIds = ref<Set<string>>(new Set());

const copiedCmd = ref(false);
const mergeDialogOpen = ref(false);
const merging = ref(false);
const mergeResponse = ref<ReviewMergeResponse | null>(null);

const selectedIdSet = computed(() => new Set(selectedIds.value));

const baselinePrdHash = computed(() => activeBatch.value?.prd_hash || preview.value?.baseline?.prd_hash || '');
const baselineSkillVersion = computed(
  () => activeBatch.value?.skill_version || preview.value?.baseline?.skill_version || '',
);
const baselineCodeCommit = computed(
  () => activeBatch.value?.code_commit || preview.value?.baseline?.code_commit || '',
);

const displayTriggerReasons = computed(() => {
  const list = activeBatch.value?.trigger_reasons?.length
    ? activeBatch.value.trigger_reasons
    : preview.value?.trigger_reasons || [];
  return list.filter(Boolean);
});

const uncheckedSources = computed(() => activeBatch.value?.unchecked_sources || []);

const existingCountEntries = computed(() =>
  Object.entries(preview.value?.existing_counts || {}).filter(([, count]) => typeof count === 'number'),
);

const reauditCommand = computed(() => `$devhub reaudit ${props.reqKey || props.reqId || 'REQ-KEY'}`);

const exclusiveCounts = computed(() => {
  const counts = { add: 0, revise: 0, dismiss: 0, review_needed: 0, keep: 0 };
  for (const c of candidates.value) {
    if (c.action === 'add') counts.add++;
    else if (c.action === 'revise') counts.revise++;
    else if (c.action === 'dismiss') counts.dismiss++;
    else if (c.action === 'review_needed') counts.review_needed++;
    else if (c.action === 'keep') counts.keep++;
  }
  return counts;
});

const pendingActionableCount = computed(
  () => candidates.value.filter((c) => c.action !== 'keep' && c.merge_status === 'pending').length,
);

watch(
  pendingActionableCount,
  (val) => {
    emit('pending-count', val);
  },
  { immediate: true },
);

const scopedByType = computed(() => {
  if (!targetTypeFilter.value) return candidates.value;
  return candidates.value.filter((c) => c.target_type === targetTypeFilter.value);
});

const actionTabs = computed(() => {
  const list = scopedByType.value;
  return [
    { key: 'actionable' as const, label: '需处理', count: list.filter((c) => c.action !== 'keep').length },
    { key: 'add' as const, label: '新增建议', count: list.filter((c) => c.action === 'add').length },
    { key: 'revise' as const, label: '修订建议', count: list.filter((c) => c.action === 'revise').length },
    { key: 'dismiss' as const, label: '撤回建议', count: list.filter((c) => c.action === 'dismiss').length },
    { key: 'review_needed' as const, label: '需复核', count: list.filter((c) => c.action === 'review_needed').length },
    { key: 'keep' as const, label: '保留记录', count: list.filter((c) => c.action === 'keep').length },
    { key: 'all' as const, label: '全部', count: list.length },
  ];
});

const filteredCandidates = computed(() => {
  return scopedByType.value.filter((c) => {
    if (actionFilter.value === 'all') return true;
    if (actionFilter.value === 'actionable') return c.action !== 'keep';
    return c.action === actionFilter.value;
  });
});

function isSelectable(c: ReviewCandidate) {
  return c.action !== 'keep' && c.merge_status === 'pending';
}

const selectableVisibleIds = computed(() =>
  filteredCandidates.value.filter(isSelectable).map((c) => c.id),
);

const selectedVisibleCount = computed(() =>
  selectableVisibleIds.value.filter((id) => selectedIdSet.value.has(id)).length,
);

const allVisibleSelected = computed(
  () => selectableVisibleIds.value.length > 0 && selectedVisibleCount.value === selectableVisibleIds.value.length,
);

const someVisibleSelected = computed(
  () => selectedVisibleCount.value > 0 && selectedVisibleCount.value < selectableVisibleIds.value.length,
);

const selectedCandidates = computed(() =>
  candidates.value.filter((c) => selectedIdSet.value.has(c.id) && isSelectable(c)),
);

const selectedBreakdown = computed(() => {
  const counts = { add: 0, revise: 0, dismiss: 0, review_needed: 0 };
  for (const c of selectedCandidates.value) {
    if (c.action === 'add') counts.add++;
    else if (c.action === 'revise') counts.revise++;
    else if (c.action === 'dismiss') counts.dismiss++;
    else if (c.action === 'review_needed') counts.review_needed++;
  }
  return counts;
});

const mergeResultStats = computed(() => {
  const res = { merged: 0, conflict: 0, failed: 0, skipped: 0 };
  for (const r of mergeResponse.value?.results || []) {
    if (r.status === 'merged') res.merged++;
    else if (r.status === 'conflict') res.conflict++;
    else if (r.status === 'failed') res.failed++;
    else if (r.status === 'skipped') res.skipped++;
  }
  return res;
});

function shortHash(h?: string) {
  if (!h) return '—';
  return h.length > 8 ? h.slice(0, 8) : h;
}

function formatTime(t?: string) {
  return t ? t.replace('T', ' ').slice(0, 19) : '';
}

function stageLabel(key: string) {
  if (!key) return '—';
  return STAGES.find((s) => s.key === key)?.label || key;
}

const ROLE_LABELS: Record<string, string> = {
  product: '产品',
  dev: '研发',
  backend: '后端',
  frontend: '前端',
  be: '后端',
  fe: '前端',
  qa: '测试',
  test: '测试',
  pm: '产品',
  design: '设计',
  dba: 'DBA',
  ops: '运维',
  arch: '架构',
  other: '其他',
};

function roleLabel(role: string) {
  return ROLE_LABELS[role] || role;
}

const TARGET_TYPE_LABELS: Record<string, string> = {
  entry: '业务澄清',
  verification: '待核实',
  source_coverage: '来源覆盖',
  change_point: '变更点',
  acceptance: '验收标准',
  assumption: '风险假设',
};

function targetTypeLabel(t: string) {
  return TARGET_TYPE_LABELS[t] || t;
}

const EXISTING_COUNT_LABELS: Record<string, string> = {
  entries: '澄清条目',
  entry: '澄清条目',
  entry_dismissed: '已撤回条目',
  verifications: '待核实项',
  verification: '待核实项',
  source_coverage: '来源覆盖',
  change_points: '变更点',
  change_point: '变更点',
  assumptions: '风险假设',
  assumption: '风险假设',
  acceptances: '验收标准',
  acceptance: '验收标准',
};

function existingCountLabel(k: string) {
  return EXISTING_COUNT_LABELS[k] || k;
}

const TRIGGER_LABELS: Record<string, string> = {
  prd_changed: '原文变化',
  skill_upgraded: '规则升级',
  skill_changed: '规则升级',
  code_drift: '代码依据变化',
  code_changed: '代码依据变化',
  code_drifted: '代码依据变化',
  no_baseline: '无历史基线',
  no_history: '无历史基线',
};

function triggerLabel(r: string) {
  return TRIGGER_LABELS[r] || r;
}

function isNeutralTrigger(r: string) {
  const lbl = triggerLabel(r);
  return lbl === '无历史基线';
}

function batchStatusLabel(s: string) {
  return (
    ({
      draft: '待合并',
      partial: '部分合并',
      merged: '已合并',
      archived: '已归档',
    } as Record<string, string>)[s] || s
  );
}

function batchStatusClass(s: string) {
  if (s === 'merged') return 'dh-tag--clarified';
  if (s === 'draft' || s === 'partial') return 'dh-tag--open';
  return '';
}

function formatBatchOption(b: ReviewBatch) {
  const time = b.reviewed_at ? formatTime(b.reviewed_at).slice(5, 16) : b.id.slice(0, 8);
  const ver = b.req_version ? `${b.req_version} · ` : '';
  return `${ver}${time} · ${batchStatusLabel(b.status)} (${b.id.slice(0, 6)})`;
}

function actionLabel(a: string) {
  return (
    ({
      add: '新增',
      revise: '修订',
      dismiss: '撤回',
      review_needed: '需复核',
      keep: '保留',
    } as Record<string, string>)[a] || a
  );
}

function actionTagClass(a: string) {
  if (a === 'add') return 'dh-tag--clarified';
  if (a === 'revise') return 'dh-tag--awaiting';
  if (a === 'dismiss') return 'dh-tag--stale';
  if (a === 'review_needed') return 'dh-tag--open';
  return '';
}

function mergeStatusLabel(s: string) {
  return (
    ({
      pending: '待处理',
      merged: '已合并',
      skipped: '已跳过',
      conflict: '基线冲突',
      failed: '合并失败',
    } as Record<string, string>)[s] || s
  );
}

function mergeStatusClass(s: string) {
  if (s === 'merged') return 'dh-tag--clarified';
  if (s === 'conflict' || s === 'failed') return 'dh-tag--stale';
  return '';
}

function disabledLabel(c: ReviewCandidate) {
  if (c.action === 'keep') return '保留无需合并';
  return mergeStatusLabel(c.merge_status);
}

function selectionDisabledReason(c: ReviewCandidate) {
  if (c.action === 'keep') return '「保留」记录无需执行合并';
  if (c.merge_status === 'merged') return '该候选已完成合并';
  if (c.merge_status === 'skipped') return '该候选已被跳过';
  if (c.merge_status === 'conflict') return '存在基线冲突，请重新复审或手动调整';
  if (c.merge_status === 'failed') return '该候选上次合并失败';
  return '勾选以纳入本次合并';
}

function afterPayloadStyle(action: string) {
  if (action === 'add') {
    return {
      background: 'var(--diff-add-bg)',
      border: '1px solid var(--rule)',
    };
  }
  if (action === 'dismiss') {
    return {
      background: 'var(--diff-del-bg)',
      border: '1px solid var(--rule)',
    };
  }
  return {
    background: 'var(--surface-1)',
    border: '1px solid var(--rule)',
  };
}

function hasContent(val: any): boolean {
  if (val === null || val === undefined) return false;
  if (typeof val === 'string') return val.trim().length > 0;
  if (Array.isArray(val)) return val.length > 0;
  if (typeof val === 'object') return Object.keys(val).length > 0;
  return true;
}

const FIELD_LABELS: Record<string, string> = {
  code: '编号',
  title: '标题',
  state: '状态',
  status: '状态',
  severity: '严重度',
  group_key: '分组',
  source_ref: '来源引用',
  body_md: '正文',
  conclusion: '结论',
  fact_needed: '待核实事实',
  required_material: '所需材料',
  owner_role: '负责角色',
  due_stage: '截止阶段',
  impact: '影响',
  result: '核实结果',
  source_key: '来源标识',
  source_kind: '来源类型',
  cp_refs: '关联变更点',
  note: '备注',
  type: '类型',
  req_text: '需求描述',
  current: '现状',
  target: '目标',
  gap: '差距/冲突',
  cost_if_wrong: '错误代价',
  statement: '假设陈述',
  reason: '原因',
  dismissed_reason: '撤回理由',
  criteria: '验收标准',
  description: '说明',
};

const PRIORITY_KEYS = [
  'title',
  'fact_needed',
  'req_text',
  'statement',
  'source_key',
  'criteria',
  'state',
  'status',
  'severity',
  'type',
  'group_key',
  'current',
  'target',
  'gap',
  'conclusion',
  'dismissed_reason',
  'body_md',
  'note',
  'impact',
  'source_ref',
];

function summarizeObject(obj: any): Array<{ label?: string; value: string; strong?: boolean }> {
  if (!obj) return [];
  if (typeof obj === 'string') {
    return [{ value: truncate(obj, 220) }];
  }
  if (typeof obj !== 'object') {
    return [{ value: String(obj) }];
  }
  const entries: Array<{ label?: string; value: string; strong?: boolean }> = [];
  const seen = new Set<string>();

  const pushKey = (k: string, strong = false) => {
    if (seen.has(k) || !(k in obj)) return;
    const raw = obj[k];
    if (raw === null || raw === undefined || raw === '') return;
    if (Array.isArray(raw) && !raw.length) return;
    seen.add(k);
    const valStr = Array.isArray(raw)
      ? raw.join(', ')
      : typeof raw === 'object'
        ? JSON.stringify(raw)
        : String(raw);
    entries.push({
      label: FIELD_LABELS[k] || k,
      value: truncate(valStr.replace(/\s+/g, ' ').trim(), 180),
      strong,
    });
  };

  for (const k of PRIORITY_KEYS) {
    if (entries.length >= 5) break;
    pushKey(k, k === 'title' || k === 'fact_needed' || k === 'req_text' || k === 'statement');
  }
  if (entries.length < 4) {
    for (const k of Object.keys(obj)) {
      if (entries.length >= 5) break;
      if (k === 'id' || k === 'req_id' || k === 'entry_id' || k === 'created_at' || k === 'updated_at') continue;
      pushKey(k);
    }
  }
  return entries.length ? entries : [{ value: truncate(JSON.stringify(obj), 180) }];
}

function truncate(str: string, max: number) {
  return str.length > max ? `${str.slice(0, max)}…` : str;
}

function formatJson(val: any) {
  try {
    return JSON.stringify(val, null, 2);
  } catch {
    return String(val);
  }
}

function toggleRawJson(id: string) {
  const next = new Set(expandedRawIds.value);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  expandedRawIds.value = next;
}

function toggleSelect(id: string) {
  if (selectedIdSet.value.has(id)) {
    selectedIds.value = selectedIds.value.filter((x) => x !== id);
  } else {
    selectedIds.value = [...selectedIds.value, id];
  }
}

function toggleSelectAllVisible() {
  if (allVisibleSelected.value) {
    const visibleSet = new Set(selectableVisibleIds.value);
    selectedIds.value = selectedIds.value.filter((id) => !visibleSet.has(id));
  } else {
    const merged = new Set([...selectedIds.value, ...selectableVisibleIds.value]);
    selectedIds.value = Array.from(merged);
  }
}

function resetDiffFilters() {
  actionFilter.value = 'all';
  targetTypeFilter.value = '';
}

function copyReauditCommand() {
  navigator.clipboard?.writeText(reauditCommand.value);
  copiedCmd.value = true;
  app.notify(`已复制增量复审指令：${reauditCommand.value}`);
  window.setTimeout(() => {
    copiedCmd.value = false;
  }, 2000);
}

function candidateTitleById(id: string) {
  const found = candidates.value.find((c) => c.id === id);
  if (!found) return id.slice(0, 8);
  return found.target_code ? `${found.target_code} · ${found.title}` : found.title;
}

function openMergeDialog() {
  if (!selectedCandidates.value.length) return;
  mergeResponse.value = null;
  mergeDialogOpen.value = true;
}

function handleMergeDialogOpen(val: boolean) {
  if (!val && merging.value) return;
  mergeDialogOpen.value = val;
  if (!val) mergeResponse.value = null;
}

function closeMergeDialog() {
  mergeDialogOpen.value = false;
  mergeResponse.value = null;
}

function buildIdempotencyKey(batchId: string) {
  const rand =
    typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
      ? crypto.randomUUID()
      : `${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
  return `merge-${batchId.slice(0, 8)}-${rand}`;
}

// Reuse the request key if the response was lost. A different selection is a new operation.
const pendingMergeKeys = new Map<string, string>();
async function confirmMerge() {
  if (merging.value || !activeBatch.value || !selectedCandidates.value.length) return;
  merging.value = true;
  try {
    const ids = selectedCandidates.value.map((c) => c.id).sort();
    const signature = JSON.stringify([activeBatch.value.id, ids]);
    const requestKey = pendingMergeKeys.get(signature) ?? buildIdempotencyKey(activeBatch.value.id);
    pendingMergeKeys.set(signature, requestKey);
    const res = await devhubApi.mergeReviewBatch(activeBatch.value.id, {
      candidate_ids: ids,
      idempotency_key: requestKey,
    });
    pendingMergeKeys.delete(signature);
    if (activeBatch.value?.id !== res.batch?.id) return;
    mergeResponse.value = res;
    if (res.batch) {
      activeBatch.value = res.batch;
      batches.value = batches.value.map((b) => (b.id === res.batch.id ? res.batch : b));
    }
    if (res.candidates) {
      candidates.value = res.candidates;
    }
    selectedIds.value = selectedIds.value.filter((id) => {
      const c = candidates.value.find((x) => x.id === id);
      return c ? isSelectable(c) : false;
    });

    const mergedNum = (res.results || []).filter((r) => r.status === 'merged').length;
    const conflictNum = (res.results || []).filter((r) => r.status === 'conflict').length;
    const failedNum = (res.results || []).filter((r) => r.status === 'failed').length;
    if (conflictNum > 0 || failedNum > 0) {
      app.notify(`合并完成：成功 ${mergedNum}，冲突 ${conflictNum}，失败 ${failedNum}`, 'danger');
    } else {
      app.notify(`已成功合并 ${mergedNum} 项复审变更`);
    }
    emit('merged');
  } catch (e: any) {
    app.notify(e?.message || '合并失败', 'danger');
  } finally {
    merging.value = false;
  }
}

async function loadBatchDetail(batchId: string) {
  if (!batchId) {
    activeBatch.value = null;
    candidates.value = [];
    batchStats.value = null;
    selectedIds.value = [];
    return;
  }
  loadingBatch.value = true;
  try {
    const detail = await devhubApi.getReviewBatch(batchId);
    activeBatch.value = detail.batch;
    candidates.value = detail.candidates || [];
    batchStats.value = detail.stats || null;
    selectedIds.value = [];
    expandedRawIds.value = new Set();
  } catch (e: any) {
    app.notify(e?.message || '加载复审批次失败', 'danger');
    activeBatch.value = null;
    candidates.value = [];
    batchStats.value = null;
  } finally {
    loadingBatch.value = false;
  }
}

async function refreshAll() {
  if (!props.reqId) return;
  loadingPreview.value = true;
  try {
    const prev = await devhubApi.previewReaudit(props.reqId);
    preview.value = prev;
    const list = prev.batches?.length ? prev.batches : prev.latest_batch ? [prev.latest_batch] : [];
    batches.value = list;
    const nextBatchId =
      (selectedBatchId.value && list.some((b) => b.id === selectedBatchId.value)
        ? selectedBatchId.value
        : prev.latest_batch?.id || list[0]?.id) || '';
    if (nextBatchId !== selectedBatchId.value) {
      selectedBatchId.value = nextBatchId;
    } else {
      await loadBatchDetail(nextBatchId);
    }
  } catch (e: any) {
    app.notify(e?.message || '获取复审基线失败', 'danger');
  } finally {
    loadingPreview.value = false;
  }
}

watch(selectedBatchId, (id) => {
  loadBatchDetail(id);
});

watch(
  () => props.reqId,
  () => {
    selectedBatchId.value = '';
    activeBatch.value = null;
    candidates.value = [];
    refreshAll();
  },
);

onMounted(() => {
  refreshAll();
});
</script>

<style scoped>
.count-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  padding: 0 8px;
  border-radius: 999px;
  border: 1px solid var(--rule);
  background: var(--surface-0);
  color: var(--ink-2);
  font-size: 11.5px;
  cursor: pointer;
  min-height: var(--nav-height);
  transition: background var(--motion), border-color var(--motion), color var(--motion);
}
.count-chip:hover {
  border-color: var(--rule-strong);
  color: var(--ink);
}
.count-chip.is-active {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--accent);
}
.count-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  flex-shrink: 0;
}
.filter-tab {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  padding: 0 9px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--ink-3);
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
  min-height: var(--nav-height);
  transition: background var(--motion), border-color var(--motion), color var(--motion);
}
.filter-tab:hover {
  background: var(--surface-1);
  color: var(--ink);
}
.filter-tab.is-active {
  background: var(--surface-2);
  color: var(--ink);
  font-weight: 600;
}
.diff-row {
  border-bottom: 1px solid var(--rule);
  transition: background var(--motion);
}
.diff-row:last-child {
  border-bottom: none;
}
.diff-row:hover {
  background: var(--surface-1);
}
.diff-row.is-selected {
  background: var(--accent-soft);
}
.diff-row.is-muted { color: var(--ink-2); }
@media (pointer: coarse) {
  .filter-tab, .count-chip, .diff-row label { min-height: 44px; }
}
</style>
