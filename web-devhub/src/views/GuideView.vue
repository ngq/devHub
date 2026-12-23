<template>
  <div class="max-w-[960px] w-full mx-auto px-8 py-8 flex flex-col gap-6">
    <!-- Header -->
    <div class="flex items-end justify-between flex-wrap gap-3 pb-4" style="border-bottom: 1px solid var(--rule)">
      <div>
        <div class="flex items-center gap-2 mb-1">
          <span class="dh-tag dh-tag--accent">使用文档</span>
          <span class="mono text-[11.5px]" style="color: var(--ink-3)">DevHub v2.1</span>
        </div>
        <h1 class="m-0 text-[24px] font-semibold tracking-tight">DevHub 研发协同平台使用指南</h1>
        <p class="mt-1 mb-0 text-[13.5px]" style="color: var(--ink-3)">
          面向中大型复杂需求 · 零 AI 依赖完整可用，接入方式 A（IDE MCP）或方式 B（Web AI）倍速提效。
        </p>
      </div>
      <div class="flex items-center gap-2 flex-wrap">
        <a href="/devhub-skill.zip" download="devhub-skill.zip" class="dh-btn dh-btn--sm">下载 AI Skill (.zip)</a>
        <router-link to="/workspace" class="dh-btn dh-btn--sm">前往配置仓库</router-link>
        <router-link to="/tokens" class="dh-btn dh-btn--sm">配置 PAT / 模型</router-link>
        <router-link to="/reqs/new" class="dh-btn dh-btn--primary dh-btn--sm">新建需求</router-link>
      </div>
    </div>

    <!-- Quick Start 4-Step Visual Flow -->
    <div class="grid grid-cols-1 md:grid-cols-4 gap-3">
      <router-link to="/workspace" class="dh-card dh-card--interactive p-4 flex flex-col gap-1.5">
        <span class="mono text-[11px] font-semibold" style="color: var(--accent)">STEP 01</span>
        <span class="font-semibold text-[14px]">登记 Git 仓库</span>
        <span class="text-[12px]" style="color: var(--ink-3)">填远程 HTTPS 地址与只读 Token，自动拉取全部分支</span>
      </router-link>
      <router-link to="/reqs/new" class="dh-card dh-card--interactive p-4 flex flex-col gap-1.5">
        <span class="mono text-[11px] font-semibold" style="color: var(--accent)">STEP 02</span>
        <span class="font-semibold text-[14px]">全屏编写 PRD</span>
        <span class="text-[12px]" style="color: var(--ink-3)">所见即所得智能文档，支持模板、导入 .md 与大纲跳转</span>
      </router-link>
      <router-link to="/tokens" class="dh-card dh-card--interactive p-4 flex flex-col gap-1.5">
        <span class="mono text-[11px] font-semibold" style="color: var(--accent)">STEP 03</span>
        <span class="font-semibold text-[14px]">对照代码生成澄清</span>
        <span class="text-[12px]" style="color: var(--ink-3)">方式 A（IDE MCP）或方式 B（Web SSE 实时读源码）</span>
      </router-link>
      <router-link to="/" class="dh-card dh-card--interactive p-4 flex flex-col gap-1.5">
        <span class="mono text-[11px] font-semibold" style="color: var(--accent)">STEP 04</span>
        <span class="font-semibold text-[14px]">拍板 → 契约 → 交付</span>
        <span class="text-[12px]" style="color: var(--ink-3)">澄清拍板、三栏契约评审、Wave 切片、工位看板与门禁</span>
      </router-link>
    </div>

    <!-- Full Markdown Guide Content -->
    <div class="dh-card p-7">
      <MarkdownView :content="guideMarkdown" />
    </div>
  </div>
</template>

<script setup lang="ts">
import MarkdownView from '@/components/ui/MarkdownView.vue';

const guideMarkdown = `## 一、DevHub 适合什么场景？

- **聚焦中大型复杂需求**：跨模块、跨前后端、涉及存量代码改造、需要多角色对齐与长期追溯的需求进入 DevHub；日常小改动直接开发即可。
- **核心主干**：\`原始 PRD\` → \`对照真实源码澄清拍板\` → \`冻结规格与技术契约\` → \`拆垂直切片交接开发\` → \`Commit 与 AC 验收\`。
- **人机平等（Human-AI Parity）**：
  - **纯人工完整可用**：全部流程均可在 Web 工作台或终端 \`devhub-cli\` 手动完成；
  - **AI 加速不越权**：AI 写入永远标记为 \`origin = ai\`，**严禁覆盖人工确认块、严禁自评、严禁推进流水线阶段**。

---

## 二、5 分钟完整使用流程

### 第 1 步：创建工作区并登记 Git 只读仓库
进入左侧 **「工作区与仓库」**：
1. 点击 **「+ 新建工作区」**（例如按产品线或研发团队命名）；
2. 点击 **「+ 登记 Git 仓库」**，推荐选择 **「远程 HTTPS 只读拉取」**：
   - 填写 GitHub / GitLab / Gitee / Gitea 的仓库 HTTPS 地址；
   - 私有库填入只读 Access Token（仅存后端，绝不回传前端）；
   - 系统会在服务端自动拉取只读裸镜像（\`git clone --bare\`），点击 **「查看分支」** 即可看到全部分支与 Tag。

### 第 2 步：全屏智能文档编写需求（PRD）
点击 **「+ 新建需求」** 进入全屏所见即所得智能文档（飞书文档 / Notion 体验）：
- 直接输入 \`# \`、\`## \`、\`- \`、\`- [ ] \`（任务清单）、\`> \`、\` \\\`\\\`\\\` \` 即时渲染，也可使用顶部悬浮工具栏插入表格或一键套用 **「PRD 模板」** / **「导入 .md」**；
- 创建后进入需求的 **「需求文档 (PRD)」** 页，左侧自动生成可点击跳转的实时大纲，按 \`⌘S\` 随时保存。

### 第 3 步：基于「PRD + 指定分支源码」生成澄清疑点（两种方式任选）

| 方式 | 适用人群 | 操作步骤 |
|---|---|---|
| **方式 A：IDE / Agent + MCP** | 研发 / 架构师（复用本地 IDE 订阅，零额外 API 费用） | 1. 在 **「PAT & MCP」** 签发带 \`read + write\` 权限的 PAT，一键复制 MCP JSON 配入 Claude / Cursor / Antigravity<br>2. 在左侧栏一键复制当前需求指令（如 \`devhub audit REQ-001\`）发给 AI 即可自动读 PRD 与代码并回填澄清条目 |
| **方式 B：Web 内置 AI 审阅（SSE 实时流）** | 产品经理 / 业务方（零 IDE 门槛，浏览器点按钮即跑） | 1. 在 **「PAT & MCP」** 顶部填入任意 OpenAI 兼容模型（DeepSeek / 通义千问 / OpenAI / Ollama）的 \`Base URL + Model + API Key\` 并启用<br>2. 在 **「需求文档 (PRD)」** 顶栏像 GitHub 一样选择 **目标仓库 + 基准分支（如 \`dev\` / \`release/v2.0\`）**<br>3. 点击 **「AI 分析生成澄清」**，弹窗实时推送 AI 正在读取的源码文件并自动落库 |

### 第 4 步：澄清工作台高效拍板
进入 **「澄清工作台」**：
- **顶部模块分组条**：按业务模块查看 \`已澄清/总数\` 进度与 \`待回复\` 提醒，可展开 **「假设」** 抽屉确认或驳回 AI 假设；
- **左侧队列**：支持状态标签（待处理 / 未澄清 / 已过期 / 待回复 / 已澄清 / 全部）、严重度（阻塞 / 高 / 中 / 低）与落地状态筛选；
- **右侧详情与快捷键**：
  - 按 \`/\` 聚焦搜索框，\`J / K\` 上下切换条目，\`⌘↵\` 提交结论并自动跳下一条；
  - 若问题正文中包含 \`方案 A：...\` / \`方案 B：...\`，系统会自动提取为 **一键采纳按钮**；
  - 支持多人并发编辑保护：若基线已被他人更新，自动弹出 **409 行级 Diff 对照框**，防止互相覆盖；
  - 澄清确认后可勾选多条批量点 **「批量标记已落地 (applied)」**，或由 AI 执行 \`devhub apply REQ-001\` 自动回填基线。

### 第 5 步：三栏契约评审、Wave 实施切片与工位看板
1. **产物与评审**：左侧切换产物（\`req_spec\` / \`api_contract\` / \`data_contract\` / \`ui_contract\`）与块目录 TOC，中间阅读渲染后的 Markdown 文档（点击编辑进入整屏智能文档），右侧提交评审结论；支持导出 **Markdown** 与 **离线 HTML 快照**。
2. **实施切片（\`s4_plan\`）**：按前置依赖自动分层为 **Wave 0 / Wave 1 / Wave 2** 并行列，顶部自动高亮尚未被切片覆盖的代码变更点；冻结后如需修订，可发起 **变更请求（\`v1.0 → v1.1\`）**。
3. **工位看板（\`s5–s8\`）**：四列 Kanban（待认领 / 开发中 / 已提交回执 / 已验收），认领切片后绑定 Git Commit SHA 与 AC 编号，提交自动生成实施回执。
4. **漂移与验收**：一键运行代码漂移探针，确认某文件改动不影响需求时可登记文件级豁免，并查看 AC 测试覆盖矩阵。

### 第 6 步：8 阶段机器门禁推进
在左侧栏点击 **「门禁检查与推进」**，系统会实时检查下一阶段的所有机器判据：
\`\`\`text
S1 澄清 → S2 冻结 → S3 设计 → S4 计划 → S5 后端实现 → S6 前端实现 → S7 测试 → S8 验收
\`\`\`
只有门禁全部通过（\`missing\` 为空）时，才可由对应负责人推进到下一阶段。

---

## 三、常用 AI Skill 与 CLI 命令速查

### IDE AI Skill 子命令（方式 A）
\`\`\`text
devhub audit REQ-001         # 审阅 PRD + 代码接地，生成澄清条目与变更点
devhub verify REQ-001        # 三层质检（引用行号 / 符号 / 禁研发黑话）
devhub apply REQ-001         # 拉取已澄清条目回填 req_spec 并落 applied 回执
devhub design REQ-001        # 起草四层技术契约块
devhub plan REQ-001          # 拆解无环垂直切片实施计划
devhub impl REQ-001 t_01     # 认领并实现单个垂直切片、绑定 Commit
devhub test REQ-001          # 生成 AC 100% 覆盖的测试用例与报告
devhub status REQ-001        # 查询阶段进度、门禁缺失项与代码漂移
\`\`\`

### 终端命令行 \`devhub-cli\`（零 AI 依赖）
\`\`\`bash
devhub-cli login --server http://100.80.19.0:13000 --token dh_pat_你的令牌
devhub-cli status --req REQ-001
devhub-cli probe --req REQ-001
devhub-cli link-commit --item wi_01 --repo repo_01 --sha a1b2c3d --ac ac.1,ac.2 --verified
devhub-cli mcp --print-config --format cursor
\`\`\`

---

## 四、外观与后台入口提示

- **双风格切换**：左侧边栏底部可随时切换 **「现代」（Linear / 飞书风）** 与 **「极简」（spec-clarify 黑白瑞士网格风）**，并独立切换浅色 / 深色 / 跟随系统；
- **系统后台管理**：左下角齿轮图标可新开独立管理后台（\`:13001\`），用于管理用户账号、角色权限与审计日志。
`;
</script>
