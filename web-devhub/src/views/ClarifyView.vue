<template>
  <div class="h-dvh flex flex-col overflow-hidden">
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
        <span class="mono text-[11px] opacity-75">{{ clarifiedCount }}/{{ entries.length }}</span>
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

      <div class="ml-auto flex items-center flex-wrap gap-2">
        <div class="flex items-center gap-2 text-[12px]" style="color: var(--ink-2)">
          <span>已澄清</span>
          <div class="w-[72px] h-1.5 rounded-full overflow-hidden" style="background: var(--surface-2)">
            <div class="h-full transition-all" :style="{ width: `${progressPercent}%`, background: 'var(--accent)' }" />
          </div>
          <span class="mono">{{ clarifiedCount }}/{{ entries.length }}</span>
          <span v-if="awaitingCount > 0" class="dh-tag dh-tag--awaiting">
            <span class="dh-tag__dot" />{{ awaitingCount }} 待回复
          </span>
        </div>

        <router-link :to="`/reqs/${reqId}/prd`" class="dh-btn dh-btn--sm">
          <FileText :size="13" />
          <span>PRD 文档</span>
        </router-link>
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
      </div>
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
              <option value="blocking">blocking（阻断）</option>
              <option value="high">high（高）</option>
              <option value="medium">medium（中）</option>
              <option value="low">low（低）</option>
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
            :class="{ 'is-selected': selectedEntry?.entry_id === item.entry_id }"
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
                <span class="dh-tag" :class="`dh-tag--${item.severity}`">{{ item.severity }}</span>
                <span class="dh-tag" :class="`dh-tag--${item.state}`">
                  <span class="dh-tag__dot" />{{ stateLabel(item.state) }}
                </span>
              </div>
            </div>
            <div class="text-[13px] font-medium leading-snug">{{ item.title }}</div>
            <div class="flex items-center flex-wrap gap-1 mt-0.5">
              <span class="dh-tag">{{ item.group_key || 'general' }}</span>
              <span v-if="item.awaiting_reply" class="dh-tag dh-tag--awaiting">
                <span class="dh-tag__dot" />待回复
              </span>
              <span v-if="item.applied" class="dh-tag dh-tag--applied">已落地</span>
              <span class="mono text-[10px] ml-auto" style="color: var(--ink-4)">rev {{ item.rev }}</span>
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
                <span class="dh-tag" :class="`dh-tag--${selectedEntry.severity}`">{{ selectedEntry.severity }}</span>
                <span class="dh-tag">{{ selectedEntry.group_key || 'general' }}</span>
                <span v-if="selectedEntry.awaiting_reply" class="dh-tag dh-tag--awaiting">
                  <span class="dh-tag__dot" />待回复
                </span>
                <span v-if="selectedEntry.applied" class="dh-tag dh-tag--applied">已落地</span>
                <span class="mono text-[11px]" style="color: var(--ink-4)">
                  rev {{ selectedEntry.rev }} · {{ (selectedEntry.content_hash || '').slice(0, 8) }}
                </span>
              </div>
              <h2 class="m-0 text-[20px] font-semibold leading-snug">{{ selectedEntry.title }}</h2>
            </div>

            <div class="flex items-center gap-1.5 shrink-0">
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

          <!-- Problem Body (Rendered Markdown + Source Ref Preview) -->
          <div class="dh-card flex flex-col gap-3">
            <div class="flex items-center justify-between flex-wrap gap-2">
              <span class="text-[11px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
                问题描述与上下文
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

            <MarkdownView
              v-if="selectedEntry.body_md"
              :content="selectedEntry.body_md"
            />
            <p v-else class="m-0 text-[13px]" style="color: var(--ink-3)">
              （暂无详细正文描述，可在下方补充讨论或决议）
            </p>

            <!-- Candidate Option One-Click Adopt Pills -->
            <div
              v-if="candidateOptions.length"
              class="pt-3 flex flex-col gap-1.5"
              style="border-top: 1px dashed var(--rule)"
            >
              <span class="text-[11px] font-semibold" style="color: var(--ink-3)">
                检测到候选方案（点击一键采纳到决议框）
              </span>
              <div class="flex flex-wrap gap-1.5">
                <button
                  v-for="(opt, idx) in candidateOptions"
                  :key="idx"
                  type="button"
                  class="dh-btn dh-btn--sm"
                  @click="adoptOption(opt)"
                >
                  <span class="font-semibold">{{ opt.label }}</span>
                  <span class="truncate max-w-[260px]" style="color: var(--ink-2)">{{ opt.text }}</span>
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
            <input v-model="newEntry.group_key" class="dh-input" placeholder="auth / billing" />
          </div>
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">严重度</label>
            <select v-model="newEntry.severity" class="dh-select">
              <option value="blocking">blocking</option>
              <option value="high">high</option>
              <option value="medium">medium</option>
              <option value="low">low</option>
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
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { diffLines } from 'diff';
import {
  Check,
  CheckCheck,
  ChevronLeft,
  ChevronRight,
  FileCode2,
  FileText,
  Plus,
  Sparkles,
} from 'lucide-vue-next';
import { devhubApi, type Assumption, type EntryState, type Resolution } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import { extractCandidateOptions } from '@/utils/markdown';
import MarkdownView from '@/components/ui/MarkdownView.vue';
import MarkdownEditor from '@/components/ui/MarkdownEditor.vue';
import UiDialog from '@/components/ui/UiDialog.vue';

const route = useRoute();
const router = useRouter();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));

const entries = ref<EntryState[]>([]);
const assumptions = ref<Assumption[]>([]);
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
const statusFilter = ref<'pending' | 'open' | 'stale' | 'awaiting' | 'clarified' | 'all'>('pending');
const severityFilter = ref('');
const appliedFilter = ref('');
const keyword = ref('');
const searchInputRef = ref<HTMLInputElement | null>(null);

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

const candidateOptions = computed(() => extractCandidateOptions(selectedEntry.value?.body_md));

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
    cur.total++;
    if (e.state === 'clarified') cur.done++;
    map.set(k, cur);
  }
  return Array.from(map.values());
});

const clarifiedCount = computed(() => entries.value.filter((e) => e.state === 'clarified').length);
const unappliedClarifiedCount = computed(
  () => entries.value.filter((e) => e.state === 'clarified' && !e.applied).length,
);
const awaitingCount = computed(() => entries.value.filter((e) => e.awaiting_reply).length);
const progressPercent = computed(() =>
  entries.value.length ? Math.round((clarifiedCount.value / entries.value.length) * 100) : 0,
);
const unverifiedAssumptions = computed(
  () => assumptions.value.filter((a) => a.status === 'unverified').length,
);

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
  if (tab === 'pending') return e.state !== 'clarified' || e.awaiting_reply;
  if (tab === 'open') return e.state === 'open' || e.state === 'reopened';
  if (tab === 'stale') return e.state === 'stale';
  if (tab === 'awaiting') return e.awaiting_reply;
  if (tab === 'clarified') return e.state === 'clarified';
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

function stateLabel(s: string) {
  return ({ open: '未澄清', clarified: '已澄清', stale: '已过期', reopened: '已重开' } as Record<string, string>)[s] || s;
}

function actionLabel(a: string) {
  return (
    ({
      resolved: '澄清结论',
      comment: '讨论 / 追问',
      ack_reply: '回复追问',
      reopened: '重新打开',
      applied: '已落地回执',
    } as Record<string, string>)[a] || a
  );
}

function formatTime(t?: string) {
  return t ? t.replace('T', ' ').slice(0, 19) : '';
}

function adoptOption(opt: { label: string; text: string }) {
  formAction.value = 'resolved';
  formConclusion.value = `采纳 ${opt.label}：${opt.text}`;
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
        resolution_id: item.latest_res_id,
        base_rev: item.rev,
        base_hash: item.content_hash,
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
    const [eRes, aRes] = await Promise.all([
      devhubApi.listEntries(reqId.value),
      devhubApi.listAssumptions(reqId.value).catch(() => ({ items: [] })),
    ]);
    entries.value = eRes.items || [];
    assumptions.value = aRes.items || [];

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
      base_hash: current.content_hash,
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

async function markApplied() {
  if (!selectedEntry.value) return;
  submitting.value = true;
  try {
    const current = selectedEntry.value;
    await devhubApi.resolveEntry(current.entry_id, {
      action: 'applied',
      resolution_id: current.latest_res_id,
      base_rev: current.rev,
      base_hash: current.content_hash,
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
    prdModalOpen.value = false;
    app.notify('已保存原始 PRD 素材至 req_spec #raw_prd');
  } catch (e: any) {
    app.notify(e?.message || '保存失败', 'danger');
  } finally {
    savingPrd.value = false;
  }
}

function onKeyDown(e: KeyboardEvent) {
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

watch(reqId, () => loadData());
onMounted(() => {
  loadData();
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
</style>
