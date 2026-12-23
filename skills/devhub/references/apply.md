# 三层质检与澄清回填基线手册（verify / apply / ack / reopen）

> 定位：吸收 `spec-clarify` 的 `verify.md` + `apply.md` 实战纪律，确保澄清条目高质量、澄清结论安全无歧义地回填进 `req_spec` 块并留痕。

---

## 1. 三层质检（`devhub verify <REQ>`）

默认**只读诊断**，不擅自改写已存在条目；逐层输出问题清单：

1. **硬校验与机器质检层**：
   - 先调用 `gate_check(req_id, "s1_clarify")` 直接消费服务端返回的 `missing` 与确定性内容质检 `warnings`（含 `OVERLONG_ITEM_TITLE`、`ENGLISH_GROUP_KEY`、`DEFAULT_GROUP_KEY`、`TOO_MANY_QUESTIONS`、`INLINE_SOURCE_REF`、`INLINE_NUMBERED_LIST`、`MATH_SET_SYMBOL`、`PRD_JARGON`、`ESCAPED_NEWLINE`、`MISSING_THREE_PART`、`DENSE_LINE_REFS`）；
   - 分组 `group_key` 为 2–6 字中文业务模块名，条目编号 `code` 需求内唯一、无空标题；
   - 所有 `assumption` 具备 `decision`、`trigger_cond` 与 `cost_if_wrong`；所有 `conflict` 差距项已关联澄清条目；
   - 若已绑定代码接地：调用 `req_inspect(req_id, views=["drift"])` 确认无 `unprobed` 与未验证符号。
2. **引用真实性层**：
   - 核对条文中提到的源码路径与符号是否通过 `code_read` / `code_symbol` 实测存在；
   - 核对原文引用行号与内容是否一致、无越界。
3. **内容质量层**：
   - 扫描研发黑话（现网/契约/幂等/兜底/在途等）并给出业务平替建议；
   - 检查是否存在可合并的同根因重复条目或应剔除的水条目。

---

## 2. 澄清结论回填基线（`devhub apply <REQ>`）

### 前置门禁（逐条执行，绝不跳过）
调用 `req_inspect(req_id, views=["entries"])` 拉取条目列表，对目标条目按状态分流：
- `state = open` 或 `state = stale` / `reopened` → **严禁回填与标 `applied`**，归入不可落地清单。
- `applied = true` → 默认跳过（若用户显式要求撤销才走 `reopen`）。
- `awaiting_reply = true`（存在未回复追问） → **归入「暂缓/需追问」**，列出追问内容，未经用户明确确认严禁忽略追问直接回填。
- `state = clarified && awaiting_reply = false && applied = false` → 进入待回填批次。

### 歧义阻断铁律
通读每条待回填条目的完整 `resolutions` 历史与追问评论：
- 结论清晰、无冲突、改动锚点明确 → **可直接回填**；
- 结论仍含糊、与既有 `req_spec` 规则冲突、或无法唯一推导出修改内容 → **禁止猜着改！** 保持 `applied = false`，调用 `resolve_add(entry_id, action="comment", conclusion="具体追问文案")` 发回评论区请产品确认。

### 先回填自检、最后落回执（时序铁律）
1. 调用 `artifact_read(req_id, kind="req_spec")` 读取当前 `req_spec` 块及各块 `rev`。
   - **人机平等护栏**：遇到 `origin = confirmed` 的块（人工已确认），若结论要求修订，必须先向用户列出差异并获授权，AI 不可强行覆盖 `confirmed` 块。
2. 调用 `block_apply(artifact_id, patches[])` 将明确结论回填至对应规范锚点（`goal` / `scope` / `rules.<id>` / `ac.<id>` / `contracts.summary`），逐块带 `expect_rev`；逐项检查 `results[].ok`。
3. 自检 `req_spec` 无跨需求依赖引用后，调用 `resolve_add(entry_id, action="applied", resolution_id=latest_resolution_id, note="已回填至 req_spec.<anchor>")` 写入回执。
4. 若回执返回 `stale_clarification` 或 `stale_item` 冲突，立即重新读取最新版结论并**同步复核或回退第 2 步写入的块改动**。

### 汇报骨架
完成后输出：
- 本批统计：已回填并标 `applied` N ｜ 暂缓/需追问 N ｜ 不可落地 N
- 已回填清单：`条目编号 | 澄清 ID | 回填 req_spec 锚点 | 回执状态`
- 门禁自检：调用 `gate_check(req_id, "s2_freeze")` 附最新 `missing` 清单，提示产品可到 Web 端确认规则块并执行冻结。
