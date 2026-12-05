# 技术契约与实施计划手册（design / plan）

> 定位：驱动 `s3_design`（技术契约）与 `s4_plan`（垂直切片实施计划）；兼顾「纯人工开发」与「AI 切片执行」两种模式。

---

## 1. 技术契约设计（`devhub design <REQ>` · `s3_design`）

### 四层契约与自由度边界
| 层 | 主导方 | 落点产物 | 原则 |
|---|---|---|---|
| 验收契约 | 人 + AI 共认 | `req_spec`（`ac.*`） | 可测试断言，冻结后只读 |
| 领域规则 | **人主导** | `req_spec`（`rules.*`） | 业务语义与边界取值，AI 不可擅改 |
| 接口契约 | AI 起草 / 开发确认 | `api_contract` | 沿用现有 API 风格；外部破坏性变更须人确认 |
| 数据契约 | AI 起草 / 开发确认 | `data_contract` | 复用现有 model；Schema 变更须人确认 |
| UI 规格 | 前端主导 / AI 辅助 | `ui_spec` | 交互、状态与接口字段对齐 |

### 执行步骤
1. 调用 `ctx_pack_get(req_id, stage="s3_design")` 获取裁剪版不可变上下文包（仅消费 `req_spec` 中 `confirmed` 块与接地符号，不乱翻仓库）。
2. 调用 `artifact_read` 检查 `api_contract` / `data_contract` / `ui_spec` 是否已有人工起草的块（绝不覆盖 `human`/`confirmed` 块）。
3. 用 `block_apply` 逐块起草（每条 AC 必须有明确承载位；引用既有代码符号必须存在于 `code_fact`）。
4. 调用 `dep_manage` 登记对 `req_spec` 当前版本哈希的同需求依赖（确保基线修订时自动触发陈旧黄条）。
5. 调用 `gate_check(req_id, "s3_design")` 并汇报待开发/前端评审确认的块清单。

---

## 2. 垂直切片实施计划（`devhub plan <REQ>` · `s4_plan`）

### 为什么必须拆垂直切片（Tracer Bullet）
- ❌ 横向分层（先数据层 → 再服务层 → 最后前端）：每片单独跑不起来，无法验证。
- ✅ 垂直切片（切片 1 跑通最小端到端通路 → 切片 2 加状态筛选 → 切片 3 加时间范围）：每片独立可验证，返工范围可控。

### 区分「人工任务」与「AI 任务」的约束
- **指派给真人开发的任务**：只需写清 `title`、`ac_refs`、`depends_on` 与 `seq`；`verify_cmd` 和 `symbol_refs` 为推荐项（软提醒），不强迫人肉填表。
- **指派给 AI 执行的任务**：以下 4 项为**硬门必填**：
  1. `cp_refs`：覆盖所有非 `reuse` 差距表变更点（`reuse` 已归零，不计入分母）；
  2. `symbol_refs`：精确到代码文件与符号坐标；
  3. `verify_cmd`：可执行验证命令（如 `go test ./internal/module/order -run TestExport`），禁止写「应该通过」等自然语言；
  4. `forbidden_paths`：明确禁改路径，防止 AI 顺手重构无关模块。

### 执行步骤
1. 调用 `ctx_pack_get(req_id, stage="s4_plan")` 与 `req_inspect(req_id, views=["change_points","impl_tasks"])`。
2. 调用 `impl_task_upsert` 按拓扑序写入任务与 `depends_on`（服务端自动执行环检测），同步用 `block_apply` 写入 `impl_plan` 人类可读说明块。
3. 调用 `gate_check(req_id, "s4_plan")` 确认 `v_impl_cp_uncovered` 为空、无依赖环、AI 任务验证完备，提交给开发负责人评审。
