---
name: devhub
description: DevHub 中大型需求多角色研发协同工作流入口：配置 MCP 接入（mcp）、大需求审阅与代码接地（audit）、单需求增量复审与差异候选保存（reaudit）、升版增量复审（revise）、澄清质检与流程查漏（verify）、产品澄清结论四层复核（review-answers）、澄清回填基线与回执（apply）、技术契约设计（design）、实施计划切片（plan）、切片编码实现（impl）、测试与验收映射（test）、查询进度与门禁（status/list/show）及查看用法（help）。当用户使用 devhub 子命令、审阅或复审大需求 PRD、复核产品澄清结论或推进 DevHub 研发流水线时激活。
disable-model-invocation: true
---

# DevHub 研发协同工作流入口

> 当前 Skill 规则版本：`2026.12-v3`（与服务端复审基线 `skill_version` 对齐）

DevHub 是面向**中大型复杂需求**的多角色协同平台（**无 AI 完整可用，有 AI 倍速提效**）。AI 只是团队里的可选协作者，必须与真人平等共享状态、遵守更严格的写入约束。**执行前必须先完整读取路由表对应的参考手册。**

## 子命令路由

| 子命令 / 意图 | 必读文件 | 说明 |
|---|---|---|
| `mcp`（配置当前 AI 工具的远程 `/mcp` + PAT） | [references/mcp.md](./references/mcp.md) | 按 Claude Code / Codex / Cursor / Antigravity 原生格式配置 |
| `sync <需求编号或ID> @<文件.md>`（同步需求文档到平台） | [同步手册](./references/mcp.md#同步本地需求原文) | 预检、明确确认、按版本提交 `req_sync` 并回读；原文不做 AI 改写 |
| `audit`（大需求审阅、代码接地与差距表） | [审阅手册](./references/audit.md) 和 [质检手册第 1 节](./references/apply.md) | 审阅全文并筛选澄清问题。全部批次结束后自动执行一次只读 `verify`，随审阅结果报告 |
| `reaudit`（单需求基线增量复审与差异批次保存） | [复审手册](./references/reaudit.md) 和 [审阅手册步骤 3A](./references/audit.md) | 基于 DevHub 权威 PRD/条目/已撤回记录做增量复审，调用 `reaudit_save` 保存 6 类成果互斥差异候选，由人工在 Web 端「复审差异」勾选合并（AI 禁调 `reaudit_merge`） |
| `revise`（需求升版或冻结后 `v1.0→v1.1` 复审） | [references/audit.md](./references/audit.md) | 仅基于真实 Diff 增量复审，严守不改旧编号 |
| `verify`（只读质检与查漏） | [质检手册第 1 节](./references/apply.md) 和 [审阅手册步骤 3A](./references/audit.md) | 核查格式、证据与提问必要性，独立从原文反查遗漏的业务决定。仅给建议 |
| `review-answers`（产品澄清完、落地前四层复核） | [references/review-answers.md](./references/review-answers.md) | 查漏答/含糊/跨条目与源码冲突/衍生新问题，默认只读，确认后可追问或追加新条 |
| `apply` / `ack` / `reopen`（回填基线与回执） | [references/apply.md](./references/apply.md) | 拉取 `clarified && !awaiting_reply` 批次 → `block_apply` → `resolve_add(applied)` |
| `design`（`s3_design` 起草接口/数据/UI 契约） | [references/design-plan.md](./references/design-plan.md) | 按四层契约自由度起草块，登记同需求上游依赖 |
| `plan`（`s4_plan` 拆垂直切片实施计划） | [references/design-plan.md](./references/design-plan.md) | 拆 `impl_task`、区分人工/AI 约束、确保非 `reuse` 变更点 100% 覆盖与无环 |
| `impl`（`s5/s6` 按垂直切片编码与回填 commit） | [references/impl-test.md](./references/impl-test.md) | 领工位 → 一次一片 → 跑 `verify_cmd` → `work_item_action(link_commit)` |
| `test`（`s7/s8` AC 覆盖用例设计与测试报告） | [references/impl-test.md](./references/impl-test.md) | 确保每条 AC 100% 用例覆盖、无 blocker 失败 |
| `status` / `list` / `show`（查询进度、门禁与漂移） | [references/mcp.md](./references/mcp.md) | 调用 `req_inspect` / `artifact_read` / `gate_check` 只读查询，禁编造计数 |
| `help` / `-h` / `--help` / 无参数调用 | 无参仅用本文件；`help <子命令>` 按需读对应手册 | 输出速查表或单命令用法；拦截未知子命令与缺参调用 |

## 常用调用示例

- `$devhub sync REQ-004 @docs/小包业务系统-V2-PRD.md`：同步指定 Markdown 及其中引用的本地图片，含图片时调用新版 devhub-cli 自动打包。

- `devhub help` / `devhub help audit`：查看子命令速查表或单命令手册
- `devhub mcp`：为当前 IDE/Agent 自动配置 DevHub 远程 `/mcp` + PAT 令牌
- `devhub audit REQ-001` 或 `devhub audit REQ-001 @docs/prd.md` 审阅后自动复核一次，无需再手动运行 `verify`。省略 `@文件` 时用 `artifact_read` 读取该需求站点原文。
- `devhub reaudit REQ-001`：基于站点权威基线与已撤回留痕执行增量复审，将互斥差异候选保存至「复审差异」等待人工勾选合并
- `devhub revise REQ-001 @docs/prd-v2.md`：基于文档修订 Diff 做增量复审
- `devhub verify REQ-001` 可单独复查站点当前版本，检查多问、问错和漏问，结果只读。
- `devhub review-answers REQ-001`：产品澄清完成后、落地前执行四层复核（查漏答、跨条目/源码冲突与衍生新问题）
- `devhub apply REQ-001`：拉取已澄清且无未回复追问的条目，回填 `req_spec` 块并落 `applied` 回执
- `devhub design REQ-001` / `devhub plan REQ-001`：起草技术契约 / 生成垂直切片实施计划
- `devhub impl REQ-001 t_01` / `devhub test REQ-001`：执行单个垂直切片 / 生成 AC 测试用例
- `devhub status REQ-001`：查看阶段进度、门禁 `missing` 清单、代码漂移与陈旧产物

## 帮助与错误用法拦截

- **未知子命令**：收到 `devhub <词>` 且既不在路由表也非明确自然语言请求时，**立即停止、不猜测意图**，给出相近命令建议与速查表。
- **缺参拦截**（立即停止，绝不盲扫全仓或擅自写入）：
  - `audit`：未提供需求 ID 且未提供本地待审文档路径时拦截；**若已提供需求 ID（如 `REQ-002`）但省略 `@文件`，允许自动通过 `artifact_read` 读取站点已有的 `req_spec` / `#raw_prd` 正文**（仅当站点也无正文且无本地文件时再停止询问）；
  - `revise`：未提供需求 ID 或新版对比文档路径；
  - `reaudit` / `apply` / `verify` / `review-answers` / `design` / `plan` / `impl` / `test`：未提供需求 ID（如 `REQ-001`）；
  - `show`：未提供目标条目或产物 ID。
- **自然语言兼容**：用户用自然语言明确说明意图与目标（如「帮我审一下 `REQ-001` 的 `@prd.md` 冲突」）时，正常路由到对应子命令。

## 全局硬红线（全工作流唯一基准）

1. **人机平等、绝不覆盖人工产出**：Web 端与终端 `devhub-cli` 同样拥有完整读写权。遇到 `origin = human / confirmed` 的块或人工已标的 `applied` / `claimed` 工位时，**严禁强行覆盖或抢活**；AI 写入永远是 `origin = ai`。
2. **不猜代码事实，不伪造漂移状态**：关于现有实现的陈述须有 `code_read` 的实际返回、已核实的符号证据或实际读取的本地源码和版本依据。只读复核禁止调用会写入证据的 `code_symbol`；`drift_status = unprobed` 不能当作 `clean`。
3. **不越权评审、合并与推进**：AI 永不调用 `review_submit` 评审自己，永不调用 `reaudit_merge` 直接合并复审候选，永不调用 `stage_advance` 推进阶段或冻结基线；复审合并与阶段流转只能由人确认触发。
4. **不跨需求引用，不绕过并发锁**：需求间零依赖边；所有写入必须带 `expect_rev` 或 `base_rev + base_hash` / `resolution_id`，冲突时读最新版并汇报差异，绝不硬写覆盖。
5. **批量部分失败必逐项核对 + 写入必回读**：`clarify_upsert` / `resolve_add` / `block_apply` 返回 `{ok_count, failed_count, results[]}` 时，必须逐项检查 `results[].ok`；批量写入后必须调用 `req_inspect` 抽样回读，核验核心字段非空、换行未双转义、`group_key` 未意外落入 `general`。
6. **一次只做一个垂直切片**：编码遇到需要新决策或阻塞时停下触发 `change_request`，绝不私自加 hack 绕过；所有输出必须显式汇报「做了什么 / 门禁状态 / 需人确认项 / AI 假设清单」。
