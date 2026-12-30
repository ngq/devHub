<template>
  <section class="delivery" :aria-busy="busy" aria-label="研发交付">
    <div class="row between">
      <h3><PackageCheck :size="16" />研发交付</h3>
      <button v-if="doc.kind === 'doc'" class="dh-btn dh-btn--sm dh-btn--ghost" :disabled="busy" @click="refresh">
        <RefreshCw :size="13" :class="{ 'animate-spin': busy }" />刷新
      </button>
    </div>
    <p v-if="error && !mode && !preview" class="dh-alert dh-alert--danger" role="alert">{{ error }}</p>
    <p v-if="doc.kind !== 'doc'" class="note">请从模板创建普通文档，再发布为需求。</p>
    <p v-else-if="!loaded" class="note">{{ busy ? '正在读取交付状态…' : '请刷新以读取交付状态。' }}</p>
    <template v-else-if="!data">
      <form v-if="editable" class="stack" @submit.prevent="previewPublication">
        <p class="note">确认发布后将在同一工作区创建需求，并将已保存正文作为 PRD 原文提供给工作台成员。后续编辑仅保存在文档中。</p>
        <label>需求编号<input v-model.trim="form.key" class="dh-input mono" required placeholder="REQ-001" maxlength="100" /></label>
        <label>需求标题<input v-model.trim="form.title" class="dh-input" required maxlength="180" /></label>
        <label>风险档位<select v-model="form.risk_level" class="dh-select">
          <option v-for="level in RISK_LEVELS" :key="level.key" :value="level.key">{{ level.label }} · {{ level.desc }}</option>
        </select></label>
        <button class="dh-btn dh-btn--primary" :disabled="busy || !form.title || !form.key"><UploadCloud :size="15" />预览并创建需求</button>
      </form>
      <p v-else class="note">尚未关联需求，请联系文档编辑者发布。</p>
    </template>
    <template v-else-if="trace">
      <div class="summary stack">
        <div class="row between">
          <strong class="mono">{{ data.req.key }} · {{ data.req.version }}</strong>
          <span class="dh-tag" :class="data.locked ? 'dh-tag--applied' : 'dh-tag--accent'">
            <LockKeyhole v-if="data.locked" :size="11" />{{ accepted ? '已验收' : data.locked ? '已冻结' : '可修订' }}
          </span>
        </div>
        <RouterLink class="req-title" :to="`${workbench}/prd`">{{ data.req.title }} <ArrowUpRight :size="14" /></RouterLink>
        <p class="note">文档 r{{ doc.rev }} · {{ data.raw_rev ? `工作台原文 r${data.raw_rev}` : '尚无原文' }}</p>
      </div>
      <p v-if="conflict" class="dh-alert dh-alert--warn" role="alert">工作台已从 r{{ data.source_rev }} 更新到 r{{ data.raw_rev }}，请先核对差异。不会自动覆盖任何一方。</p>
      <div v-if="!accepted" class="stack">
        <h3><ShieldCheck :size="15" />当前阶段 · {{ stageName }}</h3>
        <GateResultAlert v-if="gate" :gate="gate" />
        <p v-else class="dh-alert dh-alert--warn" role="status">尚无门禁结果，请刷新后查看。</p>
      </div>
      <div class="stack">
        <h3>{{ accepted ? '文档同步' : '下一步' }}</h3>
        <p v-if="conflict" class="note">请在「变更影响」中对比工作台原文与当前草稿。</p>
        <p v-else-if="pending" class="note">当前草稿尚未发布。{{ data.locked ? '如需变更，请先提交变更请求，冻结交付包不会改变。' : '发布将同步正文，不改动规则、验收项或测试。' }}</p>
        <p v-else class="note">文档 r{{ data.published_rev }} 已与工作台原文同步，后续编辑不会自动发布。</p>
        <div class="row actions">
          <button class="dh-btn" :class="{ 'dh-btn--primary': conflict }" :disabled="busy" @click="open('impact')"><GitCompare :size="14" />变更影响</button>
          <button v-if="editable && !data.locked && !conflict" class="dh-btn" :class="{ 'dh-btn--primary': pending }" :disabled="busy" @click="previewPublication"><UploadCloud :size="14" />预览发布</button>
          <button v-if="editable && data.locked" class="dh-btn" :disabled="busy" @click="open('change')">发起变更</button>
        </div>

        <p v-if="!owner && !accepted" class="note">阶段推进、冻结、接受变更与验收需由文档所有者确认。</p>
        <button v-else-if="!accepted" class="dh-btn" :class="{ 'dh-btn--primary': gate?.passed && !conflict && !(earlyStage && pending) }" :disabled="busy || conflict || !data.raw_rev" @click="open(accepting ? 'sign' : 'advance')">
          <LockKeyhole v-if="freezing" :size="14" />{{ !accepting && !gate?.passed ? '核对门禁与推进条件' : stageAction }}
        </button>
        <nav class="row links" aria-label="需求工作台">
          <RouterLink :to="`${workbench}/prd`">需求工作台 <ArrowUpRight :size="12" /></RouterLink>
          <RouterLink :to="`${workbench}/clarify`">澄清</RouterLink>
          <RouterLink :to="`${workbench}/artifacts`">产物评审</RouterLink>
          <RouterLink :to="`${workbench}/plan`">计划</RouterLink>
          <RouterLink :to="`${workbench}/workitems`">工位</RouterLink>
        </nav>
      </div>

      <div class="section stack">
        <h3><ListChecks :size="15" />追溯与测试</h3>
        <p class="note">{{ trace.rules.length }} 条规则 · {{ trace.rows.length }} 项验收 · {{ data.tasks.length }} 个任务 · {{ trace.tests.length }} 个用例</p>
        <button class="dh-btn" :disabled="busy" @click="open('trace')">查看追溯矩阵与执行记录</button>
        <div v-if="canEditTrace" class="row actions">
          <button class="dh-btn dh-btn--sm" :disabled="busy" @click="newBlock()"><Plus :size="13" />{{ data.locked ? '新增用例' : '新增规格 / 用例' }}</button>
          <button v-if="owner && canRecord" class="dh-btn dh-btn--sm" :disabled="busy || !trace.tests.length || !trace.rows.length" @click="editCoverage()">分配必测用例</button>
          <button v-if="canRecord" class="dh-btn dh-btn--sm" :disabled="busy || !executableRows.length" @click="newResult()">登记测试结果</button>
        </div>
        <p v-if="canEditTrace && !canRecord" class="note">需求已重开，请重新冻结后再分配必测用例和登记结果。</p>
        <p v-else-if="canEditTrace && !executableRows.length" class="note">请由所有者分配必测用例，并在产物评审中确认用例后再登记结果。</p>
      </div>

      <div class="section stack">
        <h3><Archive :size="15" />冻结交付包 · {{ data.versions.length }}</h3>
        <p v-if="!data.versions.length" class="note">通过冻结门禁并命名后，交付包将保留当时的原文、规格和研发上下文。</p>
        <div v-for="v in data.versions" :key="v.version" class="row between version">
          <div class="flex-1 min-w-0">
            <strong>{{ v.version }} · {{ v.name || '历史规格' }}</strong>
            <p class="note">{{ v.doc_rev == null ? '历史规格快照' : `文档 r${v.doc_rev} · 原文 r${v.source_rev}` }}<br />{{ v.created_by }} · {{ date(v.created_at) }}</p>
          </div>
          <router-link v-if="v.snapshot_id && v.doc_id" class="dh-btn dh-btn--sm" target="_blank" :to="`/docs/${v.doc_id}/versions/${v.snapshot_id}`">原版</router-link>
          <button class="dh-btn dh-btn--sm" :aria-label="`下载 ${v.version} 交付包`" :disabled="busy" @click="run(() => api.download(v.version))">
            <Download :size="13" />JSON
          </button>
        </div>
      </div>
      <details v-if="data.changes.length" class="section" :open="data.changes.some(c => c.status === 'open')">
        <summary>变更请求 · {{ data.changes.length }}</summary>
        <div v-for="cr in data.changes" :key="cr.id" class="item stack">
          <div class="row between"><span class="mono">{{ cr.baseline_ref || cr.id }}</span><span class="dh-tag">{{ cr.status === 'accepted' ? '已接受' : cr.status === 'open' ? '待处理' : '已关闭' }}</span></div>
          <p>{{ cr.reason }}</p>
          <p class="note">{{ cr.origin_req }} · {{ date(cr.created_at) }}</p>
          <button v-if="owner && data.locked && cr.status === 'open' && (!cr.baseline_ref || cr.baseline_ref === data.req.version)" class="dh-btn dh-btn--sm" :disabled="busy" @click="selectedCR = cr; open('accept')">审阅并重开</button>
        </div>
      </details>

      <UiDialog v-if="mode" :open="true" :title="dialogTitles[mode]" :wide="mode === 'trace' || mode === 'impact'" @update:open="close">
        <div class="delivery dialog">
          <p class="note">{{ data.req.key }} · {{ data.req.version }} · 原文 r{{ data.raw_rev }} · 已保存文档 r{{ data.rev }}</p>
          <p v-if="doc.rev !== data.rev" class="dh-alert dh-alert--warn">文档已更新，请关闭并重新打开后核对。</p>
          <template v-if="mode === 'advance' && gate">
            <GateResultAlert :gate="gate" />
            <p v-if="earlyStage && pending" class="dh-alert dh-alert--warn">请先将当前文档发布至工作台。</p>
            <template v-if="freezing">
              <details open><summary>本次冻结的规则与验收项</summary>
                <div v-for="b in data.blocks.filter(b => b.kind === 'req_spec')" :key="b.id" class="item"><b>{{ b.anchor }} · {{ b.origin === 'confirmed' ? '已确认' : '未确认' }}</b><p class="prose-text">{{ b.content_md }}</p></div>
              </details>
              <label>交付版本名称<input v-model.trim="freezeName" class="dh-input" maxlength="120" placeholder="如：结算一期 · 开发基线" /></label>
              <p class="note">冻结会生成不可更改的交付包。后续草稿需经变更流程后才能发布。</p>
            </template>
            <p v-else-if="!earlyStage" class="note">仅推进已冻结需求，不会将文档草稿写入基线。</p>
            <label class="row"><input v-model="confirmed" type="checkbox" />我已核对当前版本与门禁结果，同意{{ stageAction }}</label>
            <button class="dh-btn dh-btn--primary" :disabled="busy || !confirmed || !gate.passed || (earlyStage && pending) || (freezing && !freezeName)" @click="submit()">{{ stageAction }}</button>
          </template>

          <p v-else-if="mode === 'advance'" class="dh-alert dh-alert--warn" role="alert">尚无门禁结果，请关闭并刷新交付状态。</p>
          <template v-else-if="mode === 'impact' && impact">
            <label v-if="data.versions.length">对比基准<select v-model="againstRaw" class="dh-select" @change="confirmed = false">
              <option :value="false">最近冻结版本 {{ data.versions[0].version }}（含规则与验收项）</option>
              <option :value="true">工作台原文 r{{ data.raw_rev }}</option>
            </select></label>
            <p v-if="!impact.deltas.length" class="dh-alert dh-alert--ok">与所选基准一致。</p>
            <template v-else>
              <p class="note">按变更段落、来源登记、锚点、原句及任务依赖查找，未建立关联的影响需人工排查。内嵌图片以摘要区分。</p>
              <dl class="impact">
                <template v-for="group in impactGroups" :key="group.label">
                  <dt>{{ group.label }}</dt><dd>{{ group.items.join('；') || '未匹配' }}</dd>
                </template>
              </dl>
              <p v-if="impact.large" class="note">差异较大，以下展示替换前后的完整内容。</p>
              <div class="diff" role="region" aria-label="变更前后对照" tabindex="0">
                <div v-for="(delta, i) in impact.deltas" :key="i" :class="delta.added ? 'addition' : 'deletion'">
                  <b>{{ delta.added ? '＋ 新版' : '− 原版' }} · {{ delta.label }}</b><p class="prose-text">{{ delta.text }}</p>
                </div>
              </div>
            </template>
            <template v-if="conflict && againstRaw && editable && !data.locked && data.raw_rev">
              <p class="dh-alert dh-alert--warn">如需合并，请先关闭此窗口并编辑文档，再重新核对。继续会以文档 r{{ data.rev }} 替换工作台原文 r{{ data.raw_rev }}。</p>
              <button class="dh-btn dh-btn--primary" :disabled="busy || doc.rev !== data.rev" @click="previewPublication">预览合并发布</button>
            </template>
            <button v-if="editable && data.locked" class="dh-btn" :disabled="busy" @click="open('change')">提交变更请求</button>
          </template>

          <template v-else-if="mode === 'trace'">
            <div class="row between"><h3>验收项 → 规则 / 研发 / 测试 / 签署</h3>
              <button v-if="canEditTrace" class="dh-btn dh-btn--sm" @click="newBlock()">新增{{ data.locked ? '测试用例' : '规格或用例' }}</button>
            </div>
            <p class="note">仅所有者明确分配的用例属于必测关系，正文提及不等于分配。每个验收项、每个用例都需分配，且每组关系均需在当前版本通过测试。</p>
            <p v-if="!trace.rows.length" class="dh-alert dh-alert--warn">暂无 ac.* 验收项。请新增验收项并分配必测用例。</p>
            <article v-for="row in trace.rows" :key="row.ac.id" class="item stack">
              <h3>{{ row.ac.anchor }} · r{{ row.ac.rev }}</h3>
              <p class="prose-text">{{ row.ac.content_md }}</p>
              <div class="trace-grid">
                <div><b>规则与变更点</b>
                  <p v-for="rule in row.rules" :key="rule.id">{{ rule.anchor }} · {{ rule.content_md }}</p>
                  <p v-for="point in row.points" :key="point.cp_id">{{ point.cp_code }} · {{ point.req_text }} {{ point.blocker }}</p>
                  <p v-if="!row.rules.length && !row.points.length" class="note">暂无关联</p>
                </div>
                <div><b>实施任务</b>
                  <p v-for="task in row.tasks" :key="task.id">{{ taskLabel(task) }} · {{ task.state }}<br /><code>{{ task.verify_cmd }}</code></p>
                  <p v-if="!row.tasks.length" class="note">尚未拆解</p>
                  <p v-if="row.coverage" class="note">{{ row.coverage.work_item_count }} 个工位 · {{ row.coverage.commit_count }} 次提交</p>
                </div>
                <div><b>必测用例</b>
                  <div v-for="link in row.cases" :key="link.coverage.id">
                    <p>{{ link.test.anchor }} · r{{ link.test.rev }} · {{ link.test.content_md }}</p>
                    <p class="note">必测 #{{ link.coverage.id }} · {{ link.coverage.actor_id }}<span v-if="link.latest"> · 记录 #{{ link.latest.id }}</span></p>
                    <div class="row">
                      <span class="dh-tag" :class="{ 'dh-tag--applied': link.status === 'passed' }">{{ link.latest && link.status === link.latest.result ? testLabels[link.latest.result] : link.status }}</span>
                      <button v-if="owner && canRecord" class="dh-btn dh-btn--sm" @click="editCoverage(row.ac, link.test)">编辑关系</button>
                      <button v-if="canRecord && link.executable" class="dh-btn dh-btn--sm" @click="newResult(row.ac, link.test)">登记结果</button>
                    </div>
                  </div>
                  <p v-if="!row.cases.length" class="note">尚未分配必测用例</p>
                </div>
                <div><b>验收单引用</b><p v-for="signature in row.signed" :key="signature.id">{{ signature.anchor }} · {{ signature.title }}</p><p v-if="!row.signed.length" class="note">暂无签署记录</p></div>
              </div>
              <div v-if="canEditTrace" class="row">
                <button class="dh-btn dh-btn--sm" @click="newBlock(row.ac)">新增用例草稿</button>
                <button v-if="owner && canRecord && trace.tests.length" class="dh-btn dh-btn--sm" @click="editCoverage(row.ac)">分配必测用例</button>
              </div>
              <details v-if="row.runs.length"><summary>历史记录 · {{ row.runs.length }}</summary>
                <div v-for="r in row.runs" :key="r.id" class="item">
                  <b>#{{ r.id }} · {{ testLabels[r.result] }}{{ r.is_current ? '' : '（旧版本）' }}</b>
                  <p class="note">{{ r.version }} · 原文 r{{ r.source_rev }} · {{ row.ac.anchor }} r{{ r.ac_rev }} · {{ blockName(r.test_id) }} r{{ r.test_rev }} <span v-if="r.rule_id">· {{ blockName(r.rule_id) }} r{{ r.rule_rev }}</span> {{ r.task_id }} · {{ r.actor_id }} · {{ date(r.created_at) }}</p>
                  <p class="prose-text">{{ r.evidence }}</p>
                </div>
              </details>
            </article>
            <details v-if="trace.unlinkedRules.length || trace.unlinkedTasks.length || trace.unlinkedTests.length" open>
              <summary>未关联验收项</summary>
              <p v-for="b in [...trace.unlinkedRules, ...trace.unlinkedTests]" :key="b.id">{{ blockLabel(b) }}</p>
              <p v-for="task in trace.unlinkedTasks" :key="task.id">任务 · {{ taskLabel(task) }}</p>
            </details>
            <details v-for="signature in trace.signatures" :key="signature.id"><summary>{{ signature.title }}</summary><p class="prose-text">{{ signature.content_md }}</p></details>
          </template>

          <form v-else-if="mode === 'block'" class="stack" @submit.prevent="submit()">
            <label>新增至工作台<select v-model="blockKind" class="dh-select">
              <option v-if="!data.locked" value="ac">验收项</option><option v-if="!data.locked" value="rules">业务规则</option><option value="test">测试用例</option>
            </select></label>
            <label>唯一编号<div class="row"><span class="mono">{{ blockKind }}.</span><input v-model.trim="blockCode" class="dh-input flex-1" required maxlength="80" placeholder="例如 checkout 或 1" /></div></label>
            <label>内容<textarea v-model="blockText" class="dh-textarea" rows="6" required placeholder="可引用 rules.checkout、ac.1 等完整锚点" /></label>
            <p class="note">只会新增，不会覆盖已有块。请在产物评审中人工确认，并由所有者在追溯矩阵中分配必测关系。</p>
            <button class="dh-btn dh-btn--primary" :disabled="busy || !blockCode || !blockText.trim()">确认新增</button>
          </form>

          <form v-else-if="mode === 'coverage'" class="stack" @submit.prevent="submit()">
            <p class="note">每个验收项可分配多个用例，同一用例也可分配给多个验收项。修改正文、验收项或用例后需重新核对并复测。</p>
            <label>验收项<select v-model="test.ac" required class="dh-select" @change="confirmed = false">
              <option value="">选择验收项</option><option v-for="row in trace.rows" :key="row.ac.id" :value="row.ac.id">{{ blockLabel(row.ac) }}</option>
            </select></label>
            <p v-if="chosenRow" class="item prose-text">r{{ chosenRow.ac.rev }} · {{ chosenRow.ac.content_md }}</p>
            <label>用例<select v-model="test.case" required class="dh-select" @change="confirmed = false">
              <option value="">选择用例</option><option v-for="b in trace.tests" :key="b.id" :value="b.id">{{ b.title }} · {{ blockLabel(b) }}</option>
            </select></label>
            <p v-if="chosenTest" class="item prose-text">r{{ chosenTest.rev }} · {{ chosenTest.content_md }}</p>
            <template v-if="chosenTest && chosenRow">
              <p v-if="chosenCoverage?.required" class="note">已分配 #{{ chosenCoverage.id }} · 原文 r{{ chosenCoverage.source_rev }} · 验收项 r{{ chosenCoverage.ac_rev }} · 用例 r{{ chosenCoverage.test_rev }} · {{ chosenCoverage.actor_id }}</p>
              <label class="row"><input v-model="confirmed" type="checkbox" />我已核对这组关系，修改将保留历史记录，但不会沿用旧测试结果</label>
              <button v-if="!chosenCoverage?.required || !coverageCurrent" class="dh-btn dh-btn--primary" :disabled="busy || !confirmed">{{ chosenCoverage?.required ? '重新确认必测关系' : '设为必测' }}</button>
              <button v-if="chosenCoverage?.required" type="button" class="dh-btn" :disabled="busy || !confirmed" @click="submit(false)">解除必测关系</button>
            </template>
          </form>

          <form v-else-if="mode === 'record'" class="stack" @submit.prevent="submit()">
            <p class="note">结果仅归属于上方工作台版本，不包含未发布的草稿；重新冻结或修改相关块后需复测。</p>
            <label>验收项<select v-model="test.ac" required class="dh-select" @change="test.task = ''; test.case = ''">
              <option value="">选择验收项</option><option v-for="row in executableRows" :key="row.ac.id" :value="row.ac.id">{{ blockLabel(row.ac) }}</option>
            </select></label>
            <label>已确认的必测用例<select v-model="test.case" required class="dh-select">
              <option value="">选择测试用例</option><option v-for="item in executableTests" :key="item.test.id" :value="item.test.id">{{ item.test.title }} · {{ blockLabel(item.test) }}</option>
            </select></label>
            <p v-if="chosenTest" class="prose-text item">{{ chosenTest.content_md }}</p>
            <label>关联规则<select v-model="test.rule" class="dh-select">
              <option value="">未指定</option><option v-for="b in trace.rules" :key="b.id" :value="b.id">{{ blockLabel(b) }}</option>
            </select></label>
            <label>关联实施任务<select v-model="test.task" class="dh-select">
              <option value="">未指定</option><option v-for="task in chosenRow?.tasks" :key="task.id" :value="task.id">{{ taskLabel(task) }}</option>
            </select></label>
            <label>实际结果<select v-model="test.result" class="dh-select" required><option value="">请选择</option><option v-for="(label, value) in testLabels" :key="value" :value="value">{{ label }}</option></select></label>
            <label>执行证据<textarea v-model.trim="test.evidence" class="dh-textarea" required maxlength="4000" placeholder="环境、提交号、实际输出或证据链接" /></label>
            <button class="dh-btn dh-btn--primary" :disabled="busy || !test.evidence || !test.result || !chosenExecutable">写入测试报告</button>
          </form>

          <template v-else-if="mode === 'change' || mode === 'sign' || mode === 'accept'">
            <p v-if="mode === 'change'">将当前草稿保存为命名提案，仅把原因与版本引用发送至工作台。接受后仍需手动发布，旧交付包保持不变。</p>
            <template v-else-if="mode === 'accept'">
              <p class="prose-text item">{{ selectedCR?.reason }}</p>
              <p>确认后需求将重回澄清阶段，不会自动发布任何草稿或改写历史交付包。</p>
            </template>
            <template v-else>
              <GateResultAlert v-if="gate" :gate="gate" />
              <p>签署对象为冻结基线 {{ data.req.version }}，不包含草稿。所有用例必须已确认，每一组必测关系的最新执行均须通过。系统将在生成验收单时再次检查测试证据与 S8 门禁。</p>
              <button class="dh-btn dh-btn--sm" @click="open('trace')">查看测试证据</button>
            </template>
            <label v-if="mode !== 'accept'">{{ mode === 'change' ? '变更原因与影响' : '验收结论' }}<textarea v-model.trim="reason" class="dh-textarea" maxlength="4000" /></label>
            <label v-if="mode !== 'change'" class="row"><input v-model="confirmed" type="checkbox" />我已核对版本与内容，并确认执行</label>
            <button class="dh-btn dh-btn--primary" :disabled="busy || (mode !== 'accept' && !reason) || (mode !== 'change' && !confirmed)" @click="submit()">{{ dialogTitles[mode] }}</button>
          </template>
          <p v-if="error" class="dh-alert dh-alert--danger" role="alert">{{ error }}</p>
        </div>
      </UiDialog>
    </template>
    <UiDialog v-if="preview" :open="true" title="发布预览" wide @update:open="close">
      <div class="delivery dialog">
        <h3>{{ preview.command.doc_title }} · 文档 r{{ preview.command.expect_rev }}</h3>
        <p>{{ preview.command.req_id ? '更新需求' : '创建需求' }}：{{ preview.command.key }} · {{ preview.command.title }} {{ preview.command.version }} · {{ RISK_LEVELS.find(r => r.key === preview?.command.risk_level)?.label }}</p>
        <p class="note">来源 r{{ preview.command.source_rev }} · {{ preview.command.req_id ? '仅替换工作台原文，不改动规则和验收项。' : '将以下正文作为工作台原文，供工作区成员查看。' }}内嵌资源以摘要展示。</p>
        <p v-if="preview.command.reconcile_rev" class="dh-alert dh-alert--warn">工作台原文已更新，确认发布将覆盖 r{{ preview.command.reconcile_rev }}。如需先合并，请关闭并编辑文档。</p>
        <template v-if="data && impact">
          <p v-if="!impact.deltas.length" class="note">与工作台原文一致。</p>
          <div v-else class="diff" role="region" aria-label="发布前后对照" tabindex="0">
            <div v-for="(delta, i) in impact.deltas" :key="i" :class="delta.added ? 'addition' : 'deletion'">
              <b>{{ delta.added ? '＋ 新版' : '− 原版' }} · {{ delta.label }}</b><p class="prose-text">{{ delta.text }}</p>
            </div>
          </div>
        </template>
        <details :open="!data"><summary>待发布正文 · {{ preview.source.markdown.length }} 字符</summary><p class="item prose-text">{{ preview.source.markdown }}</p></details>
        <label class="row"><input v-model="confirmed" type="checkbox" />我已核对以上版本、内容与发布目标，确认以此文档为准</label>
        <p v-if="error" class="dh-alert dh-alert--danger" role="alert">{{ error }}</p>
        <button class="dh-btn dh-btn--primary" :disabled="busy || !confirmed" @click="confirmPublication">{{ preview.command.reconcile_rev ? '确认合并并发布' : preview.command.req_id ? '确认发布' : '确认创建并发布' }}</button>
      </div>
    </UiDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, shallowRef } from 'vue';
import { Archive, ArrowUpRight, Download, GitCompare, ListChecks, LockKeyhole, PackageCheck, Plus, RefreshCw, ShieldCheck, UploadCloud } from 'lucide-vue-next';
import type { DocBridge, DocDetail, DocSelection } from '@/api/documents';
import { RISK_LEVELS, STAGES, type GateResult } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';
import GateResultAlert from '@/components/GateResultAlert.vue';
import { deliveryApi, testLabels, type DeliveryBlock, type DeliveryChange, type DeliveryOverview, type DeliveryPin, type Publication, type PublicationSource, type TestInput } from './delivery';
import { capturePublication, checkPublication, type PublicationReview } from './deliveryPublication';
import { artifactLabel, blockLabel, compareDelivery, taskLabel, traceDelivery } from './deliveryAnalysis';

const props = defineProps<{ doc: DocDetail; selection: DocSelection; bridge: DocBridge }>();
const emit = defineEmits<{ refresh: [] }>();
const app = useAppStore();
const api = deliveryApi(props.doc.id);
const form = reactive<Publication>({ key: `REQ-${String(app.reqs.length + 1).padStart(3, '0')}`, title: props.doc.title, risk_level: 'standard' });
const data = shallowRef<DeliveryOverview>();
const preview = shallowRef<PublicationReview & { source: PublicationSource }>();
const loaded = ref(false);
const busy = ref(false);
const error = ref('');
const owner = computed(() => props.doc.role === 'owner');
const editable = computed(() => owner.value || props.doc.role === 'editor');
const conflict = computed(() => !!data.value && data.value.raw_rev !== data.value.source_rev);
const pending = computed(() => !!data.value && (!data.value.raw_rev || props.doc.rev !== data.value.published_rev || data.value.markdown !== data.value.raw_prd));
const workbench = computed(() => `/reqs/${data.value?.req.id}`);
const stage = computed(() => data.value?.req.current_stage);
const stageName = computed(() => STAGES.find(s => s.key === stage.value)?.label || stage.value);
const freezing = computed(() => stage.value === 's2_freeze');
const earlyStage = computed(() => stage.value === 's1_clarify' || freezing.value);
const accepting = computed(() => stage.value === 's8_accept');
const accepted = computed(() => data.value?.req.status === 'accepted');
const stageAction = computed(() => freezing.value ? '冻结并生成交付包' : accepting.value ? '签署验收单' : `完成 ${stageName.value}`);
const gate = computed(() => data.value?.readiness.gate);
const canEditTrace = computed(() => editable.value && !accepted.value && !conflict.value && !!data.value?.raw_rev);
const canRecord = computed(() => canEditTrace.value && (data.value?.locked || !data.value?.versions.length));
const trace = computed(() => data.value && traceDelivery(data.value));
const againstRaw = ref(false);
const impact = computed(() => data.value && trace.value && compareDelivery(data.value, againstRaw.value, trace.value));
const impactGroups = computed(() => {
  const result = impact.value;
  if (!result) return [];
  return [
    { label: '变更章节', items: result.headings }, { label: '模块与符号', items: result.modules },
    { label: '接口与设计', items: result.contracts.map(b => `${artifactLabel(b.kind)} · ${b.title} / ${b.anchor}`) },
    { label: '变更点', items: result.points.map(p => `${p.code} ${p.req_text}`) },
    { label: '业务规则', items: result.rules.map(blockLabel) }, { label: '实施任务', items: result.tasks.map(taskLabel) },
    { label: '回归用例', items: result.tests.map(blockLabel) }, { label: '验收项', items: result.criteria.map(blockLabel) },
    { label: '下游依赖', items: result.downstream.map(a => `${artifactLabel(a.kind)} · ${a.title}`) },
  ];
});
const dialogTitles = { impact: '变更与影响分析', trace: '需求追溯矩阵', advance: '人工阶段确认', change: '提交变更请求', accept: '接受变更并重开需求', sign: '签署验收单', record: '登记测试结果', coverage: '编辑必测关系', block: '新增规格或用例' };
type DialogMode = keyof typeof dialogTitles;
const mode = ref<DialogMode>();
const freezeName = ref('');
const selectedCR = ref<DeliveryChange>();
const reason = ref('');
const confirmed = ref(false);
const blockKind = ref('ac');
const blockCode = ref('');
const blockText = ref('');
const test = reactive({ ac: '', case: '', task: '', rule: '', evidence: '', result: '' as TestInput['result'] | '' });
const chosenRow = computed(() => trace.value?.rows.find(row => row.ac.id === test.ac));
const chosenTest = computed(() => trace.value?.tests.find(b => b.id === test.case));
const executableRows = computed(() => trace.value?.rows.filter(row => row.cases.some(c => c.executable)) ?? []);
const executableTests = computed(() => chosenRow.value?.cases.filter(c => c.executable) ?? []);
const chosenExecutable = computed(() => executableTests.value.find(c => c.test.id === test.case));
const chosenCoverage = computed(() => data.value?.test_coverage.find(c => c.ac_id === test.ac && c.test_id === test.case));
const coverageCurrent = computed(() => chosenCoverage.value?.source_rev === data.value?.raw_rev &&
  chosenCoverage.value?.ac_rev === chosenRow.value?.ac.rev && chosenCoverage.value?.test_rev === chosenTest.value?.rev);
const date = (text: string) => new Date(text).toLocaleString('zh-CN', { dateStyle: 'short', timeStyle: 'short' });

function blockName(id: string) {
  return data.value?.blocks.find(block => block.id === id)?.anchor || id;
}
async function run(work: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = '';
  try { await work(); }
  catch (e) { error.value = e instanceof Error ? e.message : '交付操作失败，请重新核对版本'; }
  finally { busy.value = false; }
}
async function load() {
  const response = await api.overview();
  data.value = 'raw_rev' in response ? response : undefined;
  loaded.value = true;
}
onMounted(() => { if (props.doc.kind === 'doc') void run(load); });
function refresh() {
  if (props.doc.kind !== 'doc') return;
  void run(async () => {
    if (editable.value) await props.bridge.flush();
    await load();
    emit('refresh');
  });
}
function close() {
  if (busy.value) return;
  mode.value = undefined;
  preview.value = undefined;
  error.value = '';
}
function open(target: DialogMode) {
  void run(async () => {
    if (editable.value) await props.bridge.flush();
    await load();
    if (!data.value) throw new Error('请先发布文档');
    confirmed.value = false;
    reason.value = '';
    mode.value = target;
    if (target === 'impact') againstRaw.value = conflict.value || !data.value.versions.length;
  });
}
function newBlock(ac?: DeliveryBlock) {
  blockKind.value = ac || data.value?.locked ? 'test' : 'ac';
  blockCode.value = '';
  blockText.value = ac ? `关联 ${ac.anchor}\n\n` : props.selection.text;
  open('block');
}
function editCoverage(ac?: DeliveryBlock, tc?: DeliveryBlock) {
  test.ac = ac?.id || '';
  test.case = tc?.id || '';
  open('coverage');
}
function newResult(ac?: DeliveryBlock, selectedTest?: DeliveryBlock) {
  Object.assign(test, { ac: ac?.id || '', case: selectedTest?.id || '', task: '', rule: '', evidence: '', result: '' });
  open('record');
}
async function pin(current: DeliveryOverview): Promise<DeliveryPin> {
  const saved = await props.bridge.flush();
  if (saved.rev !== current.rev || saved.req_id !== current.req.id || saved.source_rev !== current.source_rev) {
    throw new Error('文档或来源已更新，请关闭并重新核对当前版本');
  }
  return { expect_rev: current.rev, source_rev: current.source_rev, version: current.req.version };
}
async function completed(message: string) {
  mode.value = undefined;
  app.notify(message);
  emit('refresh');
  await Promise.all([load(), app.refreshReqs()]);
}
function previewPublication() {
  void run(async () => {
    const review = capturePublication(props.doc, form, data.value, props.bridge.hasPendingChanges());
    const source = await api.overview();
    checkPublication(review, props.doc, form, source, props.bridge.hasPendingChanges());
    if (!source.markdown.trim()) throw new Error('不能发布空白文档');
    data.value = source.req ? source : undefined;
    againstRaw.value = true;
    mode.value = undefined;
    confirmed.value = false;
    preview.value = { ...review, source };
  });
}
function confirmPublication() {
  void run(async () => {
    const review = preview.value;
    if (!review || !confirmed.value) return;
    try {
      checkPublication(review, props.doc, form, review.source, props.bridge.hasPendingChanges());
      const saved = await props.bridge.flush();
      checkPublication(review, saved, form, review.source, props.bridge.hasPendingChanges());
      checkPublication(review, props.doc, form, review.source, props.bridge.hasPendingChanges());
      const result = await api.publish(review.command);
      preview.value = undefined;
      await completed(`已发布至 ${result.req.key} · 原文 r${result.source_rev}`);
    } catch (err) {
      preview.value = undefined;
      throw err;
    }
  });
}
function submit(required = true) {
  void run(async () => {
    const current = data.value;
    const action = mode.value;
    if (!current || !action) return;
    const target = await pin(current);
    let result: GateResult | undefined;
    switch (action) {
      case 'advance':
        result = await api.advance(target, current.req.current_stage, current.spec_revision, freezing.value ? freezeName.value : '');
        if (!result.passed) {
          data.value = { ...current, readiness: { ...current.readiness, gate: result } };
          throw new Error('未推进：请先处理门禁问题。');
        }
        freezeName.value = '';
        break;
      case 'sign': await api.sign(target, reason.value); break;
      case 'accept':
        if (!selectedCR.value) return;
        await api.accept(target, selectedCR.value);
        break;
      case 'change': await api.request(target, reason.value); break;
      case 'block': await api.add(target, `${blockKind.value}.${blockCode.value}`, blockText.value); break;
      case 'coverage': {
        const ac = chosenRow.value?.ac, tc = chosenTest.value;
        if (!confirmed.value || !ac || !tc) return;
        await api.setCoverage(target, { ac_id: ac.id, ac_rev: ac.rev, test_id: tc.id, test_rev: tc.rev,
          expect_id: chosenCoverage.value?.id ?? 0, required });
        break;
      }
      case 'record': {
        const ac = chosenRow.value?.ac, entry = chosenExecutable.value;
        const rule = trace.value?.rules.find(r => r.id === test.rule);
        if (!ac || !entry || !test.result) return;
        await api.record(target, { coverage_id: entry.coverage.id, ac_id: ac.id, ac_rev: ac.rev, test_id: entry.test.id, test_rev: entry.test.rev,
          task_id: test.task, rule_id: rule?.id, rule_rev: rule?.rev, evidence: test.evidence, result: test.result });
        break;
      }
      default: return;
    }
    await completed(action === 'advance' ? `已${stageAction.value}` : `已${dialogTitles[action]}`);
  });
}
</script>

<style scoped>
.delivery, .stack { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
.delivery { gap: min(var(--card-pad), 16px); color: var(--ink-body); font-size: 13px; line-height: 1.6; overflow-wrap: anywhere; }
.delivery .dh-btn { white-space: normal; min-height: var(--control-height); height: auto; padding-block: 4px; }
.delivery .dh-tag { white-space: normal; height: auto; min-height: 22px; }
.delivery :is(.dh-select, .dh-input, .dh-textarea) { min-width: 0; max-width: 100%; }
.req-title { font-size: 16px; color: var(--ink); font-weight: 600; }
.req-title:hover { color: var(--accent); }
.req-title svg { display: inline; }
.delivery p { margin: 0; }
.delivery h3, .row { display: flex; align-items: center; flex-wrap: wrap; gap: 7px; }
.delivery h3 { color: var(--ink); font-weight: 600; font-size: 14px; margin: 0; }
.delivery h3 svg, .links a { color: var(--accent); }
.links a { display: inline-flex; align-items: center; min-height: var(--nav-height); font-size: 13px; }
.links { column-gap: 12px; }
.links a:hover { text-decoration: underline; }
.between { justify-content: space-between; }
.actions button { flex: 1 0 auto; max-width: 100%; }
.note { color: var(--ink-2); font-size: 12px; }
.summary { gap: 4px; }
.item { padding-block: 12px; border-top: 1px solid var(--rule); }
.section { border-top: 1px solid var(--rule); padding-top: min(var(--card-pad), 16px); }
.delivery label:not(.row) { display: grid; grid-template-columns: minmax(0, 1fr); gap: 4px; }
.delivery label.row { display: grid; grid-template-columns: auto minmax(0, 1fr); cursor: pointer; min-height: var(--control-height); }
.delivery input[type=checkbox] { accent-color: var(--accent); width: 16px; height: 16px; }
.delivery summary { cursor: pointer; font-weight: 500; min-height: var(--control-height); }
.delivery details[open] > summary, .delivery details > .item { margin-bottom: 8px; }
.version { align-items: flex-start; min-height: var(--row-height); }
.version + .version { padding-top: 8px; border-top: 1px solid var(--rule); }
.version > div { flex-basis: 120px; }
.prose-text { white-space: pre-wrap; font-size: 14px; }
.trace-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr)); gap: 12px; }
.trace-grid > div { min-width: 0; padding: 12px; background: var(--surface-1); border-radius: var(--radius-sm); }
.trace-grid > div > * + * { margin-top: 8px; }
.diff { max-height: 38dvh; overflow: auto; border-radius: var(--radius); }
.diff > div { padding: 8px 12px; }
.addition { background: var(--diff-add-bg); }
.deletion { background: var(--diff-del-bg); }
.impact { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 7px 14px; }
.impact dt { color: var(--ink-2); }
.impact dd { margin: 0; }
@media (pointer: coarse) {
  .delivery :is(.dh-btn, .links a, summary, label.row) { min-height: 44px; }
}
</style>
