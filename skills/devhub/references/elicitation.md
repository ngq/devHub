# 提问方法论（Vendor 素材）

> 本文件是方法论层，不是架构层。架构见 `DESIGN.md`。
> 所有条目标注出处，便于溯源与致谢。

---

## 1. 四状态追踪

**出处**：`yuqiangdede/My-Prompts` · 技能/需求 设计 实现/2需求澄清 Skill.md

对话式澄清 skill 产出四类状态：

| 对话式状态 | 本系统落点 |
|---|---|
| 已确认 | `block.origin = confirmed` |
| 待验证假设 | `block.origin = ai` + `assumption.trigger_cond` |
| 仍需确认 | `question` 表中一条 `answer_status = unanswered` |
| 存在冲突 | `entry.kind = conflict` + `change_point.type = conflict` |

**为什么采纳**：这个四分法已被实践验证有效。问题在于它只在上下文里活着 ——
上下文一清空四类状态全部蒸发。把它映射成数据库字段，是本系统存在的理由。

---

## 2. 六槽位定义卡

**出处**：`ttmouse/skills` · requirements-clarifier

```
Goal / Audience / Scope(含 Out of scope) / Constraints / Inputs / Acceptance
```

**落点**：`req_spec` 产物的顶层结构。这六个槽位比自定义字段列表更规整，
且天然覆盖"需求是什么"和"验收怎么判"。

**注意**：本系统在此基础上追加了两个槽位，因为多角色协同需要：

```
Contracts  接口/数据契约 —— 交给开发与前端
Rules      领域规则       —— 产品真正的主场
```

---

## 3. 最少追问 3–7 个，且问题必须可回答

**出处**：`ttmouse/skills` · requirements-clarifier

两条约束：

1. 追问数量在 3–7 之间（少于 3 说明没挖透，多于 7 说明没做过滤）
2. 每个问题必须**可回答** —— 二选一 / 填空 / 给样本，避免开放式空耗

**本系统的调整**：下限放宽为 0，上限固定为 8。
理由是本系统有 L1 事实自查层 —— 真正的模糊需求经过四层过滤后可能只剩 2–3 个
真问题，硬凑到 3 个反而会引入无用问题。

**"可回答"的实现**：每个问题必须带 `options` 数组 + `recommended` 默认值。
产品点一下即完成。

---

## 4. 事实归 AI，决策归人

**出处**：`mattpocock/skills` · grilling；`jimyag/dotfiles` · brainstorming

原始表述：

> Facts are your job, never the user's.
> 能查到的事实不要再问用户。

**落点**：L1 事实自查层。这是问题数量的主要削减来源（30–40%），
也是让产品愿意回答的根本原因 —— 问的每一题都是代码回答不了的。

**grilling 的补充**：

> dispatch a sub-agent with a fresh context window to find it

接地必须用独立上下文窗口的子 agent。接地要读几十个文件、几十 K token，
塞进主上下文会稀释主上下文的注意力。

**本系统的落点**：`req_ground` 由独立子 agent 执行，
产出结构化接地清单，主上下文只拿清单，不拿源码。

---

## 5. Frontier 依赖调度（改造后使用）

**出处**：`mattpocock/skills` · grilling

**原始模型**：把需求建成决策树，只有前置依赖已确定的决策才能现在问。
一轮里把整个 frontier 全问掉。

**原始约束**：

> Ask the whole frontier in one round... Then wait for the user's answers before the next round.

**本系统的改造 —— 反转策略**：

grilling 的策略适用于**同步访谈**（一轮 = 一次对话轮次，成本高）。
本系统的成本模型是**异步等待**：产品明天早上才打开链接，
"下一轮"意味着又一次等待、又一次打扰。

成本集中在**打扰次数**上，不在问题数上。所以策略反过来：

```
一次性发出全部问题（包括依赖未决的）
  但显式标注依赖关系，让产品能跳过答不了的

Q4 含退款单吗？
   依赖 Q1（导出哪些状态）
   若 Q1 的答案不影响你判断这一题，直接答即可
   推荐：否
```

**落点**：

- `question.depends_on` — 存依赖关系
- 前端排序：无依赖的排前面，有依赖的排后面并标注
- AI 重算时：依赖未决的问题标记为 `blocked` 而非 `unknown`

---

## 6. 每题带推荐答案，且"是"即采纳

**出处**：`mattpocock/skills` · grilling

> Word each question so "yes" accepts your recommended answer.

**落点**：`question.recommended` 字段。

这不只是提问技巧，是**交互成本的设计**。8 道题如果每道都要产品思考，
实际成本是 30 分钟；8 道题都是"是/不是"，实际成本是 30 秒。

**两层设计**：

1. 默认展示推荐答案（认同就不动）
2. 不认同的才需要展开、改、写

---

## 7. Grill the send, not the subject

**出处**：`mattpocock/skills` · to-questionnaire

> Interview the user only about the *send*, which they can always answer:
> who it goes to, and what you need back.

问卷不问你不知道的事，只问「你发给谁」和「你需要拿回什么」。

**在本系统中的扩展**（多角色场景）：

| send 的要素 | 本系统落点 |
|---|---|
| 收件人角色 | `work_item.assignee_role` |
| 收件人专业度 | 决定问题的抽象层级 |
| 从收件人那要什么 | `work_item.gate_spec` |
| 答案会被怎么用 | `question.reason` + `assumption.source_refs` |

**「你的答案会被怎么用」这个字段是信任感来源** —— 不是装饰。

---

## 8. 「答不上来也有价值」

**出处**：`mattpocock/skills` · to-questionnaire

原模板中把 "I don't know" 列为合法答案。

**落点**：`question.answer_status = 'unknown'`。

**为什么重要**：产品一旦发现"答不出会被追责"，就会乱填。
明确承认 unknown 是有价值的答案，才能拿到真实信息。

**配套**：`unknown` 的问题不阻塞门禁，但会进入假设清单，
标注"产品未能确认"。

---

## 9. 默认假设 + 超期自动采用

**出处**：`yuqiangdede/My-Prompts` · 需求澄清 Skill

Step 4 的机制：每个问题挂一个默认值，产品不答就自动采用。

**落点**：

- `decision.resolved_by = 'ai_default'`
- `assumption.status = 'open'`（可反驳）

**关键差异**：本系统不会真的"超期自动采用" —— 门禁要求残余量归零，
所以不答的问题不能靠超时消失。但**默认答案仍然必须存在**，
因为它把"未答"变成"待反驳"而非"空白"。

---

## 10. 追问优先级

**出处**：`yuqiangdede/My-Prompts` · 需求澄清 Skill

按优先级决定先问哪个。**落点**：`question.round` + `cost_if_wrong`。
影响面大、成本高的先问。

---

## 明确不采纳

### 100 分清晰度评分

**出处**：`pedronauck/skills` · requirements-clarity

**不采纳的理由**：

1. 分数可被 AI 自我美化 —— 它给自己打 95 分毫无成本
2. 制造伪严谨 —— "82 分"到底意味着什么？没有对应的动作
3. 与"机器可检查的硬判据"是两种哲学

**替代**：`gate_check` 返回 `{passed, missing[]}`。判据是布尔和清单，不是分数。

### 严格串行的 frontier 分轮

见 §5，已改造。

### 直接安装这些 skill

它们的 `description` 语义与 DevHub 主 Skill 高度重叠（都是"需求模糊时使用"）。
装在一起会导致：

- 模型随机挑一个触发，或两个都触发
- 对话式 skill 抢在 DevHub 之前接管流程，输出一坨 markdown 就结束，
  版本化、持久化、门禁全都没跑

**解法**：不安装，vendor 进 `references/`。
（`awesome-claude-skills` 的 CONTRIBUTING 也要求标注灵感来源。）
