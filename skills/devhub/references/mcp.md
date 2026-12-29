# MCP 21 工具契约与多客户端接入指南（mcp / status / list / show）

> 定位：DevHub 远程 Streamable HTTP `/mcp` 的唯一权威工具速查、字段契约与客户端 PAT 配置手册。

---

## 1. 客户端接入配置（`devhub mcp`）

DevHub 远程 MCP 统一走 **Streamable HTTP `/mcp` + 绑定账号的 PAT 令牌（`dh_pat_...`）**。
用户可在 Web 端 **「PAT & MCP」** 页（`/tokens`）创建令牌（审阅/回填需勾选 `read` + `write`）并一键复制配置：

```json
{
  "mcpServers": {
    "devhub": {
      "type": "http",
      "url": "https://<devhub-host>/mcp",
      "headers": {
        "Authorization": "Bearer ${DEVHUB_PAT}"
      }
    }
  }
}
```

> **权限交集原则**：PAT 实际生效权限 = `token.scopes ∩ 账号角色`；当账号为 `actor_kind = ai` 时，服务端硬性收回 `review` 与 `advance` 权限。

---

## 2. 21 个高内聚 MCP 工具速查

| 分组 | 工具名 | 所需 Scope | 核心用途与约束 |
|---|---|---|---|
| **需求与查询** | `req_list` | `read` | 列出工作区需求（支持 `workspace_id` / `query` / `stage` 过滤），快速查 `req_id` 与 `key` |
| | `req_create` | `write` | 创建新需求（支持省略 `workspace_id` 默认取首个工作区、可选 `risk_level`: `light\|standard\|strict` 默认 `standard`、可选 `prd_md` 自动初始化 `#raw_prd`；严格拒绝未知字段） |
| | `ctx_pack_get` | `read` | 获取裁剪版不可变上下文包（`req_id`, `stage`, `include?`, `exclude?`） |
| | `artifact_read` | `read` | 列产物，或按 `artifact_id` + `anchors[]` 选择性读块 |
| | `req_inspect` | `read` | 一次查询多视图（支持传 `req_id` 或编号如 `REQ-002`；`overview` 含 `risk_level`；支持 `entries`/`verifications`/`source_coverage`/`impl_tasks` 等视图并返回 `groups` 分组统计） |
| | `repo_list` | `read` | 列工作区仓库、HEAD 缓存与探测模式 |
| **Git 探测与接地** | `code_read` | `read` | 白名单只读沙箱读指定 `commit:path` 源码（带 `max_bytes` 截断） |
| | `code_symbol` | `write` | 提取符号证据哈希并缓存至 `dh_code_fact`；**支持客户端直报模式**（传 `snippet_hash` / `evidence_hash` + `line_start` 直接入库，无需服务端挂载源码） |
| | `drift_check` | `write` / `advance` | 执行两级漂移探测（`action="check"`）；或人工豁免 `file` 级漂移（`action="waive"`） |
| **澄清、核实与计划** | `clarify_upsert` | `write` | 批量写入接地/差距表/条目/问题/假设/决策（严格字段校验，拒绝未知字段，逐项返回 `results[].ok`） |
| | `resolve_add` | `write` / `comment` | 提交结论/撤回/已答复/评论/已合入回执（`resolved\|reopened\|ack_reply\|comment\|applied`，强制带基线令牌） |
| | `verification_upsert` | `write` | 批量创建/更新待核实事项（`dh_verification_item`，支持 `REQ-xxx` 编号；省略 `code` 自动生成 `V1`/`V2`…；严格拒绝未知字段） |
| | `verification_resolve` | `write` | 核实闭环或升级为产品澄清条目（`action`: `verified\|not_applicable\|stale\|open\|escalate`；严格拒绝未知字段） |
| | `source_coverage_upsert` | `write` | 批量登记来源段落/表格/图示/附件的覆盖状态（`dh_source_coverage`，支持 `REQ-xxx` 编号；严格拒绝未知字段） |
| | `impl_task_upsert` | `write` | 写入垂直切片任务与依赖（支持完整 13 业务字段 + Kahn 环检测 + 严格拒绝未知字段） |
| **产物与工位** | `block_apply` | `write` | 块级写入（`confirmed` 保护 + `expect_rev` 乐观锁；AI 强制 `origin=ai`） |
| | `dep_manage` | `write` | 登记同需求上游依赖或执行基线修订 `rebase` |
| | `work_item_action` | `write` | 领工位（`claim`）、关联已校验 commit 与 AC（`link_commit`）、提审（`submit`） |
| | `review_submit` | `review` | 提交 block 级评审（禁止 AI 评审；联动 `origin` 流转） |
| **门禁与流转** | `gate_check` | `read` | 执行阶段门禁，返回 `{passed, status?, summary?, missing[], warnings[]}` |
| | `stage_advance` | `advance` | 门禁驱动推进阶段/冻结基线（硬禁止 AI 调用） |

---

## 3. `clarify_upsert` 严格字段契约（严禁传错字段名）

> 服务端已开启**未知字段拦截 + 必填字段校验**；误传 `group_name` / `statement`（用于 assumption）/ `category` 将直接报错，不再静默丢弃。

| 顶层数组 | 必填字段 | 完整合法字段清单与约束 |
|---|---|---|
| `groundings[]` | `repo_id`, `commit_sha` | `id?`, `repo_id`, `commit_sha`, `read_files[]`（字符串数组）, `symbols[]`（字符串数组） |
| `change_points[]` | `code`, `type`, `req_text` | `id?`, `entry_id?`, `code`（如 `CP-01`）, `type`（枚举：`reuse\|modify\|conflict\|add`）, `req_text`, `current`, `target`, `symbol_refs[]`, `gap`, `affects[]`, `cost_if_wrong`（`high\|medium\|low`） |
| `entries[]` | `code`, `title`, `body_md` | `id?`, `code`（推荐按当前项目模块分配前缀编号如 `L1` / `O1`）, **`group_key`**（**不是 `group_name`**；必须从当前待审 PRD 章节与源码模块动态提炼 **2–6 字中文业务模块名**，严禁照抄示例词，中文需求严禁使用英文 key 或 `general`）, `severity`（`blocking\|high\|medium\|low`）, **`kind`**（**不是 `category`**；`requirement\|conflict\|gap\|edge_case\|security\|compat`）, `title`（≤24 字单决策标题）, `body_md`（真实换行 `\n`，含建议/现状/影响/待确认，源码放末尾括注）, `sort_order?` |
| `questions[]` | `code`, `text` | `id?`, `entry_id?`, `code`（如 `Q-01`）, `round?`, `text`, `options[]`, `recommended`, `affects[]`, `reason`, `cost_if_wrong`, `blocking`（bool）, `depends_on[]` |
| `assumptions[]` | `decision`, `trigger_cond`, `cost_if_wrong` | `id?`, `entry_id?`, **`decision`**（**不是 `statement`**）, `source_refs[]`, `trigger_cond`, `cost_if_wrong`（`high\|medium\|low`）, `affects[]`, `origin?`, `status?` |
| `decisions[]` | `code`, `statement` | `id?`, `entry_id?`, `code`（如 `D-01`）, `statement`, `observable`（bool）, `resolved_by`（`human\|ai_default\|unresolved`）, `affects[]`, `trigger_cond?`, `cost_if_wrong` |

### 客户端直报代码接地（服务端无源码挂载时）
当本地 IDE 已读取代码而 DevHub 服务端未挂载仓库时：
1. 调用 `code_symbol` 时补充传入本地提取的 `line_start`、`line_end`、`snippet_hash`（或 `evidence_hash`）、`kind`、`summary`、`constraint`，服务端直接落盘至 `dh_code_fact`（若无可用 `repo_id`，传 `repo_name` 或 `repo_id: "local"` 可自动创建/复用 `client` 探测模式仓库）；
2. 在 `clarify_upsert` 中同时提交 `groundings: [{ repo_id, commit_sha, read_files: [...], symbols: [...] }]`，即可消除 `no_grounding` 警告。

### 写入后强制回读核验（硬红线）
每次批量调用 `clarify_upsert` 成功后，**必须**立即执行一次 `req_inspect(req_id, views=["entries","change_points","assumptions","verifications","source_coverage"])` 抽样核对：
- `entries[].title` / `body_md` / `group_key` 非空且未意外全部落入 `general`；
- `body_md` 中换行正常（无字面 `\\n` 双转义）；
- `change_points[].type` 均为有效四分类，且每条 `conflict` 均已关联至少 1 条澄清条目；
- `assumptions[].decision` / `trigger_cond` / `cost_if_wrong` 均非空。

---

## 4. 待核实、来源覆盖与实施计划严格字段契约

> 以下工具全部开启 `DisallowUnknownFields()` 严格字段校验，并支持传入 `req_id` 或需求编号（如 `REQ-002`）。

### 4.1 `verification_upsert`（`write`）
独立于产品业务问答的**取证/查数/查现状**待核实事项批量写入（落库 `dh_verification_item`）。

- 顶层入参：`{ "req_id": "REQ-002", "items": [ ... ] }`
- `items[]` 合法字段：

| 字段 | 必填 | 类型 / 枚举与说明 |
|---|---|---|
| `id` | 否 | 主键 ID（传入时按 `id` 更新；省略时按 `(req_id, code)` 幂等更新） |
| `code` | 否 | 编号如 `V1`；**省略时自动按该需求顺序生成 `V1`、`V2`…** |
| `cp_id` | 否 | 关联的差距项 ID 或编号（如 `CP-01`） |
| `fact_needed` | **是** | 需要核实的事实描述（**不是 `fact`**） |
| `required_material` | 否 | 需要查证的资料、环境或数据口径说明 |
| `owner_role` | 否 | 核实责任角色：`dev`（默认）\| `product` \| `qa` \| `ops`（**不是 `role`**） |
| `due_stage` | 否 | 截止门禁阶段：`s1_clarify` \| `s2_freeze`（默认）\| `s3_design` \| `s4_plan` |
| `impact` | 否 | 未核实或与预期不符时的影响范围 |
| `status` | 否 | 状态：`open`（默认）\| `verified` \| `escalated` \| `not_applicable` \| `stale` |
| `result` | 否 | 核实结论 |
| `evidence` | 否 | 取证依据（命令输出、SQL/日志结果或代码路径） |

- 返回格式：`{ req_id, ok_count, failed_count, results: [{ target, ok, id?, code?, error_code?, message? }], items: [...] }`

### 4.2 `verification_resolve`（`write`）
核实闭环或将待核实事项升级为产品澄清条目（`dh_entry`）。

| 字段 | 必填 | 类型 / 枚举与说明 |
|---|---|---|
| `item_id` | **是** | 待核实事项 ID（**不是 `verification_id`**） |
| `action` | **是** | `verified` \| `not_applicable` \| `stale` \| `open` \| `escalate` |
| `result` | 否 | 核实结论（`action="verified"` 时建议填写） |
| `evidence` | 否 | 取证依据 |
| `group_key` | 否 | 仅 `action="escalate"` 使用：新建澄清条目的业务模块分组名（默认 `核实转待决`） |
| `severity` | 否 | 仅 `action="escalate"` 使用：`blocking` \| `high`（默认）\| `medium` \| `low` |
| `title` | 否 | 仅 `action="escalate"` 使用：新建澄清条目标题（省略时由 `fact_needed` 自动生成） |
| `body_md` | 否 | 仅 `action="escalate"` 使用：新建澄清条目正文（省略时自动汇总核实背景、发现与依据） |

- 返回格式：
  - `action="escalate"`：`{ verification, entry }`（自动生成唯一条目编号 `VE1`/`VE2`…，并禁止重复升级）
  - 其余动作：`{ verification }`

### 4.3 `source_coverage_upsert`（`write`）
登记需求来源段落、表格、图示与附件的阅读与覆盖状态（落库 `dh_source_coverage`，按 `(req_id, source_key)` 幂等更新）。

- 顶层入参：`{ "req_id": "REQ-002", "items": [ ... ] }`
- `items[]` 合法字段：

| 字段 | 必填 | 类型 / 枚举与说明 |
|---|---|---|
| `source_key` | **是** | 来源唯一标识（如 `PRD§3.2`、`attachment:fee_table.xlsx`；**不是 `source_id`**） |
| `source_kind` | 否 | `section`（默认）\| `attachment` \| `diagram` \| `table` |
| `status` | **是** | `linked` \| `background` \| `duplicate` \| `excluded` \| `unreadable` \| `unchecked` |
| `cp_refs` | 否 | 关联的差距项编号数组（如 `["CP-01"]`，默认 `[]`） |
| `note` | 否 | 补充说明（如不可读原因、背景材料或排除理由） |

- 返回格式：`{ req_id, ok_count, failed_count, results: [{ target, ok, id?, error_code?, message? }], items: [...] }`

### 4.4 `impl_task_upsert`（`write`）
批量写入实施计划切片任务并执行 Kahn 环检测（严格拒绝未知字段，与网页端和数据库字段全量对齐）。

- 顶层入参：`{ "req_id": "REQ-002", "artifact_id"?: "art_xxx", "tasks": [ ... ] }`
- `tasks[]` 合法字段：

| 字段 | 必填 | 类型 / 枚举与说明 |
|---|---|---|
| `id` | 否 | 可选任务 ID |
| `code` | 否 | 切片编号（如 `t_01`） |
| `seq` | 否 | 执行序号（正整数；省略时按数组顺序从 `1` 自动编号） |
| `title` | **是** | 切片标题 |
| `slice_type` | 否 | `vertical`（默认）\| `horizontal` |
| `owner_role` | 否 | 归属角色（如 `dev` / `frontend` / `qa`；**不是 `role`**） |
| `description` | 否 | 切片实现说明（**不是 `desc`**） |
| `ac_refs` | 否 | 覆盖的 AC 锚点编号数组（如 `["ac.1"]`） |
| `cp_refs` | 否 | 覆盖的差距项编号或 ID 数组（如 `["CP-01"]`） |
| `symbol_refs` | 否 | 关联代码符号坐标数组 |
| `depends_on` | 否 | 前置切片编号或 ID 数组 |
| `verify_cmd` | 否 | 验证命令或人工验收步骤 |
| `freedom` | 否 | `free` \| `constrained`（默认） |
| `forbidden_paths` | 否 | 禁止修改的路径数组 |
| `state` | 否 | `planned`（默认）\| `claimed` \| `done` \| `verified` |

---

## 5. 只读查询速查（`status / list / show`）

- `req_inspect` 支持视图列表：
  `overview`（含 `risk_level`）、`entries`（含 `groups` 分组统计）、`change_points`、`assumptions`、`decisions`、`drift`、`verifications`（待核实事项列表）、`source_coverage`（来源覆盖登记列表）、`impl_tasks`、`cp_coverage`、`ac_coverage`、`code_reviews`。
- `devhub status <REQ>`：调用 `req_inspect(req_id, views=["overview","entries","verifications","source_coverage","drift"])` + `gate_check(req_id, current_stage)`，汇总阶段、风险档位、条目分布、待核实计数、来源覆盖、漂移状态与门禁 `missing`，**禁止编造计数**。
- `devhub list <REQ> [条件]`：调用 `req_inspect(req_id, views=["entries"])` 按严重度/状态/分组过滤展示。
- `devhub show <id>`：调用 `artifact_read` 或 `req_inspect` 展示完整正文与历史记录。

## 6. 错误与并发处理纪律

- 工具级错误统一格式 `{code, message, retryable}`。
- 批量接口部分失败返回 `{ok_count, failed_count, results: [{target, ok, error_code, message}]}`，**必须逐项检查 `results[].ok`**。
- 遇到 `stale_clarification` / `stale_item` / `rev_conflict` 时，**立即重读最新版并向用户汇报差异**，绝不拿旧版本号强写。
