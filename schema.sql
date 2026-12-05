-- ============================================================================
--  DevHub · 多角色研发协同平台 · SQLite Schema
--
--  核心约束（三条，全部由结构强制）：
--    1. 需求独立  —— 需求之间零依赖边。artifact_dependency 两端必须同 req_id。
--    2. 状态唯一入口 —— 状态只能被 gate_run 结果驱动，无人可手动改。
--    3. 信任三态  —— block.origin ∈ {ai, human, confirmed}，下游只消费 confirmed。
--       且 confirmed 块不可被非授权方改写（handler 强制，见 service 层）。
-- ============================================================================

PRAGMA foreign_keys = ON;
PRAGMA journal_mode = WAL;

-- ============================================================================
--  ① 事实层（共享只读 · 全角色引用 · 不含任何决策）
-- ============================================================================

-- 工作区：多个 repo 的集合。仓库本身的属性在 repo 表。
CREATE TABLE IF NOT EXISTS workspace (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

-- 仓库：只读探测的落点。一个工作区可以有多个仓库（前端 / 后端 / 基础设施）。
--
-- 为什么单独成表而不挂在 workspace 上：
--   1. 探测必须知道「在哪执行」—— local_path 是执行位置，不是工作区属性；
--   2. 一个需求可能接地在多个仓库（monorepo 拆分、前后端分仓）；
--   3. head_commit 是「最近一次探测到的 HEAD」—— 探测缓存，跟着仓库走才对。
--
-- probe_mode:
--   local  —— 探测在开发者本地检出上执行，结果回传中心（v1 默认）
--   remote —— 中心持有浅克隆镜像，自行执行（v2）
-- 两种模式下中心存的表结构完全一样，差别只在谁执行 git 命令。
CREATE TABLE IF NOT EXISTS repo (
    id             TEXT PRIMARY KEY,
    workspace_id   TEXT NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    local_path     TEXT NOT NULL,          -- 只读探测的执行位置（本地检出目录）
    remote_url     TEXT,
    default_branch TEXT NOT NULL DEFAULT 'main',
    head_commit    TEXT,                   -- 最近一次探测到的 HEAD（缓存，可为空）
    head_branch    TEXT,
    probe_mode     TEXT NOT NULL DEFAULT 'local',  -- local|remote
    last_probed_at TEXT,
    created_at     TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (workspace_id, name)
);

-- 代码事实缓存：(repo, commit, symbol) → 事实。纯函数产物，跨需求复用安全。
CREATE TABLE IF NOT EXISTS code_fact (
    id            TEXT PRIMARY KEY,
    repo_id       TEXT NOT NULL REFERENCES repo(id) ON DELETE CASCADE,
    commit_sha    TEXT NOT NULL,
    symbol        TEXT NOT NULL,
    file_path     TEXT NOT NULL,
    line_start    INTEGER,
    line_end      INTEGER,
    kind          TEXT NOT NULL,        -- struct|func|const|field|table|api|route
    summary       TEXT NOT NULL,        -- 现有行为一句话
    constraint_   TEXT,                 -- 该符号隐含的限制
    evidence_hash TEXT,                 -- 原文哈希，漂移检测用
    created_at    TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (repo_id, commit_sha, symbol)
);
CREATE INDEX IF NOT EXISTS idx_code_fact_symbol ON code_fact(symbol);
CREATE INDEX IF NOT EXISTS idx_code_fact_repo ON code_fact(repo_id, commit_sha);

-- 术语候选库：AI 提议的映射，任何角色可引用为「推荐默认值」。
-- 注意：存的是候选不是绑定；生效的绑定在各产物自己的 block 里。
CREATE TABLE IF NOT EXISTS term_candidate (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    req_term     TEXT NOT NULL,
    code_term    TEXT NOT NULL,
    note         TEXT,
    origin_req   TEXT,
    UNIQUE (workspace_id, req_term, code_term)
);

CREATE TABLE IF NOT EXISTS source_doc (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    path         TEXT NOT NULL,
    content_hash TEXT NOT NULL,
    body         TEXT,
    imported_at  TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (workspace_id, path)
);

-- 源文档引用：锚点（稳定）+ 行号（可能过期）双存
CREATE TABLE IF NOT EXISTS source_ref (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    doc_id       TEXT NOT NULL REFERENCES source_doc(id) ON DELETE CASCADE,
    anchor       TEXT NOT NULL,
    line_start   INTEGER,
    line_end     INTEGER,
    text_hash    TEXT,
    status       TEXT NOT NULL DEFAULT 'valid'  -- valid|relocated|invalid
);
CREATE INDEX IF NOT EXISTS idx_source_ref_anchor ON source_ref(anchor);

-- ============================================================================
--  ② 需求层（需求之间零依赖）
-- ============================================================================

CREATE TABLE IF NOT EXISTS req (
    id            TEXT PRIMARY KEY,
    workspace_id  TEXT NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    key           TEXT NOT NULL,          -- REQ-A
    title         TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'draft',
    -- draft|analyzing|clarifying|confirmed|frozen|implementing|testing|accepted|reopened
    current_stage TEXT NOT NULL DEFAULT 's1_clarify',
    version       TEXT NOT NULL DEFAULT 'v0.0',
    version_major INTEGER NOT NULL DEFAULT 0,
    version_minor INTEGER NOT NULL DEFAULT 0,
    created_at    TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at    TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (workspace_id, key)
);
CREATE INDEX IF NOT EXISTS idx_req_stage ON req(status, current_stage);

-- 接地清单：AI 读代码的产出，可复核。
-- commit_sha 是接地的坐标系 —— 所有「这个符号在那一版存在吗」的判定都相对它。
-- repo_id 指明探测在哪个仓库执行。
CREATE TABLE IF NOT EXISTS grounding (
    id          TEXT PRIMARY KEY,
    req_id      TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    repo_id     TEXT NOT NULL REFERENCES repo(id) ON DELETE CASCADE,
    commit_sha  TEXT NOT NULL,
    read_files  TEXT NOT NULL,           -- JSON array
    symbols     TEXT NOT NULL,           -- JSON array of code_fact.symbol
    created_at  TEXT NOT NULL DEFAULT (datetime('now')),
    -- 唯一性按 repo 划界：同一个需求可能在多个仓库接地，
    -- 而不同仓库的 commit sha 空间独立（甚至可能撞上同一个 sha）。
    UNIQUE (req_id, repo_id, commit_sha)
);
CREATE INDEX IF NOT EXISTS idx_grounding_repo ON grounding(repo_id, commit_sha);

-- 漂移探测结果：接地基线 vs 观测到的 HEAD。
--
-- 为什么单独建表而不是实时算：
--   漂移判定需要执行 git diff（本地）或查镜像（远端），是外部调用，
--   不能放在每次查视图的路径上。结果物化，视图只读物化结果。
--
-- drift_level 分两级 —— 这是本表的核心设计：
--   file   粗粒度：base..head 变更文件 ∩ read_files 非空 → 保守判定为漂移
--   symbol 细粒度：接地球定的符号，其 evidence_hash 在 HEAD 变了 → 精确判定
--   两者都为空 → 未漂移
--
-- 为什么需要两级：diff 动了文件不代表动了接地球定的那个符号。
-- 只报文件级会误报大量「其实没影响」的漂移，几次之后没人看告警；
-- 只报符号级会漏掉「文件被重写但符号没变」的隐性影响。
-- file 级保底，symbol 级消噪 —— 告警必须让人愿意看。
CREATE TABLE IF NOT EXISTS code_drift (
    id           TEXT PRIMARY KEY,
    grounding_id TEXT NOT NULL REFERENCES grounding(id) ON DELETE CASCADE,
    req_id       TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    repo_id      TEXT NOT NULL REFERENCES repo(id) ON DELETE CASCADE,
    base_commit  TEXT NOT NULL,
    head_commit  TEXT NOT NULL,
    drift_level  TEXT NOT NULL,          -- none|file|symbol
    changed_files TEXT NOT NULL DEFAULT '[]',  -- base..head 变更文件
    hit_files     TEXT NOT NULL DEFAULT '[]',  -- ∩ read_files
    hit_symbols   TEXT NOT NULL DEFAULT '[]',  -- evidence_hash 变化的符号
    probed_at     TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (grounding_id, head_commit)
);
CREATE INDEX IF NOT EXISTS idx_drift_req ON code_drift(req_id, drift_level);
CREATE INDEX IF NOT EXISTS idx_drift_grounding ON code_drift(grounding_id);

-- 差距表：变更点四分类 reuse|modify|conflict|add
CREATE TABLE IF NOT EXISTS change_point (
    id            TEXT PRIMARY KEY,
    req_id        TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    entry_id      TEXT,
    code          TEXT NOT NULL,
    type          TEXT NOT NULL,         -- reuse|modify|conflict|add
    req_text      TEXT,
    current_      TEXT,
    target        TEXT,
    symbol_refs   TEXT NOT NULL DEFAULT '[]',
    gap           TEXT,
    affects       TEXT NOT NULL DEFAULT '[]',
    cost_if_wrong TEXT NOT NULL DEFAULT 'medium',
    created_at    TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_cp_req ON change_point(req_id, type);
CREATE INDEX IF NOT EXISTS idx_cp_req ON change_point(req_id);

-- 条目树：澄清的推进单位
CREATE TABLE IF NOT EXISTS entry (
    id         TEXT PRIMARY KEY,
    req_id     TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    code       TEXT NOT NULL,             -- R1 / C1
    title      TEXT NOT NULL,
    kind       TEXT NOT NULL,             -- requirement|conflict|constraint
    status     TEXT NOT NULL DEFAULT 'unclarified',
    sort_order INTEGER NOT NULL DEFAULT 0,
    rev        INTEGER NOT NULL DEFAULT 1,   -- 条目级版本号，澄清结论的 base_rev 基准
    updated_at TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (req_id, code)
);

-- 澄清问题：预算 ≤ 8
CREATE TABLE IF NOT EXISTS question (
    id            TEXT PRIMARY KEY,
    req_id        TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    entry_id      TEXT REFERENCES entry(id) ON DELETE CASCADE,
    code          TEXT NOT NULL,          -- q_01
    round         INTEGER NOT NULL DEFAULT 1,
    text          TEXT NOT NULL,
    options       TEXT NOT NULL,          -- JSON array
    recommended   TEXT,
    affects       TEXT NOT NULL,          -- JSON array
    reason        TEXT,
    cost_if_wrong TEXT NOT NULL DEFAULT 'medium',
    blocking      INTEGER NOT NULL DEFAULT 0,
    depends_on    TEXT NOT NULL DEFAULT '[]',
    answer_status TEXT NOT NULL DEFAULT 'unanswered',  -- unanswered|answered|unknown
    answer        TEXT,
    answer_note   TEXT,
    answered_by   TEXT,
    answered_at   TEXT,
    created_at    TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_question_req ON question(req_id);

-- 澄清结论：三段式（结论 / 依据 / 探询文档位置）
-- 并发保护：提交必须携带 base_rev（我基于哪一版提交的）+ base_hash（我看到的原文哈希）。
-- 若当前 entry.rev / block.content_hash 已变 → 拒绝并返回最新版，让前端保留草稿。
-- 修订不覆盖：新的 resolution 追加，旧的不删，通过 supersedes 链表达演进。
-- （借鉴 spec-clarify 的 baseClarificationId 机制：不让两人同时作答互相埋掉）
CREATE TABLE IF NOT EXISTS resolution (
    id          TEXT PRIMARY KEY,
    req_id      TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    entry_id    TEXT REFERENCES entry(id) ON DELETE CASCADE,
    question_id TEXT REFERENCES question(id) ON DELETE SET NULL,
    conclusion  TEXT NOT NULL,
    evidence    TEXT,
    source_refs TEXT NOT NULL DEFAULT '[]',
    resolved_by TEXT NOT NULL,            -- human|ai_default
    -- 基线令牌：并发写入的校验依据
    base_rev    INTEGER,                  -- 提交时 entry.rev
    base_hash   TEXT,                     -- 提交时 block.content_hash
    supersedes  TEXT REFERENCES resolution(id) ON DELETE SET NULL,  -- 修订链
    action      TEXT NOT NULL DEFAULT 'resolved',  -- resolved|reopened
    resolved_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_resolution_req ON resolution(req_id);
CREATE INDEX IF NOT EXISTS idx_resolution_supersedes ON resolution(supersedes);

-- 假设清单：超出问题预算的决策点，降级而非丢弃
CREATE TABLE IF NOT EXISTS assumption (
    id            TEXT PRIMARY KEY,
    req_id        TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    entry_id      TEXT REFERENCES entry(id) ON DELETE CASCADE,
    decision      TEXT NOT NULL,
    source_refs   TEXT NOT NULL DEFAULT '[]',
    trigger_cond  TEXT,
    cost_if_wrong TEXT NOT NULL DEFAULT 'medium',
    affects       TEXT NOT NULL DEFAULT '[]',
    origin        TEXT NOT NULL DEFAULT 'ai',
    status        TEXT NOT NULL DEFAULT 'open',  -- open|accepted|overridden|rejected
    created_at    TEXT NOT NULL DEFAULT (datetime('now'))
);

-- 决策台账：残余量 = 本需求 observable && unresolved 的计数
CREATE TABLE IF NOT EXISTS decision (
    id            TEXT PRIMARY KEY,
    req_id        TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    entry_id      TEXT REFERENCES entry(id) ON DELETE CASCADE,
    code          TEXT NOT NULL,          -- d_017
    statement     TEXT NOT NULL,
    observable    INTEGER NOT NULL DEFAULT 1,
    resolved_by   TEXT NOT NULL DEFAULT 'unresolved',  -- human|ai_default|unresolved
    affects       TEXT NOT NULL DEFAULT '[]',
    trigger_cond  TEXT,
    cost_if_wrong TEXT NOT NULL DEFAULT 'medium',
    created_at    TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_decision_req ON decision(req_id, resolved_by);

CREATE TABLE IF NOT EXISTS req_version (
    id             TEXT PRIMARY KEY,
    req_id         TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    version        TEXT NOT NULL,        -- v0.3 / v1.0
    parent_version TEXT,
    state          TEXT NOT NULL,        -- draft|confirmed|frozen
    snapshot       TEXT NOT NULL,        -- JSON
    changelog      TEXT,
    created_by     TEXT,
    created_at     TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (req_id, version)
);

-- 变更请求：跨需求一致性问题的唯一合法通道。
-- 只针对一个需求，不在需求之间建立依赖边。
CREATE TABLE IF NOT EXISTS change_request (
    id           TEXT PRIMARY KEY,
    req_id       TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    origin_req   TEXT,                   -- 仅作文本溯源，不建外键
    reason       TEXT NOT NULL,
    baseline_ref TEXT,
    status       TEXT NOT NULL DEFAULT 'open',  -- open|accepted|dismissed
    created_at   TEXT NOT NULL DEFAULT (datetime('now')),
    resolved_at  TEXT
);

-- ============================================================================
--  ③ 产物层（依赖边只存在于同一 req 内）
-- ============================================================================

-- 一切产物的容器。六种 kind 复用一套版本/评审/审计逻辑。
CREATE TABLE IF NOT EXISTS artifact (
    id            TEXT PRIMARY KEY,
    req_id        TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    kind          TEXT NOT NULL,
    -- req_spec | api_contract | data_contract | ui_spec | impl_plan
    -- | be_impl | fe_impl | test_case | test_report | acceptance
    stage         TEXT NOT NULL,
    -- s1_clarify|s2_freeze|s3_design|s4_plan|s5_impl_be|s6_impl_fe|s7_test|s8_accept
    title         TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'draft',
    -- draft|in_progress|reviewing|approved|rejected|merged|stale
    owner_role    TEXT NOT NULL,         -- product|dev|frontend|qa|ai|admin
    owner_actor   TEXT,                  -- 具体负责人 actor id
    version       TEXT NOT NULL DEFAULT 'v0.1',
    content_hash  TEXT NOT NULL,         -- 当前内容的规范化哈希（陈旧检测基准）
    created_at    TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at    TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_artifact_req ON artifact(req_id, stage, kind);
CREATE INDEX IF NOT EXISTS idx_artifact_owner ON artifact(owner_role, status);

-- 块：最小的可寻址、可编辑、可评审单元。
-- anchor 稳定；origin 三态即全平台信任机制；rev 做字段级乐观锁。
-- content_hash 是「陈旧」判定的基准：下游确认/评审绑定的是某个 hash，
-- 块内容一变 hash 变，比对即失配 → 派生状态自动从 clarified 转 stale。
-- （借鉴 spec-clarify 的 digest 机制：状态由内容派生，不落库为可被改写的字段）
CREATE TABLE IF NOT EXISTS block (
    id           TEXT PRIMARY KEY,
    artifact_id  TEXT NOT NULL REFERENCES artifact(id) ON DELETE CASCADE,
    entry_id     TEXT REFERENCES entry(id) ON DELETE SET NULL,
    anchor       TEXT NOT NULL,           -- api_contract.ac[2].text
    content_md   TEXT NOT NULL,
    content_hash TEXT NOT NULL DEFAULT '',  -- 归一化内容哈希（空白/表格对齐不计入）
    origin       TEXT NOT NULL DEFAULT 'ai',   -- ai|human|confirmed
    rev          INTEGER NOT NULL DEFAULT 1,   -- 字段级乐观锁（基线令牌）
    updated_by   TEXT,
    updated_at   TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (artifact_id, anchor)
);
CREATE INDEX IF NOT EXISTS idx_block_origin ON block(artifact_id, origin);
CREATE INDEX IF NOT EXISTS idx_block_hash ON block(content_hash);

-- 陈旧引用检测的唯一载体。
-- to_hash 记录下游建立依赖时上游的哈希；上游一变，比对即失配。
-- 结构上保证依赖只在同一 req 内：两端 artifact 的 req_id 必须相同（由 service 校验）。
CREATE TABLE IF NOT EXISTS artifact_dependency (
    id               TEXT PRIMARY KEY,
    req_id           TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    from_artifact_id TEXT NOT NULL REFERENCES artifact(id) ON DELETE CASCADE,
    to_artifact_id   TEXT NOT NULL REFERENCES artifact(id) ON DELETE CASCADE,
    to_version       TEXT NOT NULL,
    to_hash          TEXT NOT NULL,
    created_at       TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (from_artifact_id, to_artifact_id)
);
CREATE INDEX IF NOT EXISTS idx_dep_to ON artifact_dependency(to_artifact_id);

-- 交接快照：不可变，带内容哈希。
-- 交接不是链接，是一份可对比、可审计的快照。
CREATE TABLE IF NOT EXISTS context_pack (
    id                 TEXT PRIMARY KEY,
    req_id             TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    stage              TEXT NOT NULL,
    consumed           TEXT NOT NULL,    -- JSON: [{artifact_id, version, hash}]
    payload            TEXT NOT NULL,    -- JSON: 裁剪后的完整内容
    content_hash       TEXT NOT NULL,
    created_by         TEXT,
    created_at         TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_ctxpack_req ON context_pack(req_id, stage);

-- 交接记录：谁把什么交给了谁
CREATE TABLE IF NOT EXISTS handoff (
    id            TEXT PRIMARY KEY,
    req_id        TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    from_stage    TEXT NOT NULL,
    to_stage      TEXT NOT NULL,
    ctx_pack_id   TEXT REFERENCES context_pack(id) ON DELETE SET NULL,
    from_actor    TEXT NOT NULL,
    to_role       TEXT NOT NULL,
    accepted_by   TEXT,
    accepted_at   TEXT,
    status        TEXT NOT NULL DEFAULT 'pending',  -- pending|accepted|rejected
    created_at    TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_handoff_req ON handoff(req_id, status);

-- 评审：一等对象。评审对象是 artifact，评审粒度是 block。
CREATE TABLE IF NOT EXISTS review (
    id            TEXT PRIMARY KEY,
    artifact_id   TEXT NOT NULL REFERENCES artifact(id) ON DELETE CASCADE,
    reviewer_id   TEXT NOT NULL,
    reviewer_role TEXT NOT NULL,
    verdict       TEXT NOT NULL,         -- approve|request_changes|reject
    summary       TEXT,
    -- 评审绑定的内容哈希：块内容一变，这次评审自动降级为「需复核」
    -- （派生机制，见 v_stale_block；库中不存可被改写的 status）
    content_hash  TEXT,
    created_at    TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_review_artifact ON review(artifact_id, created_at);

CREATE TABLE IF NOT EXISTS review_comment (
    id         TEXT PRIMARY KEY,
    review_id  TEXT NOT NULL REFERENCES review(id) ON DELETE CASCADE,
    anchor     TEXT,                     -- 精确到 block
    content    TEXT NOT NULL,
    author_id  TEXT NOT NULL,
    resolved   INTEGER NOT NULL DEFAULT 0,
    -- 评审意见可锚到代码：file:line 或符号名
    code_ref   TEXT,                     -- 如 internal/svc/export.go:42 或 ExportQuery.Status
    ac_ref     TEXT,                     -- 关联的验收标准
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_comment_review ON review_comment(review_id);
CREATE INDEX IF NOT EXISTS idx_comment_code_ref ON review_comment(code_ref);

-- 工位：任务分配单元。AI 只能改分配给它的 block（handler 强制）。
-- 工位驱动：开发在 Web 领任务 → IDE 写码 → 回 Web 关联 commit。
CREATE TABLE IF NOT EXISTS work_item (
    id            TEXT PRIMARY KEY,
    artifact_id   TEXT NOT NULL REFERENCES artifact(id) ON DELETE CASCADE,
    req_id        TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    slot_anchor   TEXT,                  -- 具体要填的块
    assignee_id   TEXT NOT NULL,         -- actor id
    assignee_role TEXT NOT NULL,
    state         TEXT NOT NULL,         -- pending|claimed|in_progress|submitted|reviewed
    gate_spec     TEXT,                  -- 提交前必须满足的条件
    ac_refs       TEXT NOT NULL DEFAULT '[]',  -- 本工位覆盖的验收标准
    impl_ref      TEXT,                  -- 实现产物 artifact id（be_impl/fe_impl）
    branch        TEXT,                  -- 建议分支名（生成用，非强制）
    claimed_at    TEXT,
    created_at    TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at    TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_work_assignee ON work_item(assignee_id, state);
CREATE INDEX IF NOT EXISTS idx_work_req ON work_item(req_id, state);

-- 工位 ↔ 代码的对应关系：开发在 IDE 写码，平台靠这个表把实现进度接回来。
-- 只记录「哪个 commit 实现了哪个工位的哪些 AC」，不接管代码本身（代码用 Git）。
CREATE TABLE IF NOT EXISTS work_item_commit (
    id            TEXT PRIMARY KEY,
    work_item_id  TEXT NOT NULL REFERENCES work_item(id) ON DELETE CASCADE,
    req_id        TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    commit_sha    TEXT NOT NULL,
    repo_id       TEXT NOT NULL REFERENCES repo(id) ON DELETE CASCADE,
    branch        TEXT,
    ac_refs       TEXT NOT NULL DEFAULT '[]',   -- 本次提交覆盖的 AC
    files_changed TEXT NOT NULL DEFAULT '[]',  -- 变更文件列表
    note          TEXT,
    created_at    TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (work_item_id, commit_sha)
);
CREATE INDEX IF NOT EXISTS idx_wic_item ON work_item_commit(work_item_id);
CREATE INDEX IF NOT EXISTS idx_wic_req ON work_item_commit(req_id);

-- 实施文档的任务分解（impl_plan 产物的结构化侧面）。
-- 为什么任务不直接用 block 存：block.content_md 是给人读的 Markdown，
-- 而「依赖关系」和「验证命令」必须可机器检查（拓扑序、命令可执行），
-- 所以是结构化列；块的正文另存于 block 表，anchor = task[N]。
--
-- tracer_bullet 原则：每个任务是端到端可跑通的垂直切片，
-- 而不是「先做数据层、再做服务层、最后做前端」这种横向分层 ——
-- 横向分层的每一片单独跑不起来，等于没法验证。
CREATE TABLE IF NOT EXISTS impl_task (
    id              TEXT PRIMARY KEY,
    artifact_id     TEXT NOT NULL REFERENCES artifact(id) ON DELETE CASCADE,
    req_id          TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    seq             INTEGER NOT NULL,             -- 执行顺序（拓扑序）
    title           TEXT NOT NULL,
    slice_type      TEXT NOT NULL DEFAULT 'vertical',  -- vertical|horizontal
    ac_refs         TEXT NOT NULL DEFAULT '[]',    -- 本任务覆盖的验收标准
    cp_refs         TEXT NOT NULL DEFAULT '[]',    -- 本任务覆盖的差距表变更点
    symbol_refs     TEXT NOT NULL DEFAULT '[]',    -- 代码坐标 file:line / symbol
    depends_on      TEXT NOT NULL DEFAULT '[]',    -- 依赖的任务 id
    verify_cmd      TEXT NOT NULL,                 -- 可执行的验证命令（非自然语言）
    freedom         TEXT NOT NULL DEFAULT 'constrained',  -- free|constrained
    forbidden_paths TEXT NOT NULL DEFAULT '[]',    -- 禁止改动的路径
    state           TEXT NOT NULL DEFAULT 'planned',     -- planned|claimed|done|verified
    created_at      TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (artifact_id, seq)
);
CREATE INDEX IF NOT EXISTS idx_impl_task_req ON impl_task(req_id, seq);
CREATE INDEX IF NOT EXISTS idx_impl_task_state ON impl_task(req_id, state);

-- 门禁执行记录：状态转移的唯一入口 + 可追溯
CREATE TABLE IF NOT EXISTS gate_run (
    id           TEXT PRIMARY KEY,
    req_id       TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    stage        TEXT NOT NULL,
    passed       INTEGER NOT NULL,
    missing      TEXT NOT NULL,          -- JSON: [{type, target, desc}]
    evaluated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_gate_req ON gate_run(req_id, stage, evaluated_at);

-- 在场感：谁在线、看哪里（缓解并发困惑）
CREATE TABLE IF NOT EXISTS presence (
    actor_id    TEXT NOT NULL,
    artifact_id TEXT NOT NULL REFERENCES artifact(id) ON DELETE CASCADE,
    anchor      TEXT,
    last_seen   TEXT NOT NULL,
    PRIMARY KEY (actor_id, artifact_id)
);

-- 活动流：通知与追溯的来源
CREATE TABLE IF NOT EXISTS event (
    id          TEXT PRIMARY KEY,
    req_id      TEXT REFERENCES req(id) ON DELETE CASCADE,
    artifact_id TEXT REFERENCES artifact(id) ON DELETE CASCADE,
    actor_id    TEXT NOT NULL,
    type        TEXT NOT NULL,            -- block_changed|review|gate_pass|gate_fail|stale|handoff
    payload     TEXT,
    created_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_event_req ON event(req_id, created_at);

-- 审计日志：谁在什么时候改了哪个块
CREATE TABLE IF NOT EXISTS audit_log (
    id         TEXT PRIMARY KEY,
    req_id     TEXT REFERENCES req(id) ON DELETE CASCADE,
    actor_id   TEXT NOT NULL,
    actor_role TEXT NOT NULL,
    action     TEXT NOT NULL,            -- apply_block|review|advance|freeze|reopen|handoff
    target     TEXT,
    detail     TEXT,
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_audit_req ON audit_log(req_id, created_at);

-- ============================================================================
--  ⑤ 只追加不变量（借鉴 spec-clarify 的 DB 层强制）
--  审计与澄清记录是资产，不是可编辑的状态。
--  把「只能追加」写成触发器，而不是靠应用层自觉 —— 绕过应用层直接写库也改不动。
--  状态变更 = 追加新记录（reopen），而不是 UPDATE 旧记录。
-- ============================================================================
CREATE TRIGGER IF NOT EXISTS event_no_update BEFORE UPDATE ON event
    BEGIN SELECT RAISE(ABORT, 'event is append-only'); END;
CREATE TRIGGER IF NOT EXISTS event_no_delete BEFORE DELETE ON event
    BEGIN SELECT RAISE(ABORT, 'event is append-only'); END;

CREATE TRIGGER IF NOT EXISTS audit_log_no_update BEFORE UPDATE ON audit_log
    BEGIN SELECT RAISE(ABORT, 'audit_log is append-only'); END;
CREATE TRIGGER IF NOT EXISTS audit_log_no_delete BEFORE DELETE ON audit_log
    BEGIN SELECT RAISE(ABORT, 'audit_log is append-only'); END;

CREATE TRIGGER IF NOT EXISTS resolution_no_update BEFORE UPDATE ON resolution
    BEGIN SELECT RAISE(ABORT, 'resolution is append-only; supersede by appending a new row'); END;
CREATE TRIGGER IF NOT EXISTS resolution_no_delete BEFORE DELETE ON resolution
    BEGIN SELECT RAISE(ABORT, 'resolution is append-only'); END;

CREATE TRIGGER IF NOT EXISTS gate_run_no_update BEFORE UPDATE ON gate_run
    BEGIN SELECT RAISE(ABORT, 'gate_run is append-only'); END;
CREATE TRIGGER IF NOT EXISTS gate_run_no_delete BEFORE DELETE ON gate_run
    BEGIN SELECT RAISE(ABORT, 'gate_run is append-only'); END;

CREATE TRIGGER IF NOT EXISTS context_pack_no_update BEFORE UPDATE ON context_pack
    BEGIN SELECT RAISE(ABORT, 'context_pack is an immutable snapshot'); END;
CREATE TRIGGER IF NOT EXISTS context_pack_no_delete BEFORE DELETE ON context_pack
    BEGIN SELECT RAISE(ABORT, 'context_pack is an immutable snapshot'); END;

-- ============================================================================
--  ④ 参与者（人与 AI 同构）
-- ============================================================================

CREATE TABLE IF NOT EXISTS actor (
    id           TEXT PRIMARY KEY,        -- u:zhangwei | ai:agent-1
    kind         TEXT NOT NULL,          -- human|ai
    display_name TEXT NOT NULL,
    role         TEXT NOT NULL,          -- product|dev|frontend|qa|ai|admin
    created_at   TEXT NOT NULL DEFAULT (datetime('now'))
);

-- 角色权限矩阵（可审计、可配置，不散落在代码里）
CREATE TABLE IF NOT EXISTS role_permission (
    role       TEXT NOT NULL,
    kind       TEXT NOT NULL,            -- artifact kind
    action     TEXT NOT NULL,            -- write|review|advance|freeze|admin
    allowed    INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (role, kind, action)
);

-- ============================================================================
--  ⑤ 派生视图（不落库 · 随时计算 · 绝不阻塞）
-- ============================================================================

-- 条目澄清状态：由「最新结论绑定的 base_hash」与「当前 block 哈希」比对派生。
-- 不存 status 字段 —— 存了就会被改写漂移；派生则永远正确。
--   open        尚无结论
--   clarified   有结论，且结论所依据的原文未变
--   stale       有结论，但原文已变 → 结论自动降级为「需复核」
--   reopened    结论被显式撤回（追加了 action='reopened' 的行）
-- （借鉴 spec-clarify 的 itemState()：status = f(digest, latestActivity)）
CREATE VIEW IF NOT EXISTS v_entry_state AS
WITH latest_res AS (
    SELECT r.entry_id,
           r.action,
           r.base_hash,
           r.id,
           ROW_NUMBER() OVER (PARTITION BY r.entry_id ORDER BY r.resolved_at DESC, r.id DESC) AS rn
    FROM resolution r
    WHERE r.entry_id IS NOT NULL
)
SELECT
    e.id                        AS entry_id,
    e.req_id,
    e.code,
    CASE
        WHEN lr.id IS NULL THEN 'open'
        WHEN lr.action = 'reopened' THEN 'reopened'
        WHEN lr.base_hash IS NOT NULL AND lr.base_hash <> COALESCE(b.content_hash, '') THEN 'stale'
        ELSE 'clarified'
    END                        AS state,
    lr.id                       AS latest_resolution_id,
    lr.base_hash                AS resolved_against_hash,
    COALESCE(b.content_hash,'') AS current_hash,
    EXISTS (
        SELECT 1 FROM question q
        WHERE q.entry_id = e.id AND q.answer_status <> 'unanswered'
    )                          AS has_answer
FROM entry e
LEFT JOIN latest_res lr ON lr.entry_id = e.id AND lr.rn = 1
LEFT JOIN block b       ON b.entry_id = e.id;

-- 块级陈旧：评审/确认所绑定的哈希与当前产物哈希不一致。
-- 评审是对整个产物的判断，所以比对的是 artifact 级哈希；
-- 但展示粒度是 block —— 告诉评审者「哪些块变了，需要重新看」。
CREATE VIEW IF NOT EXISTS v_stale_block AS
SELECT
    r.artifact_id,
    r.id            AS review_id,
    r.reviewer_id,
    r.reviewer_role,
    r.created_at,
    r.content_hash  AS reviewed_against_hash,
    a.content_hash  AS current_artifact_hash,
    b.anchor,
    b.content_hash  AS current_block_hash
FROM review r
JOIN artifact a ON a.id = r.artifact_id
JOIN block b    ON b.artifact_id = r.artifact_id
WHERE r.content_hash IS NOT NULL
  AND r.content_hash <> ''
  AND r.content_hash <> a.content_hash;

-- 陈旧产物：上游哈希已变
CREATE VIEW IF NOT EXISTS v_stale_artifact AS
SELECT
    d.req_id,
    d.from_artifact_id,
    d.to_artifact_id,
    d.to_version                        AS depended_on_version,
    a.version                          AS current_version,
    d.to_hash                          AS depended_on_hash,
    a.content_hash                     AS current_hash
FROM artifact_dependency d
JOIN artifact a ON a.id = d.to_artifact_id
WHERE d.to_hash <> a.content_hash;

-- 每个需求的决策残余量（需求之间互不影响）
CREATE VIEW IF NOT EXISTS v_req_residual AS
SELECT
    r.id         AS req_id,
    r.key        AS req_key,
    r.status     AS status,
    r.current_stage,
    r.version,
    COUNT(d.id)  AS residual_count
FROM req r
LEFT JOIN decision d
       ON d.req_id = r.id
      AND d.observable = 1
      AND d.resolved_by = 'unresolved'
GROUP BY r.id;

-- 工作区看板：按角色看待办
CREATE VIEW IF NOT EXISTS v_role_backlog AS
SELECT
    w.assignee_role                              AS role,
    w.state                                     AS state,
    COUNT(*)                                     AS item_count,
    COUNT(DISTINCT w.artifact_id)                AS artifact_count
FROM work_item w
GROUP BY w.assignee_role, w.state;

-- 待我评审
CREATE VIEW IF NOT EXISTS v_pending_review AS
SELECT
    a.req_id,
    a.kind,
    a.id                                         AS artifact_id,
    a.title,
    a.owner_role,
    COUNT(r.id)                                   AS review_count,
    MAX(r.created_at)                             AS last_review_at
FROM artifact a
JOIN review r ON r.artifact_id = a.id
WHERE a.status = 'reviewing'
GROUP BY a.id;

-- 门禁历史：最近一次各阶段结果
CREATE VIEW IF NOT EXISTS v_gate_latest AS
SELECT
    g.req_id,
    g.stage,
    g.passed,
    g.missing,
    g.evaluated_at
FROM gate_run g
JOIN (
    SELECT req_id, stage, MAX(evaluated_at) AS mx
    FROM gate_run GROUP BY req_id, stage
) latest
  ON latest.req_id = g.req_id
 AND latest.stage = g.stage
 AND latest.mx = g.evaluated_at;

-- ============================================================================
--  ⑦ 开发侧工作台视图（全角色 Web 端的核心数据源）
-- ============================================================================

-- 我的工位：开发在 Web 端领任务、推进、回填 commit 的入口。
-- 一行一个工位，带上需求上下文与已关联的提交数。
CREATE VIEW IF NOT EXISTS v_my_workitem AS
SELECT
    w.id                AS work_item_id,
    w.assignee_id,
    w.assignee_role,
    w.state,
    w.req_id,
    r.key               AS req_key,
    r.title             AS req_title,
    w.artifact_id,
    a.kind              AS artifact_kind,
    a.title             AS artifact_title,
    a.stage,
    w.ac_refs,
    w.gate_spec,
    w.branch,
    w.claimed_at,
    w.updated_at,
    (SELECT COUNT(*) FROM work_item_commit c WHERE c.work_item_id = w.id) AS commit_count,
    (SELECT MAX(c.created_at) FROM work_item_commit c WHERE c.work_item_id = w.id) AS last_commit_at
FROM work_item w
JOIN req r      ON r.id = w.req_id
JOIN artifact a ON a.id = w.artifact_id;

-- 实现覆盖矩阵：AC × 实现产物，标出哪些 AC 已有代码提交、哪些还没有。
-- 这是 s4/s5 门禁「每条 AC 对应至少一个测试槽位已填」的前置视图，
-- 也是开发工作台最常被问的问题：「还有哪条没做？」
CREATE VIEW IF NOT EXISTS v_ac_impl_coverage AS
SELECT
    w.req_id,
    je.value                          AS ac_ref,
    COUNT(DISTINCT w.id)              AS work_item_count,
    COUNT(DISTINCT c.id)              AS commit_count,
    MAX(c.commit_sha)                 AS latest_commit,
    GROUP_CONCAT(DISTINCT c.commit_sha) AS commits,
    SUM(CASE WHEN w.state = 'reviewed' THEN 1 ELSE 0 END) AS reviewed_items,
    CASE
        WHEN COUNT(DISTINCT c.id) = 0 THEN 'not_started'
        WHEN SUM(CASE WHEN w.state = 'reviewed' THEN 1 ELSE 0 END) > 0 THEN 'reviewed'
        WHEN SUM(CASE WHEN w.state IN ('in_progress','submitted') THEN 1 ELSE 0 END) > 0 THEN 'in_progress'
        ELSE 'assigned'
    END                               AS coverage_state
FROM work_item w
JOIN json_each(w.ac_refs) je
LEFT JOIN work_item_commit c ON c.work_item_id = w.id
GROUP BY w.req_id, je.value;

-- 代码锚定的评审意见：开发最需要的一类信息 —— 「谁在哪个文件哪一行提了什么」
CREATE VIEW IF NOT EXISTS v_code_anchored_review AS
SELECT
    rc.id            AS comment_id,
    rc.code_ref,
    rc.ac_ref,
    rc.content,
    rc.author_id,
    rc.resolved,
    rc.created_at,
    r.artifact_id,
    r.reviewer_role,
    a.req_id
FROM review_comment rc
JOIN review r   ON r.id = rc.review_id
JOIN artifact a ON a.id = r.artifact_id
WHERE rc.code_ref IS NOT NULL AND rc.code_ref <> '';

-- ============================================================================
--  ⑦ 实施文档门禁视图（s4_plan 的判据来源）
-- ============================================================================

-- 覆盖检查：差距表里每条变更点是否至少被一个任务覆盖。
-- 漏一条 = 需求少做了一块，而且没人会发现 —— 这是实施文档最重要的一条判据。
-- change_point.code 是变更点编号（cp_01），type 是变更类型。
-- reuse 类型已被接地阶段归零（现有代码已能做），不参与覆盖检查。
CREATE VIEW IF NOT EXISTS v_impl_cp_coverage AS
SELECT
    t.req_id,
    cp.code            AS cp_id,
    cp.type            AS cp_type,
    cp.req_text        AS summary,
    COUNT(t.id)        AS covering_tasks,
    GROUP_CONCAT(t.id) AS task_ids
FROM impl_task t
JOIN json_each(t.cp_refs) je
JOIN change_point cp ON cp.code = je.value AND cp.req_id = t.req_id
WHERE cp.type <> 'reuse'
GROUP BY t.req_id, cp.code, cp.type, cp.req_text;

-- 未被任何任务覆盖的变更点（门禁 s4_plan 的 missing 来源）
CREATE VIEW IF NOT EXISTS v_impl_cp_uncovered AS
SELECT
    cp.req_id,
    cp.code       AS cp_id,
    cp.type       AS cp_type,
    cp.req_text   AS summary,
    cp.cost_if_wrong
FROM change_point cp
WHERE cp.type <> 'reuse'
  AND NOT EXISTS (
    SELECT 1 FROM impl_task t
    JOIN json_each(t.cp_refs) je ON je.value = cp.code
    WHERE t.req_id = cp.req_id
  );

-- 验证完备性：每个任务是否有可执行的验证命令 + 是否声明了代码坐标。
-- 没有 verify_cmd 的任务 = 「做完了怎么算」没有答案 = 验收靠许愿。
CREATE VIEW IF NOT EXISTS v_impl_task_verifiability AS
SELECT
    t.req_id,
    t.id            AS task_id,
    t.seq,
    t.title,
    t.state,
    CASE WHEN TRIM(COALESCE(t.verify_cmd, '')) = '' THEN 0 ELSE 1 END AS has_verify_cmd,
    CASE WHEN t.symbol_refs = '[]' THEN 0 ELSE 1 END               AS has_symbol_refs,
    CASE WHEN t.ac_refs = '[]' THEN 0 ELSE 1 END                   AS has_ac_refs,
    CASE
        WHEN TRIM(COALESCE(t.verify_cmd, '')) = '' THEN 'missing_verify'
        WHEN t.symbol_refs = '[]' THEN 'missing_grounding'
        WHEN t.ac_refs = '[]' THEN 'missing_ac'
        ELSE 'ok'
    END           AS gap_type
FROM impl_task t;

-- 任务依赖图（用于拓扑序检查 + 切片顺序可视化）
CREATE VIEW IF NOT EXISTS v_impl_task_deps AS
SELECT
    t.req_id,
    t.id                AS task_id,
    t.seq,
    t.title,
    d.value             AS depends_on_task_id,
    dp.seq              AS depends_on_seq
FROM impl_task t
JOIN json_each(t.depends_on) d
LEFT JOIN impl_task dp ON dp.id = d.value AND dp.req_id = t.req_id;

-- ============================================================================
--  ⑧ Git 探测层视图（只读探测结果的消费口）
-- ============================================================================

-- 漂移视图：每个需求的接地基线与最近一次探测到的 HEAD 的关系。
-- s2_freeze 门禁「接地未漂移」的 missing 来源。
-- 只取每个 grounding 最近一次探测结果 —— 旧探测不参与判定。
CREATE VIEW IF NOT EXISTS v_code_drift AS
SELECT
    g.req_id,
    g.id            AS grounding_id,
    g.repo_id,
    g.commit_sha    AS base_commit,
    r.head_commit,
    d.drift_level,
    d.changed_files,
    d.hit_files,
    d.hit_symbols,
    d.probed_at,
    CASE
        WHEN d.id IS NULL                    THEN 'unprobed'   -- 从未探测：无法判定
        WHEN d.drift_level = 'none'          THEN 'clean'
        WHEN d.drift_level = 'symbol'        THEN 'symbol'     -- 精确漂移：接地球定的符号真的变了
        ELSE 'file'                                          -- 粗粒度漂移：相关文件被改过
    END AS drift_status,
    CASE
        WHEN d.id IS NULL           THEN '接地尚未探测，无法确认是否漂移'
        WHEN d.drift_level = 'none' THEN '接地与当前代码一致'
        WHEN d.drift_level = 'symbol'
            THEN '接地球定的符号已变更：' || d.hit_symbols
        ELSE '相关文件被改动：' || d.hit_files
    END AS drift_reason
FROM grounding g
JOIN repo r          ON r.id = g.repo_id
LEFT JOIN code_drift d ON d.id = (
    SELECT cd.id FROM code_drift cd
    WHERE cd.grounding_id = g.id
    ORDER BY cd.probed_at DESC
    LIMIT 1
);

-- 只看有漂移的（Web 端黄条 / 门禁 missing 列表用）
CREATE VIEW IF NOT EXISTS v_code_drift_alert AS
SELECT * FROM v_code_drift
WHERE drift_status IN ('symbol', 'file');

-- 符号存在性检查：接地球定的符号在 code_fact 里是否真的登记过。
-- s2_freeze 门禁「符号真实存在」的 missing 来源 ——
--  grounding.symbols 里列出的符号必须有对应的 code_fact 记录（含 file_path/line）。
-- 没有 code_fact 记录 = AI 声称读了但平台没验证过 = 不可信。
CREATE VIEW IF NOT EXISTS v_grounding_symbol_check AS
SELECT
    g.req_id,
    g.id            AS grounding_id,
    g.commit_sha,
    je.value        AS symbol,
    CASE
        WHEN cf.id IS NULL THEN 'missing'
        WHEN cf.evidence_hash IS NULL OR cf.evidence_hash = '' THEN 'no_evidence'
        ELSE 'ok'
    END AS check_status
FROM grounding g
JOIN json_each(g.symbols) je
LEFT JOIN code_fact cf
    ON cf.repo_id    = g.repo_id
   AND cf.commit_sha = g.commit_sha
   AND cf.symbol     = je.value;

-- 符号级漂移明细：哪些接地球定的符号，其原文哈希在 HEAD 变了。
-- file 级漂移的原因清单 —— 「为什么这个需求要重新澄清」的可解释来源。
--
-- 判定依据是 evidence_hash 的比较，不是「HEAD 上还有没有这个符号」。
-- 符号还在但正文改了（白名单从 [paid,completed] 变成 [paid,completed,refunded]）
-- 才是真正的漂移；符号还在且哈希一致 = 没漂移。
CREATE VIEW IF NOT EXISTS v_symbol_drift_detail AS
SELECT
    g.req_id,
    g.id            AS grounding_id,
    g.commit_sha    AS base_commit,
    cf.symbol,
    cf.file_path,
    cf.summary,
    CASE
        WHEN cf.evidence_hash IS NULL OR cf.evidence_hash = '' THEN 'no_base_evidence'
        WHEN hcf.id IS NULL THEN 'removed'    -- HEAD 上找不到了：符号被删或改名
        WHEN hcf.evidence_hash IS NULL OR hcf.evidence_hash = '' THEN 'no_head_evidence'
        WHEN hcf.evidence_hash <> cf.evidence_hash THEN 'changed'
        ELSE 'unchanged'
    END AS symbol_drift,
    cf.evidence_hash AS base_evidence_hash,
    hcf.evidence_hash AS head_evidence_hash
FROM grounding g
JOIN json_each(g.symbols) je
JOIN code_fact cf
    ON cf.repo_id    = g.repo_id
   AND cf.commit_sha = g.commit_sha
   AND cf.symbol     = je.value
LEFT JOIN code_fact hcf
    ON hcf.repo_id   = g.repo_id
   AND hcf.symbol    = cf.symbol
   AND hcf.commit_sha = (
       SELECT r.head_commit FROM repo r
       WHERE r.id = g.repo_id AND r.head_commit IS NOT NULL
   );

-- ============================================================================
--  ⑥ 门禁判据速查（实现见 service/gate.go）
-- ============================================================================
--  s1_clarify : 接地就位 + read_files 非空 + 问题数 ≤ 8
--               + 每题有 options/affects/recommended
--               + 假设清单覆盖未问高影响决策点
--  s2_freeze  : 残余量 = 0 + 每条 AC 有可执行断言 + 领域规则层全 confirmed
--               + 文档自包含（跨需求引用 = 0）+ 接地未漂移 + 符号真实存在
--               + 接地已探测（unprobed 也算不通过：没探测过不能宣称未漂移）
--  s3_design  : 每条 AC 有承载 + 无未定义引用 + 契约符号在代码库真实存在
--  s4_plan    : 每个变更点至少被一个任务覆盖（集合覆盖检查）
--               + 任务依赖无环（拓扑序）
--               + 每个任务有可执行验证命令 + 有代码坐标 + 有 AC 引用
--               + 任务均为垂直切片（slice_type = vertical）
--  s5/s6_impl : 上游契约全部 confirmed + 陈旧引用 = 0
--               + 每条 AC 对应至少一个测试槽位已填
--  s7_test    : 每条 AC 被至少一条用例覆盖 + 用例全部 confirmed
--               + 执行报告无 blocker 级失败
--  s8_accept  : 陈旧引用 = 0 + 无未决变更请求 + 产品已签署 + 发布单已生成
