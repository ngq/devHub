# 借鉴清单 · spec-clarify

> 来源：`github.com/aawai/spec-clarify`（同事的实现，v0.5.0）
> 定位：**设计参考，不是集成对象。** 不引入其代码、不改造其仓库、不复用其存储层。
> 本文只记录"它验证过哪些机制，我们怎么落地，以及我们为什么改"。

---

## 0. 为什么是借鉴而非集成

同事的工具解决的是：**一个项目 = 一份审核文档集 → 逐条给出澄清结论**。

DevHub 要解决的是：**多个需求 × 五个角色 × 七道流水线**。

两者容器边界不同，所以**集成 = 把一个窄容器塞进宽容器**，必然要在对方模型上打补丁：
它的顶层实体是"审核条目"（A1/L2 这类编号），没有"需求"这一层；
它的角色是 admin/product/engineer 三种权限，不是流水线工位；
它的"落地"终点是回填文档，没有契约层和交接快照。

**结论**：借鉴它的**不变量设计范式**（下面三个），自研平台层。

---

## 1. 范式一 · 状态由内容派生，不落库为可改写字段

### 它的做法

```typescript
// src/clarification.ts
export function itemState(item, activity): ItemState {
  const clarification = activity?.latestClarification;
  const status = !clarification
    ? "open"
    : clarification.itemDigest === item.digest
      ? "clarified"
      : "stale";
  ...
}
```

条目内容算出一个 `digest`（sha256 前 16 位，空白与表格对齐不计入）。
澄清记录里存下"我当时看到的 digest"。判定时比当前 digest：

- 相同 → `clarified`
- 不同 → `stale`（需复核）
- 无澄清 → `open`

**状态是纯函数算出来的，库里没有 status 字段。**

### 为什么值得借鉴

我们原设计里 `block.origin ∈ {ai, human, confirmed}` 承担了两件事：
授权语义（谁能改）+ 状态语义（这条定了没）。**混在一起必然出现漂移** ——
origin 是可写字段，谁都能改；而"内容变没变"是客观事实，不该由人维护。

拆开：
- `origin` 只管**授权**（谁能改这个块）
- `content_hash` 管**陈旧判定**（结论是否还成立）

### 我们的落地

```sql
-- block 新增列
content_hash TEXT NOT NULL DEFAULT ''   -- 归一化内容哈希
```

```sql
-- 派生视图（已验证）
CREATE VIEW v_entry_state AS ...
  CASE
    WHEN lr.id IS NULL THEN 'open'
    WHEN lr.action = 'reopened' THEN 'reopened'
    WHEN lr.base_hash <> COALESCE(b.content_hash,'') THEN 'stale'
    ELSE 'clarified'
  END
```

**实测结果**（见验证脚本）：

| 场景 | 派生状态 |
|---|---|
| 尚无结论 | `open` |
| 有结论且原文未变 | `clarified` |
| 原文改了 | `stale`（自动降级，无需人工标记） |
| 显式撤回 | `reopened` |

**关键收益**：原文一改，几十条结论自动降级为"需复核"。
没有这个机制的话，改一行原文要人工翻几百条结论去核对 —— 这是真实项目里最耗时的事。

---

## 2. 范式二 · 不变量下沉到 DB 层

### 它的做法

```sql
CREATE TRIGGER IF NOT EXISTS entries_no_update BEFORE UPDATE ON entries
  BEGIN SELECT RAISE(ABORT, 'entries are append-only'); END;
CREATE TRIGGER IF NOT EXISTS entries_no_delete BEFORE DELETE ON entries
  BEGIN SELECT RAISE(ABORT, 'entries are append-only'); END;
```

审计表物理不可改。绕过应用层直接写 SQLite 也改不动。

### 为什么值得借鉴

我们原设计的 `event` / `audit_log` / `resolution` / `gate_run` 都是普通表 ——
"只追加"只是文档里的一句话，**任何有写权限的代码都能 UPDATE**。
在多人协同 + AI 参与的场景下，"审计记录会不会被改"是个必须硬保证的问题。

### 我们的落地

10 个触发器，覆盖 5 张表：

| 表 | 为什么必须只追加 |
|---|---|
| `event` | 活动流是通知与追溯的来源，改了就等于没记录 |
| `audit_log` | 审计日志，改了就没有审计了 |
| `resolution` | 澄清结论是签字，改了等于撕毁签字 |
| `gate_run` | 门禁执行记录，改了就无法追溯谁放行的 |
| `context_pack` | 交接快照必须是不可变的历史事实 |

**追加而非覆盖的语义**：状态变更 = 追加新记录，不是 UPDATE 旧记录。
`resolution` 加了 `supersedes` 列表达修订链，`action ∈ {resolved, reopened}` 表达状态演进。

**实测**：UPDATE / DELETE 均被拒绝，错误信息直接写进 ABORT 文本。

---

## 3. 范式三 · 并发保护用"基线令牌"

### 它的做法

```typescript
// 提交澄清必须声明"我基于哪一版"
if (row && Number(row.id) !== entry.baseClarificationId) {
  await tx.rollback();
  return { ok: false, latest: toEntry(row) };   // 返回最新版
}
```

三条校验，任一不匹配就整笔事务回滚：
1. `baseClarificationId` ≠ 当前最新澄清 id → `stale_clarification`
2. `itemDigest` ≠ 当前条目 digest → `stale_item`
3. 落地回执的 `clarificationId` 不匹配 → 拒绝

关键：**拒绝时返回最新版，且前端保留草稿，不丢用户输入。**

### 为什么值得借鉴

我们的 `block.rev` 是字段级乐观锁，但只有"rev 不匹配就拒绝"这一个信号 ——
**冲突时用户不知道发生了什么**。它的错误分类做得更好：

| 错误 | 含义 | 用户该怎么响应 |
|---|---|---|
| `stale_clarification` | 期间有人提交了更新的结论 | 看最新版，基于新版本重答 |
| `stale_item` | 条目原文本身变了 | 结论作废，需要重新澄清 |

两者要分开 —— 前者是"有人抢先答了"，后者是"题目变了"。合并成一个 409 就无法给出正确指引。

### 我们的落地

```sql
-- resolution 新增列
base_rev  INTEGER,   -- 提交时 entry.rev
base_hash TEXT,      -- 提交时 block.content_hash
```

配合已有的 `block.rev`，形成两级基线令牌：
- 块级 `rev` → 细粒度到字段的乐观锁
- 结论级 `base_rev` + `base_hash` → 澄清结论的乐观锁

MCP 工具的 `resolve` 入参必须携带这两个值，冲突时返回
`{reason, latest_entry, latest_block}`，前端保留草稿。

---

## 4. 明确不借鉴的部分

| 它有什么 | 为什么不借鉴 |
|---|---|
| 单项目 = 单审核文档集 | 我们要多需求独立（用户硬约束），容器边界不同 |
| 三角色（admin/product/engineer） | 它是**权限角色**，我们是**流水线工位**，需要一人多角与工位归属 |
| 编号体系（A1/L2 全局唯一不复用） | 我们用 entry.code 按需求内编号，跨需求唯一无意义 |
| CLI + 站点双形态 | 它的场景是单人逐条批处理；我们是多角色在场协同 |
| `spec-clarify.config.json` 项目配置 | 我们的配置在 workspace 表，且需要运行时可改 |
| 1000+ 行单文件 Web 实现 | 我们的 Web 端是三栏 + 多需求视图，规模与结构都不同 |
| 源文档行号锚定（`:132-157`） | 它把行号当定位主键；我们用 anchor + content_hash，行号仅作辅助引用 |

---

## 5. 借鉴带来的三处 schema 变更汇总

| 变更 | 位置 | 目的 |
|---|---|---|
| `block.content_hash` | 新增列 + 索引 | 陈旧判定的基准 |
| `resolution.base_rev` / `base_hash` / `supersedes` / `action` | 新增列 + 索引 | 基线令牌 + 追加式修订 |
| 10 个 append-only 触发器 | 5 张表 | DB 层强制不变量 |
| `v_entry_state` / `v_stale_block` | 新增视图 | 状态派生，不落库 |

**验证状态**：schema 可执行（29 表 / 7 视图 / 10 触发器）；
派生状态机四态转换实测通过；append-only 拒绝实测通过。

---

## 6. 还有两处它的做法值得后续跟进

这两处本轮未落 schema，但设计已认可：

**a) 部分失败不返回工具级错误**

它的 `resolve_items` 批量操作遇到单条冲突时，**返回正常 JSON**（`failed > 0`，
逐项 `results[].ok === false`），而不是 `isError: true`。
文档里专门强调"必须逐项检查 `results[].ok`"。

这条对 MCP 工具设计很重要：**批量操作的错误要逐项可辨，不能压成一个布尔**。
我们的 `req_resolve` / `req_freeze` 批量接口应遵循同样约定。

**b) 落地回执的时序约束**

它的 `apply.md` 明确要求：**先完成文档/代码改动并自检通过，最后才标记已落地**。
并且"若结论仍含糊，禁止猜着改"——保持 `applied=false`，转成追问。

这条对应我们的 `handoff` 表：`accepted` 状态必须在下游确认产物已存在之后才写入，
不能先标记后落地。这避免了"账面完成、实际没做"的静默失败。

---

## 7. 出处

- 仓库：`github.com/aawai/spec-clarify`，v0.5.0（commit `3e6790a`）
- 关键文件：
  - `src/clarification.ts` — `itemState()` 派生状态
  - `src/store/database.ts` — append-only 触发器
  - `src/store/entries.ts` — 基线令牌并发保护
  - `src/review/model.ts` — `digestOf()` 内容哈希
  - `skills/spec-clarify/references/apply.md` — 落地回执时序
