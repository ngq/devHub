# MCP 16 工具契约与多客户端接入指南（mcp / status / list / show）

> 定位：DevHub 远程 Streamable HTTP `/mcp` 的唯一权威工具速查与客户端 PAT 配置手册。

---

## 1. 客户端接入配置（`devhub mcp`）

DevHub 远程 MCP 统一走 **Streamable HTTP `/mcp` + 绑定账号的 PAT 令牌（`dh_pat_...`）**。
用户可在 Web 端「PAT 令牌与 MCP」页（`/devhub/tokens`）创建令牌并一键复制配置：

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

## 2. 16 个高内聚 MCP 工具速查

| 分组 | 工具名 | 所需 Scope | 核心用途与约束 |
|---|---|---|---|
| **读与查询** | `ctx_pack_get` | `read` | 获取裁剪版不可变上下文包（`req_id`, `stage`, `include?`, `exclude?`） |
| | `artifact_read` | `read` | 列产物，或按 `artifact_id` + `anchors[]` 选择性读块 |
| | `req_inspect` | `read` | 一次查询多视图（`views[]`：`overview/entries/change_points/assumptions/decisions/impl_tasks/deps/drift/ac_coverage/cp_coverage/code_reviews`） |
| | `repo_list` | `read` | 列工作区仓库、HEAD 缓存与探测模式 |
| **Git 探测** | `code_read` | `read` | 白名单只读沙箱读指定 `commit:path` 源码（带 `max_bytes` 截断） |
| | `code_symbol` | `write` | 提取符号证据哈希（Go AST / grep 降级）并缓存至 `dh_code_fact` |
| | `drift_check` | `write` / `advance` | 执行两级漂移探测（`action="check"`）；或人工豁免 `file` 级漂移（`action="waive"`） |
| **澄清与计划** | `clarify_upsert` | `write` | 批量写入接地/差距表/条目/问题/假设/决策（逐项返回 `results[].ok`） |
| | `resolve_add` | `write` / `comment` | 提交结论/撤回/已答复/评论/已合入回执（`resolved|reopened|ack_reply|comment|applied`，强制带基线令牌） |
| | `impl_task_upsert` | `write` | 写入垂直切片任务与依赖（自动环检测） |
| **产物与工位** | `block_apply` | `write` | 块级写入（`confirmed` 保护 + `expect_rev` 乐观锁；AI 强制 `origin=ai`） |
| | `dep_manage` | `write` | 登记同需求上游依赖或执行基线修订 `rebase` |
| | `work_item_action` | `write` | 领工位（`claim`）、关联已校验 commit 与 AC（`link_commit`）、提审（`submit`） |
| | `review_submit` | `review` | 提交 block 级评审（禁止 AI 评审；联动 `origin` 流转） |
| **门禁与流转** | `gate_check` | `read` | 执行阶段门禁，返回 `{passed, missing[], warnings[]}` |
| | `stage_advance` | `advance` | 门禁驱动推进阶段/冻结基线（硬禁止 AI 调用） |

---

## 3. 只读查询速查（`status / list / show`）

- `devhub status <REQ>`：调用 `req_inspect(req_id, views=["overview","entries","drift"])` + `gate_check(req_id, current_stage)`，汇总阶段、条目分布（未澄清/需复核/待回复/已合入）、漂移状态与门禁 `missing`，**禁止编造计数**。
- `devhub list <REQ> [条件]`：调用 `req_inspect(req_id, views=["entries"])` 按严重度/状态/分组过滤展示。
- `devhub show <id>`：调用 `artifact_read` 或 `req_inspect` 展示完整正文与历史记录。

## 4. 错误与并发处理纪律

- 工具级错误统一格式 `{code, message, retryable}`。
- 批量接口部分失败返回 `{ok_count, failed_count, results: [{target, ok, error_code, message}]}`，**必须逐项检查 `results[].ok`**。
- 遇到 `stale_clarification` / `stale_item` / `rev_conflict` 时，**立即重读最新版并向用户汇报差异**，绝不拿旧版本号强写。
