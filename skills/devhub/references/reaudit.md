# 增量复审与差异候选保存手册（reaudit）

> 定位：驱动 `$devhub reaudit <REQ>` 对已有需求执行**基于权威基线的单需求增量复审**，按统一 6 类成果输出互斥差异建议并保存至 DevHub 复审差异批次；**AI 仅负责复审分析与保存候选（`reaudit_save`），严禁直接合并（`reaudit_merge` 对 AI 硬禁止）**，所有变更必须由产品/负责人在 Web 端 **「澄清工作台 → 复审差异」** 逐项勾选确认后合并。
>
> 当前规则版本：`skill_version = 2026.12-v3`

---

## 1. 全局硬红线（必须逐条遵守）

1. **只读权威来源，严禁自动猜测本地文件**：
   - 必须从 DevHub 服务端读取当前需求的权威 PRD 原文（`artifact_read(req_id, kind="req_spec")`）、既有澄清条目（含 `dismissed` 条目与撤回理由）、澄清结论、待核实事项、来源覆盖、变更点、假设与代码接地（`req_inspect`）。
   - **禁止**在用户未显式指定 `@本地文件` 时，自行在当前工作区翻找或猜测某个本地 `.md` 文件当作需求原文。
   - 若用户显式提供了 `@本地文件`，须先与站点 `#raw_prd` 对比版本与差异，并在报告中写明依据哪一份版本；未获授权不得擅自覆盖站点原文。
2. **严禁覆盖或绕过人工决策，AI 硬禁止调用 `reaudit_merge`**：
   - AI 只能调用只读的 `reaudit_preview` 与写入差异草稿批次的 `reaudit_save`。
   - **AI 永不调用 `reaudit_merge`**（服务端亦做硬拦截）；所有 `add / revise / dismiss / review_needed` 候选必须留给人工在 Web 端 **「澄清工作台 → 复审差异」** 勾选合并。
3. **绝不重复追问已撤回（`dismissed`）条目**：
   - 必须读取 `req_inspect(views=["entries"])` 返回的全部 `state == "dismissed"` 条目及其 `dismissed_reason` / `dismissed_evidence`。
   - 除非新版 PRD 原文或经实证的代码变化**实质性推翻了原撤回前提**，否则**严禁**再次提出同一问题或重复新建条目；若确有新依据推翻原撤回前提，必须在 `evidence` 与 `reason` 中显式引用原撤回理由及新变化，给出 `review_needed` 或带明确增量依据的候选。
4. **不可读/未核查来源严禁触发 `dismiss`**：
   - 遇到加密/损坏/缺失的附件、无法拉取的外部链接、未挂载或无法访问的代码仓库时，**绝不能**因为“没读到依据”而对任何既有条目/核实项/变更点推荐 `dismiss`！
   - 正确做法：将其路径或标识登记至 `reaudit_save.unchecked_sources[]`，并按需生成 `target_type="source_coverage"`（`status="unreadable"` 或 `"unchecked"`）候选；对受其影响的已有条目应标 `keep` 或 `review_needed`，绝不标 `dismiss`。
5. **稳定编号与锚点匹配（措辞微调不造新号）**：
   - 对既有条目、待核实事项、变更点、来源覆盖、验收标准块与风险假设，必须通过稳定 `target_id` / `target_code`（如 `C-01`、`V1`、`CP-01`、`ac.1`、`PRD§2.1`）精准匹配原对象。
   - **仅为换说法、润色表达或顺序调整时，严禁生成 `action="add"` 新编号**；若语义不变记 `keep`，若确实需要补充边界或修正表述则对原 `target_id` 记 `revise` 并携带 `expect_rev`。
6. **冻结基线保护**：
   - 当 `reaudit_preview.frozen == true`（需求已进入 `s3_design` 及以后阶段，或 `req_spec` 状态为 `frozen`）时，**禁止**静默覆盖冻结快照或已确认（`confirmed`）的验收标准块；如需修改业务规则，须在报告中醒目提示人工走变更升版流程（`revise` / `change_request`）。

---

## 2. 标准执行流程（`$devhub reaudit <REQ>`）

### 步骤 1：基线探测与现状盘点（只读）

依次调用（可并行只读查询）：
1. `reaudit_preview(req_id)`：
   - 获取当前权威基线 `{ prd_hash, skill_version, code_commit }`、`frozen`、`latest_batch`、`trigger_reasons`（`prd_changed | skill_upgraded | code_drift | no_baseline`）、`recommended_hint`（`建议复审 | 尚未核实 | ""`）、`existing_counts` 与历史 `batches`。
2. `artifact_read(req_id, kind="req_spec")`（随后按 `artifact_id` 读取全部 blocks，重点含 `#raw_prd`、`rules.*`、`ac.*`）：
   - 获取站点权威 PRD 原文与当前基线块。若站点既无 `#raw_prd` 也无规格块且用户未提供 `@文件`，立即停止并提示用户先在 Web 端补充原文或通过 `req_create` / `block_apply` 录入原文。
3. `req_inspect(req_id, views=["overview", "entries", "change_points", "assumptions", "verifications", "source_coverage", "drift"])`：
   - 一次性拉取全量既有资产，重点核对：
     - `entries[]`（含 `state == "dismissed"` 及 `dismissed_reason`、`rev`、`current_hash`、`awaiting_reply`、`applied`）；
     - `verifications[]`（待核实事项 `V1..Vn` 状态与结论）；
     - `source_coverage[]`（已登记覆盖的章节/表格/附件及 `unreadable`/`unchecked` 项）；
     - `change_points[]`、`assumptions[]` 与 `drift[]`（仅关注已接地文件的 `file`/`symbol` 漂移）。
4. 若 `drift` 或 `code_commit` 涉及已绑定源码且可只读核查，使用 `code_read` 或本地真实源码（记录精确 commit 与路径行号）核实变化，**只读复审阶段不伪造代码事实，不盲改 `dh_code_fact`**。

### 步骤 2：独立查漏与澄清准入筛选（严格执行 `audit.md` 步骤 3A）

对照权威 PRD 原文、已确认结论、真实代码证据与既有资产，**先独立检查，再与既有条目逐一对齐**：
1. 严格套用 [审阅手册步骤 3A「澄清准入」](./audit.md) 的 6 种处理分流（`已明确` / `可推导` / `内部验证` / `合并` / `收窄` / `保留`）与 3 条件同时成立门槛，以及资金/权限/合规/不可逆操作的反向检查。
2. 遵循 [审阅手册步骤 4–5](./audit.md) 的质量标准：
   - 新增或修订的 `entry` 仍须满足「一条一决策」、标题 ≤24 字、2–6 字中文业务模块 `group_key`、三段式直白业务语言（建议/现状/影响/待确认，无研发黑话、真实 `\n` 换行、源码坐标放末尾括注）。
3. 核对已撤回条目（`state == "dismissed"`）：
   - 逐条对照 `dismissed_reason`；若撤回理由在当前 PRD 与代码下仍然成立，保持忽略（或无需重复建单），**绝不重新开单**。
4. 核对不可读/未核查来源：
   - 将所有无法访问或未验证的附件/外部规范/未挂载仓库记入 `unchecked_sources[]`，并确保没有任何条目仅因该来源未读而被建议 `dismiss`。

### 步骤 3：互斥 5 动作 × 6 类成果分类对齐

对每一项既有资产（以及独立发现的新增缺口），必须归入 **且仅归入 1 个**互斥动作（`keep | revise | dismiss | review_needed | add`）：

| `action` | 适用条件 | 必填关注点 |
|---|---|---|
| `keep` | 既有资产依然有效、准确、无需改动（包括仅措辞可换但语义一致的条目） | 填 `target_id` / `target_code`；保留记录，便于统计覆盖率与审计留痕 |
| `revise` | 原对象仍成立，但因 PRD/代码变化或规则升级需补充边界、修正表述或更新状态 | 填 `target_id` / `target_code` + **`expect_rev`**（对 `entry`/`acceptance` 必填当前 `rev`）+ 完整 `after_payload` + `reason` + `evidence` |
| `dismiss` | 经一手原文/代码/已确认结论**确凿证实**该项已不再需要（如 PRD 已明确定义、功能已删减、核实项不再适用） | 填 `target_id` / `target_code` + `expect_rev` + **明确 `reason` 与 `evidence`**；**严禁因来源不可读推荐 `dismiss`** |
| `review_needed` | 既有已澄清条目/已核实事项/已确认 AC 与新原文或代码存在冲突、前提动摇或需人工复核（**不覆盖原结论**） | 填 `target_id` / `target_code` + `reason` + `evidence` + `impact_summary`；合并时仅追加复核提示评论或标 `stale` |
| `add` | 经步骤 3A 筛选后确认漏掉、且**无任何既有编号或已撤回条目覆盖**的真正增量项 | `target_id` 留空；提供完整 `after_payload`、`evidence`、`reason`、`owner_role`、`due_stage` |

#### 6 类 `target_type` 与 `after_payload` 字段约定

| `target_type` | 对应 DevHub 资产 | `after_payload` 核心字段 |
|---|---|---|
| `entry` | 业务澄清条目（`dh_entry`） | `{ code?, group_key, severity, kind, title, body_md, sort_order? }`；`dismiss` 时可附 `{ conclusion?, evidence? }` |
| `verification` | 待核实事项（`dh_verification_item`） | `{ code?, cp_id?, fact_needed, required_material?, owner_role, due_stage, impact?, status?, result?, evidence? }` |
| `source_coverage` | 来源覆盖登记（`dh_source_coverage`） | `{ source_key, source_kind, status, cp_refs?, note? }` |
| `change_point` | 差距表变更点（`dh_change_point`） | `{ code?, entry_id?, type, req_text, current?, target?, symbol_refs?, gap?, affects?, cost_if_wrong? }` |
| `acceptance` | 验收标准块（`req_spec` 的 `ac.*` 块） | `{ anchor, content_md }`（如 `anchor: "ac.3"`；已 `confirmed` 块受保护不可静默覆盖） |
| `assumption` | 风险假设（`dh_assumption`） | `{ decision, source_refs?, trigger_cond, cost_if_wrong, affects?, origin?, status? }` |

> **关键提示**：
> - `before_snapshot` 若省略，服务端会自动从数据库回填原记录快照；若已有精确快照也可显式传入。
> - `expect_rev`：对 `entry` 和 `acceptance` 的 `revise` / `dismiss` 候选，务必填入从 `req_inspect` / `artifact_read` 读到的当前 `rev`，以便人工合并时触发并发乐观锁保护。

### 步骤 4：带幂等键保存差异批次（`reaudit_save`）

调用 `reaudit_save` 持久化复审批次与候选清单：
- **构造确定性 `idempotency_key`**：推荐格式 `reaudit:<REQ-KEY>:<prd_hash前12位>:<skill_version>:<YYYYMMDD>`（如 `reaudit:REQ-002:a1b2c3d4e5f6:2026.12-v3:20261229`），避免重试或超时重放导致重复建批次。
- **透传基线信息**：传入 `prd_hash`、`skill_version`（`"2026.12-v3"`）、`code_commit`、`trigger_reasons`（与 `reaudit_preview` 一致）、`unchecked_sources` 与完整 `candidates[]`。
- **检查返回**：核实 `batch.id`、`summary` 与 `candidates` 数量（若是重放，`idempotent_replay: true` 表示已安全命中既有批次）。

### 步骤 5：输出交接报告并指引人工 Web 端合并

**绝对禁止在此时调用 `reaudit_merge`**。向用户输出简洁清晰的复审交接报告，必须包含：
1. **复审基线与触发原因**：需求编号、版本、`prd_hash`（前 12 位）、`skill_version`、`code_commit`、`trigger_reasons`、批次 ID（`batch.id`）及是否冻结提示（`frozen`）。
2. **互斥分类统计**：按 `新增 (add)` / `修订 (revise)` / `撤回 (dismiss)` / `需复核 (review_needed)` / `保留 (keep)` 汇总，并按 6 类 `target_type` 列出关键变更摘要。
3. **未核查来源警告**：若有 `unchecked_sources`，逐项列出并说明为何未做撤回建议。
4. **已撤回保护声明**：说明已读取并避开 N 条历史 `dismissed` 条目，未重复提问。
5. **下一步指引（给人工）**：
   > 「复审差异已保存至批次 `<batch.id>`（AI 未执行合并）。请产品/负责人在 DevHub Web 端打开该需求 → **「澄清工作台 → 复审差异」**，逐项查看三栏对比（原有记录 / 依据与差异 / 处理结果），勾选确认后点击 **「合并选中项」** 完成落盘。」
