# MCP 18 工具契约与多客户端接入指南（mcp / status / list / show）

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

## 2. 18 个高内聚 MCP 工具速查

| 分组 | 工具名 | 所需 Scope | 核心用途与约束 |
|---|---|---|---|
| **需求与查询** | `req_list` | `read` | 列出工作区需求（支持 `workspace_id` / `query` / `stage` 过滤），快速查 `req_id` 与 `key` |
| | `req_create` | `write` | 创建新需求（支持省略 `workspace_id` 默认取首个工作区，可选 `prd_md` 自动初始化 `#raw_prd`） |
| | `ctx_pack_get` | `read` | 获取裁剪版不可变上下文包（`req_id`, `stage`, `include?`, `exclude?`） |
| | `artifact_read` | `read` | 列产物，或按 `artifact_id` + `anchors[]` 选择性读块 |
| | `req_inspect` | `read` | 一次查询多视图（支持传 `req_id` 或编号如 `REQ-002`；返回 `groups` 分组统计与各视图） |
| | `repo_list` | `read` | 列工作区仓库、HEAD 缓存与探测模式 |
| **Git 探测与接地** | `code_read` | `read` | 白名单只读沙箱读指定 `commit:path` 源码（带 `max_bytes` 截断） |
| | `code_symbol` | `write` | 提取符号证据哈希并缓存至 `dh_code_fact`；**支持客户端直报模式**（传 `snippet_hash` / `evidence_hash` + `line_start` 直接入库，无需服务端挂载源码） |
| | `drift_check` | `write` / `advance` | 执行两级漂移探测（`action="check"`）；或人工豁免 `file` 级漂移（`action="waive"`） |
| **澄清与计划** | `clarify_upsert` | `write` | 批量写入接地/差距表/条目/问题/假设/决策（严格字段校验，拒绝未知字段，逐项返回 `results[].ok`） |
| | `resolve_add` | `write` / `comment` | 提交结论/撤回/已答复/评论/已合入回执（`resolved|reopened|ack_reply|comment|applied`，强制带基线令牌） |
| | `impl_task_upsert` | `write` | 写入垂直切片任务与依赖（自动环检测） |
| **产物与工位** | `block_apply` | `write` | 块级写入（`confirmed` 保护 + `expect_rev` 乐观锁；AI 强制 `origin=ai`） |
| | `dep_manage` | `write` | 登记同需求上游依赖或执行基线修订 `rebase` |
| | `work_item_action` | `write` | 领工位（`claim`）、关联已校验 commit 与 AC（`link_commit`）、提审（`submit`） |
| | `review_submit` | `review` | 提交 block 级评审（禁止 AI 评审；联动 `origin` 流转） |
| **门禁与流转** | `gate_check` | `read` | 执行阶段门禁，返回 `{passed, missing[], warnings[]}` |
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
每次批量调用 `clarify_upsert` 成功后，**必须**立即执行一次 `req_inspect(req_id, views=["entries","change_points","assumptions"])` 抽样核对：
- `entries[].title` / `body_md` / `group_key` 非空且未意外全部落入 `general`；
- `body_md` 中换行正常（无字面 `\\n` 双转义）；
- `change_points[].type` 均为有效四分类，且每条 `conflict` 均已关联至少 1 条澄清条目；
- `assumptions[].decision` / `trigger_cond` / `cost_if_wrong` 均非空。

---

## 4. 只读查询速查（`status / list / show`）

- `devhub status <REQ>`：调用 `req_inspect(req_id, views=["overview","entries","drift"])` + `gate_check(req_id, current_stage)`，汇总阶段、条目分布（未澄清/需复核/待回复/已合入）、分组统计、漂移状态与门禁 `missing`，**禁止编造计数**。
- `devhub list <REQ> [条件]`：调用 `req_inspect(req_id, views=["entries"])` 按严重度/状态/分组过滤展示。
- `devhub show <id>`：调用 `artifact_read` 或 `req_inspect` 展示完整正文与历史记录。

## 5. 错误与并发处理纪律

- 工具级错误统一格式 `{code, message, retryable}`。
- 批量接口部分失败返回 `{ok_count, failed_count, results: [{target, ok, error_code, message}]}`，**必须逐项检查 `results[].ok`**。
- 遇到 `stale_clarification` / `stale_item` / `rev_conflict` 时，**立即重读最新版并向用户汇报差异**，绝不拿旧版本号强写。
