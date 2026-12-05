# 切片实现与测试验收手册（impl / test）

> 定位：驱动 `s5_impl_be` / `s6_impl_fe`（垂直切片编码）与 `s7_test` / `s8_accept`（AC 覆盖测试与验收）。

---

## 1. 垂直切片实现（`devhub impl <REQ> [task_id]` · `s5/s6_impl`）

### 编码前自检（防陈旧与抢活）
1. 调用 `req_inspect(req_id, views=["deps","drift","impl_tasks"])`：
   - 若上游契约已标陈旧（`stale`），**立即停止编码**，对比差异并请人类决定是更新契约、回滚还是 `dep_manage(rebase)`。
   - 若目标任务/工位已被真人开发认领（`claimed`），绝不抢活。
2. 调用 `ctx_pack_get(req_id, stage="s5_impl_be"|"s6_impl_fe")` 取当前切片裁剪上下文包。
3. 调用 `work_item_action(action="claim", work_item_id=...)` 领工位。

### 切片执行铁律（一次只做一片）
1. **严格限定改动范围**：只改本切片 `symbol_refs` 相关代码，绝不触碰 `forbidden_paths`。
2. **运行实机验证命令**：
   - 执行本任务的 `verify_cmd`，以及全量编译/测试（后端 `go build ./... && go test ./...`，前端检查 HMR 无报错或 `pnpm build`）。
   - **切片失败或遇到未定义业务决策时**：**立即停下**，在 DevHub 发起 `change_request` 或评论追问，**严禁私自加特判、写 hack 绕过**。
3. **回填代码接缝（零手写实现文档）**：
   - 代码提交到 Git 后，调用 `work_item_action(action="link_commit", commit_sha=..., ac_refs=[...], verify_passed=true)`。
   - 平台自动校验 commit 真实存在并物化 `be_impl` / `fe_impl` 实现回执，无需手写 Markdown 实现文档。
4. 调用 `work_item_action(action="submit")` 提交评审，汇报「完成的切片 / commit sha / `verify_cmd` 结果 / AI 内部实现假设」。

---

## 2. 测试设计与验收（`devhub test <REQ>` · `s7_test` / `s8_accept`）

1. 调用 `artifact_read(req_id, kind="req_spec")` 读取全部已冻结 `ac.*` 块，调用 `req_inspect(req_id, views=["ac_coverage"])` 核对实现覆盖情况。
2. 用 `block_apply` 在 `test_case` 产物中为**每条 AC** 起草至少一条可执行测试用例（含前置条件、输入、预期断言与边界用例），标注 `origin = ai` 等待 QA 评审确认。
3. 执行测试后将结果写入 `test_report`（标明通过数、失败数及是否存在 `blocker` 级失败）。
4. 调用 `gate_check(req_id, "s7_test")` 验证 AC 100% 覆盖与零 blocker 失败。
5. `s8_accept` 验收签核与最终推进**只能由人类产品负责人**在 Web 端执行（AI 仅可调用 `gate_check(req_id, "s8_accept")` 协助核对无陈旧引用、无未决 `change_request`）。
