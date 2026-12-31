# DevHub · 中大型需求多角色研发协同平台

> **面向中大型复杂需求，零 AI 依赖完整可用，接入 AI 倍速提效。**  
> 基于现有代码库，将原始需求素材转化为可澄清、可接地、可冻结、可评审、可切片交付的完整研发产物链。

---

## 核心定位与特性

- **聚焦中大型需求**：小改动直接开发即可，不进 DevHub；中大型、跨端、多角色、需长期追溯的需求走完整 8 阶段流水线。
- **人机平等（Human-AI Parity）**：
  - **纯人工可用**：Web 工作台 + `devhub-cli` 覆盖全链路（澄清录入、手动回填与回执、契约编写、切片认领、commit 绑定、离线 HTML 快照导出）。
  - **AI 加速协作**：通过远程 **Streamable HTTP `/mcp`（16 个高内聚工具）** 与 [`skills/devhub/`](skills/devhub/SKILL.md) 接入主流 AI 编程工具；AI 写入永远标记为 `origin = ai`，**禁止覆盖人工块、禁止自评、禁止推进阶段**。
- **代码接地与防漂移**：内置只读 Git 沙箱与 Go AST 符号级哈希，自动检测需求引用代码是否漂移，支持文件级豁免与防漂移锚点重定位。
- **强约束与防篡改**：基于 PostgreSQL 16+（35 张业务表、18 个固定视图、7 个 append-only 触发器）与两级并发乐观锁（409 左右分栏合并）。

---

## 一、快速部署（Docker + 宿主机原生 PostgreSQL）

### 1. 前置准备

- Docker & Docker Compose
- 宿主机已运行 PostgreSQL 16+（推荐直接复用宿主机原生数据库，不额外拉起容器数据库）
- 在 PostgreSQL 中创建数据库（例如 `dev_hub`）：

```bash
PGPASSWORD=123456 psql -h 192.168.3.38 -U postgres -d postgres -c "CREATE DATABASE dev_hub;"
```

### 2. 配置环境变量

在项目根目录创建 `.env`（已被 `.gitignore` 忽略，不会提交到仓库）：

```env
DATABASE_DSN=postgres://postgres:123456@192.168.3.38:5432/dev_hub?sslmode=disable&TimeZone=Asia/Shanghai
```

> 说明：默认 [`docker-compose.yml`](docker-compose.yml) 中后端容器使用 `network_mode: host` 并监听 `:19080`，可直接以宿主机 IP 访问原生 PostgreSQL；前端 Nginx 监听宿主机 `:13000` 并自动代理 `/api/` 与 `/mcp`。

#### 图片和附件存储

文档正文、协作版本和资源权限保存在 PostgreSQL。上传的图片及附件优先使用阿里云 OSS；在根目录 `.env` 中配置 `DEVHUB_OSS_REGION`（例如 `cn-hangzhou`）、`DEVHUB_OSS_BUCKET`、`DEVHUB_OSS_ACCESS_KEY_ID` 和 `DEVHUB_OSS_ACCESS_KEY_SECRET`。自定义服务地址可设置 `DEVHUB_OSS_ENDPOINT`，临时凭证还需要 `DEVHUB_OSS_SECURITY_TOKEN`。密钥仅交给后端；配置不完整或上传失败时会报错，不会静默改存本地。

完全未设置上述变量时，新文件保存在服务端 `DEVHUB_DOC_ASSETS_DIR`（Compose 宿主机默认 `./data/doc-assets`）。旧版需求附件仍从 `DEVHUB_ASSETS_DIR` 读取。切换存储时请保留原有存储及读取配置；多实例请使用同一 OSS 桶，或为所有实例挂载同一个持久化目录。备份时除数据库外还需包含文件目录及 OSS 对象。升级前请为 PostgreSQL 安装 `pg_trgm` 扩展或授予迁移账号创建该扩展的权限。

### 3. 构建并启动

```bash
# 如当前 shell 未加载 docker 组，可加 sg docker -c "..."
docker compose up -d --build
```

启动后后端会自动执行尚未应用的 Goose SQL 迁移并初始化默认管理员账号。

### 4. 访问与验证

| 服务 | 访问地址 | 说明 |
|---|---|---|
| **DevHub 研发协同工作台（独立 Web）** | `http://127.0.0.1:13000` | 独立 Vue 3 极简协同工作台（澄清分栏 / 产物评审 / 计划切片 / 工位 / 漂移 / PAT） |
| **系统后台管理（Vben Admin）** | `http://127.0.0.1:13001` | 独立管理后台（用户 / 角色 / 菜单 / 系统参数 / 审计日志） |
| **后端健康检查** | `http://127.0.0.1:19080/healthz` | 返回 `status: healthy` |
| **MCP 端点** | `http://127.0.0.1:13000/mcp` | Streamable HTTP JSON-RPC 2.0（需 PAT） |
| **默认管理员** | `admin` / `admin123` | 首次登录后建议及时修改密码 |

常用运维命令：

```bash
docker compose ps                  # 查看容器状态
docker compose logs -f backend     # 查看后端与迁移日志
docker compose restart             # 重启服务
docker compose down                # 停止并移除容器
```

---

## 二、本地源码开发运行

### 后端（Go 1.26+）

```bash
cd backend
export DATABASE_DSN="postgres://postgres:123456@192.168.3.38:5432/dev_hub?sslmode=disable&TimeZone=Asia/Shanghai"

# 编译与全量测试
go build ./...
go test -count=1 ./...

# 启动后端服务（监听 config/app.yaml 中配置的 :19080）
go run ./cmd/app
```

### 前端（Node.js 20+ / pnpm）

```bash
cd web
pnpm install --frozen-lockfile
pnpm --filter @vben/web-antd dev      # 开发模式（HMR）
pnpm --filter @vben/web-antd build    # 生产构建
```

### 编译 `devhub-cli`

```bash
cd backend
go build -o bin/devhub-cli ./cmd/devhub-cli
```

---

## 三、三种使用方式

### 方式 1：Web 工作台（纯人工 / 团队协作）

浏览器打开 `http://127.0.0.1:13000`，使用 `admin` / `admin123` 登录后进入 **DevHub** 菜单：

1. **工作区与仓库（`/devhub/workspace`）**
   - 创建工作区并登记需要代码接地的本地 Git 仓库路径（只读挂载）。
   - 执行漂移检测（`drift_check`），对确认无影响的旧改动可登记文件级豁免。
2. **需求管理（`/devhub/reqs`）**
   - 创建需求（如 `REQ-001`），查看当前所处阶段（`s1_clarify` ~ `s8_accept`）、门禁状态与缺失项（`missing`）。
   - 满足门禁后由对应角色负责人点击推进阶段。
3. **澄清工作台（`/devhub/clarify`）**
   - 按模块与严重度（`blocking / high / medium / low`）查看或手动录入澄清条目、提问与假设。
   - 提交澄清决议（支持两级基线校验，并发修改冲突时自动触发 409 左右分栏合并）。
   - 支持手动标记 `applied` 回执。
4. **产物基线与评审（`/devhub/artifact`）**
   - 查看与编辑 `req_spec`、`api_contract`、`data_contract`、`ui_contract` 等结构化文档块。
   - 对块提交审阅意见（`review_submit`）、查看上游陈旧依赖并执行 rebase、支持导出 Markdown 与**离线 HTML 快照**。
5. **实施计划切片（`/devhub/plan`）**
   - 将设计契约拆解为无环的垂直切片（`impl_task`），检查非 `reuse` 变更点 100% 覆盖情况。
   - 冻结后如需变更，可发起 `change_request`（`v1.0 → v1.1`）。
6. **工作项工位（`/devhub/workitem`）**
   - 创建/认领前后端切片工位，绑定 Git Commit SHA 与 AC 验收项，自动回填实施回执块。
7. **个人访问令牌（`/devhub/tokens`）**
   - 签发与吊销 PAT（`dh_pat_...`），供 `devhub-cli` 或 AI MCP 接入使用（明文仅创建时展示一次）。

---

### 方式 2：AI 协同接入（MCP + Skill）

#### 第 1 步：签发 PAT 令牌

在 Web 工作台 **DevHub → 个人访问令牌** 创建 PAT，按需勾选 `scopes`：

| Scope | 说明 | AI 账号是否可用 |
|---|---|---|
| `read` | 读取需求、产物、代码符号与门禁状态（默认始终包含） | 可用 |
| `comment` | 发表追问、澄清评论与讨论 | 可用 |
| `write` | 写入澄清条目、产物草稿块（`origin=ai`）、切片计划与工位提交 | 可用 |
| `review` | 提交正式评审结论 | **AI 硬禁止** |
| `advance` | 推进流水线阶段 / 冻结基线 | **AI 硬禁止** |

> 最终生效权限为 `令牌 scopes ∩ 账号角色 ∩ actor_kind 限制`。

#### 第 2 步：在 IDE / Agent 中配置远程 `/mcp`

可使用 `devhub-cli` 一键生成各工具配置片段：

```bash
devhub-cli mcp --print-config \
  --server http://127.0.0.1:13000 \
  --token dh_pat_你的令牌 \
  --format antigravity   # 可选: claude | codex | cursor | antigravity
```

或在支持 Streamable HTTP MCP 的客户端中手动配置：

```json
{
  "mcpServers": {
    "devhub": {
      "url": "http://127.0.0.1:13000/mcp",
      "headers": {
        "Authorization": "Bearer dh_pat_你的令牌"
      }
    }
  }
}
```

#### 第 3 步：配合 `skills/devhub/` 使用子命令

将本仓库 [`skills/devhub/`](skills/devhub/SKILL.md) 加载到你的 AI 工具后，可直接使用以下子命令推进研发：

| 命令示例 | 适用阶段 | 说明 |
|---|---|---|
| `devhub help` / `devhub help audit` | 任意 | 查看速查表或单命令手册 |
| `devhub mcp` | 初始化 | 引导配置当前 AI 工具的远程 `/mcp` 与 PAT |
| `devhub audit REQ-001 @docs/prd.md` | `s1_clarify` | 审阅大需求 PRD、执行代码接地并生成差距表与澄清条目 |
| `devhub revise REQ-001 @docs/prd-v2.md` | 修订/升版 | 仅基于文档 Diff 增量复审，严守不改旧编号 |
| `devhub verify REQ-001` | `s1_clarify` | 对已有澄清条目执行三层质检（引用/符号/业务语言） |
| `devhub apply REQ-001` | `s1_clarify` | 拉取已澄清且无未回复追问的条目，回填 `req_spec` 并落 `applied` 回执 |
| `devhub design REQ-001` | `s3_design` | 起草接口/数据/UI 四层契约块并登记同需求上游依赖 |
| `devhub plan REQ-001` | `s4_plan` | 拆解垂直切片实施计划，校验变更点覆盖与依赖无环 |
| `devhub impl REQ-001 t_01` | `s5/s6` | 认领单个垂直切片、编码、验证并回填 commit |
| `devhub test REQ-001` | `s7/s8` | 生成 AC 100% 覆盖的测试用例与验收报告 |
| `devhub status REQ-001` | 任意 | 查看阶段进度、门禁 `missing` 清单、代码漂移与陈旧产物 |

#### 已注册的 16 个 MCP 工具

- **代码探测与漂移**：`repo_list`、`code_read`、`code_symbol`、`drift_check`
- **需求与产物读取**：`req_inspect`、`artifact_read`、`ctx_pack_get`
- **澄清与回填**：`clarify_upsert`、`resolve_add`、`block_apply`
- **设计、计划与工位**：`dep_manage`、`impl_task_upsert`、`work_item_action`
- **评审与流水线**：`review_submit`、`gate_check`、`stage_advance`

---

### 方式 3：终端命令行 `devhub-cli`（零 AI 依赖）

适用于习惯终端操作或在 CI/脚本中调用的研发人员：

```bash
# 1. 登录并保存配置到 ~/.devhub/config.json（也支持环境变量 DEVHUB_SERVER / DEVHUB_PAT）
devhub-cli login --server http://127.0.0.1:13000 --token dh_pat_你的令牌

# 2. 查看需求状态与门禁缺失项
devhub-cli status --req REQ-001

# 同步 Markdown 和引用的本地图片。图片放在 Markdown 同目录或其子目录，文件名的空格写成 %20。
# 预检不上传，确认覆盖输入 yes。外部链接不下载；单图限 25 MiB，合计 50 MiB。
devhub-cli sync --dry-run REQ-004 @docs/小包业务系统-V2-PRD.md
devhub-cli sync REQ-004 @docs/小包业务系统-V2-PRD.md
# 在已安装新版 Skill 的 AI 客户端中使用：$devhub sync REQ-004 @docs/小包业务系统-V2-PRD.md

# 3. 触发代码漂移探针
devhub-cli probe --req REQ-001

# 4. 手动回执某条澄清项已落地
devhub-cli ack --entry ent_01 --resolution res_01 --note "已人工合入规格文档"

# 5. 将本地 Git Commit 绑定到工作项与 AC
devhub-cli link-commit --item wi_01 --repo repo_01 --sha a1b2c3d --ac ac.1,ac.2 --verified

# 6. 打印 MCP 客户端接入配置
devhub-cli mcp --print-config --format cursor
```

---

## 四、八阶段流水线与门禁

```text
s1_clarify 澄清 → s2_freeze 冻结 → s3_design 设计 → s4_plan 实施计划
    → s5_impl_be / s6_impl_fe 前后端并行实现 → s7_test 测试 → s8_accept 验收
```

- **门禁驱动**：所有阶段流转均通过 `gate_check` 校验机器判据，不满足时返回明确的 `missing` 清单，禁止跳过。
- **冻结与升版**：`s2_freeze` 冻结后，需求文档不可随意篡改；后续变更需通过 `change_request` 升版（`v1.0 → v1.1`）并触发下游陈旧检测。

---

## 五、项目结构与核心文档

```text
devHub/
├── backend/                  # Go 1.26+ 后端服务（Gin + GORM + Goose + MCP Server + devhub-cli）
│   ├── cmd/app/              # 服务端入口
│   ├── cmd/devhub-cli/       # 独立命令行工具
│   ├── config/app.yaml       # 服务配置
│   ├── internal/module/      # 垂直业务模块（iam/workspace/clarify/artifact/mcpserver 等）
│   └── migrations/postgres/  # PostgreSQL 16+ Goose 迁移（00001 + 00002）
├── web/                      # Vue 3 Vben Admin 前端工作台（@vben/web-antd）
├── deploy/nginx.conf         # 前端与 /api、/mcp 反向代理配置
├── docker-compose.yml        # Docker 编排（复用宿主机原生 PostgreSQL）
├── skills/devhub/            # AI 协同工作流 Skill 与 6 份操作手册
├── BLUEPRINT.md              # v2.1 完整技术实施蓝图
├── AGENTS.md                 # AI 协作开发与验证规范
└── docs/                     # 架构借鉴与演进记录
```

延伸阅读：
- 完整架构与实施蓝图：[`BLUEPRINT.md`](BLUEPRINT.md)
- AI Skill 路由与操作手册：[`skills/devhub/SKILL.md`](skills/devhub/SKILL.md)
- 开发与验证规范：[`AGENTS.md`](AGENTS.md)
