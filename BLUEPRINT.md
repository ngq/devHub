# DevHub 完整技术与落地方案（定调稿）

> 版本：v2.1 · 2026-12-05 · 状态：**已定调（人机平等 · 无 AI 完整可用，有 AI 倍速提效）**
>
> **本文档定位**：面向 AI 编程实施的**完整技术与架构蓝图**。以 `github.com/ngq/admin-platform` 为前后端工程底座，整合 `SOLUTION.md`（产品与价值）、`DESIGN.md`（机制规格）、`schema.sql`（数据模型）以及 `spec-clarify v0.7.5+` 的大需求澄清与实战经验，形成可直接进入迭代 0 实施的唯一权威规格。

---

## 1. 架构定调与关键决策

| # | 决策项 | 定调结论 | 理由与取舍 |
|---|---|---|---|
| D1 | **产品定位与边界** | **仅面向中大型复杂需求的团队共享研发平台（内网常驻 + Docker/K8s）** | 小需求/小改动直接走 IDE + AI，不进平台；DevHub 专注解决大需求的多角色交接损耗、上游漂移与 AI 中途偏航，保持完整 8 阶段模型纯粹一致。 |
| D2 | **工程底座与技术栈** | **基于 `ngq/admin-platform`：`Go 1.26` + `gorp` + Gin + GORM + Goose（PostgreSQL 16+）+ Wire + Casbin + 官方 `go-sdk`（MCP）+ Vue 3 Vben Admin** | 直接复用成熟的 IAM（用户/部门/角色/菜单/按钮/API 权限）、Casbin、JWT、操作/登录审计日志、Goose 迁移、Wire 注入、架构守卫测试与 Vben Admin 前端底座，省去 30%–40% 基础设施造轮子；PostgreSQL 原生支持 `JSONB` + GIN 索引与行级 MVCC。 |
| D3 | **入口划分与人机平等** | **无 AI 完整可用，有 AI 倍速提效：Web + CLI 面向真人全流程完整读写，MCP + Skill 面向 AI 加速** | AI 编程只是实现方式之一，不是必须前提。真人在 Web/CLI 可独立完成建条目、Markdown 导入/编辑、改契约、拆任务、手动标 `applied`、领工位、关联 commit 与评审；AI 走同一套 Service 做加速，但受更严安全锁（`origin=ai`、不可评审与推进）。 |
| D4 | **门禁策略** | **硬门 + 软提醒 + `file` 级漂移豁免 + 人机差异化约束** | 1) 不可协商项做硬门（残余量 = 0、陈旧引用 = 0、高优条目澄清且已合入、领域规则 confirmed、跨需求依赖 = 0）；2) **Git 漂移门禁仅在需求已绑定代码接地时硬拦**（不卡纯业务讨论期需求）；3) `s4_plan` 的 `verify_cmd`/`symbol_refs` 对 **AI 任务为硬门**，对**人工任务为软提醒**；4) `file` 级漂移支持人工豁免留痕。 |
| D5 | **Git 探测位置** | **服务侧直连只读镜像为主 + 本机 `devhub-cli` 代理探测上报为辅（双模同表）** | 若中心服务可挂载/拉取只读仓库镜像，Web 端点「检查漂移/冻结」可立即执行，产品无需等开发开电脑；同时保留本机 `devhub-cli mcp --server` / `devhub-cli probe` 上报路径（`repo.probe_mode = local \| server \| remote`），表结构完全一致。 |
| D6 | **符号级漂移精度** | **`SymbolExtractor` 插件接口：Go 用 `go/ast` 精确提取，非 Go 降级为 `git grep` + `file` 级保底** | 不在 v1 引入多语言重型 AST/LSP 依赖；Go 仓库通过标准库获得函数/结构体级精确源码哈希（行号位移不误报），其他语言平滑降级。 |
| D7 | **身份与鉴权** | **复用 `admin-platform` `iam`（JWT + Casbin 多角色）+ 扩展 AI 账号类型 + PAT 个人访问令牌（`dh_pat_...`）** | 不建两套用户表。Web 端沿用现有 JWT + Casbin；MCP 远程模式强制使用绑定 `iam` 用户的 PAT（`Authorization: Bearer dh_pat_...`），库里只存 `sha256(token)`，**最终权限 = `token.scopes ∩ 用户角色`**，账号停用或吊销即时失效。 |
| D8 | **内容哈希与离线导出** | **统一服务端归一化 `sha256`（前 16 位）+ Go 侧 `goldmark` 离线快照渲染** | 归一化规则：统一 `\r\n` → `\n`、去行尾空白、折叠连续空行、忽略表格对齐空格。Web 端由 Vben Admin 渲染交互，离线单 HTML 快照由后端 `goldmark` 生成供下载。 |
| D9 | **实现产物形态** | **`be_impl` / `fe_impl` 为自动物化的实现回执，非手写文档** | 避免开发在提交代码后再手写 Markdown 填表；内容由 `impl_task` + `work_item_commit` + `verify_cmd` 结果自动汇总生成。 |
| D10 | **MCP 工具粒度** | **高内聚设计，全集收敛为 16 个工具** | 降低前置 schema token 开销，提高 AI 工具选择准确率；读/查询类与澄清批量写入合并，核心写不变量边界保持独立。 |
| D11 | **统一阶段与命名** | **全系统统一为 8 阶段；漂移状态统一用 `unprobed \| clean \| file \| symbol`** | 修正历史文档遗留（`roles.md` 7 阶段编号、漂移状态 `none`/`clean` 混用）。 |
| D12 | **大需求澄清逻辑** | **融合 `spec-clarify` 澄清机制（分组 + 严重度 + 防洪阀 + `applied` 回执）+ DevHub 接地/差距表** | 取消机械的「问题数 ≤ 8」上限（不适合大需求），改用 4 项准入 + 同根因合并 + Do-Not-Report 防洪阀 + 严重度分级（`阻塞/高/中/低`）分批澄清，并用业务语言三段式表达；通过 `applied` 回执闭环把已澄清结论安全回填进 `req_spec` 块。 |

---

## 2. 全局领域模型与硬不变量

### 2.1 八阶段流水线与十种产物

```
s1_clarify   澄清          产品主责 · AI 接地与起草      → req_spec (draft)
s2_freeze    冻结基线      产品主责                      → req_spec (frozen) + req_version
s3_design    技术设计      开发(接口+数据) / 前端(UI) 并行 → api_contract, data_contract, ui_spec
s4_plan      实施计划      开发主责 · AI 拆任务          → impl_plan (+ impl_task 结构化表)
s5_impl_be   服务端实现    开发 + AI（按垂直切片）        → be_impl（自动物化回执：impl_task + work_item_commit + verify_cmd）
s6_impl_fe   前端实现      前端 + AI（按垂直切片）        → fe_impl（自动物化回执：impl_task + work_item_commit + verify_cmd）
s7_test      测试          测试主责 · AI 起草用例        → test_case, test_report
s8_accept    验收          产品主责                      → acceptance
```

### 2.2 五条系统级硬不变量（代码 + PostgreSQL 双重强制，不靠提示词）

1. **需求独立性**：`artifact_dependency` 两端 artifact 必须属于同一个 `req_id`；冻结文档中禁止出现跨需求依赖引用（只能复制口径并标注文字溯源）。
2. **状态唯一入口**：`req.current_stage` / `req.status` 只能由 `StageService.Advance` 内部调用 `GateEngine.Evaluate` 通过后推进，不提供任何直接改状态的 API 或 MCP 工具。
3. **信任三态与 AI 边界**：
   - `block.origin ∈ {ai, human, confirmed}`，下游只消费 `confirmed`。
   - AI 写入的 block 强制 `origin = 'ai'`，且只能修改已分配给它的 `work_item` 范围内的 block。
   - `confirmed` 块不可被非主责角色或 AI 改写；AI 不可执行 `review`、`stage_advance`、`baseline_freeze`。
4. **状态由内容派生**：条目澄清状态（`open / clarified / stale / reopened` + `awaiting_reply` + `applied`）、评审有效性、上游依赖陈旧度均由 `content_hash` 与记录时序派生，不落库为可自由改写的 status 字段。
5. **只追加不变量（PostgreSQL 触发器锁死）**：`event`、`audit_log`、`resolution`、`entry_receipt`、`gate_run`、`context_pack`、`drift_waiver` 七张表在 DB 层挂 `BEFORE UPDATE OR DELETE` 触发器直接 `RAISE EXCEPTION`；修订与撤回一律追加新行（`resolution.supersedes` + `action`）。

### 2.3 澄清台账 vs `req_spec` 产物的单一事实来源（SSOT）与 `applied` 回执闭环

- **台账表是过程记录**：`entry`（含模块分组 `group_key`、严重度 `severity`、三段式业务描述）/ `question` / `resolution` / `entry_receipt`（`applied/reopened` 回执）/ `assumption` / `decision` / `change_point` 承载大需求的逐条澄清过程，**不直接作为下游阶段消费物**。
- **`req_spec` 的 `block` 是唯一对外契约**：按规范锚点组织（`goal` / `scope` / `rules.<id>` / `ac.<id>` / `contracts.summary`），下游只消费 `req_spec` 中 `origin = confirmed` 的块。
- **融合 `spec-clarify` 的安全回填闭环**：
  1. 产品在 `s1_clarify` 按模块与严重度（`阻塞 / 高 / 中 / 低`）逐条拍板，写下 `resolution`；开发/测试有疑问时评论追问触发 `awaiting_reply = true`。
  2. 仅当条目满足 `state = clarified && awaiting_reply = false && applied = false` 时，AI 才拉取该批次执行回填；若结论仍有歧义，**禁止猜着改**，保持未回填并在评论区追问。
  3. AI 通过 `block_apply` 将明确结论回填至 `req_spec` 对应块并自检通过后，携带 `resolution.id` 追加一条 `entry_receipt(action='applied')` 回执（防并发覆盖）；若后续出现新版澄清或条目变为 `stale`，该 `applied` 自动失效。
  4. **单向同步铁律**：回答 `question` 或追加 `resolution` 绝不静默覆盖 `confirmed` 块，必须经显式回填与评审确认。

### 2.4 冻结后变更闭环（`v1.0 → v1.1`）

```
下游/产品提交 change_request（说明变更原因与影响）
  → 产品接受 change_request
  → req_spec 派生可编辑草稿 v1.1-draft（req_version 中的 v1.0 快照永久不可变）
  → 仅修改受影响的 block（未改动的 block 其 content_hash 保持不变）
  → 重新通过 s2_freeze 门禁，冻结为 v1.1（写入新的 req_version）
  → v_stale_artifact 自动标红所有依赖 v1.0 的下游产物
  → 下游角色查看 diff 后二选一：
      ① 同步修改自身产物，并更新 artifact_dependency 的 to_version/to_hash
      ② 确认本次基线变更不影响本产物，显式执行 dep_manage(action="rebase")（记入 audit_log）
```

---

## 3. 系统架构与工程目录规划（严格遵守 `admin-platform` 架构守卫）

### 3.1 运行形态

```bash
# 1. 本地开发启动 PostgreSQL 16
docker compose up -d

# 2. 启动中心后端服务（提供 REST API /api/* + MCP Streamable HTTP /mcp + Goose 自动迁移）
cd backend && go run ./cmd/app

# 3. 启动 Vben Admin 前端工作台（代理 /api 与 /mcp 到 :8080）
cd web && pnpm --filter @vben/web-admin dev

# 4. 轻量本机 CLI 工具（开发机按需使用）
devhub-cli mcp --server https://devhub.company.internal --token "$DEVHUB_PAT"  # stdio 代理 + 本地 gitprobe
devhub-cli mcp --print-config --format claude|codex|cursor|antigravity         # 一键生成客户端配置
devhub-cli probe --server https://devhub.company.internal --token "$DEVHUB_PAT" --req REQ-A
devhub-cli skill install [--target .agents/skills/devhub]
devhub-cli skill check
```

### 3.2 目录结构（对齐 `admin-platform` `arch_guard_test.go`）

> **架构守卫强制约束**：
> - **禁止**建横向分层目录（`internal/domain` / `internal/store` / `internal/service` / `internal/handler`）；业务按领域垂直落在 `backend/internal/module/<domain>/`。
> - **禁止**在 `internal/module/` 内放路由文件；每个业务域必须在 `backend/internal/router/<domain>.go` 注册路由。
> - **禁止**运行期 `AutoMigrate`；所有 DDL 统一写 `backend/migrations/postgres/` 的 Goose SQL 迁移。
> - Handler 统一用 `httpx.Success` / `httpx.Error`，禁止直接调用 `c.JSON` 或导入 `gorm`。
> - 跨层（Handler → Service → Repo）严格传递 `ctx context.Context`。

```text
devHub/
├── docker-compose.yml                   # 本地开发一键启动 PostgreSQL 16
├── backend/
│   ├── cmd/
│   │   ├── app/                         # 主服务入口（Wire 装配、Goose 迁移、HTTP + /mcp）
│   │   └── devhub-cli/                  # 轻量本机 CLI（mcp stdio 代理 / probe / skill install）
│   ├── config/
│   │   ├── app.yaml                     # database.driver: postgres, migrate_mode: goose
│   │   └── casbin_model.conf
│   ├── migrations/postgres/
│   │   ├── 00001_init_schema.sql        # admin-platform 原有 IAM / System / Audit 表
│   │   └── 00002_devhub_schema.sql      # DevHub 完整 PG 表、JSONB+GIN、7 表只追加触发器与派生视图
│   └── internal/
│       ├── model/                       # 公共 GORM 模型与只读视图 struct
│       ├── middleware/                  # JWT + Casbin（已有）+ PAT 令牌鉴权中间件（新增）
│       ├── pkg/
│       │   ├── httpx/                   # 已有统一响应封装
│       │   ├── contenthash/             # 归一化 content_hash & canonical JSON sha256
│       │   ├── anchor/                  # 行内锚点防漂移重定位算法（relocateAnchor）
│       │   └── gitprobe/                # Git 只读探测沙箱（白名单 + go/ast + grep 降级）
│       ├── module/
│       │   ├── arch_guard_test.go       # 架构守卫测试（持续守护全部新模块）
│       │   ├── iam/                     # 已有：用户/部门/角色/菜单/权限 + 新增：AI 账号标记 & PAT 令牌管理
│       │   ├── system/                  # 已有：系统参数与看板
│       │   ├── audit/                   # 已有：操作/登录/错误日志
│       │   ├── setup/                   # 已有：初始化向导
│       │   ├── workspace/               # 新增：工作区、仓库、code_fact、两级漂移探测与 drift_waiver
│       │   ├── clarify/                 # 新增：需求、接地、差距表、条目/结论/回执（spec-clarify 逻辑）、假设、决策
│       │   ├── artifact/                # 新增：Artifact+Block 引擎、并发控制、依赖陈旧、上下文包、评审、工位、实施计划、8 阶段门禁与流转、离线快照导出
│       │   └── mcpserver/               # 新增：官方 go-sdk 16 个高内聚 MCP 工具适配层（只调上述 module Service）
│       └── router/
│           ├── iam.go / system.go / audit.go / setup.go  # 已有
│           ├── workspace.go             # 新增：/api/v1/workspaces/*, /api/v1/repos/*
│           ├── clarify.go               # 新增：/api/v1/reqs/*, /api/v1/entries/*
│           ├── artifact.go              # 新增：/api/v1/artifacts/*, /api/v1/workitems/*, /api/v1/gates/*
│           └── mcpserver.go             # 新增：/mcp（Streamable HTTP + PAT 鉴权）
├── web/                                 # Vue 3 + Vben Admin（基于 admin-platform/web）
│   └── apps/web-admin/src/views/
│       ├── system/                      # 已有：用户/角色/菜单/日志管理
│       └── devhub/                      # 新增：DevHub 全角色业务工作台
│           ├── workspace/               # 工作区与仓库探测状态
│           ├── req/                     # 需求列表、新建与阶段门禁灯
│           ├── clarify/                 # 三栏澄清工作台（原文对照、409 并排合并、需复核 Diff、快捷键）
│           ├── artifact/                # 产物四区详情页（块级编辑、陈旧黄条、评审、上游依赖、diff）
│           ├── plan/                    # 实施计划（垂直切片拓扑、变更点覆盖检查）
│           ├── workitem/                # 开发工位首页、AC 覆盖矩阵、代码锚定评审
│           └── token/                   # 个人 PAT 令牌管理 + 一键生成多客户端 MCP 配置
└── skills/devhub/                       # 配套 AI Skill 编排指令（同步融入 spec-clarify audit/apply 纪律）
```

---

## 4. 六大核心引擎详细规格

### 4.1 门禁引擎（`module/artifact`）

`gate_check(req_id, stage)` 返回 `{passed, missing[], warnings[]}` 并追加写入 `gate_run` 表（`passed` 仅由 `missing` 为空决定）：

| 阶段 | 硬门判据（`missing`，任一不满足则拦截） | 软提醒（`warnings`） |
|---|---|---|
| `s1_clarify` | 1. 至少存在 1 条 `grounding` 且 `read_files` 非空<br>2. 澄清条目均已标注模块分组与严重度（`阻塞/高/中/低`），每道问题均有 `options`、`affects`、`recommended`<br>3. 所有 `assumption` 均有 `trigger_cond` 与 `cost_if_wrong` | 单批次阻塞/高优未决条目过多（提示按模块分批） |
| `s2_freeze` | 1. `v_req_residual.residual_count == 0`<br>2. `v_entry_state` 中所有 `阻塞/高` 严重度条目均满足 `state = clarified && applied = true && awaiting_reply = false`，全需求无 `stale` 或 `reopened` 条目<br>3. `req_spec` 领域规则块（`anchor` 以 `rules.` 开头）全部 `origin = confirmed`<br>4. 每条 AC 块（`ac.*`）包含可执行断言标记<br>5. 文档自包含：扫描所有 block 无跨需求依赖链接<br>6. **若已绑定代码接地**：`v_code_drift` 无 `unprobed`、无 `symbol` 漂移、`file` 级漂移须已豁免，且 `v_grounding_symbol_check` 全部 `ok` | 尚未绑定代码接地（纯业务期可放行）；存在低严重度 `awaiting_reply` 追问或 `open` 假设 |
| `s3_design` | 1. 每条 AC 在 `api_contract` / `data_contract` / `ui_spec` 中至少有一处承载引用<br>2. 设计契约所有 block 均已 `confirmed`<br>3. 若已绑定代码接地，契约引用的代码符号在 `code_fact` 中存在 | `ui_spec` 尚未关联前端负责人 |
| `s4_plan` | 1. 若存在差距表，`v_impl_cp_uncovered` 为空（非 `reuse` 变更点 100% 覆盖）<br>2. `impl_task` 依赖图无环且 `seq` 符合拓扑序<br>3. **指派给 AI 的任务**必须满足 `v_impl_task_verifiability = ok`（有 `verify_cmd` + `symbol_refs` + `ac_refs`）且 `slice_type = vertical`<br>4. `impl_plan` 产物已评审通过 | 人工任务缺少 `verify_cmd`/`symbol_refs`；单切片关联 AC 超过 3 条 |
| `s5_impl_be` / `s6_impl_fe` | 1. 依赖的所有上游产物 `origin = confirmed`<br>2. `v_stale_artifact` 中无本产物的陈旧依赖<br>3. `v_ac_impl_coverage` 中本端负责的 AC 均有至少 1 个已验证的 `work_item_commit`（commit 经 `git cat-file` 确认存在） | 存在未解决的 `review_comment` |
| `s7_test` | 1. 每条 AC 被至少 1 条 `test_case` 块覆盖<br>2. `test_case` 全部 `confirmed`<br>3. `test_report` 无 blocker 级失败 | 存在非 blocker 级失败 |
| `s8_accept` | 1. `v_stale_artifact` 全需求陈旧引用 = 0<br>2. 无 `status = open` 的 `change_request`<br>3. `acceptance` 产物已由 `product` 角色 `confirmed` | — |

### 4.2 Git 只读探测与符号提取（`pkg/gitprobe` + `module/workspace`）

- **进程安全沙箱**：白名单 `rev-parse` / `show` / `diff` / `cat-file` / `grep` / `ls-tree` / `log`；显式黑名单拦全部写与远端命令；`exec.CommandContext` 参数数组不拼 shell；清空 Env 并强制 `GIT_TERMINAL_PROMPT=0`、`GIT_OPTIONAL_LOCKS=0`、`GIT_PAGER=cat`；超时 10s/30s，stdout 截断 1 MiB，拒绝二进制，路径防目录穿越。
- **两级漂移算法**：`file` 级（`changed_files ∩ read_files` 保底）+ `symbol` 级（Go 用 `go/ast` 精确源码体哈希，非 Go 降级 `git grep`，精确消噪）；幂等物化到 `code_drift`；`file` 级漂移支持 `drift_waiver` 豁免当前 `head_commit`。

### 4.3 Block 写入、两级并发控制与行内防漂移锚点

- **`block_apply`**：全量校验（角色权限 → AI `work_item` 边界 → `confirmed` 保护 → `expect_rev` 乐观锁）后单事务落库，重算 `block.content_hash` 与 `artifact.content_hash`。
- **`resolve_add`**：强制携带 `base_rev` + `base_hash`（或 `resolution_id`），精确返回 `stale_clarification` / `stale_item` / `rev_conflict` 并附带最新版数据，前端并排合并并保留草稿；支持「核对无实质变更 · 维持原结论」一键刷新 `base_hash`。
- **行内锚点防漂移重定位（`pkg/anchor`）**：记录 `line_text` + 上下各 2 行上下文；改行后在 `±40` 行窗口打分重定位 `exact / relocated / drifted`，同时服务 `source_ref` 和 `review_comment.code_ref`。

### 4.4 上下文包、陈旧检测与「待回复」派生

- `context_pack` 不可变快照，支持 `include`/`exclude` 裁剪，写入即由 DB 触发器锁定。
- **陈旧检测四合一**：上游产物哈希失配（`v_stale_artifact`）+ 原文改动致结论失效（`v_entry_state = stale`）+ 评审后产物改动（`v_stale_block`）+ 代码库漂移（`v_code_drift`）。
- **「待回复（`awaiting_reply`）」派生**：非主责角色在最新澄清与最近一次 `ack_reply` 后追问触发；主责人补充澄清或点「标记已答复（结论不变）」自动消除。

### 4.5 评审、工位与自动实现回执

- **评审联动**：`review_submit` 绑定当前 `artifact.content_hash`；`approve` → `confirmed`，`request_changes` → `human`，`reject` → `draft`。AI 不可评审；同角色评审自己不可 `reject`。
- **工位驱动 + 自动实现回执**：AI 仅可在分配的 `work_item.slot_anchor` 内写 `block`；开发关联 commit（服务端校验真实存在）后，平台自动物化 `be_impl` / `fe_impl` 只读摘要块供评审，开发零手写 Markdown。

### 4.6 身份打通 `iam` 与 PAT 令牌（`module/iam` + `middleware`）

- 复⽤ `admin-platform` 的用户、角色与 Casbin 体系，用户表扩展 `actor_kind`（`human | ai`）。
- 新增 `api_token` 表（`dh_pat_` 前缀，库内存 `sha256` 哈希，`scopes TEXT[]`，`last_used_at` 30 秒节流更新）；生效权限 = `token.scopes ∩ 用户 Casbin 角色`。

---

## 5. 完整接口契约

### 5.1 MCP 工具全集（16 个高内聚工具，挂载于 `/mcp`）

| 分组 | 工具名 | 核心职责与强制约束 |
|---|---|---|
| **读与查询（4）** | `ctx_pack_get` | 物化并获取裁剪后的不可变上下文包（`req_id`, `stage`, `include?`, `exclude?`）—— AI 主入口 |
| | `artifact_read` | 统一读取产物列表、单产物或按 `anchors[]` 选择性读取块，支持 `diff_with` 版本对比 |
| | `req_inspect` | 统一查询需求状态视图（`views[]`：`overview` / `change_points` / `impl_tasks` / `deps` / `drift` / `ac_coverage` / `cp_coverage` / `code_reviews` / `events` / `history`） |
| | `repo_list` | 列出工作区仓库、HEAD 缓存与探测模式 |
| **Git 只读探测（3）** | `code_read` | 读指定 `repo_id + commit + path` 原文（白名单沙箱 + `max_bytes` 截断与续读提示） |
| | `code_symbol` | 定位符号并计算 `evidence_hash`（Go 用 `go/ast`，非 Go 降级），写入 `code_fact` 缓存 |
| | `drift_check` | 触发两级漂移探测并物化到 `code_drift`（支持服务直连或本机代理上报；支持 `waive` 豁免 `file` 级漂移） |
| **澄清与计划写（3）** | `clarify_upsert` | 原子批量写入澄清期对象（`req` / `source_doc` / `grounding` / `entries` / `change_points` / `questions` / `assumptions` / `decisions`），逐项返回部分失败结果 |
| | `resolve_add` | 提交三段式澄清结论、撤回、标记已答复或标记已合入基线回执（`resolved \| reopened \| ack_reply \| applied`），**强制携带 `base_rev` + `base_hash` / `resolution_id`** |
| | `impl_task_upsert` | 写入/更新 `impl_plan` 任务分解（`ac_refs` / `cp_refs` / `symbol_refs` / `verify_cmd` / `depends_on`），写入前自动环检测 |
| **产物与工位写（4）** | `block_apply` | 块级写入（权限 + AI 工位边界 + `confirmed` 保护 + `expect_rev` 乐观锁），自动重算哈希与事件 |
| | `dep_manage` | 登记同需求上游依赖（强制 `from.req_id == to.req_id`）或在基线修订后执行 `rebase` 确认 |
| | `work_item_action` | 统一工位动作：`claim`（领工位）/ `link_commit`（关联已校验 commit 与 AC、自动刷新实现回执）/ `submit`（提审） |
| | `review_submit` | 提交 block 级评审（禁止 AI 评审；联动 `origin` 流转；意见可带 `code_ref` / `ac_ref` 及防漂移上下文） |
| **门禁与流转（2）** | `gate_check` | 执行阶段门禁，返回 `{passed, missing[], warnings[]}` 并追加写入 `gate_run` |
| | `stage_advance` | 门禁驱动推进阶段（含 `s2_freeze` 冻结生成 `req_version`、冻结后 `change_request` 触发 `v1.1-draft` 修订） |

> **统一约定**：所有工具出错统一返回 `{code, message, retryable}`；批量写入遇到单条冲突返回 `{ok_count, failed_count, results: [{target, ok, error_code, latest}]}`。

### 5.2 前端工作台规划（`web/apps/web-admin/src/views/devhub/`）

在 Vben Admin 既有菜单与权限体系下新增「研发协同（DevHub）」一级目录，保持高信噪比编辑工作台风格（避免花哨装饰，重点突出状态点、陈旧黄条、原文高亮与 Diff）：

| 菜单 / 路由 | 核心页面 | 关键交互（吸收 `spec-clarify` 高频体验） |
|---|---|---|
| `/devhub/workspaces` | 工作区与仓库探测 | 维护工作区与仓库、查看 `head_commit` 与漂移状态、触发 `drift_check` |
| `/devhub/reqs` | 需求列表 | 8 阶段进度条、门禁灯、残余量、漂移状态、多关键词筛选、新建需求 |
| `/devhub/reqs/:id/clarify` | **三栏澄清工作台** | 左：按模块分组与严重度（阻塞/高/中/低）筛选的条目树（`open/clarified/stale` + `待回复` + `已合入`）；中：原文对照摘录 + 业务语言三段式条目 + 结论表单（含 409 并排合并、需复核 Diff 一键维持原结论、快捷键与本地草稿）；右：假设清单一键反驳/采纳与回填进度 |
| `/devhub/artifacts/:id` | **产物四区详情页** | 顶栏门禁灯 + 版本号；主体块级编辑器（origin 底色 + 陈旧黄条 + 代码锚点跳转 + Markdown 预览）；右侧：评审意见（含防漂移代码锚定）/ 上游依赖影响面 / 历史 Diff / 离线单 HTML 快照下载 |
| `/devhub/reqs/:id/plan` | **实施计划视图** | 垂直切片拓扑图、变更点覆盖率（`v_impl_cp_uncovered`）、每任务 `verify_cmd` 与 `symbol_refs` |
| `/devhub/workitems` | **开发工位与 AC 矩阵** | 领工位、一键复制裁剪版 `ctx_pack`、关联 commit、查看 `v_ac_impl_coverage` / `v_code_anchored_review` |
| `/devhub/tokens` | **个人 PAT 与 MCP 配置** | 创建/吊销 `dh_pat_` 令牌，一键复制 Claude Code / Codex / Cursor / Antigravity 即用 MCP 配置 |

### 5.3 双层命令体系（终端 CLI + AI Skill 路由）

1. **终端原生 CLI（`devhub-cli`，纯人工开发与 CI 零 AI 依赖可用，支持 `--json`）**：
   - 配置与接入：`devhub login`、`devhub mcp --print-config --format <claude|codex|cursor|antigravity>`、`devhub skill install|check`
   - 查询与导出：`devhub status [REQ]`、`devhub list`、`devhub show <id>`、`devhub export <req|artifact> [-o file.md]`
   - 探测与回填：`devhub probe <REQ>`、`devhub ack <entry>`、`devhub link-commit <work_item> <sha>`
2. **AI 对话 Skill 路由（`skills/devhub/SKILL.md` 极简总路由 + 6 份按需加载实操手册）**：
   - `devhub help [子命令]` / `devhub mcp` / `devhub status|list|show`
   - 澄清闭环：`devhub audit <REQ> @prd.md`、`devhub revise <REQ> @prd-v2.md`、`devhub verify <REQ>`、`devhub apply <REQ>`
   - 下游研发链：`devhub design <REQ>`、`devhub plan <REQ>`、`devhub impl <REQ> [task]`、`devhub test <REQ>`

---

## 6. 数据库迁移清单（`backend/migrations/postgres/00002_devhub_schema.sql`）

在 `admin-platform` 原有 `00001_init_schema.sql` 基础上，以 Goose 迁移文件落地 DevHub 完整 PostgreSQL 16+ 模型：

1. **PG 原生类型与索引**：全部 JSON 数组列采用 `JSONB` + `GIN` 索引；时间列统一 `TIMESTAMPTZ NOT NULL DEFAULT NOW()`；视图使用 `jsonb_array_elements_text(...)`。
2. **7 张只追加表触发器**：通用函数 `devhub_prevent_mutation()` 绑定到 `event`、`audit_log`、`resolution`、`entry_receipt`、`gate_run`、`context_pack`、`drift_waiver`（`BEFORE UPDATE OR DELETE`）。
3. **身份打通与新增表**：扩展 `iam` 用户表 `actor_kind`（`human|ai`），新增 `api_token`（PAT）、`drift_waiver`（文件级漂移豁免）、`entry_receipt`（`applied/reopened` 回执）。
4. **大需求澄清与防漂移列**：`entry` 补充 `group_key` / `severity` / `body_md` / `content_hash`；`source_ref` 和 `review_comment` 补充 `line_text` / `context_before` / `context_after`。
5. **视图修复**：`v_pending_review` 改为 `LEFT JOIN review`；`block(entry_id)` 建部分唯一索引防止 `v_entry_state` 一对多并完整派生 `state / awaiting_reply / applied`；`v_gate_latest` 改用 `ROW_NUMBER()`；移除重复 `idx_cp_req`；漂移状态统一为 `unprobed | clean | file | symbol`。

---

## 7. 迭代路线（4 期垂直切片）

| 期次 | 名称 | 核心交付 | 验收闭环 |
|---|---|---|---|
| **迭代 0** | **底座融合与 PG 迁移** | 引入 `ngq/admin-platform` 框架骨架 + `docker-compose.yml`（PG16）+ `00002_devhub_schema.sql` + `iam` 扩展（`actor_kind` + `api_token` PAT 中间件）+ `module/{workspace,clarify,artifact,mcpserver}` 空壳与路由对齐 `arch_guard_test.go` | `docker compose up -d && go test ./... && go run ./cmd/app` 与 Vben Admin 全部绿灯；7 表只追加触发器、派生视图、PAT 权限交集单测通过 |
| **迭代 1** | **澄清闭环 + Git 只读探测** | `pkg/gitprobe`（白名单沙箱 + Go `go/ast` + 非 Go 降级）+ `module/workspace`（两级漂移与 `drift_waiver`）+ `module/clarify`（融合 `spec-clarify` 分组/严重度/回执）+ `s1/s2` 门禁 + `/mcp` 首批 11 工具 + `cmd/devhub-cli` 基础版 + Vben 三栏澄清工作台/PAT 配置页/基线导出 | 真实大需求：AI 接地生成分组/分级澄清条目 → 产品在 Vben 工作台分批澄清 → AI 回填 `req_spec` 并标 `applied` → 改代码触发 `symbol` 漂移被门禁拦截 → 冻结 `v1.0` |
| **迭代 2** | **契约协同 + 实施计划 + 冻结后修订** | `api_contract` / `data_contract` / `ui_spec` / `impl_plan` + `ctx_pack_get` 裁剪快照 + `dep_manage` 陈旧检测 + block 级评审 + `impl_task` 环检测与非 `reuse` 变更点 100% 覆盖门禁 + `v1.0 → v1.1` 冻结后修订流 + Vben 产物四区页与计划视图 | 前后端基于 `v1.0` 并行写契约 → 后端改 `api_contract` 前端立刻见陈旧黄条 → `impl_plan` 漏覆盖变更点被 `s4_plan` 门禁拦截，补齐后放行 |
| **迭代 3** | **实现回执 + 测试验收全闭环** | `work_item_action`（AI 边界强制、`link_commit` 校验、自动物化 `be_impl`/`fe_impl`）+ `s5–s8` 门禁 + Vben 开发工位首页/AC 覆盖矩阵/代码锚定评审 + 离线单 HTML 快照导出 + `devhub-cli skill install/check` & `mcp --print-config` | AI 按垂直切片编码并回填 commit → AC 覆盖矩阵自动亮绿 → 测试 100% 覆盖 AC → 产品签核完成 8 阶段 |
