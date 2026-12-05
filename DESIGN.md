# DevHub · 多角色研发协同平台 · 设计规格

> 版本 v0.4 · 2026-12-05 · 状态：待评审
>
> **v0.4 变更**：新增 §5.4「Git 只读探测层」—— 把"符号真实存在""代码库未漂移"
> 从人工核对变成机器判据。新增 `repo` / `code_drift` 两表与四个漂移视图。
> 同时确立**跨文档引用约定**（见下方提示）：SOLUTION.md 与本文档的章节编号
> 是**两套独立编号空间**，同名编号语义不同，必须写全来源。
>
> **v0.3 变更**：从同事的 `spec-clarify` 借鉴三个**不变量设计范式**（不集成其代码）：
> ① 陈旧状态由内容哈希派生而非落库 ② 只追加不变量下沉到 SQLite 触发器
> ③ 并发保护改用两级基线令牌，冲突分类可区分。详见 `docs/borrow-from-spec-clarify.md`。
>
> **v0.2 变更**：v0.1 只设计了「需求澄清」这一个环节。v0.2 把它重新定位为
> 研发流水线上的第一道工序，整体扩展为覆盖产品 / 开发 / 前端 / 测试 / AI
> 五种角色协同的平台。澄清的成果不再是终点，而是一个可被下游消费的**基线产物**。

---

## ⚠️ 跨文档引用约定

**`SOLUTION.md` 与本文档的章节编号是两套独立编号空间，同名编号语义不同。**

| 编号 | SOLUTION.md | DESIGN.md（本文档） |
|---|---|---|
| §7.1 | 基于代码库接地 | 在场感 |
| §9 | 实施路线 | Web 端形态 |
| §10 | 界面形态 | MCP 工具面 |
| §12 | 明确不做 | 实施顺序 |

**因此**：跨文档引用一律写全来源 ——
`SOLUTION.md §7.1`（方案侧）或 `DESIGN.md §5.4`（设计侧）；
本文档内部引用写 `本章 §5.4`。
**不写裸的 `§X.Y`** —— 读者无从判断指的是哪一份。

---

## 0. 设计参考来源

本设计借鉴了几个开源项目的**已被验证的机制**，但不集成它们的代码。
每个借鉴点都标注了出处与"为什么改"：

| 来源 | 借鉴了什么 | 我们改了什么 | 详见 |
|---|---|---|---|
| `aawai/spec-clarify`（同事） | 派生状态 / append-only 触发器 / 基线令牌 | 加了需求层与流水线层；origin 与 hash 职责分离 | `docs/borrow-from-spec-clarify.md` |
| `mattpocock/skills` | frontier 依赖调度、"事实归 AI 决策归人" | 同步访谈改异步（一次性全发 + 依赖标注） | `skills/devhub/references/elicitation.md` |
| `ttmouse/skills` | 6 槽位定义卡、最少追问约束 | 槽位换成四层契约 + 代码库接地 | `skills/devhub/references/contracts.md` |
| `yuqiangdede/My-Prompts` | 四状态追踪、追问优先级 | 从上下文文字变成数据库字段 | `skills/devhub/references/elicitation.md` |
| `bmad-code-org/BMAD-METHOD` | 提问方法库（methods.csv） | 按文档类型动态加载 | `skills/devhub/references/elicitation.md` |

**统一原则**：借鉴**机制**，不借鉴**功能边界**。凡是与我们场景绑定的东西
（容器模型、角色划分、交互形态）一律自研。

---

## 1. 产品定义

### 1.1 一句话

> **DevHub 是研发团队的共享工作台：需求澄清是源头，各角色在同一份可追溯的
> 产物链上接力，每一步交接都有门禁，每一次改动都有出处。**

### 1.2 为什么要做成平台而不是工具集

| 角色 | 单独工具的问题 | 平台的解法 |
|---|---|---|
| 产品 | 需求写完就失联，不知道开发理解成什么样 | 产出的基线是下游唯一输入，改动自动通知下游 |
| 开发 | 从需求到代码之间靠人肉传话，理解偏差不可见 | 交接物是**契约 + 上下文包**，带机器可检的门禁 |
| 前端 | 等后端接口，往往等到联调才发现对不上 | 前端消费接口契约，后端改契约 → 前端立刻看到"你依据的契约已变" |
| 测试 | 用例靠人写，和验收标准对不上 | 每条 AC 自动派生出测试槽位，漏了会被门禁拦住 |
| AI | 只能一次性对话，做完就失忆，责任不清 | AI 是**团队里的一个角色**，有身份、有产出物、产出物必须被人 review |

**核心判断**：多角色协同的难点不是"多个界面"，是**交接处的信息损耗**。
一个角色认为已经明确的东西，另一个角色理解成另一个意思 —— 这个损耗在
纯口头/纯 IM 协作里是系统性存在的，而且无法事后追责。

平台的唯一使命：**让交接处的信息损耗变成机器可检的**。

### 1.3 三个正交维度

这是整个架构的骨架，也是澄清所有歧义的钥匙。

```
┌──────────────────────────────────────────────────────────────┐
│ 维度一：需求独立（横向）                                       │
│   REQ-A / REQ-B / REQ-C 三条流水线完全隔离，零依赖边             │
│   依据：每个需求的澄清独立（用户约束）                            │
├──────────────────────────────────────────────────────────────┤
│ 维度二：阶段串联（纵向）                                        │
│   澄清 → 基线 → 设计 → 实现 → 测试 → 验收                     │
│   依据：角色分工天然需要交接                                    │
├──────────────────────────────────────────────────────────────┤
│ 维度三：角色分工（纵深）                                        │
│   产品 / 开发 / 前端 / 测试 / AI 各有产出物与权限                │
│   依据：专业分工                                              │
└──────────────────────────────────────────────────────────────┘
```

**关键澄清**：需求独立（横向）与角色交接（纵向）**不矛盾**，
因为它们作用在不同轴上。约束是：

> **依赖边只能存在于同一个需求内部。需求之间零依赖边。**

这条约束被完整落进 schema：所有 `artifact_dependency` 的两端必须在同一个 `req_id` 下。

---

## 2. 核心模型：Artifact + Block

### 2.1 关键决策：一份实现，所有角色复用

不建六个实体（需求文档、接口契约、UI 稿、代码、用例、评审记录），
而是抽象出**两个通用结构**：

```
artifact  = 一件可版本化、可评审、可交接的产物
  kind    = req_spec | api_contract | data_contract | ui_spec | impl_plan
          | be_impl | fe_impl | test_case | test_report | acceptance
  stage   = 它属于流水线哪一站
  owner   = 主责角色
  upstream= 它依赖哪些上游产物的哪个版本

block    = artifact 内最小的可寻址、可编辑、可评审单元
  anchor  = 稳定标识（如 api_contract.ac[2].text）
  content = Markdown 正文
  origin  = ai | human | confirmed
  rev     = 字段级乐观锁
```

**为什么这个抽象是关键**：

版本、diff、评审、评论、审计、权限、订阅通知 —— 这些逻辑**只写一次**，
六个 artifact kind 全部复用。如果不抽象，就会变成六个半成品功能，
每个都缺 diff、缺评审、缺审计，最后谁都不好用。

`block` 模型是从需求文档设计中提炼出来的，它天然适合所有产物：
一段接口定义、一条 AC、一个测试步骤，都是"有锚点、有内容、有来源、有版本"的块。

### 2.2 Origin 三态在全平台复用

v0.1 里 origin 是需求文档的机制，v0.2 里它是**全平台的信任机制**：

| origin | 含义 | 谁可以改 | 下游能消费吗 |
|---|---|---|---|
| `ai` | AI 生成或 AI 起草 | AI、人 | ❌ 需人确认 |
| `human` | 人写/人改，但未正式确认 | 人 | ❌ 需人确认 |
| `confirmed` | 角色主责人已确认 | 只能由同角色或更高权限改 | ✅ |

**「下游能消费吗」这一列是新增的关键语义**：
门禁检查的是"这个 artifact 的所有 block 是否都是 confirmed"，
而不是"这个字段是否非空"。

这直接解决了 AI 角色的问题：**AI 的产出默认不可信，必须经人 review 才能往下流。**

### 2.3 陈旧状态由内容派生，不落库

> 本节机制借鉴自同事的 `spec-clarify`（详见 `docs/borrow-from-spec-clarify.md`）。

`origin` 只回答"**谁能改**"，不回答"**这条结论还成不成立**"。后者由内容哈希派生。

```
block.content_hash      当前块的归一化内容哈希（空白/表格对齐不计入）
resolution.base_hash    结论写下时看到的哈希
```

派生规则（`v_entry_state` 视图，**库里没有 status 字段**）：

| 条件 | 派生状态 |
|---|---|
| 无结论 | `open` |
| `base_hash == block.content_hash` | `clarified` |
| `base_hash != block.content_hash` | `stale`（自动降级为需复核） |
| 追加了 `action='reopened'` 的行 | `reopened` |

**为什么必须派生而不是存字段**：

`origin` / `status` 这类字段一旦可写就会漂移 —— 原文改了一行，
几十条结论还标着 `clarified`，没人会去核对。而"内容变没变"是客观事实，
应该由系统算出来。

**这个机制解决的是真实项目里最耗时的事**：改一行原文，
要人工翻几百条结论去核对哪些失效。派生之后自动全部降级为 `stale`，
产品打开就看到"这 23 条需要复核"。

**注意分工**：`origin` 是**授权语义**（谁能改），`content_hash` 是**事实语义**（变没变）。
两者不互相替代。

---

## 3. 角色模型

### 3.1 五个角色

| 角色 | 代码 | 主责工位 | 产出物 |
|---|---|---|---|
| 产品 | `product` | 澄清 / 基线 / 验收 | req_spec, acceptance |
| 开发（后端） | `dev` | 技术设计（接口+数据） / 实施计划 / 服务端实现 | api_contract, data_contract, impl_plan, be_impl |
| 前端 | `frontend` | UI 设计 / 前端实现 | ui_spec, fe_impl |
| 测试 | `qa` | 测试设计 / 执行 | test_case, test_report |
| AI | `ai` | 全环节辅助 | 无独立 kind，只填充他人 artifact 的 block |

### 3.2 AI 是角色，不是按钮

这是 v0.2 的核心增量。AI 必须和人类一样：

- **有身份**：`actor.kind = 'ai'`，`actor_id = 'ai:<agent_id>'`
- **有产出归属**：AI 写的 block 一律 `origin = 'ai'`，写进 `audit_log`
- **有工作量**：AI 有自己的工位队列（哪些 artifact 的 block 待填）
- **有责任边界**：AI 的产出必须被人 review 才变成 `confirmed`
- **有可度量**：可统计"哪个环节 AI 填充比例最高"「AI 产出被驳回率」

### 3.3 权限矩阵

不是"谁能写这个字段"，而是"谁能对什么 kind 的 artifact 做什么动作"：

| 角色 | 写自己的产物 | 写他人产物 | 评审 | 推进阶段 | 冻结基线 |
|---|---|---|---|---|---|
| 产品 | ✅ | ❌ | 需求/验收 | ✅ | ✅ |
| 开发 | ✅ | ❌ | 接口契约 | ✅ | ❌ |
| 前端 | ✅ | ❌ | UI 稿 | ✅ | ❌ |
| 测试 | ✅ | ❌ | 用例 | ✅ | ❌ |
| AI | ✅（受 gate 限制） | ❌ | ❌ | ❌ | ❌ |
| 管理员 | ✅ | ✅ | ✅ | ✅ | ✅ |

**关键**：AI 只能写「当前阶段分配给它」的 block，不能自由改动。
由 `work_item` 分配，而不是靠它自觉。

---

## 4. 流水线与门禁

### 4.1 八个阶段

```
s1_clarify  澄清          产品主责 · AI 辅助分析      → req_spec
s2_freeze   冻结基线      产品主责                    → baseline (req_spec frozen)
s3_design   技术设计      开发(接口+数据) 前端(UI) 并行 → api_contract, data_contract, ui_spec
s4_plan     实施计划      开发主责 · AI 起草          → impl_plan（任务分解 + 验证方式）
s5_impl_be  服务端实现    开发 + AI 并行              → be_impl
s6_impl_fe  前端实现      前端 + AI 并行              → fe_impl
s7_test     测试          测试主责 · AI 可起草用例     → test_case, test_report
s8_accept   验收          产品主责                    → acceptance
```

s3 之后 s4/s5 并行 —— 这是"多角色"的第一个真实考验：
前端和后端同时基于同一份基线开工，两边的契约必须先对齐。

### 4.2 门禁是状态转移的唯一入口

**没有人能手动把状态改成"已澄清""已冻结""已完成"。**
门禁是算出来的，状态由门禁结果驱动。

每个阶段的门禁由一组可机器检查的判据组成，`gate_check(req_id, stage)` 返回：

```json
{
  "passed": false,
  "missing": [
    { "type": "unanswered_blocking", "target": "q_03", "desc": "3 个阻塞问题未答" },
    { "type": "residual_decision",  "target": "d_017", "desc": "可观察决策仍未决" },
    { "type": "not_confirmed",      "target": "api_contract.ac[2]", "desc": "该块仍是 ai 来源，未被评审确认" },
    { "type": "stale_upstream",     "target": "fe_impl", "desc": "依赖的 api_contract v1.2 已变更，当前基于 v1.1" }
  ]
}
```

**返回 missing 清单而不是布尔**，AI 和人都知道下一步干什么。

### 4.3 各阶段判据

| 阶段 | 判据 |
|---|---|
| `s1_clarify` | 接地清单就位 + 问题数 ≤ 8 + 每题有 options/affects/recommended + 假设清单有 trigger/cost |
| `s2_freeze` | 残余量 = 0 + 每条 AC 有可执行断言 + 领域规则层全部 confirmed + 文档自包含（跨需求引用 = 0）+ 接地未漂移 + **接地已探测** + 符号真实存在 |
| `s3_design` | 每条 AC 有对应接口/数据/UI 承载 + 无未定义引用 + 契约符号在代码库真实存在 |
| `s4_plan` | 差距表每条非 reuse 变更点至少被一个任务覆盖 + 任务依赖无环 + 每任务有可执行验证命令 + 有代码坐标 + 有 AC 引用 + 均为垂直切片 |
| `s5/s6_impl` | 依赖的上游契约全部 confirmed + 无陈旧引用 + 每条 AC 对应至少一个测试槽位已填 |
| `s7_test` | 每条 AC 被至少一条用例覆盖 + 用例全部 confirmed + 执行报告无 blocker 级失败 |
| `s8_accept` | 无未决变更请求 + 陈旧引用为 0 + 产品已签署 + 发布单已生成 |

---

## 4.5 实施文档：s4_plan 的产物设计

### 4.5.1 为什么需要它

s2 冻结基线说"要什么"，s3 契约说"长什么样"，
两者都不是"怎么一步步做出来"。AI 拿到这两样仍然得自己做几十个实现期决策 ——
**决策残余量在实现期重新出现**，正是本设计要消灭的东西。

```
实施文档 = 澄清基线（要什么）
         + 技术契约（长什么样）
         + 代码库接地（改哪里）        ← 缺这个，AI 得自己找文件
         + 任务分解（什么顺序做）      ← 缺这个，AI 得自己排依赖
         + 验证方式（怎么算做完）      ← 缺这个，验收就是许愿
```

### 4.5.2 任务的双重存储

任务的**正文**存 `block`（Markdown，给人读，anchor = `task[3]`）；
任务的**依赖与验证命令**存 `impl_task`（结构化列，机器检查）。

分工的理由：依赖关系要跑拓扑排序、验证命令要检查可执行性，
Markdown 承载不了这两件事。

```sql
impl_task(
    seq, title, slice_type,        -- vertical | horizontal
    ac_refs, cp_refs, symbol_refs, -- 验收标准 / 变更点 / 代码坐标
    depends_on,                    -- 依赖的任务 id（拓扑序）
    verify_cmd,                    -- 可执行命令（非自然语言）
    freedom,                       -- free | constrained
    forbidden_paths                -- 禁改路径
)
```

### 4.5.3 tracer bullet 原则

任务必须是**端到端可跑通的垂直切片**，不是横向分层
（先数据层、再服务层、最后前端）—— 横向分层的每片单独跑不起来，
等于没法验证。

### 4.5.4 三条机器可检判据

| 判据 | 视图 | 为什么关键 |
|---|---|---|
| 覆盖率 | `v_impl_cp_uncovered` | 漏一条变更点 = 需求少做一块，且**没人会发现** |
| 拓扑序 | `v_impl_task_deps` | 有环说明分解错了，执行必然卡住 |
| 验证完备性 | `v_impl_task_verifiability` | 缺 verify_cmd = "做完怎么算"没答案 |

`reuse` 类型的变更点已被接地阶段归零，**不参与覆盖检查** ——
把它们算进分母会逼 AI 去"实现"一个已经存在的东西。

### 4.5.5 AI 执行纪律

**一次只做一个切片。** 一次性写完整个需求有三个失败机制：
上下文稀释（前面的约束被摊薄）、失败不可定位、中途偏航无法察觉
（AI 遇到困难倾向加特判绕过，而绕过的代码功能上"能跑"，review 极难发现）。

铁律：**切片失败就停下触发 `change_request`，不要自己绕过去。**
这能把偏航从静默变成显式。

---

## 5. 交接 = 上下文包

### 5.1 问题

"开发接了一个需求，他手上到底有什么？" —— 如果答案是"一个链接"，
那所有信息损耗都发生在点开链接之后。链接会变、会被改、会被覆盖。

### 5.2 解法：不可变上下文包

每个阶段交接时，工具**物化**一份上下文包：

```
context_pack
  req_id          = REQ-A
  stage           = s3_design
  consumed_artifact_ids = [req_spec@v1.0(frozen), api_contract@v1.0]
  payload = {
    "req_spec":     { "blocks": [...], "ac_list": [...], "assumptions": [...] },
    "grounding":    { "commit": "a1b2c3d", "symbols": [...] },
    "terms":        { "有效订单": "Order.Status IN (paid, completed)" },
    "api_contract": { "blocks": [...] },
    "open_slots":   [ { "ac": "ac[3]", "needs": "api_contract 承载" } ]
  }
  content_hash = sha256(canonical_json(payload))
```

**它是快照，不可变，带内容哈希。**

这带来三个好处：

1. **AI one-shot 的输入就是它** —— 不需要读整个仓库猜上下文
2. **可对比** —— 上游变了，上下文包哈希变了吗？变了就说明你的依据变了
3. **可审计** —— 三个月后能回答"当时开发是依据哪份基线写的"

### 5.3 陈旧引用检测（多人协作的真正杀手）

这是我认为整个平台**最重要的一个机制**，也是从 v0.1 的 drift check 泛化而来。

问题场景：

```
t0  开发产出 api_contract v1.0，前端基于它开工
t1  开发发现设计有误，改了 api_contract → v1.2
t2  前端还在按 v1.0 写，代码 review 时才发现接口对不上
```

纯靠人盯是盯不住的。必须机器检测。

**机制**：`artifact_dependency` 表记录下游产物依赖上游的**哪个版本 + 哪个哈希**。

```sql
CREATE TABLE artifact_dependency (
  from_artifact_id TEXT NOT NULL,
  to_artifact_id   TEXT NOT NULL,
  to_version       TEXT NOT NULL,
  to_hash          TEXT NOT NULL,     -- 上游当时的 content_hash
  ...
);
```

**检测**：读下游产物时，比对上游当前 hash 与记录的 `to_hash`：

```
upstream_hash != recorded.to_hash  →  陈旧
```

前端界面上直接标红：`⚠ 你依据的 api_contract 已从 v1.0 变为 v1.2，需重新确认`。

**这个机制同时覆盖三种场景**：

| 场景 | 表现 |
|---|---|
| 上游产物被改 | 下游全部标记陈旧，列出差异 |
| 需求基线被改 | 所有下游产物（含实现、用例）全部陈旧 |
| 代码库漂移 | 接地清单对应的符号变了 → 基线陈旧 |

**一次实现，覆盖全部**。这是把 v0.1 的 grounding drift check 泛化成平台级机制。

---

## 5.4 Git 只读探测层

§5.3 表格里「代码库漂移」这一行，在 v1.3 之前只有描述没有实现 ——
它需要执行 `git diff` 才能判定。§5.4 补上这层。

### 5.4.1 三个只读原语

| 原语 | 命令 | 用途 |
|---|---|---|
| 定位当前版本 | `git rev-parse HEAD` | 得到 HEAD commit，作为漂移判定的"当前端" |
| 读指定版本 | `git show <sha>:<path>` | 接地时读代码；校验符号在指定 commit 真实存在 |
| 比较两个版本 | `git diff --name-only <base>..<head>` | 得到变更文件清单 |

配套两个辅助原语：

| 原语 | 命令 | 用途 |
|---|---|---|
| 校验对象存在 | `git cat-file -t <sha>` | 确认 commit 真实存在（防人填假 sha） |
| 定位符号 | `git grep -n -e <symbol> <sha> -- <path>` | 确认符号在某版本存在且拿到行号 |

**全部是 `git` 的只读子命令**。没有一条会修改仓库状态。

### 5.4.2 命令白名单与安全边界

只读探测 = 执行外部进程。这是整个系统唯一的进程执行点，
也是最大的攻击面 —— 所以边界必须是硬的。

```go
// service/gitprobe/probe.go

// 白名单：只有这些子命令可以被执行。
// 任何不在表里的命令一律拒绝 —— 不是警告，是拒绝。
var allowedCommands = map[string]bool{
    "rev-parse": true,
    "show":      true,
    "diff":      true,
    "cat-file":  true,
    "grep":      true,
    "ls-tree":   true,
    "log":       true,
}

// 明确禁止的写操作 —— 列出来是为了让 review 时能一眼看到边界。
// 之所以显式列出而不只是"不在白名单里"：
// 白名单是隐式的，新增子命令时容易顺手带进写操作。
var forbiddenCommands = map[string]bool{
    "push": true, "commit": true, "checkout": true, "reset": true,
    "clean": true, "config": true, "fetch": true, "pull": true,
    "clone": true, "merge": true, "rebase": true, "stash": true,
}
```

**六条硬约束**：

| 约束 | 实现 |
|---|---|
| **命令白名单** | 子命令必须命中 `allowedCommands`，且必须不在 `forbiddenCommands` |
| **参数不可注入** | 用 `exec.Command` 的参数数组形式，**绝不**拼 shell 字符串 |
| **路径约束** | 被读文件解析后必须在 `repo.local_path` 之内（`filepath.Abs` + `strings.HasPrefix`） |
| **超时** | 每次执行 `context.WithTimeout`，默认 10s（`diff` 可放宽到 30s） |
| **输出上限** | 读 stdout 时截断（默认 1 MiB）。`git show` 一个大文件会炸 |
| **不碰凭据** | 不读 `.git/config`、不读 token、不设 remote。探测只读工作树与对象库 |

**进程环境**：清空 `GIT_*` 环境变量注入面，显式设置
`GIT_TERMINAL_PROMPT=0`（防止认证提示挂死）、
`GIT_OPTIONAL_LOCKS=0`（探测不该在仓库上留锁）、
`GIT_PAGER=cat` / `core.pager=cat`（防止分页器挂住）。

### 5.4.3 执行位置：本地探测，中心存结果

```
开发机（IDE 侧）
  MCP / CLI ──▶ 跑白名单命令 ──▶ 原始结果
                                   │
                                   ▼ 回传（结构化，不是原始 stdout）
中心服务
  code_drift 表（物化）──▶ v_code_drift ──▶ 门禁 / Web 端
```

中心服务**不持仓库**（v1）。理由与代价见 SOLUTION.md §16.4。

`repo.probe_mode` 预留 `local` / `remote`：
`remote` 模式下中心持有浅克隆镜像（`--depth`），自行执行探测。
**两种模式下中心的表结构完全一样** —— 差别只在谁执行 git 命令。
这个字段的存在让 v2 升级不需要改数据模型。

### 5.4.4 两级漂移判定算法

```
输入：grounding(base_commit, read_files, symbols)、repo.head_commit

step 1  粗粒度（file 级）
        changed = git diff --name-only base..head
        hit     = changed ∩ read_files
        hit 非空 → drift_level 至少为 file

step 2  细粒度（symbol 级）
        对 grounding.symbols 中每个符号 s：
            base_evidence = code_fact(repo, base, s).evidence_hash
            head_evidence = code_fact(repo, head, s).evidence_hash
            head 中找不到 s            → removed
            两者哈希不同                 → changed
            两者哈希相同                 → unchanged
        存在 changed 或 removed → drift_level = symbol

step 3  优先级
        symbol 优先于 file —— 精确判定覆盖保守判定。
        但 step 1 的 hit_files 仍然保留，
        用于解释「为什么这个需求要重新澄清」。
```

**为什么要两级**：diff 动了文件不代表动了接地球定的那个符号。
只报文件级 → 误报大量"其实没影响"的漂移 → 几次之后没人看告警；
只报符号级 → 漏掉"文件被重写但符号没变"的隐性影响。
**file 级保底，symbol 级消噪** —— 告警必须让人愿意看。

**`unprobed` 是一等状态**：没有探测记录 ≠ 未漂移。
`s2_freeze` 门禁因此有两条独立判据：

```
接地未漂移   → v_code_drift.drift_status = 'none'
接地已探测   → 存在 code_drift 记录（drift_status ≠ 'unprobed'）
```

少了第二条，一个刚建的需求能直接通过漂移检查。

### 5.4.5 探测结果的物化

漂移判定要执行外部调用，不能放在每次查视图的路径上。
所以结果物化进 `code_drift` 表，视图只读物化结果：

```sql
CREATE TABLE code_drift (
    id            TEXT PRIMARY KEY,
    grounding_id  TEXT NOT NULL REFERENCES grounding(id) ON DELETE CASCADE,
    req_id        TEXT NOT NULL REFERENCES req(id) ON DELETE CASCADE,
    repo_id       TEXT NOT NULL REFERENCES repo(id) ON DELETE CASCADE,
    base_commit   TEXT NOT NULL,
    head_commit   TEXT NOT NULL,
    drift_level   TEXT NOT NULL,     -- none|file|symbol
    changed_files TEXT NOT NULL DEFAULT '[]',
    hit_files     TEXT NOT NULL DEFAULT '[]',
    hit_symbols   TEXT NOT NULL DEFAULT '[]',
    probed_at     TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (grounding_id, head_commit)
);
```

`UNIQUE (grounding_id, head_commit)` 让同一 HEAD 的重复探测幂等 ——
翻页时不重复写入。

**调用纪律**：`drift_status` 读物化结果（不执行外部调用），
`drift_check` 才触发探测。Web 端翻页用前者，
门禁校验或用户显式点"检查漂移"用后者。
否则每个人打开页面都触发一次 `git diff`。

### 5.4.6 Go 实现骨架

```go
package gitprobe

type Prober struct {
    RepoPath string
    Timeout  time.Duration
    MaxBytes int
}

// Probe 读指定版本的文件内容。路径必须在 RepoPath 之内。
func (p *Prober) ReadFile(ctx context.Context, commit, relPath string) ([]byte, error) {
    if err := p.assertInsideRepo(relPath); err != nil {
        return nil, err
    }
    return p.run(ctx, "show", fmt.Sprintf("%s:%s", commit, relPath))
}

// DiffFiles 返回两个版本之间变更的文件清单。
func (p *Prober) DiffFiles(ctx context.Context, base, head string) ([]string, error) {
    out, err := p.run(ctx, "diff", "--name-only", base+".."+head)
    if err != nil {
        return nil, err
    }
    return splitLines(out), nil
}

// Head 返回当前 HEAD 的 commit sha。
func (p *Prober) Head(ctx context.Context) (string, error) {
    out, err := p.run(ctx, "rev-parse", "HEAD")
    return strings.TrimSpace(out), err
}

// run 是唯一的进程执行点 —— 所有安全约束在这里收口。
func (p *Prober) run(ctx context.Context, args ...string) (string, error) {
    if len(args) == 0 || !allowedCommands[args[0]] || forbiddenCommands[args[0]] {
        return "", ErrCommandNotAllowed   // 拒绝，不是警告
    }
    ctx, cancel := context.WithTimeout(ctx, p.Timeout)
    defer cancel()

    cmd := exec.CommandContext(ctx, "git", args...)
    cmd.Dir = p.RepoPath
    cmd.Env = safeGitEnv()
    cmd.Env = append(cmd.Env, "GIT_PAGER=cat", "GIT_OPTIONAL_LOCKS=0",
                           "GIT_TERMINAL_PROMPT=0")

    // 输出截断 —— git show 大文件会撑爆内存
    var buf limitedBuffer
    buf.limit = p.MaxBytes
    cmd.Stdout = &buf
    cmd.Stderr = io.Discard

    if err := cmd.Run(); err != nil {
        return "", fmt.Errorf("git %s: %w", args[0], err)
    }
    if buf.truncated {
        return "", ErrOutputTooLarge
    }
    return buf.String(), nil
}
```

**注意 `exec.Command` 的参数数组形式** —— 不拼 shell 字符串。
拼字符串的话，`repo_path` 里的空格或引号就是注入点。

### 5.4.7 与三个核心机制的关系

Git 接入不是新增功能，是**给三个已有机制补上事实来源**：

| 机制 | 没有 Git | 有 Git |
|---|---|---|
| 接地（SOLUTION.md §7.1） | AI 声称读了哪些文件 | 平台验证文件与符号在指定 commit 真实存在 |
| 陈旧检测（本章 §5.3） | 上游产物哈希失配（已实现）+ 代码漂移（无实现） | 三条全部机器可判 |
| 实现覆盖（SOLUTION.md §10.4） | 人填 commit sha | commit 真实存在，diff 与 AC 声称一致 |

> **引用约定**：本章的章节号与 SOLUTION.md 不同名。
> 跨文档引用一律写全「SOLUTION.md §X.Y」或「本章 §X.Y」，
> 不写裸的 `§X.Y` —— 两份文档的编号空间是独立的。

接 Git 之前，这三个机制里只有陈旧检测的上游产物那部分是机器可判的。
另外两部分都依赖"人说它是真的" —— 这正是方案要消灭的东西。

---

## 6. 评审模型

多角色 ≠ 多人同时编辑。**评审是独立的动作**，必须是一等对象。

```sql
CREATE TABLE review (
  id            TEXT PRIMARY KEY,
  artifact_id   TEXT NOT NULL,
  reviewer_id   TEXT NOT NULL,      -- actor id
  reviewer_role TEXT NOT NULL,
  verdict       TEXT NOT NULL,      -- approve | request_changes | reject
  summary       TEXT,
  created_at    TEXT NOT NULL
);

CREATE TABLE review_comment (
  id          TEXT PRIMARY KEY,
  review_id   TEXT NOT NULL,
  anchor      TEXT,                 -- 精确到 block
  content     TEXT NOT NULL,
  author_id   TEXT NOT NULL,
  resolved    INTEGER NOT NULL DEFAULT 0,
  ...
);
```

**关键规则**：

1. **评审对象是 artifact，评审粒度是 block** —— 可以只驳回一个块
2. **驳回 = 把该块降级** —— `confirmed → human`，必须重写后才能再评审
3. **AI 不能评审** —— `reviewer_role != 'ai'`
4. **同角色评审需二次确认** —— 开发评审自己的产出只能 approve 不能 reject，
   驳回自己的产出无意义（但可以 request_changes 留痕）

### 6.1 评审与 origin 的联动

```
block.origin = 'ai'
      ↓ AI 提交，等待评审
review.verdict = 'approve'  →  block.origin = 'confirmed'   ✅ 可被下游消费
review.verdict = 'request_changes' → block.origin = 'human'  ⚠️ 需重写
review.verdict = 'reject'   →  退回 draft，artifact 版本回退
```

**这是"AI 产出不直接进下游"的强制点**。没有这一条，AI 的错误会静默地
传播到代码里，然后由测试发现 —— 但那时已经浪费了整个实现阶段。

---

## 7. 并发模型

多角色 = 同一 artifact 上多人同时改。三层并发，三种机制：

| 层级 | 冲突形式 | 机制 | 粒度 |
|---|---|---|---|
| 块级 | 两人改同一个块 | 字段级乐观锁（`rev`） | 单个 block |
| 产物级 | 上游改了，下游还在用 | 陈旧引用检测 | artifact 对 |
| 仓库级 | 两人同时改代码 | Git 本身的 merge | 文件 |

**必须用字段级锁，不能用文档级锁** —— 产品改需求说明的同时开发在写接口说明，
文档级锁会把他们互相锁死。

```go
func (s *Service) ApplyBlocks(ctx context.Context, in ApplyBlocksInput) (ApplyBlocksOut, error) {
    for _, p := range in.Patches {
        b, err := s.store.GetBlock(ctx, in.ArtifactID, p.Anchor)
        if err != nil { return ApplyBlocksOut{}, err }
        // 不变量：已确认块不可被非授权方改写
        if b.Origin == OriginConfirmed && !s.canEditActor(in.ActorID, b) {
            return ApplyBlocksOut{}, ErrConfirmedImmutable
        }
        // 乐观锁：版本不匹配 → 冲突，拒绝静默覆盖
        if b.Rev != p.ExpectRev {
            return ApplyBlocksOut{}, ErrRevConflict
        }
    }
    // 全量校验通过后再落库，避免半写入
    ...
}
```

**冲突提示要具体**：`"该字段已被张伟修改（3 分钟前），你的版本落后"`，
而不是 `409 Conflict`。产品看不懂 409，但看得懂这句话。

### 7.0.1 两级基线令牌

> 机制借鉴自 `spec-clarify` 的 `baseClarificationId`（详见 `docs/borrow-from-spec-clarify.md`）。

冲突不能只有一个信号。**两种冲突要分开报**，因为用户该做的事完全不同：

| 冲突 | 判定 | 用户该做什么 |
|---|---|---|
| `stale_clarification` | 期间有人提交了更新的结论（`base_rev` 落后） | 看最新版，基于新版本重答 |
| `stale_item` | 被澄清的原文本身变了（`base_hash` 不匹配） | 结论作废，需要重新澄清 |
| `rev_conflict` | 目标块被别人改了（`block.rev` 不匹配） | 看最新版块，基于新块改 |

所以澄清结论的提交要带**两个**基线令牌：

```
resolution.base_rev    我基于哪一版条目提交的
resolution.base_hash   我看到的原文内容哈希
```

```go
func (s *Service) Resolve(ctx context.Context, in ResolveInput) (ResolveOut, error) {
    e, err := s.store.GetEntry(ctx, in.EntryID)
    if err != nil { return ResolveOut{}, err }
    b, err := s.store.GetBlockByEntry(ctx, in.EntryID)
    if err != nil { return ResolveOut{}, err }

    if in.BaseRev != e.Rev {
        // 期间有人提交了更新的结论
        return ResolveOut{}, ErrStaleClarification{Latest: s.store.LatestResolution(ctx, in.EntryID)}
    }
    if in.BaseHash != b.ContentHash {
        // 题目本身变了
        return ResolveOut{}, ErrStaleItem{CurrentHash: b.ContentHash}
    }
    ...
}
```

**拒绝时必须返回最新版，且前端保留草稿。** 丢掉用户已经写好的结论
是协作体验里最劝退的一件事。

### 7.0.2 只追加不变量下沉到 DB 层

> 机制借鉴自 `spec-clarify` 的 append-only 触发器。

审计与签字记录是资产，不是可编辑的状态。**"只追加"不能只写在文档里** ——
任何有写权限的代码都能 UPDATE 一张普通表。

```sql
CREATE TRIGGER resolution_no_update BEFORE UPDATE ON resolution
  BEGIN SELECT RAISE(ABORT, 'resolution is append-only; supersede by appending a new row'); END;
```

已落地 5 张表：`event` / `audit_log` / `resolution` / `gate_run` / `context_pack`。

**配套语义**：状态变更 = 追加新记录。`resolution.supersedes` 表达修订链，
`action ∈ {resolved, reopened}` 表达状态演进。旧记录永远留着。

### 7.1 在场感

多角色协同时，"谁在线"本身就有价值：

```sql
CREATE TABLE presence (
  actor_id    TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  anchor      TEXT,              -- 正在看/正在改哪个块
  last_seen   TEXT NOT NULL
);
```

前端据此显示"张伟正在编辑 接口契约 / ac[2]"，
避免两个人同时改一个块 —— 乐观锁能防住覆盖，但防不住"我明明改过了怎么没了"的困惑。

---

## 8. AI 工位

### 8.1 两种 AI 参与形态

| 形态 | 描述 | 落点 |
|---|---|---|
| **填充型** | 给一个 artifact 填 block（如 AI 起草接口契约） | `work_item` 分配给 ai actor |
| **评审型** | AI 检查是否有漏掉的 AC、契约是否覆盖需求 | 只读 + 产出建议 block（origin=ai） |

两种都不允许 AI 推进阶段、不允许 AI 冻结基线、不允许 AI 评审。

### 8.2 AI 工位的分配

```sql
CREATE TABLE work_item (
  id            TEXT PRIMARY KEY,
  artifact_id   TEXT NOT NULL,
  slot_anchor   TEXT,             -- 具体要填的块
  assignee_id   TEXT NOT NULL,     -- actor id
  assignee_role TEXT NOT NULL,
  state         TEXT NOT NULL,    -- pending | in_progress | submitted | reviewed
  gate_spec     TEXT,             -- 提交前必须满足的条件
  created_at    TEXT NOT NULL
);
```

**AI 只能改 `work_item` 分配给它的 block**。handler 里校验，
不靠提示词。

### 8.3 AI 上下文装配

AI 拿到的不是整个仓库，是一份**裁剪过的上下文包**：

```
喂给 AI 的东西：
  ✅ 当前 stage 的契约文档（req_spec / api_contract / ui_spec）
  ✅ 接地清单里与本次变更相关的符号
  ✅ 上游 confirmed 的 AC 列表
  ✅ 本次 work_item 指定的 block
  ✅ 允许引用的既有代码片段（从 code_fact 取，不给整个仓库）
  ❌ 其他需求的任何内容
  ❌ 未 confirmed 的他人产出（会污染）
```

这既是上下文预算管理，也是**信息隔离**：AI 看不到不该看的东西，
就不会把别的需求的假设带进来。

---

## 9. Web 端形态：全角色统一工作台

> v1.1 修订：早期版本只服务产品与测试。开发也需要 Web 端 ——
> 不是为了写代码（那在 IDE），而是为了**读契约、看 diff、评审、确认、处理陈旧**。
> 详见 `SOLUTION.md` §10.1。

### 9.0 入口划分：按操作性质，不按角色

| 操作性质 | 入口 |
|---|---|
| 生产代码、跑测试、提交 Git | IDE / 终端 |
| 读契约、看 diff、评审、确认结论、处理陈旧 | **Web 端（全角色）** |
| 批量操作、AI 编排、上下文装配 | MCP / CLI |

**Web 端与 CLI/MCP 共享同一份状态，不是两套系统。**
开发的完整路径：Web 领工位 → 取上下文包 → IDE 写码 → Web 关联 commit → 提交评审。

### 9.1 三种角色视图，同一套引擎

不是每个角色一套页面，而是同一份数据、三种默认视图：

```
全局导航：需求列表 │ 我的工位 │ 待我评审 │ 陈旧警告 │ 活动流

产品视角              开发视角                测试视角
· 待澄清条目           · 我的工位列表           · AC 覆盖矩阵
· 待答问题（≤8）       · 契约速读（只读）       · 待写用例的 AC
· 假设清单待审阅       · 陈旧依赖影响面         · 阻塞级失败
· 待冻结的基线         · 代码锚定评审意见       · 用例评审队列

动作：答问题/确认/签核   动作：领工位/关联commit   动作：写用例/标覆盖
```

### 9.2 产物详情页（四区，所有角色共用）

```
┌─────────────────────────────────────────────────────────────┐
│ REQ-A / 订单导出 / api_contract v1.2 / 主责：开发   [门禁灯 ●]│
├──────────┬──────────────────────────────────────────────────┤
│ 需求列表  │  ┌────────────────────────────────────────────┐  │
│ REQ-A ●  │  │ 主体：块级编辑器（Markdown 双窗格）           │  │
│ REQ-B ○  │  │  · origin 底色区分 ai / human / confirmed   │  │
│ REQ-C ○  │  │  · 陈旧块顶部黄条：依据已变更，需重新确认     │  │
│          │  │  · 代码锚点：点击跳到 file:line（只读引用）   │  │
│ 过滤器   │  ├────────────────────────────────────────────┤  │
│ ·阶段    │  │ 右侧栏：评审 / 评论 / 上游依赖 / 变更历史       │  │
│ ·角色    │  │  · 代码锚定意见：谁在哪个文件哪一行提了什么    │  │
│ ·状态    │  └────────────────────────────────────────────┘  │
│ ·陈旧 ⚠  │                                                    │
└──────────┴──────────────────────────────────────────────────┘
```

### 9.3 开发侧：工位驱动的实现流程

```
① 领任务   work_item_claim → state = claimed
           工位卡片直接给出：AC 列表 + 契约原文 + 相关代码符号坐标
② 取上下文 ctx_pack_get（裁剪版）→ 复制到 IDE / 让 AI 装配
③ 写代码   在 IDE 里写（平台不碰代码，代码用 Git）
④ 回填     work_item_link_commit(commit_sha, ac_refs, files_changed)
⑤ 提交     work_item_submit → 触发评审
```

**平台与代码的唯一接缝**是 `work_item_commit` 表 ——
只记录「哪个 commit 实现了哪个工位的哪些 AC」，不接管代码本身。

### 9.4 开发侧三个高频问题必须直接可答

| 问题 | 数据源 |
|---|---|
| 「还有哪条 AC 没做？」 | `v_ac_impl_coverage` — 每条 AC 的状态 + 关联 commit |
| 「我依赖的契约变了吗？」 | `v_stale_artifact` + `v_my_workitem` — 受影响的工位 |
| 「别人对我的代码提了什么？」 | `v_code_anchored_review` — `file:line` + 意见 + 关联 AC |

**这三个视图是开发侧 Web 端存在的理由。** 没有它们，开发就该回到 IM 问人。

### 9.5 关键交互

- **门禁灯**：头部一个灯，显示当前阶段门禁是否通过 + 缺什么。点开是 missing 清单。
- **陈旧黄条**：陈旧块顶部强制显示，提供「查看差异」「重新确认」两个动作。
- **待我评审**：顶部横幅，直接跳到 block 级评审界面。
- **上游依赖面板**：右侧列出这个产物依赖谁、被谁依赖，一眼看到影响面。
- **代码锚定跳转**：契约里的符号坐标可点击（`vscode://` 深链或 IDE 扩展）。
- **上下文包下载**：任何阶段可导出当前上下文包（JSON / Markdown / 静态 HTML）。

### 9.6 离线降级

每个产物可导出单 HTML 静态快照（内嵌 JSON + 渲染好的 Markdown）。
双击可看、可评审（意见存 localStorage，回传时合并）。
内网、会议室大屏、外部评审场景都能用。

---

## 10. MCP 工具面

MCP 是 **AI 的手，且被铐在特定位置**。不变量落在 handler，不落在提示词。

### 10.1 按角色分组

```
【读】
  ctx_pack_get(req_id, stage)          取上下文包（AI 的主要入口）
  artifact_get(artifact_id, selector?)  取产物（支持按块选择性返回）
  artifact_list(filter)                 列产物
  block_get(artifact_id, anchor)        取单块
  dep_check(artifact_id)                陈旧引用检测
  gate_check(req_id, stage)             门禁，返回 {passed, missing[]}
  change_point_list(req_id)             差距表变更点（s4_plan 的输入）
  impl_task_list(artifact_id)           任务分解（含依赖与验证命令）

【写】
  block_apply(artifact_id, patches[])   块级写入（origin 保护 + 乐观锁）
  resolve_add(req_id, entry_id, ...)    提交澄清结论（带基线令牌）
  impl_task_add(artifact_id, task)      加任务（带 ac/cp/symbol/verify）
  impl_task_link(artifact_id, task_id, depends_on[])  声明任务依赖
  work_item_claim(work_item_id)         领取工位
  work_item_submit(work_item_id)        提交（触发评审）
  work_item_link_commit(work_item_id, ...)  关联 commit 与覆盖的 AC
  review_submit(artifact_id, verdict, comments[])  评审

【流转】
  stage_advance(req_id, stage)          推进阶段（门禁不通过则拒绝）
  baseline_freeze(req_id)               冻结基线（自包含 + 接地未漂移）

【溯源】
  artifact_diff(a, b)                   版本差异
  history(artifact_id)                  变更历史
  events(req_id)                        活动流
  coverage_matrix(req_id)               AC 覆盖矩阵（还有哪条没做）
  cp_coverage(req_id)                   变更点覆盖检查（实施文档漏没漏）
  code_reviews(req_id)                  代码锚定的评审意见

【Git 只读探测】（v1.3 新增，详见 §5.4）
  repo_list()                           列仓库与探测状态
  code_read(repo_id, commit, path)      读指定版本的文件内容（接地用）
  code_symbol(repo_id, commit, symbol)  查符号坐标与原文哈希
  drift_check(req_id)                   探测当前 HEAD 与接地基线的差异
  drift_status(req_id)                  读最近一次探测结果（不触发探测）
```

**约 29 个工具**，粒度合适：每个对应一个领域动作，读工具都支持选择性返回。

**探测工具的调用纪律**：`drift_status` 读物化结果（不执行外部调用），
`drift_check` 才触发探测。Web 端翻页用前者，
门禁校验或用户显式点"检查漂移"用后者 ——
否则每个人打开页面都触发一次 `git diff`。

### 10.2 上下文预算纪律

`ctx_pack_get` 必须支持裁剪，否则 AI 会被文档体积淹没：

```
ctx_pack_get(req_id, "s5_impl_be",
  include = ["req_spec.blocks", "impl_plan.tasks", "api_contract.blocks", "grounding.symbols"],
  exclude = ["req_spec.assumptions.detail"]
)
```

**默认给 AI 的裁剪版**：只要 AC 列表 + 相关契约 + 相关符号 + **当前切片的任务定义**，
不给完整历史、不给全部假设细节。AI 需要细节时再显式取。

---

## 11. 数据模型总览

详见 `schema.sql`。表分三层：

```
① 事实层（共享只读，全角色引用）
   workspace, repo, code_fact, code_drift, source_doc, source_ref, term_candidate

② 需求层（需求之间零依赖）
   req, req_version, grounding, entry, question, resolution,
   assumption, decision, change_request

③ 产物层（依赖边只在同 req 内）
   artifact, block, artifact_dependency, context_pack, handoff,
   review, review_comment, work_item, work_item_commit, impl_task,
   gate_run, presence, event, audit_log
```

**新增于 v0.2 的核心表**：

| 表 | 作用 | 为什么必须有 |
|---|---|---|
| `artifact` | 一切产物的容器 | 六种产物复用一套版本/评审/审计逻辑 |
| `artifact_dependency` | 上游版本 + 哈希 | 陈旧引用检测的唯一载体 |
| `context_pack` | 交接快照 | 交接不是链接，是不可变快照 |
| `review` / `review_comment` | 评审一等对象 | 多角色的信任机制 |
| `work_item` | 工位分配 | AI 边界的强制点 |
| `gate_run` | 门禁执行记录 | 状态转移的唯一入口 + 可追溯 |
| `presence` | 在场感 | 减少并发困惑 |
| `event` | 活动流 | 通知与追溯 |

**新增于 v1.3 的 Git 探测层**（详见 §5.4）：

| 表/视图 | 作用 | 为什么必须有 |
|---|---|---|
| `repo` | 仓库一等实体 + 探测落点 | 探测要有落点；一个工作区可有多个仓库；`head_commit` 是探测缓存 |
| `code_drift` | 漂移探测结果物化 | 探测需执行外部调用，不能放在查视图的路径上 |
| `v_code_drift` | 四态漂移判定 | `clean` / `file` / `symbol` / `unprobed`，s2_freeze 的 missing 来源 |
| `v_grounding_symbol_check` | 符号存在性检查 | "符号真实存在"从人工核对变成机器判据 |
| `v_symbol_drift_detail` | 符号级漂移明细 | 可解释原因 —— 为什么这个需求要重新澄清 |

---

## 12. 实施顺序

| 步 | 交付 | 为什么先做这个 |
|---|---|---|
| 1 | `domain/` + `store/` + artifact/block/dependency/gate_run + `gate_check` | 脊柱。门禁是状态转移唯一入口，必须最先立 |
| 2 | `service/gitprobe/` + `repo`/`code_drift` + `drift_check`/`drift_status` | **v1.3 提前**。理由见下 |
| 3 | Web：产物详情页 + 块级编辑器 + 评审 + 陈旧黄条 | 多人协作的核心交互 |
| 4 | 上下文包物化 + `ctx_pack_get` + AI 工位 | AI 接入的前提 |
| 5 | SKILL.md 编排（各 stage 一个子流程） | 把 AI 挂到流水线上 |
| 6 | 活动流 / 通知 / 导出 / 离线快照 | 体验完善 |

**第 1 步必须先做**，理由：多角色协同的复杂度 80% 在「交接 + 门禁 + 陈旧检测」，
而这三样都在 artifact 层。先把骨架立对，后面加角色只是加配置。

**为什么 Git 探测层（第 2 步）要提前到第 3 步之前**（v1.3 调整）：

接地是澄清阶段的输入，而 §5.4.7 已经说明 ——
**没有 Git，"符号真实存在""代码库未漂移"这两条判据就是人工核对**。
先做 Web 端再补探测，等于让团队在没有漂移检测的情况下先澄清一轮需求，
那轮澄清的结论没有任何机器保障 —— 返工的是需求本身，不是代码。

探测层本身不大（一个进程执行点 + 6 条约束 + 一张物化表），
但它决定了 s1/s2 两条门禁能不能真正自动判定。

---

## 13. 明确不做（v1）

- ❌ 不做即时通讯（不是 IM 的替代品，只做产物与门禁）
- ❌ 不做代码托管（用 Git，平台只记录「代码对应哪个 artifact 版本」）
- ❌ **不做 Git 写操作**（v1.3 补充）—— 不代为 commit / push / 建分支 / 开 PR。
  平台一旦管代码就成第二个 Git 客户端，必然和真实仓库打架
- ❌ 不做 Jira 集成（先把内部模型做扎实，v2 再接）
- ❌ 不做跨需求依赖边（违反独立性约束）
- ❌ 不让 MCP Server 承担 LLM 调用（保持纯本地服务，可独立测试）
- ❌ 不做富文本编辑器（textarea + 服务端渲染，够用）
