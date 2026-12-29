<template>
  <div class="h-dvh flex flex-col overflow-hidden">
    <!-- Integrated Top View Switcher (业务澄清 | 待核实 N | 来源覆盖 N | 复审差异 N) -->
    <div
      class="shrink-0 px-4 py-2 flex items-center justify-between flex-wrap gap-2"
      style="background: var(--surface-0); border-bottom: 1px solid var(--rule)"
    >
      <div
        class="inline-flex items-center p-0.5 rounded-[var(--radius)]"
        style="background: var(--surface-2)"
        role="tablist"
        aria-label="澄清工作台视图切换"
      >
        <button
          type="button"
          role="tab"
          :aria-selected="activeView === 'clarify'"
          class="view-tab-btn"
          :class="{ 'is-active': activeView === 'clarify' }"
          @click="switchView('clarify')"
        >
          <span>业务澄清</span>
          <span class="mono text-[11px] opacity-75">{{ clarifiedCount }}/{{ activeEntriesCount }}</span>
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="activeView === 'verifications'"
          class="view-tab-btn"
          :class="{ 'is-active': activeView === 'verifications' }"
          @click="switchView('verifications')"
        >
          <span>待核实</span>
          <span
            class="mono text-[11px] px-1.5 rounded-full"
            :style="
              pendingVerificationCount > 0
                ? { background: 'var(--alert-warn-bg)', color: 'var(--dot-open)' }
                : { opacity: '0.7' }
            "
          >
            {{ pendingVerificationCount }}
          </span>
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="activeView === 'source_coverage'"
          class="view-tab-btn"
          :class="{ 'is-active': activeView === 'source_coverage' }"
          @click="switchView('source_coverage')"
        >
          <span>来源覆盖</span>
          <span
            class="mono text-[11px] px-1.5 rounded-full"
            :style="
              sourceCoverageWarningCount > 0
                ? { background: 'var(--alert-danger-bg)', color: 'var(--dot-danger)' }
                : { opacity: '0.7' }
            "
          >
            {{ sourceCoverageItems.length }}
          </span>
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="activeView === 'reaudit'"
          class="view-tab-btn"
          :class="{ 'is-active': activeView === 'reaudit' }"
          @click="switchView('reaudit')"
        >
          <span>复审差异</span>
          <span
            class="mono text-[11px] px-1.5 rounded-full"
            :style="
              reauditPendingCount > 0
                ? { background: 'var(--alert-warn-bg)', color: 'var(--dot-open)' }
                : { opacity: '0.7' }
            "
          >
            {{ reauditPendingCount }}
          </span>
        </button>
      </div>

      <div class="flex items-center flex-wrap gap-2">
        <div v-if="activeView === 'clarify'" class="flex items-center gap-2 text-[12px]" style="color: var(--ink-2)">
          <span>已澄清</span>
          <div class="w-[72px] h-1.5 rounded-full overflow-hidden" style="background: var(--surface-2)">
            <div class="h-full transition-all" :style="{ width: `${progressPercent}%`, background: 'var(--accent)' }" />
          </div>
          <span class="mono">{{ clarifiedCount }}/{{ activeEntriesCount }}</span>
          <span v-if="awaitingCount > 0" class="dh-tag dh-tag--awaiting">
            <span class="dh-tag__dot" />{{ awaitingCount }} 待回复
          </span>
        </div>

        <router-link :to="`/reqs/${reqId}/prd`" class="dh-btn dh-btn--sm">
          <FileText :size="13" />
          <span>PRD 文档</span>
        </router-link>
        <template v-if="activeView === 'clarify'">
          <button type="button" class="dh-btn dh-btn--sm" @click="showAssumptions = !showAssumptions">
            <Sparkles :size="13" />
            <span>假设 ({{ unverifiedAssumptions }})</span>
          </button>
          <button
            v-if="unappliedClarifiedCount > 0"
            type="button"
            class="dh-btn dh-btn--primary dh-btn--sm"
            title="将所有已澄清结论一键合入 req_spec 基线并移交开发"
            @click="handoffOpen = true"
          >
            <CheckCheck :size="13" />
            <span>合入规格移交开发 ({{ unappliedClarifiedCount }})</span>
          </button>
          <button type="button" class="dh-btn dh-btn--sm" @click="openCreateModal">
            <Plus :size="13" />
            <span>新建澄清</span>
          </button>
        </template>
      </div>
    </div>

    <!-- Verification Sub-View -->
    <VerificationPanel
      v-if="activeView === 'verifications'"
      :req-id="reqId"
      :items="verifications"
      :change-points="changePoints"
      :existing-groups="groups.map((g) => g.key)"
      :loading="loadingVerifications"
      @refresh="refreshVerifications"
      @jump-entry="handleJumpToEntry"
    />

    <!-- Source Coverage Sub-View -->
    <SourceCoveragePanel
      v-else-if="activeView === 'source_coverage'"
      :req-id="reqId"
      :items="sourceCoverageItems"
      :change-points="changePoints"
      :loading="loadingSourceCoverage"
      @refresh="refreshSourceCoverage"
    />

    <!-- Incremental Reaudit Diff Sub-View -->
    <ReauditDiffPanel
      v-else-if="activeView === 'reaudit'"
      :req-id="reqId"
      :req-key="currentReqKey"
      @merged="handleReauditMerged"
      @pending-count="reauditPendingCount = $event"
    />

    <!-- Default Clarify Workbench View -->
    <template v-else>
    <!-- Horizontal Group Rail (spec-clarify style) -->
    <nav
      class="shrink-0 flex flex-wrap items-center gap-1.5 px-4 py-1.5"
      style="background: var(--surface-1); border-bottom: 1px solid var(--rule)"
      aria-label="模块分组"
    >
      <span class="text-[11px] font-semibold mr-1" style="color: var(--ink-3)">模块</span>
      <button
        type="button"
        class="group-pill"
        :class="{ 'is-active': selectedGroup === '' }"
        @click="selectedGroup = ''"
      >
        <span>全部</span>
        <span class="mono text-[11px] opacity-75">{{ clarifiedCount }}/{{ activeEntriesCount }}</span>
      </button>
      <button
        v-for="g in groups"
        :key="g.key"
        type="button"
        class="group-pill"
        :class="{ 'is-active': selectedGroup === g.key }"
        @click="selectedGroup = g.key"
      >
        <span>{{ g.key }}</span>
        <span class="mono text-[11px] opacity-75">{{ g.done }}/{{ g.total }}</span>
      </button>
    </nav>

    <!-- Batch Action Strip (when items checked) -->
    <div
      v-if="batchSelectedIds.length"
      class="shrink-0 px-4 py-1.5 flex items-center justify-between gap-2 text-[12px]"
      style="background: var(--accent-soft); border-bottom: 1px solid var(--rule)"
    >
      <span>已勾选 <strong class="mono">{{ batchSelectedIds.length }}</strong> 条已澄清项</span>
      <div class="flex items-center gap-2">
        <button type="button" class="dh-btn dh-btn--sm" @click="batchSelectedIds = []">取消选择</button>
        <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" :disabled="submitting" @click="batchMarkApplied">
          <CheckCheck :size="13" />
          <span>批量标记已落地 (applied)</span>
        </button>
      </div>
    </div>

    <!-- Master-Detail Panes -->
    <div class="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-[var(--master-width)_minmax(0,1fr)] overflow-hidden">
      <!-- Left Master Queue -->
      <aside
        class="flex flex-col min-h-0"
        style="background: var(--surface-1); border-right: 1px solid var(--rule)"
      >
        <div class="shrink-0 px-3 pb-2.5 flex flex-col gap-2" style="border-bottom: 1px solid var(--rule)">
          <nav class="flex items-stretch gap-3 h-10 -mx-3 px-3 overflow-x-auto" style="border-bottom: 1px solid var(--rule)">
            <button
              v-for="tab in statusTabs"
              :key="tab.key"
              type="button"
              class="status-tab"
              :class="{ 'is-active': statusFilter === tab.key }"
              @click="statusFilter = tab.key"
            >
              <span>{{ tab.label }}</span>
              <span class="mono text-[11px] opacity-70">{{ tab.count }}</span>
            </button>
          </nav>

          <div class="relative">
            <input
              ref="searchInputRef"
              v-model="keyword"
              class="dh-input h-8 text-[12.5px] pr-7"
              type="search"
              placeholder="搜索编号、标题或引用…"
            />
            <span class="dh-kbd absolute right-2 top-1.5 pointer-events-none">/</span>
          </div>

          <div class="flex items-center gap-1.5">
            <select v-model="severityFilter" class="dh-select h-8 py-0 px-2 text-[12px]">
              <option value="">全部严重度</option>
              <option value="blocking">阻塞</option>
              <option value="high">高</option>
              <option value="medium">中</option>
              <option value="low">低</option>
            </select>
            <select v-model="appliedFilter" class="dh-select h-8 py-0 px-2 text-[12px]">
              <option value="">全部落地状态</option>
              <option value="unapplied">未落地</option>
              <option value="applied">已落地</option>
            </select>
            <button v-if="hasActiveFilter" type="button" class="dh-btn dh-btn--ghost dh-btn--sm" @click="resetFilters">
              重置
            </button>
          </div>
        </div>

        <div class="flex-1 overflow-y-auto">
          <div v-if="loadingEntries" class="p-8 text-center text-[13px]" style="color: var(--ink-3)">加载中…</div>
          <div v-else-if="!filteredEntries.length" class="p-10 text-center flex flex-col items-center" style="color: var(--ink-3)">
            <div
              class="w-10 h-10 rounded-xl flex items-center justify-center mb-2.5"
              style="background: var(--surface-2); color: var(--ink-3)"
            >
              <CheckCheck :size="18" />
            </div>
            <p class="m-0 text-[13px] font-medium" style="color: var(--ink-2)">当前筛选下暂无条目</p>
            <p class="mt-1 mb-3 text-[12px]">可切换状态标签，或新建一条待确认问题。</p>
            <button type="button" class="dh-btn dh-btn--sm" @click="openCreateModal">
              <Plus :size="13" />
              <span>新建澄清条目</span>
            </button>
          </div>

          <div
            v-for="item in filteredEntries"
            :key="item.entry_id"
            class="queue-item"
            :class="{
              'is-selected': selectedEntry?.entry_id === item.entry_id,
              'opacity-75': item.state === 'dismissed',
            }"
            @click="selectEntry(item)"
          >
            <div class="flex items-center justify-between gap-1.5">
              <div class="flex items-center gap-1.5">
                <input
                  v-if="item.state === 'clarified' && !item.applied"
                  type="checkbox"
                  :checked="batchSelectedIds.includes(item.entry_id)"
                  title="勾选以批量标记已落地"
                  @click.stop
                  @change="toggleBatch(item.entry_id)"
                />
                <span class="mono text-[11px] font-semibold" style="color: var(--ink-2)">{{ item.code }}</span>
              </div>
              <div class="flex items-center gap-1">
                <span class="dh-tag" :class="`dh-tag--${item.severity}`">{{ severityLabel(item.severity) }}</span>
                <span class="dh-tag" :class="`dh-tag--${item.state}`">
                  <span class="dh-tag__dot" />{{ stateLabel(item.state) }}
                </span>
              </div>
            </div>
            <div class="text-[13px] font-medium leading-snug">{{ item.title }}</div>
            <div
              v-if="item.state === 'dismissed' && item.dismissed_reason"
              class="text-[11.5px] truncate"
              style="color: var(--ink-3)"
              :title="item.dismissed_reason"
            >
              撤回理由：{{ item.dismissed_reason }}
            </div>
            <div class="flex items-center flex-wrap gap-1 mt-0.5">
              <span class="dh-tag">{{ item.group_key || 'general' }}</span>
              <span v-if="item.awaiting_reply" class="dh-tag dh-tag--awaiting">
                <span class="dh-tag__dot" />待回复
              </span>
              <span v-if="item.applied" class="dh-tag dh-tag--applied">已落地</span>
              <button
                v-if="item.state === 'dismissed'"
                type="button"
                class="dh-btn dh-btn--ghost h-[22px] px-1.5 text-[11px] ml-auto"
                :disabled="submitting"
                @click.stop="restoreDismissedEntry(item)"
              >
                <RotateCcw :size="11" />
                <span>恢复（重开）</span>
              </button>
              <span
                class="mono text-[10px]"
                :class="item.state === 'dismissed' ? '' : 'ml-auto'"
                style="color: var(--ink-4)"
              >
                rev {{ item.rev }}
              </span>
            </div>
          </div>
        </div>
      </aside>

      <!-- Right Detail Reading & Resolution Pane -->
      <section class="overflow-y-auto px-7 py-6" style="background: var(--surface-0)">
        <!-- Collapsible Assumptions Strip -->
        <div v-if="showAssumptions" class="dh-card dh-card--muted max-w-[860px] mx-auto mb-5">
          <div class="flex items-center justify-between mb-2.5">
            <span class="text-[12px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
              AI / 业务假设清单（确认或驳回）
            </span>
            <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" @click="showAssumptions = false">收起</button>
          </div>
          <div v-if="!assumptions.length" class="text-[12px]" style="color: var(--ink-3)">暂无假设记录。</div>
          <div v-else class="flex flex-col gap-2">
            <div
              v-for="a in assumptions"
              :key="a.id"
              class="flex items-start justify-between gap-3 p-2.5 border"
              style="background: var(--surface-0); border-color: var(--rule); border-radius: var(--radius)"
            >
              <div class="text-[13px]">
                <span class="mono font-semibold mr-1.5">{{ a.code }}</span>
                <span>{{ a.statement }}</span>
                <div v-if="a.impact" class="text-[12px] mt-0.5" style="color: var(--ink-3)">影响：{{ a.impact }}</div>
              </div>
              <div class="flex items-center gap-1.5 shrink-0">
                <span class="dh-tag">{{ a.status }}</span>
                <button
                  type="button"
                  class="dh-btn dh-btn--sm"
                  :disabled="a.status === 'confirmed'"
                  @click="setAssumption(a.id, 'confirmed')"
                >
                  确认
                </button>
                <button
                  type="button"
                  class="dh-btn dh-btn--sm dh-btn--danger"
                  :disabled="a.status === 'rejected'"
                  @click="setAssumption(a.id, 'rejected')"
                >
                  驳回
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Empty State -->
        <div v-if="!selectedEntry" class="h-full flex flex-col items-center justify-center text-center py-20" style="color: var(--ink-3)">
          <div
            class="w-12 h-12 rounded-2xl flex items-center justify-center mb-3"
            style="background: var(--accent-soft); color: var(--accent)"
          >
            <Sparkles :size="20" />
          </div>
          <p class="m-0 text-[15px] font-semibold" style="color: var(--ink)">选择左侧澄清项开始审阅与拍板</p>
          <p class="mt-1.5 text-[12.5px]">
            快捷键：<span class="dh-kbd">J</span> / <span class="dh-kbd">K</span> 切换条目 ·
            <span class="dh-kbd">/</span> 搜索 · <span class="dh-kbd">⌘↵</span> 提交结论
          </p>
        </div>

        <!-- Selected Entry Detail -->
        <div v-else class="max-w-[860px] mx-auto flex flex-col gap-4 pb-10">
          <!-- Header -->
          <div class="flex items-start justify-between flex-wrap gap-3 pb-3.5" style="border-bottom: 1px solid var(--rule)">
            <div class="min-w-0 flex-1">
              <div class="flex items-center flex-wrap gap-1.5 mb-1.5">
                <span class="mono text-[12px] font-semibold" style="color: var(--accent)">{{ selectedEntry.code }}</span>
                <span class="dh-tag" :class="`dh-tag--${selectedEntry.state}`">
                  <span class="dh-tag__dot" />{{ stateLabel(selectedEntry.state) }}
                </span>
                <span class="dh-tag" :class="`dh-tag--${selectedEntry.severity}`">{{ severityLabel(selectedEntry.severity) }}</span>
                <span class="dh-tag">{{ selectedEntry.group_key || 'general' }}</span>
                <span v-if="selectedEntry.awaiting_reply" class="dh-tag dh-tag--awaiting">
                  <span class="dh-tag__dot" />待回复
                </span>
                <span v-if="selectedEntry.applied" class="dh-tag dh-tag--applied">已落地</span>
                <span class="mono text-[11px]" style="color: var(--ink-4)">
                  rev {{ selectedEntry.rev }} · {{ (selectedEntry.current_hash || selectedEntry.content_hash || '').slice(0, 8) }}
                </span>
              </div>
              <h2 class="m-0 text-[20px] font-semibold leading-snug">{{ selectedEntry.title }}</h2>
            </div>

            <div class="flex items-center gap-1.5 shrink-0">
              <button
                v-if="selectedEntry.state === 'dismissed'"
                type="button"
                class="dh-btn dh-btn--primary dh-btn--sm"
                :disabled="submitting"
                @click="restoreDismissedEntry(selectedEntry)"
              >
                <RotateCcw :size="13" />
                <span>恢复（重开）</span>
              </button>
              <button
                v-else
                type="button"
                class="dh-btn dh-btn--sm"
                title="将该条目标记为已撤回（不计入待处理和门禁阻断，随时可恢复）"
                @click="openDismissModal"
              >
                <ArchiveX :size="13" />
                <span>撤回</span>
              </button>
              <button type="button" class="dh-btn dh-btn--sm" :disabled="selectedIndex <= 0" @click="stepEntry(-1)">
                <ChevronLeft :size="14" />
                <span>上一条</span>
              </button>
              <button
                type="button"
                class="dh-btn dh-btn--sm"
                :disabled="selectedIndex < 0 || selectedIndex >= filteredEntries.length - 1"
                @click="stepEntry(1)"
              >
                <span>下一条</span>
                <ChevronRight :size="14" />
              </button>
            </div>
          </div>

          <!-- Dismissed Rationale Banner with One-Click Restore -->
          <div
            v-if="selectedEntry.state === 'dismissed'"
            class="dh-alert flex items-start justify-between flex-wrap gap-3"
            style="border-left-color: var(--dot-muted); background: var(--surface-1)"
          >
            <div class="min-w-0 flex-1 flex flex-col gap-1">
              <div class="flex items-center gap-2">
                <span class="dh-tag dh-tag--dismissed">
                  <span class="dh-tag__dot" />已撤回
                </span>
                <span class="text-[12.5px] font-semibold" style="color: var(--ink)">
                  该澄清条目已撤回，不计入待处理队列与阶段门禁
                </span>
              </div>
              <div class="text-[12.5px] leading-relaxed" style="color: var(--ink-2)">
                <strong style="color: var(--ink-3)">撤回理由：</strong>
                {{ dismissedRationale.conclusion || '未填写撤回理由' }}
              </div>
              <div v-if="dismissedRationale.evidence" class="text-[12px] mono" style="color: var(--ink-3)">
                依据：{{ dismissedRationale.evidence }}
              </div>
            </div>
            <button
              type="button"
              class="dh-btn dh-btn--sm shrink-0"
              :disabled="submitting"
              @click="restoreDismissedEntry(selectedEntry)"
            >
              <RotateCcw :size="13" />
              <span>恢复（重开）</span>
            </button>
          </div>

          <!-- Problem Body (Rendered Markdown + Source Ref Preview) -->
          <div class="dh-card flex flex-col gap-3">
            <div class="flex items-center justify-between flex-wrap gap-2">
              <span class="text-[11px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
                01 审核意见与上下文
              </span>
              <button
                v-if="selectedEntry.source_ref"
                type="button"
                class="dh-btn dh-btn--ghost dh-btn--sm mono text-[11px]"
                @click="toggleRefPreview"
              >
                <FileCode2 :size="13" />
                <span>引用：{{ selectedEntry.source_ref }}</span>
              </button>
            </div>

            <div v-if="showRefPreview && selectedEntry.source_ref" class="dh-alert text-[12px] flex flex-col gap-2">
              <div class="flex items-center justify-between">
                <strong class="mono">
                  {{ selectedEntry.source_ref }}
                  <span v-if="refSnippet" class="font-normal opacity-75">
                    ({{ refSnippet.repo_name }} @ {{ refSnippet.ref }} · L{{ refSnippet.start_line }}-L{{ refSnippet.end_line }})
                  </span>
                </strong>
                <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" @click="showRefPreview = false">收起</button>
              </div>
              <div v-if="loadingRef" style="color: var(--ink-3)">正在从目标分支读取源码…</div>
              <pre
                v-else-if="refSnippet"
                class="mono text-[11.5px] p-2.5 m-0 rounded overflow-x-auto max-h-[260px]"
                style="background: var(--surface-code); border: 1px solid var(--rule); line-height: 1.55"
              >{{ refSnippet.content }}</pre>
              <p v-else class="m-0" style="color: var(--ink-2)">
                {{ refError || '请先在「需求文档 (PRD)」顶部绑定代码仓库与分支，即可直接在此预览目标源码。' }}
              </p>
            </div>

            <!-- Structured Suggestion Rows with Quick Adopt (spec-clarify style) -->
            <div
              v-if="candidateOptions.length"
              class="flex flex-col gap-2 pb-3"
              style="border-bottom: 1px solid var(--rule)"
            >
              <div class="flex items-start gap-3">
                <span class="text-[12px] font-medium shrink-0 pt-1.5 w-[44px]" style="color: var(--ink-3)">建议</span>
                <div class="flex-1 min-w-0 flex flex-col gap-1.5">
                  <div
                    v-for="(opt, idx) in candidateOptions"
                    :key="idx"
                    class="flex items-start justify-between gap-3 px-2.5 py-1.5 rounded transition-colors"
                    :style="{
                      background: isOptionAdopted(opt) ? 'var(--accent-soft, rgba(124,58,237,0.08))' : 'var(--surface-1)',
                      border: `1px solid ${isOptionAdopted(opt) ? 'var(--accent)' : 'var(--rule)'}`,
                    }"
                  >
                    <div class="flex items-start gap-2 min-w-0 text-[13px] leading-relaxed">
                      <span class="mono font-semibold shrink-0" style="color: var(--ink-2)">{{ opt.label }}</span>
                      <span style="color: var(--ink-1)">
                        {{ opt.text }}
                        <span v-if="opt.recommended" class="dh-tag dh-tag--accent ml-1.5 align-middle text-[10.5px]">推荐</span>
                      </span>
                    </div>
                    <div class="flex items-center gap-1.5 shrink-0 pt-0.5">
                      <button
                        type="button"
                        class="dh-btn dh-btn--sm"
                        :class="isOptionAdopted(opt) ? 'dh-btn--primary' : ''"
                        title="填入下方决议框，可微调后按 ⌘↵ 提交"
                        @click="adoptOption(opt)"
                      >
                        {{ isOptionAdopted(opt) ? '已填入' : '采纳' }}
                      </button>
                      <button
                        type="button"
                        class="dh-btn dh-btn--ghost dh-btn--sm"
                        :disabled="submitting"
                        title="直接按该方案提交澄清并跳转下一条"
                        @click="adoptAndSubmit(opt)"
                      >
                        直接拍板
                      </button>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            <MarkdownView
              v-if="renderedBodyMd"
              :content="renderedBodyMd"
              :req-id="reqId"
            />
            <p v-else-if="!candidateOptions.length" class="m-0 text-[13px]" style="color: var(--ink-3)">
              （暂无详细正文描述，可在下方补充讨论或决议）
            </p>
          </div>

          <!-- 02 原文对照（需求冲突锚点 + PRD 原文高亮行对照） -->
          <div class="dh-card flex flex-col gap-3">
            <div class="flex items-center justify-between flex-wrap gap-2">
              <div class="flex items-center flex-wrap gap-2">
                <span class="text-[11px] font-semibold uppercase tracking-wide mono" style="color: var(--ink-3)">
                  02 原文对照
                </span>
                <span v-if="prdExcerpt.hitLines.length" class="dh-tag mono text-[11px]">
                  {{ prdExcerpt.matchedBy === 'section' ? '章节匹配' : prdExcerpt.matchedBy === 'search' ? '搜索定位' : '定位行' }}
                  ：{{ prdExcerpt.hitLines.slice(0, 6).map((n) => `:${n}`).join(' · ') }}
                  {{ prdExcerpt.hitLines.length > 6 ? ` 等 ${prdExcerpt.hitLines.length} 行` : '' }}
                </span>
                <span v-if="relatedChangePoints.length" class="dh-tag dh-tag--blocking text-[11px]">
                  关联差距/冲突 {{ relatedChangePoints.length }} 项
                </span>
              </div>
              <div class="flex items-center gap-1.5 flex-wrap">
                <span v-if="prdExcerpt.items.length" class="text-[11px] hidden sm:inline" style="color: var(--ink-4)">
                  悬停行首点击 + 添加行内评论
                </span>
                <label
                  class="dh-btn dh-btn--ghost dh-btn--sm cursor-pointer"
                  title="一键上传含图片的 .zip 导出包或 Word (.docx) 文档"
                >
                  <span>{{ importingAssets ? '上传中…' : '导入 .zip / .docx' }}</span>
                  <input type="file" accept=".zip,.docx" class="hidden" @change="onImportZipInClarify" />
                </label>
                <label
                  class="dh-btn dh-btn--ghost dh-btn--sm cursor-pointer"
                  title="选择本地图片目录（如 图片和附件/）批量上传"
                >
                  <span>传图片目录</span>
                  <input type="file" multiple webkitdirectory class="hidden" @change="onUploadImageFolderInClarify" />
                </label>
                <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" @click="openPrdDrawer">
                  {{ prdSourceText ? '编辑 / 查看 PRD' : '上传 PRD 原文' }}
                </button>
              </div>
            </div>

            <!-- 关联的差距表 / 冲突对照摘要（说明哪里冲突、基于哪条需求） -->
            <div v-if="relatedChangePoints.length" class="flex flex-col gap-2">
              <div
                v-for="cp in relatedChangePoints"
                :key="cp.id"
                class="px-3 py-2 rounded text-[12.5px] flex flex-col gap-1"
                style="background: var(--surface-1); border: 1px solid var(--rule)"
              >
                <div class="flex items-center flex-wrap gap-1.5">
                  <span class="mono font-semibold text-[11.5px]" style="color: var(--accent)">{{ cp.code }}</span>
                  <span class="dh-tag text-[10.5px]" :class="cp.type === 'conflict' ? 'dh-tag--blocking' : ''">
                    {{ cpTypeLabel(cp.type) }}
                  </span>
                  <span class="font-medium" style="color: var(--ink-1)">{{ cp.req_text }}</span>
                </div>
                <div v-if="cp.current || cp.gap" class="flex flex-col gap-0.5 text-[12px]" style="color: var(--ink-2)">
                  <div v-if="cp.current"><strong style="color: var(--ink-3)">现状：</strong>{{ cp.current }}</div>
                  <div v-if="cp.gap"><strong style="color: var(--ink-3)">冲突/差距：</strong>{{ cp.gap }}</div>
                </div>
              </div>
            </div>

            <!-- PRD 行号上下文窗口 -->
            <template v-if="prdSourceText">
              <div
                v-if="prdExcerpt.items.length"
                class="rounded overflow-hidden"
                style="border: 1px solid var(--rule); background: var(--surface-0)"
              >
                <div
                  class="px-3 py-1.5 flex items-center justify-between gap-2 text-[12px]"
                  style="background: var(--surface-1); border-bottom: 1px solid var(--rule); color: var(--ink-2)"
                >
                  <span class="font-medium truncate">
                    {{ currentReqTitle || '原始需求 PRD' }}
                    <span class="mono text-[11px] ml-1.5" style="color: var(--ink-4)">共 {{ prdExcerpt.totalLines }} 行</span>
                  </span>
                  <div class="flex items-center gap-1.5 shrink-0">
                    <input
                      v-model="prdSearchQuery"
                      class="dh-input h-[24px] text-[11.5px] w-[150px] px-2"
                      placeholder="跳行号如 :76 或搜词"
                    />
                    <button
                      v-if="prdSearchQuery"
                      type="button"
                      class="dh-btn dh-btn--ghost dh-btn--sm"
                      @click="prdSearchQuery = ''"
                    >
                      重置
                    </button>
                  </div>
                </div>

                <div class="overflow-x-auto max-h-[420px] overflow-y-auto">
                  <template v-for="item in prdExcerpt.items" :key="item.id">
                    <!-- 省略段折叠条 -->
                    <div
                      v-if="item.kind === 'gap'"
                      class="px-3 py-1.5 text-[11.5px] flex items-center justify-between cursor-pointer select-none"
                      style="background: var(--surface-1); border-top: 1px solid var(--rule); border-bottom: 1px solid var(--rule); color: var(--ink-3)"
                      @click="expandPrdGap(item.id)"
                    >
                      <span>省略第 {{ item.from }}–{{ item.to }} 行（共 {{ item.count }} 行）</span>
                      <span class="font-medium" style="color: var(--accent)">点击展开原文</span>
                    </div>

                    <!-- 上下文行块 -->
                    <div v-else class="flex flex-col">
                      <div
                        v-for="ln in item.lines"
                        :key="ln.num"
                        class="prd-line group flex items-stretch text-[12.5px] leading-[1.65]"
                        :class="{ 'is-highlighted': ln.highlighted }"
                      >
                        <div class="w-[26px] shrink-0 flex items-center justify-center">
                          <button
                            type="button"
                            class="prd-line__add"
                            title="引用此行添加讨论/追问评论"
                            @click="quotePrdLine(ln)"
                          >
                            +
                          </button>
                        </div>
                        <span
                          class="mono text-[11.5px] w-[40px] shrink-0 text-right pr-3 py-0.5 select-none"
                          style="color: var(--ink-4)"
                        >
                          {{ ln.num }}
                        </span>
                        <div class="flex-1 min-w-0 pr-3 py-0.5 whitespace-pre-wrap break-words font-sans" style="color: var(--ink-1)">
                          <div>{{ ln.text || ' ' }}</div>
                          <div
                            v-if="lineImages(ln.text).length"
                            class="flex flex-wrap gap-2 mt-1.5 mb-1"
                          >
                            <button
                              v-for="(img, imgIdx) in lineImages(ln.text)"
                              :key="`${ln.num}-${imgIdx}`"
                              type="button"
                              class="group/img p-1 rounded border flex flex-col items-start gap-1 cursor-zoom-in text-left bg-transparent"
                              style="border-color: var(--rule); background: var(--surface-0)"
                              :title="`点击全屏放大查看：${img.rawPath}`"
                              @click="openLightbox(img.url, img.alt || img.rawPath)"
                            >
                              <img
                                :src="img.url"
                                :alt="img.alt"
                                loading="lazy"
                                class="max-h-[120px] max-w-[240px] object-contain rounded"
                              />
                              <span class="mono text-[10.5px] max-w-[220px] truncate" style="color: var(--ink-3)">
                                {{ img.alt || img.rawPath }}
                              </span>
                            </button>
                          </div>
                        </div>
                      </div>
                    </div>
                  </template>
                </div>
              </div>

              <!-- 有 PRD 原文，但当前条目未写行号或未命中 -->
              <div
                v-else
                class="px-3 py-2.5 rounded flex items-center justify-between flex-wrap gap-2 text-[12.5px]"
                style="background: var(--surface-1); border: 1px dashed var(--rule); color: var(--ink-3)"
              >
                <span>当前条目未标注具体 PRD 行号（如 <code class="mono">:76</code>），可输入关键词或行号即时定位原文：</span>
                <div class="flex items-center gap-1.5">
                  <input
                    v-model="prdSearchQuery"
                    class="dh-input h-[28px] text-[12px] w-[180px]"
                    placeholder="输入行号如 :76 或关键词"
                  />
                  <button type="button" class="dh-btn dh-btn--sm" @click="prdSearchQuery = ':1-25'">
                    查看前 25 行
                  </button>
                </div>
              </div>
            </template>

            <!-- 尚未上传 PRD 原文 -->
            <div
              v-else
              class="px-3 py-3 rounded flex items-center justify-between flex-wrap gap-2 text-[12.5px]"
              style="background: var(--surface-1); border: 1px dashed var(--rule); color: var(--ink-3)"
            >
              <span>
                尚未在 DevHub 保存本需求的 PRD 原文（<code class="mono">req_spec #raw_prd</code>）；上传后将按条目引用的行号（如 <code class="mono">:76</code>、<code class="mono">:113</code>）自动高亮展示上下文对照与原型图片。
              </span>
              <div class="flex items-center gap-1.5">
                <label class="dh-btn dh-btn--primary dh-btn--sm cursor-pointer">
                  <span>{{ importingAssets ? '导入中…' : '一键导入 .zip / .docx' }}</span>
                  <input type="file" accept=".zip,.docx" class="hidden" @change="onImportZipInClarify" />
                </label>
                <button type="button" class="dh-btn dh-btn--sm" @click="openPrdDrawer">
                  粘贴 / 导入 .md
                </button>
              </div>
            </div>
          </div>

          <!-- 409 Side-by-Side Diff Merge Drawer -->
          <div v-if="conflictData" class="dh-alert dh-alert--danger flex flex-col gap-2.5">
            <div class="flex items-center justify-between">
              <strong>并发写入冲突（409 基线已更新 · 差异对照）</strong>
              <button type="button" class="dh-btn dh-btn--sm" @click="conflictData = null">关闭</button>
            </div>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-2.5">
              <div class="dh-card p-3">
                <div class="text-[11px] font-semibold mb-1.5" style="color: var(--ink-3)">你的待提交内容</div>
                <pre class="mono text-[12px] m-0 whitespace-pre-wrap">{{ formConclusion }}</pre>
              </div>
              <div class="dh-card p-3">
                <div class="text-[11px] font-semibold mb-1.5" style="color: var(--ink-3)">行级 Diff（对比服务端最新基线）</div>
                <div class="mono text-[12px] flex flex-col">
                  <div
                    v-for="(part, i) in conflictDiffParts"
                    :key="i"
                    class="px-1.5 py-0.5 whitespace-pre-wrap"
                    :style="{
                      background: part.added ? 'var(--diff-add-bg)' : part.removed ? 'var(--diff-del-bg)' : 'transparent',
                    }"
                  >
                    {{ part.added ? '+ ' : part.removed ? '- ' : '  ' }}{{ part.value }}
                  </div>
                </div>
              </div>
            </div>
            <div>
              <button type="button" class="dh-btn dh-btn--primary dh-btn--sm" @click="reloadAndRetry">
                拉取最新基线并重试提交
              </button>
            </div>
          </div>

          <!-- Resolution & Discussion Timeline -->
          <div class="flex flex-col gap-2">
            <div class="flex items-center justify-between">
              <span class="text-[11px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
                决议与讨论记录 ({{ resolutions.length }})
              </span>
              <button
                v-if="selectedEntry.state === 'clarified' && !selectedEntry.applied"
                type="button"
                class="dh-btn dh-btn--sm"
                :disabled="submitting"
                @click="markApplied"
              >
                <Check :size="13" />
                <span>人工标记已落地 (applied)</span>
              </button>
            </div>

            <div v-if="!resolutions.length" class="dh-card dh-card--muted text-[13px]" style="color: var(--ink-3)">
              尚无决议或讨论记录。在下方提交澄清结论后，条目将自动转为「已澄清」。
            </div>

            <div
              v-for="res in resolutions"
              :key="res.id"
              class="dh-card dh-card--muted p-3.5 flex flex-col gap-1.5"
            >
              <div class="flex items-center justify-between text-[12px]">
                <div class="flex items-center gap-1.5">
                  <span class="dh-tag" :class="res.action === 'applied' ? 'dh-tag--applied' : ''">
                    {{ actionLabel(res.action) }}
                  </span>
                  <span class="mono text-[11px]" style="color: var(--ink-4)">base rev {{ res.base_rev }}</span>
                </div>
                <span class="mono text-[11px]" style="color: var(--ink-4)">{{ formatTime(res.created_at) }}</span>
              </div>
              <MarkdownView v-if="res.conclusion" :content="res.conclusion" />
              <div v-if="res.evidence" class="text-[12px]" style="color: var(--ink-3)">
                依据 / 备注：{{ res.evidence }}
              </div>
            </div>
          </div>

          <!-- Action Composer -->
          <div class="dh-card flex flex-col gap-2.5">
            <div class="flex items-center flex-wrap gap-1.5">
              <button
                v-for="act in composerActions"
                :key="act.key"
                type="button"
                class="dh-btn dh-btn--sm"
                :class="formAction === act.key ? 'dh-btn--primary' : ''"
                @click="formAction = act.key"
              >
                {{ act.label }}
              </button>
            </div>

            <textarea
              v-model="formConclusion"
              class="dh-textarea"
              rows="4"
              :placeholder="composerPlaceholder"
              @keydown.meta.enter.prevent="submitResolution"
              @keydown.ctrl.enter.prevent="submitResolution"
            />

            <div class="flex items-center justify-between flex-wrap gap-2">
              <input
                v-model="formEvidence"
                class="dh-input flex-1 min-w-[220px] h-8"
                placeholder="依据或文档链接（选填，如会议纪要 / PR / 规格段落）"
              />
              <div class="flex items-center gap-2">
                <span class="text-[11px]" style="color: var(--ink-3)">
                  <span class="dh-kbd">⌘↵</span> 提交并跳下一条
                </span>
                <button
                  type="button"
                  class="dh-btn dh-btn--primary"
                  :disabled="submitting || !formConclusion.trim()"
                  @click="submitResolution"
                >
                  {{ submitting ? '提交中…' : '提交' }}
                </button>
              </div>
            </div>
          </div>
        </div>
      </section>
    </div>
    </template>

    <!-- Dismiss Entry Dialog -->
    <UiDialog :open="dismissModalOpen" title="撤回澄清条目" @update:open="dismissModalOpen = $event">
      <form class="flex flex-col gap-3.5" @submit.prevent="submitDismissEntry">
        <div
          v-if="selectedEntry"
          class="px-3 py-2 rounded-[var(--radius)] text-[12.5px] flex items-center gap-2"
          style="background: var(--surface-1); border: 1px solid var(--rule)"
        >
          <span class="mono font-semibold" style="color: var(--accent)">{{ selectedEntry.code }}</span>
          <span class="truncate" style="color: var(--ink)">{{ selectedEntry.title }}</span>
        </div>
        <p class="m-0 text-[12.5px] leading-relaxed" style="color: var(--ink-3)">
          撤回后该条目将移至「已撤回」列表，不再阻断待处理队列与阶段门禁；如需继续确认可随时一键恢复。
        </p>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">撤回理由 *</label>
          <textarea
            v-model="dismissReason"
            class="dh-textarea"
            rows="3"
            placeholder="请说明为何撤回该澄清项（如：PRD 原文已删除相关需求、与另一条目重复、或经代码核实属误报）…"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">佐证依据（选填）</label>
          <input
            v-model="dismissEvidence"
            class="dh-input"
            placeholder="相关源码路径、PRD 段落或会议结论链接"
          />
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" :disabled="dismissing" @click="dismissModalOpen = false">
            取消
          </button>
          <button
            type="submit"
            class="dh-btn dh-btn--primary"
            :disabled="dismissing || !dismissReason.trim()"
          >
            {{ dismissing ? '撤回中…' : '确认撤回' }}
          </button>
        </div>
      </form>
    </UiDialog>

    <!-- Manual Create Clarify Entry Dialog -->
    <UiDialog :open="createModalOpen" title="手动新建澄清条目" @update:open="createModalOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="grid grid-cols-3 gap-2.5">
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">条目编号</label>
            <input v-model="newEntry.code" class="dh-input mono" placeholder="Q-001" />
          </div>
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">模块分组</label>
            <input v-model="newEntry.group_key" class="dh-input" placeholder="如：登录 / 订单 / 权限" />
          </div>
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">严重度</label>
            <select v-model="newEntry.severity" class="dh-select">
              <option value="blocking">阻塞</option>
              <option value="high">高</option>
              <option value="medium">中</option>
              <option value="low">低</option>
            </select>
          </div>
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">问题标题</label>
          <input v-model="newEntry.title" class="dh-input" placeholder="用业务语言一句话概括待确认问题" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">来源引用（选填）</label>
          <input v-model="newEntry.source_ref" class="dh-input mono" placeholder="docs/prd.md#L42-L58" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">详细说明（支持 Markdown 及「方案 A：...」候选选项）</label>
          <textarea v-model="newEntry.body_md" class="dh-textarea" rows="5" />
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="createModalOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" :disabled="creating" @click="createManualEntry">
            {{ creating ? '创建中…' : '创建条目' }}
          </button>
        </div>
      </div>
    </UiDialog>

    <!-- PRD Raw Source Drawer Dialog -->
    <UiDialog :open="prdModalOpen" title="原始 PRD 素材（存入 req_spec #raw_prd）" wide @update:open="prdModalOpen = $event">
      <div class="flex flex-col gap-3">
        <p class="m-0 text-[12.5px]" style="color: var(--ink-3)">
          PM 可直接将原始 PRD 粘贴到此处保存为需求基线的 `#raw_prd` 块；随后既可人工对照拆澄清条目，也可让 AI 执行 `devhub audit` 自动审阅。
        </p>
        <MarkdownEditor
          v-model="prdText"
          show-template
          :min-height="320"
          placeholder="粘贴原始 Markdown PRD 内容或导入 .md 文件…"
        />
        <div class="flex justify-end gap-2">
          <button type="button" class="dh-btn" @click="prdModalOpen = false">关闭</button>
          <button type="button" class="dh-btn dh-btn--primary" :disabled="savingPrd" @click="savePrdSource">
            {{ savingPrd ? '保存中…' : '保存 PRD 素材' }}
          </button>
        </div>
      </div>
    </UiDialog>
    <!-- One-Click Handoff to Dev Dialog -->
    <UiDialog :open="handoffOpen" title="合入需求规格基线并移交开发" @update:open="handoffOpen = $event">
      <div class="flex flex-col gap-3.5">
        <p class="m-0 text-[13px]" style="color: var(--ink-2)">
          将把当前 <strong class="mono">{{ unappliedClarifiedCount }}</strong> 条「已澄清且未落地」的拍板结论自动合入
          <span class="mono">req_spec</span> 规格文档，并自动标记为 <span class="dh-tag dh-tag--applied">已落地</span>，方便开发直接拿走执行。
        </p>
        <label class="flex items-center gap-2 text-[13px] cursor-pointer">
          <input v-model="handoffUseAI" type="checkbox" />
          <span>同时使用已配置大模型，将原始 PRD 与澄清结论融合为完整版最终规格（未配 Key 时自动降级为结构化汇总）</span>
        </label>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="handoffOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" :disabled="handingOff" @click="runHandoff">
            {{ handingOff ? '正在合入规格…' : '确认合入并查看最终规格' }}
          </button>
        </div>
      </div>
    </UiDialog>

    <!-- Fullscreen Image Lightbox -->
    <Teleport to="body">
      <div
        v-if="lightboxSrc"
        class="fixed inset-0 z-[200] flex items-center justify-center p-6 cursor-zoom-out"
        style="background: rgba(0, 0, 0, 0.8)"
        @click="lightboxSrc = ''"
      >
        <div class="max-w-[92vw] max-h-[90vh] flex flex-col items-center gap-2.5" @click.stop>
          <img
            :src="lightboxSrc"
            :alt="lightboxAlt"
            class="max-w-full max-h-[82vh] rounded shadow-2xl object-contain"
            style="background: #fff"
          />
          <div class="flex items-center gap-3 text-[12px] text-white/90">
            <span class="mono">{{ lightboxAlt }}</span>
            <a :href="lightboxSrc" target="_blank" rel="noopener" class="underline text-white">新标签打开原图</a>
            <button
              type="button"
              class="px-2.5 py-1 rounded bg-white/15 hover:bg-white/25 text-white border-0 cursor-pointer"
              @click="lightboxSrc = ''"
            >
              关闭 (ESC)
            </button>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { diffLines } from 'diff';
import {
  ArchiveX,
  Check,
  CheckCheck,
  ChevronLeft,
  ChevronRight,
  FileCode2,
  FileText,
  Plus,
  RotateCcw,
  Sparkles,
} from 'lucide-vue-next';
import {
  devhubApi,
  type Assumption,
  type ChangePoint,
  type EntryState,
  type Resolution,
  type SourceCoverageItem,
  type VerificationItem,
} from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import { extractLineImages, parseEntrySuggestions, type CandidateOption } from '@/utils/markdown';
import { buildPrdExcerptBlocks, type PrdExcerptLine } from '@/utils/prdExcerpt';
import MarkdownView from '@/components/ui/MarkdownView.vue';
import MarkdownEditor from '@/components/ui/MarkdownEditor.vue';
import UiDialog from '@/components/ui/UiDialog.vue';
import VerificationPanel from '@/components/VerificationPanel.vue';
import SourceCoveragePanel from '@/components/SourceCoveragePanel.vue';
import ReauditDiffPanel from '@/components/ReauditDiffPanel.vue';

const route = useRoute();
const router = useRouter();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));

const activeView = ref<'clarify' | 'verifications' | 'source_coverage' | 'reaudit'>('clarify');
const reauditPendingCount = ref(0);
const entries = ref<EntryState[]>([]);
const assumptions = ref<Assumption[]>([]);
const changePoints = ref<ChangePoint[]>([]);
const verifications = ref<VerificationItem[]>([]);
const sourceCoverageItems = ref<SourceCoverageItem[]>([]);
const loadingVerifications = ref(false);
const loadingSourceCoverage = ref(false);
const prdSourceText = ref('');
const prdSearchQuery = ref('');
const expandedPrdGaps = ref<Set<string>>(new Set());
const importingAssets = ref(false);
const assetBust = ref(0);
const lightboxSrc = ref('');
const lightboxAlt = ref('');
const resolutions = ref<Resolution[]>([]);
const loadingEntries = ref(false);
const selectedEntry = ref<EntryState | null>(null);
const showAssumptions = ref(false);
const showRefPreview = ref(false);
const loadingRef = ref(false);
const refSnippet = ref<any>(null);
const refError = ref('');
const handoffOpen = ref(false);
const handoffUseAI = ref(false);
const handingOff = ref(false);
const batchSelectedIds = ref<string[]>([]);

const selectedGroup = ref('');
const statusFilter = ref<'pending' | 'open' | 'stale' | 'awaiting' | 'clarified' | 'dismissed' | 'all'>('pending');
const severityFilter = ref('');
const appliedFilter = ref('');
const keyword = ref('');
const searchInputRef = ref<HTMLInputElement | null>(null);

const dismissModalOpen = ref(false);
const dismissReason = ref('');
const dismissEvidence = ref('');
const dismissing = ref(false);

const formAction = ref<'resolved' | 'comment' | 'ack_reply' | 'reopened'>('resolved');
const formConclusion = ref('');
const formEvidence = ref('');
const submitting = ref(false);
const conflictData = ref<any>(null);

const createModalOpen = ref(false);
const creating = ref(false);
const newEntry = reactive({
  code: '',
  group_key: 'general',
  severity: 'high' as 'blocking' | 'high' | 'medium' | 'low',
  title: '',
  source_ref: '',
  body_md: '',
});

const prdModalOpen = ref(false);
const prdText = ref('');
const prdArtifactId = ref('');
const prdBlockRev = ref(0);
const savingPrd = ref(false);

const composerActions = [
  { key: 'resolved' as const, label: '提交澄清结论' },
  { key: 'comment' as const, label: '讨论 / 追问' },
  { key: 'ack_reply' as const, label: '回复追问' },
  { key: 'reopened' as const, label: '重新打开' },
];

const composerPlaceholder = computed(() => {
  if (formAction.value === 'resolved') return '写下明确的业务决议结论（支持 Markdown，提交后自动变为「已澄清」）…';
  if (formAction.value === 'comment') return '提出追问或补充讨论意见…';
  if (formAction.value === 'ack_reply') return '回复追问并消除「待回复」标记…';
  return '说明为何需要重新打开该澄清项…';
});

const parsedSuggestions = computed(() => parseEntrySuggestions(selectedEntry.value?.body_md));
const candidateOptions = computed(() => parsedSuggestions.value.options);
const renderedBodyMd = computed(() => parsedSuggestions.value.bodyWithoutSuggestions);

const currentReqKey = computed(() => app.getReqById(reqId.value)?.key || '');

const currentReqTitle = computed(() => {
  const r = app.getReqById(reqId.value);
  return r ? `${r.key} · ${r.title}` : '';
});

const dismissedRationale = computed(() => {
  const latestDismissed = [...resolutions.value]
    .reverse()
    .find((r) => r.action === 'dismissed');
  return {
    conclusion: selectedEntry.value?.dismissed_reason || latestDismissed?.conclusion || '',
    evidence: latestDismissed?.evidence || '',
  };
});

const prdExcerpt = computed(() =>
  buildPrdExcerptBlocks(
    prdSourceText.value,
    selectedEntry.value?.body_md,
    selectedEntry.value?.source_ref,
    {
      expandedGaps: expandedPrdGaps.value,
      manualQuery: prdSearchQuery.value,
    },
  ),
);

const relatedChangePoints = computed(() => {
  const ent = selectedEntry.value;
  if (!ent || !changePoints.value.length) return [];
  const hay = `${ent.title || ''}\n${ent.body_md || ''}`;
  return changePoints.value.filter((cp) => {
    if (cp.entry_id && cp.entry_id === ent.entry_id) return true;
    if (cp.code && hay.includes(cp.code)) return true;
    return false;
  });
});

const conflictDiffParts = computed(() => {
  if (!conflictData.value) return [];
  const serverStr =
    typeof conflictData.value === 'string'
      ? conflictData.value
      : JSON.stringify(conflictData.value, null, 2);
  return diffLines(serverStr, formConclusion.value || '');
});

const groups = computed(() => {
  const map = new Map<string, { key: string; total: number; done: number }>();
  for (const e of entries.value) {
    const k = e.group_key || 'general';
    const cur = map.get(k) || { key: k, total: 0, done: 0 };
    if (e.state !== 'dismissed') {
      cur.total++;
      if (e.state === 'clarified') cur.done++;
    }
    map.set(k, cur);
  }
  return Array.from(map.values());
});

const activeEntriesCount = computed(() => entries.value.filter((e) => e.state !== 'dismissed').length);
const clarifiedCount = computed(() => entries.value.filter((e) => e.state === 'clarified').length);
const unappliedClarifiedCount = computed(
  () => entries.value.filter((e) => e.state === 'clarified' && !e.applied).length,
);
const awaitingCount = computed(() => entries.value.filter((e) => e.state !== 'dismissed' && e.awaiting_reply).length);
const progressPercent = computed(() =>
  activeEntriesCount.value ? Math.round((clarifiedCount.value / activeEntriesCount.value) * 100) : 0,
);
const unverifiedAssumptions = computed(
  () => assumptions.value.filter((a) => a.status === 'unverified').length,
);
const pendingVerificationCount = computed(
  () => verifications.value.filter((v) => v.status === 'open' || v.status === 'stale').length,
);
const sourceCoverageWarningCount = computed(
  () => sourceCoverageItems.value.filter((s) => s.status === 'unreadable' || s.status === 'unchecked').length,
);

function switchView(view: 'clarify' | 'verifications' | 'source_coverage' | 'reaudit') {
  activeView.value = view;
  const nextQuery: Record<string, any> = { ...route.query };
  if (view === 'clarify') delete nextQuery.tab;
  else nextQuery.tab = view;
  router.replace({ query: nextQuery });
}

async function loadReauditPendingCount() {
  if (!reqId.value) {
    reauditPendingCount.value = 0;
    return;
  }
  try {
    const preview = await devhubApi.previewReaudit(reqId.value);
    const latestId = preview.latest_batch?.id || preview.batches?.[0]?.id;
    if (!latestId) {
      reauditPendingCount.value = 0;
      return;
    }
    const detail = await devhubApi.getReviewBatch(latestId);
    reauditPendingCount.value = (detail.candidates || []).filter(
      (c) => c.action !== 'keep' && c.merge_status === 'pending',
    ).length;
  } catch {
    reauditPendingCount.value = 0;
  }
}

async function handleReauditMerged() {
  await Promise.all([loadData(selectedEntry.value?.entry_id), app.refreshReqs()]);
}

async function refreshVerifications() {
  if (!reqId.value) return;
  loadingVerifications.value = true;
  try {
    const res = await devhubApi.listVerifications(reqId.value);
    verifications.value = res.items || [];
  } catch {
    verifications.value = [];
  } finally {
    loadingVerifications.value = false;
  }
}

async function refreshSourceCoverage() {
  if (!reqId.value) return;
  loadingSourceCoverage.value = true;
  try {
    const res = await devhubApi.listSourceCoverage(reqId.value);
    sourceCoverageItems.value = res.items || [];
  } catch {
    sourceCoverageItems.value = [];
  } finally {
    loadingSourceCoverage.value = false;
  }
}

async function handleJumpToEntry(entryId: string) {
  switchView('clarify');
  await loadData(entryId);
  const target = entries.value.find((e) => e.entry_id === entryId);
  if (target) {
    if (!filteredEntries.value.some((e) => e.entry_id === entryId)) {
      resetFilters();
      statusFilter.value = 'all';
    }
    await selectEntry(target);
  }
}

function matchesSecondary(e: EntryState) {
  if (selectedGroup.value && (e.group_key || 'general') !== selectedGroup.value) return false;
  if (severityFilter.value && e.severity !== severityFilter.value) return false;
  if (appliedFilter.value === 'applied' && !e.applied) return false;
  if (appliedFilter.value === 'unapplied' && e.applied) return false;
  if (keyword.value.trim()) {
    const q = keyword.value.trim().toLowerCase();
    const hay = `${e.code} ${e.title} ${e.body_md || ''} ${e.source_ref || ''}`.toLowerCase();
    if (!hay.includes(q)) return false;
  }
  return true;
}

function matchesStatus(e: EntryState, tab: string) {
  if (tab === 'all') return true;
  if (tab === 'pending') return e.state !== 'dismissed' && (e.state !== 'clarified' || e.awaiting_reply);
  if (tab === 'open') return e.state === 'open' || e.state === 'reopened';
  if (tab === 'stale') return e.state === 'stale';
  if (tab === 'awaiting') return e.state !== 'dismissed' && e.awaiting_reply;
  if (tab === 'clarified') return e.state === 'clarified';
  if (tab === 'dismissed') return e.state === 'dismissed';
  return true;
}

const statusTabs = computed(() => {
  const scoped = entries.value.filter(matchesSecondary);
  const count = (t: string) => scoped.filter((e) => matchesStatus(e, t)).length;
  return [
    { key: 'pending' as const, label: '待处理', count: count('pending') },
    { key: 'open' as const, label: '未澄清', count: count('open') },
    { key: 'stale' as const, label: '已过期', count: count('stale') },
    { key: 'awaiting' as const, label: '待回复', count: count('awaiting') },
    { key: 'clarified' as const, label: '已澄清', count: count('clarified') },
    { key: 'dismissed' as const, label: '已撤回', count: count('dismissed') },
    { key: 'all' as const, label: '全部', count: scoped.length },
  ];
});

const filteredEntries = computed(() =>
  entries.value.filter((e) => matchesSecondary(e) && matchesStatus(e, statusFilter.value)),
);

const selectedIndex = computed(() =>
  selectedEntry.value
    ? filteredEntries.value.findIndex((e) => e.entry_id === selectedEntry.value?.entry_id)
    : -1,
);

const hasActiveFilter = computed(
  () => Boolean(selectedGroup.value || severityFilter.value || appliedFilter.value || keyword.value.trim()),
);

function resetFilters() {
  selectedGroup.value = '';
  severityFilter.value = '';
  appliedFilter.value = '';
  keyword.value = '';
}

function openLightbox(url: string, alt: string) {
  lightboxSrc.value = url;
  lightboxAlt.value = alt;
}

function lineImages(text: string) {
  const imgs = extractLineImages(text, reqId.value);
  if (!assetBust.value) return imgs;
  return imgs.map((img) => ({
    ...img,
    url: img.url.startsWith('/api/') ? `${img.url}${img.url.includes('?') ? '&' : '?'}v=${assetBust.value}` : img.url,
  }));
}

async function onImportZipInClarify(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file || !reqId.value) return;
  importingAssets.value = true;
  try {
    const res = await devhubApi.importReqDoc(reqId.value, file);
    assetBust.value = Date.now();
    if (res.markdown) {
      const ensured = await devhubApi.ensureReqSpec(reqId.value);
      const detail = await devhubApi.getArtifact(ensured.id);
      const rawBlock = (detail.blocks || []).find((b) => b.anchor === 'raw_prd');
      await devhubApi.applyBlocks(ensured.id, [
        {
          anchor: 'raw_prd',
          content_md: res.markdown,
          origin: 'human',
          expect_rev: rawBlock?.rev || 0,
        },
      ]);
      prdSourceText.value = res.markdown;
    }
    app.notify(`已导入 ${res.md_filename || 'ZIP 压缩包'} 并保存 ${res.asset_count} 个图片/附件`);
  } catch (err: any) {
    app.notify(err?.message || '导入 ZIP 失败', 'danger');
  } finally {
    importingAssets.value = false;
  }
}

async function onUploadImageFolderInClarify(e: Event) {
  const input = e.target as HTMLInputElement;
  const files = Array.from(input.files || []);
  input.value = '';
  if (!files.length || !reqId.value) return;
  const allowed = files.filter((f) => /\.(png|jpe?g|gif|webp|bmp|svg|pdf)$/i.test(f.name));
  if (!allowed.length) {
    app.notify('所选目录中未找到图片或 PDF 附件', 'danger');
    return;
  }
  importingAssets.value = true;
  try {
    const entriesPayload = allowed.map((file) => {
      const rel = ((file as any).webkitRelativePath as string) || file.name;
      return { file, relPath: rel };
    });
    const res = await devhubApi.uploadReqAssets(reqId.value, entriesPayload);
    assetBust.value = Date.now();
    app.notify(`已上传 ${res.items?.length || 0} 个图片/附件，原文图片已刷新`);
  } catch (err: any) {
    app.notify(err?.message || '上传图片目录失败', 'danger');
  } finally {
    importingAssets.value = false;
  }
}

function cpTypeLabel(t: string) {
  return ({ reuse: '复用', modify: '改造', conflict: '冲突', add: '新增' } as Record<string, string>)[t] || t;
}

function expandPrdGap(gapId: string) {
  const next = new Set(expandedPrdGaps.value);
  next.add(gapId);
  expandedPrdGaps.value = next;
}

function quotePrdLine(ln: PrdExcerptLine) {
  const snippet = (ln.text || '').trim().slice(0, 80);
  const quote = `> 定位：PRD 第 ${ln.num} 行${snippet ? `：${snippet}` : ''}\n\n`;
  formAction.value = 'comment';
  formConclusion.value = formConclusion.value.trim() ? `${formConclusion.value}\n\n${quote}` : quote;
  app.notify(`已引用 PRD 第 ${ln.num} 行至讨论框`);
}

function severityLabel(s: string) {
  return ({ blocking: '阻塞', high: '高', medium: '中', low: '低' } as Record<string, string>)[s] || s;
}

function stateLabel(s: string) {
  return (
    ({
      open: '未澄清',
      clarified: '已澄清',
      stale: '已过期',
      reopened: '已重开',
      dismissed: '已撤回',
    } as Record<string, string>)[s] || s
  );
}

function actionLabel(a: string) {
  return (
    ({
      resolved: '澄清结论',
      comment: '讨论 / 追问',
      ack_reply: '回复追问',
      reopened: '重新打开',
      applied: '已落地回执',
      dismissed: '撤回条目',
    } as Record<string, string>)[a] || a
  );
}

function formatTime(t?: string) {
  return t ? t.replace('T', ' ').slice(0, 19) : '';
}

function formatAdoptedText(opt: CandidateOption) {
  return `采纳 ${opt.label} ${opt.text}`;
}

function isOptionAdopted(opt: CandidateOption) {
  return formConclusion.value.trim() === formatAdoptedText(opt).trim();
}

function adoptOption(opt: CandidateOption) {
  formAction.value = 'resolved';
  formConclusion.value = formatAdoptedText(opt);
  app.notify('已采纳到下方决议框，可补充备注或按 ⌘↵ 提交');
}

async function adoptAndSubmit(opt: CandidateOption) {
  formAction.value = 'resolved';
  formConclusion.value = formatAdoptedText(opt);
  await submitResolution();
}

function toggleBatch(id: string) {
  if (batchSelectedIds.value.includes(id)) {
    batchSelectedIds.value = batchSelectedIds.value.filter((x) => x !== id);
  } else {
    batchSelectedIds.value.push(id);
  }
}

async function batchMarkApplied() {
  submitting.value = true;
  let ok = 0;
  try {
    for (const id of batchSelectedIds.value) {
      const item = entries.value.find((e) => e.entry_id === id);
      if (!item) continue;
      await devhubApi.resolveEntry(item.entry_id, {
        action: 'applied',
        resolution_id: item.latest_resolution_id || item.latest_res_id,
        base_rev: item.rev,
        base_hash: item.current_hash || item.content_hash,
        note: '批量人工确认已落地',
      });
      ok++;
    }
    batchSelectedIds.value = [];
    app.notify(`已批量标记 ${ok} 条为「已落地」`);
    await loadData(selectedEntry.value?.entry_id);
  } catch (e: any) {
    app.notify(e?.message || '批量标记部分失败', 'danger');
  } finally {
    submitting.value = false;
  }
}

async function loadData(keepEntryId?: string) {
  if (!reqId.value) return;
  loadingEntries.value = true;
  try {
    const [eRes, aRes, cpRes, artsRes, vRes, scRes] = await Promise.all([
      devhubApi.listEntries(reqId.value),
      devhubApi.listAssumptions(reqId.value).catch(() => ({ items: [] })),
      devhubApi.listChangePoints(reqId.value).catch(() => ({ items: [] })),
      devhubApi.listArtifacts(reqId.value, 'req_spec').catch(() => ({ items: [] })),
      devhubApi.listVerifications(reqId.value).catch(() => ({ items: [] })),
      devhubApi.listSourceCoverage(reqId.value).catch(() => ({ items: [] })),
    ]);
    entries.value = eRes.items || [];
    assumptions.value = aRes.items || [];
    changePoints.value = cpRes.items || [];
    verifications.value = vRes.items || [];
    sourceCoverageItems.value = scRes.items || [];
    loadReauditPendingCount();

    // 加载需求原文（优先 #raw_prd 块，其次拼接 req_spec 全部块）供「02 原文对照」高亮展示
    const reqSpecArt = (artsRes.items || [])[0];
    if (reqSpecArt?.id) {
      try {
        const detail = await devhubApi.getArtifact(reqSpecArt.id);
        const rawBlock = (detail.blocks || []).find((b) => b.anchor === 'raw_prd');
        prdSourceText.value =
          rawBlock?.content_md ||
          (detail.blocks || [])
            .map((b) => b.content_md || '')
            .filter(Boolean)
            .join('\n\n');
      } catch {
        prdSourceText.value = '';
      }
    } else {
      prdSourceText.value = '';
    }

    const targetId = keepEntryId || selectedEntry.value?.entry_id;
    const found = entries.value.find((e) => e.entry_id === targetId);
    if (found) await selectEntry(found);
    else if (filteredEntries.value.length) await selectEntry(filteredEntries.value[0]);
    else if (entries.value.length) {
      statusFilter.value = 'all';
      await selectEntry(entries.value[0]);
    } else {
      selectedEntry.value = null;
      resolutions.value = [];
    }
  } finally {
    loadingEntries.value = false;
  }
}

async function selectEntry(item: EntryState) {
  selectedEntry.value = item;
  conflictData.value = null;
  showRefPreview.value = false;
  refSnippet.value = null;
  refError.value = '';
  prdSearchQuery.value = '';
  expandedPrdGaps.value = new Set();
  try {
    const res = await devhubApi.listResolutions(item.entry_id);
    resolutions.value = res.items || [];
  } catch {
    resolutions.value = [];
  }
}

async function toggleRefPreview() {
  showRefPreview.value = !showRefPreview.value;
  if (!showRefPreview.value || !selectedEntry.value?.source_ref) return;
  const reqObj = app.getReqById(reqId.value);
  const repoId = reqObj?.target_repo_id;
  if (!repoId) {
    refError.value = '当前需求尚未绑定代码仓库，请先在「需求文档 (PRD)」顶部选择仓库和分支。';
    return;
  }
  const rawRef = selectedEntry.value.source_ref.trim();
  const m = rawRef.match(/^([^:#]+)(?:[:#]L?(\d+)(?:-L?(\d+))?)?/);
  if (!m) return;
  const path = m[1];
  const start = m[2] ? Math.max(1, Number(m[2]) - 5) : 1;
  const end = m[3] ? Number(m[3]) + 10 : start + 45;
  loadingRef.value = true;
  refError.value = '';
  try {
    refSnippet.value = await devhubApi.readRepoFile(repoId, {
      ref: reqObj?.target_branch || undefined,
      path,
      start,
      end,
    });
  } catch (e: any) {
    refSnippet.value = null;
    refError.value = e?.message || '读取源码片段失败';
  } finally {
    loadingRef.value = false;
  }
}

async function runHandoff() {
  if (!reqId.value) return;
  handingOff.value = true;
  try {
    const res = await devhubApi.applyClarifications(reqId.value, handoffUseAI.value);
    handoffOpen.value = false;
    app.notify(`已合入 ${res.applied_count} 条澄清结论至 req_spec #${res.anchor}`);
    await Promise.all([loadData(), app.refreshReqs()]);
    router.push(`/reqs/${reqId.value}/artifacts`);
  } catch (e: any) {
    app.notify(e?.message || '合入规格失败', 'danger');
  } finally {
    handingOff.value = false;
  }
}

function stepEntry(delta: number) {
  const next = filteredEntries.value[selectedIndex.value + delta];
  if (next) selectEntry(next);
}

async function submitResolution() {
  if (!selectedEntry.value || !formConclusion.value.trim()) return;
  submitting.value = true;
  conflictData.value = null;
  try {
    const current = selectedEntry.value;
    const res = await devhubApi.resolveEntry(current.entry_id, {
      action: formAction.value,
      conclusion: formConclusion.value.trim(),
      evidence: formEvidence.value.trim() || undefined,
      base_rev: current.rev,
      base_hash: current.current_hash || current.content_hash,
    });
    if (res && res.ok === false && res.conflict) {
      conflictData.value = res.conflict;
      app.notify('检测到并发基线冲突，请对照差异', 'danger');
      return;
    }
    formConclusion.value = '';
    formEvidence.value = '';
    app.notify('已提交记录');
    const nextCandidate =
      formAction.value === 'resolved'
        ? filteredEntries.value.find((e) => e.entry_id !== current.entry_id)
        : undefined;
    await Promise.all([loadData(nextCandidate?.entry_id || current.entry_id), app.refreshReqs()]);
  } catch (e: any) {
    app.notify(e?.message || '提交失败', 'danger');
  } finally {
    submitting.value = false;
  }
}

async function reloadAndRetry() {
  if (!selectedEntry.value) return;
  await loadData(selectedEntry.value.entry_id);
  conflictData.value = null;
  await submitResolution();
}

function openDismissModal() {
  if (!selectedEntry.value) return;
  dismissReason.value = '';
  dismissEvidence.value = '';
  dismissModalOpen.value = true;
}

async function submitDismissEntry() {
  if (!selectedEntry.value || !dismissReason.value.trim()) return;
  dismissing.value = true;
  conflictData.value = null;
  try {
    const current = selectedEntry.value;
    const res = await devhubApi.resolveEntry(current.entry_id, {
      action: 'dismissed',
      conclusion: dismissReason.value.trim(),
      evidence: dismissEvidence.value.trim() || undefined,
      base_rev: current.rev,
      base_hash: current.current_hash || current.content_hash,
    });
    if (res && res.ok === false && res.conflict) {
      dismissModalOpen.value = false;
      conflictData.value = res.conflict;
      app.notify('检测到并发基线冲突，请对照差异', 'danger');
      return;
    }
    dismissModalOpen.value = false;
    dismissReason.value = '';
    dismissEvidence.value = '';
    app.notify(`已撤回条目 ${current.code}`);
    const nextCandidate = filteredEntries.value.find((e) => e.entry_id !== current.entry_id);
    await Promise.all([loadData(nextCandidate?.entry_id || current.entry_id), app.refreshReqs()]);
  } catch (e: any) {
    app.notify(e?.message || '撤回失败', 'danger');
  } finally {
    dismissing.value = false;
  }
}

async function restoreDismissedEntry(entry: EntryState) {
  submitting.value = true;
  try {
    const res = await devhubApi.resolveEntry(entry.entry_id, {
      action: 'reopened',
      conclusion: '恢复该澄清项继续确认',
      base_rev: entry.rev,
      base_hash: entry.current_hash || entry.content_hash,
    });
    if (res && res.ok === false && res.conflict) {
      conflictData.value = res.conflict;
      app.notify('检测到并发基线冲突，请先刷新后再重试', 'danger');
      return;
    }
    app.notify(`已恢复条目 ${entry.code}，已回到待处理队列`);
    await Promise.all([loadData(entry.entry_id), app.refreshReqs()]);
  } catch (e: any) {
    app.notify(e?.message || '恢复失败', 'danger');
  } finally {
    submitting.value = false;
  }
}

async function markApplied() {
  if (!selectedEntry.value) return;
  submitting.value = true;
  try {
    const current = selectedEntry.value;
    await devhubApi.resolveEntry(current.entry_id, {
      action: 'applied',
      resolution_id: current.latest_resolution_id || current.latest_res_id,
      base_rev: current.rev,
      base_hash: current.current_hash || current.content_hash,
      note: '人工确认已合入基线文档',
    });
    app.notify('已标记为「已落地」');
    await loadData(current.entry_id);
  } catch (e: any) {
    app.notify(e?.message || '标记失败', 'danger');
  } finally {
    submitting.value = false;
  }
}

async function setAssumption(id: string, status: Assumption['status']) {
  try {
    await devhubApi.updateAssumptionStatus(id, status);
    app.notify(`假设状态已更新为 ${status}`);
    await loadData(selectedEntry.value?.entry_id);
  } catch (e: any) {
    app.notify(e?.message || '更新失败', 'danger');
  }
}

function openCreateModal() {
  newEntry.code = `Q-${String(entries.value.length + 1).padStart(3, '0')}`;
  newEntry.group_key = selectedGroup.value || 'general';
  newEntry.severity = 'high';
  newEntry.title = '';
  newEntry.source_ref = '';
  newEntry.body_md = '';
  createModalOpen.value = true;
}

async function createManualEntry() {
  if (!reqId.value || !newEntry.code.trim() || !newEntry.title.trim()) {
    app.notify('请填写条目编号和标题', 'danger');
    return;
  }
  creating.value = true;
  try {
    await devhubApi.batchUpsertClarify(reqId.value, {
      entries: [
        {
          code: newEntry.code.trim(),
          group_key: newEntry.group_key.trim() || 'general',
          severity: newEntry.severity,
          title: newEntry.title.trim(),
          kind: 'question',
          source_ref: newEntry.source_ref.trim(),
          body_md: newEntry.body_md.trim(),
        },
      ],
    });
    createModalOpen.value = false;
    app.notify(`已创建澄清条目 ${newEntry.code}`);
    await Promise.all([loadData(), app.refreshReqs()]);
  } catch (e: any) {
    app.notify(e?.message || '创建失败', 'danger');
  } finally {
    creating.value = false;
  }
}

async function openPrdDrawer() {
  if (!reqId.value) return;
  prdModalOpen.value = true;
  try {
    const ensured = await devhubApi.ensureReqSpec(reqId.value);
    prdArtifactId.value = ensured.id;
    const detail = await devhubApi.getArtifact(ensured.id);
    const rawBlock = (detail.blocks || []).find((b) => b.anchor === 'raw_prd');
    prdText.value = rawBlock?.content_md || '';
    prdBlockRev.value = rawBlock?.rev || 0;
  } catch {
    prdText.value = '';
  }
}

async function savePrdSource() {
  if (!prdArtifactId.value) return;
  savingPrd.value = true;
  try {
    await devhubApi.applyBlocks(prdArtifactId.value, [
      {
        anchor: 'raw_prd',
        content_md: prdText.value,
        origin: 'human',
        expect_rev: prdBlockRev.value,
      },
    ]);
    prdSourceText.value = prdText.value;
    prdModalOpen.value = false;
    app.notify('已保存原始 PRD 素材至 req_spec #raw_prd，原文对照已自动生效');
  } catch (e: any) {
    app.notify(e?.message || '保存失败', 'danger');
  } finally {
    savingPrd.value = false;
  }
}

function onKeyDown(e: KeyboardEvent) {
  if (e.key === 'Escape' && lightboxSrc.value) {
    lightboxSrc.value = '';
    return;
  }
  const tag = (e.target as HTMLElement)?.tagName;
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
  if (e.key === '/') {
    e.preventDefault();
    searchInputRef.value?.focus();
  } else if (e.key === 'j' || e.key === 'J') {
    stepEntry(1);
  } else if (e.key === 'k' || e.key === 'K') {
    stepEntry(-1);
  }
}

function syncViewFromQuery() {
  const tab = String(route.query.tab || '');
  if (tab === 'verifications' || tab === 'source_coverage' || tab === 'reaudit') {
    activeView.value = tab;
  } else if (tab === 'clarify' || route.query.entry) {
    activeView.value = 'clarify';
  }
}

watch(
  () => [route.query.tab, route.query.entry],
  async ([_tab, entryParam]) => {
    syncViewFromQuery();
    const targetId = entryParam ? String(entryParam) : '';
    if (targetId && entries.value.length) {
      const target = entries.value.find((e) => e.entry_id === targetId);
      if (target) {
        if (!filteredEntries.value.some((e) => e.entry_id === targetId)) {
          resetFilters();
          statusFilter.value = 'all';
        }
        await selectEntry(target);
      }
    }
  },
);

watch(reqId, () => loadData(route.query.entry ? String(route.query.entry) : undefined));
onMounted(() => {
  syncViewFromQuery();
  loadData(route.query.entry ? String(route.query.entry) : undefined);
  window.addEventListener('keydown', onKeyDown);
});
onUnmounted(() => {
  window.removeEventListener('keydown', onKeyDown);
});
</script>

<style scoped>
.group-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  padding: 0 8px;
  border: 1px solid var(--rule);
  border-radius: var(--radius-sm);
  background: var(--surface-0);
  font-size: 12px;
  color: var(--ink-2);
  cursor: pointer;
  transition: all var(--motion);
}
.group-pill:hover {
  background: var(--surface-2);
  border-color: var(--rule-strong);
  color: var(--ink);
}
.group-pill.is-active {
  background: var(--accent);
  border-color: var(--accent);
  color: var(--accent-fg);
  font-weight: 500;
}
.status-tab {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  border: none;
  border-bottom: 2px solid transparent;
  background: transparent;
  padding: 0;
  font-size: 12px;
  font-weight: 500;
  color: var(--ink-3);
  cursor: pointer;
  white-space: nowrap;
}
.status-tab:hover {
  color: var(--ink);
}
.status-tab.is-active {
  color: var(--accent);
  border-bottom-color: var(--accent);
  font-weight: 600;
}
.queue-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  border-bottom: 1px solid var(--rule);
  cursor: pointer;
  transition: background var(--motion);
}
.queue-item:hover {
  background: var(--surface-2);
}
.queue-item.is-selected {
  background: var(--surface-0);
  box-shadow: inset 3px 0 0 var(--accent);
}
.prd-line {
  transition: background var(--motion);
}
.prd-line:hover {
  background: var(--surface-1);
}
.prd-line.is-highlighted {
  background: rgba(245, 158, 11, 0.14);
  box-shadow: inset 3px 0 0 #d97706;
}
.prd-line__add {
  opacity: 0;
  width: 18px;
  height: 18px;
  border: none;
  border-radius: 3px;
  background: var(--ink);
  color: var(--surface-0);
  font-size: 13px;
  line-height: 1;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: opacity var(--motion);
}
.prd-line:hover .prd-line__add,
.prd-line__add:focus-visible {
  opacity: 1;
}
.view-tab-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 11px;
  border: none;
  border-radius: calc(var(--radius) - 2px);
  background: transparent;
  color: var(--ink-2);
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
  transition: all var(--motion);
}
.view-tab-btn:hover {
  color: var(--ink);
}
.view-tab-btn.is-active {
  background: var(--surface-0);
  color: var(--ink);
  font-weight: 600;
  box-shadow: var(--shadow-pill);
}
.dh-tag--dismissed {
  background: var(--surface-2);
  border-color: transparent;
  color: var(--ink-3);
}
.dh-tag--dismissed .dh-tag__dot {
  background: var(--dot-muted);
}
</style>
