<template>
  <div class="access max-w-[1024px] w-full mx-auto flex flex-col gap-6">
    <div>
      <h1 class="m-0 text-[24px] font-semibold tracking-tight">AI 与访问令牌</h1>
      <p class="mt-1 mb-0 text-[13.5px]" style="color: var(--ink-3)">
        配置网页审阅模型，或签发个人令牌，让开发工具连接 DevHub。
      </p>
    </div>

    <!-- Method B: Web Built-in OpenAI-Compatible LLM Config -->
    <div class="dh-card flex flex-col gap-4">
      <div class="flex items-center justify-between flex-wrap gap-2">
        <div>
          <div class="flex items-center gap-2">
            <Bot :size="18" />
            <h2>网页 AI 审阅</h2>
          </div>
          <p class="mt-1 mb-0 text-[12.5px]" style="color: var(--ink-3)">
            支持 DeepSeek、通义千问、OpenAI、OneAPI 或本地 Ollama；配置后在「需求文档 (PRD)」可一键结合指定 Git
            分支源码生成澄清项。
          </p>
        </div>
        <label class="flex items-center gap-2 text-[13px] cursor-pointer">
          <input v-model="llm.enabled" type="checkbox" :disabled="pending || !!modelError || savingLLM" />
          <span>启用 Web AI 审阅</span>
        </label>
      </div>

      <div v-if="modelError" role="alert" class="dh-alert dh-alert--danger">
        {{ modelError }} <button class="dh-btn dh-btn--sm" @click="load">重试</button>
      </div>
      <div v-else-if="pending" role="status" class="text-[var(--ink-3)]">正在读取模型设置…</div>
      <div v-else class="grid grid-cols-1 lg:grid-cols-3 gap-3">
        <div class="flex flex-col gap-1">
          <label for="api-url">API 地址</label>
          <input
            id="api-url"
            v-model="llm.base_url"
            class="dh-input mono"
            placeholder="https://api.deepseek.com/v1"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">模型名称 (Model)</label>
          <input v-model="llm.model" class="dh-input mono" placeholder="deepseek-chat / gpt-4o-mini" />
        </div>
        <div class="flex flex-col gap-1">
          <label for="api-key">API Key {{ llm.has_api_key ? '（留空保持不变）' : '' }}</label>
          <input id="api-key" v-model="llm.api_key" class="dh-input mono" type="password" placeholder="sk-..." />
        </div>
      </div>

      <div class="flex justify-end">
        <button
          type="button"
          class="dh-btn dh-btn--primary"
          :disabled="pending || !!modelError || savingLLM"
          @click="saveLLM"
        >
          {{ savingLLM ? '保存中…' : '保存模型配置' }}
        </button>
      </div>
    </div>

    <!-- Method A: PAT & MCP -->
    <div class="dh-card flex flex-col gap-4">
      <div class="flex items-center justify-between flex-wrap gap-2">
        <div>
          <div class="flex items-center gap-2">
            <KeyRound :size="18" />
            <h2>个人访问令牌</h2>
          </div>
          <p class="mt-1 mb-0 text-[12.5px]" style="color: var(--ink-3)">
            用于 devhub-cli 或通过 MCP 连接开发工具。令牌明文仅在签发时展示一次。
          </p>
        </div>
        <div class="flex items-center gap-2 flex-wrap">
          <button type="button" class="dh-btn dh-btn--primary" @click="createOpen = true">+ 签发新令牌</button>
        </div>
      </div>

      <!-- Companion Skill Install Strip -->
      <div
        class="p-3.5 flex flex-col gap-2"
        style="background: var(--surface-1); border: 1px solid var(--rule); border-radius: var(--radius)"
      >
        <div class="flex items-center justify-between flex-wrap gap-2">
          <div class="flex flex-wrap items-center gap-2 text-[13px]">
            <Package class="w-4 h-4" style="color: var(--accent)" />
            <span class="font-medium">配套 AI Skill 规范包（可选但强烈推荐）</span>
            <span class="dh-tag mono">devhub/SKILL.md + 9 份手册</span>
          </div>
          <div class="flex items-center gap-1.5">
            <button type="button" class="dh-btn dh-btn--sm" @click="copy(skillInstallCmd)">
              复制一键安装命令
            </button>
            <a href="/devhub-skill.zip" download="devhub-skill.zip" class="dh-btn dh-btn--sm">下载压缩包</a>
          </div>
        </div>
        <p class="m-0 text-[12px]" style="color: var(--ink-3)">
          解压后将 <code class="mono">devhub/</code> 目录放入对应工具的 skills 目录（Claude Code:
          <code class="mono">~/.claude/skills/</code> · Cursor: <code class="mono">~/.cursor/skills/</code> ·
          Codex: <code class="mono">~/.codex/skills/</code> · Antigravity:
          <code class="mono">~/.gemini/config/skills/</code>），即可直接用
          <code class="mono">devhub audit / apply / plan / impl</code> 完整工作流。
        </p>
        <pre
          class="mono text-[11.5px] px-2.5 py-2 m-0 overflow-x-auto"
          style="
            background: var(--surface-0);
            border: 1px solid var(--rule);
            border-radius: var(--radius-sm);
            color: var(--ink-2);
          "
          >{{ skillInstallCmd }}</pre
        >
      </div>

      <div v-if="freshToken" class="dh-alert dh-alert--ok flex flex-col gap-2.5">
        <div class="flex items-center justify-between flex-wrap gap-3">
          <strong>新 PAT 已签发（请立即复制，刷新后不可再见）</strong>
          <div class="flex gap-1.5">
            <button type="button" class="dh-btn dh-btn--sm" @click="copy(freshToken)">复制令牌</button>
            <button type="button" class="dh-btn dh-btn--sm" @click="copy(mcpSnippet)">复制 MCP 配置</button>
          </div>
        </div>
        <pre
          class="mono text-[12px] p-2.5 m-0 rounded"
          style="background: var(--surface-0); border: 1px solid var(--rule)"
          >{{ freshToken }}</pre
        >
        <pre
          class="mono text-[12px] p-2.5 m-0 rounded"
          style="background: var(--surface-0); border: 1px solid var(--rule)"
          >{{ mcpSnippet }}</pre
        >
      </div>

      <div v-if="tokenError" role="alert" class="dh-alert dh-alert--danger">
        {{ tokenError }} <button class="dh-btn dh-btn--sm" @click="load">重试</button>
      </div>
      <div v-else-if="pending" role="status">正在读取令牌…</div>
      <div v-else-if="!tokens.length" class="text-[13px] py-4 text-center" style="color: var(--ink-3)">
        暂无个人访问令牌。
      </div>
      <div v-for="t in tokens" :key="t.id" class="token-row flex items-center justify-between flex-wrap gap-2">
        <div>
          <div class="font-medium text-[14px]">
            {{ t.name }} <span class="mono text-[11px]" style="color: var(--ink-3)">({{ t.id }})</span>
          </div>
          <div class="flex items-center flex-wrap gap-1 mt-1">
            <span v-for="s in t.scopes" :key="s" class="dh-tag mono">{{ s }}</span>
            <span class="mono text-[11px] ml-2" style="color: var(--ink-4)">
              {{ (t.created_at || '').slice(0, 19).replace('T', ' ') }}
            </span>
          </div>
        </div>
        <div class="flex items-center gap-2">
          <span class="dh-tag" :class="t.revoked_at ? 'dh-tag--blocking' : 'dh-tag--applied'">
            {{ t.revoked_at ? '已吊销' : '有效' }}
          </span>
          <button
            v-if="!t.revoked_at"
            type="button"
            class="dh-btn dh-btn--sm dh-btn--danger"
            @click="revoke(t.id)"
          >
            吊销
          </button>
        </div>
      </div>
    </div>

    <UiDialog :open="createOpen" title="签发个人访问令牌" @update:open="createOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="flex flex-col gap-1">
          <label for="token-name">令牌名称</label>
          <input id="token-name" v-model="tokenName" class="dh-input" placeholder="如：cursor-mcp-local" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">
            权限范围（默认含 read；audit / apply / plan / impl 需勾选 read + write；最终生效 = scopes ∩ 账号角色 ∩
            actor_kind）
          </label>
          <div class="flex flex-wrap gap-3">
            <label v-for="sc in allScopes" :key="sc" class="flex items-center gap-1.5 text-[13px] cursor-pointer">
              <input
                type="checkbox"
                :checked="selectedScopes.includes(sc)"
                :disabled="sc === 'read'"
                @change="toggleScope(sc)"
              />
              <span class="mono">{{ sc }}</span>
            </label>
          </div>
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="createOpen = false">取消</button>
          <button
            type="button"
            class="dh-btn dh-btn--primary"
            :disabled="issuing || !tokenName.trim()"
            @click="createToken"
          >
            {{ issuing ? '签发中…' : '签发' }}
          </button>
        </div>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import { Bot, KeyRound, Package } from 'lucide-vue-next';
import { devhubApi, type PATRecord } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const app = useAppStore();
const tokens = ref<PATRecord[]>([]);
const createOpen = ref(false);
const tokenName = ref('');
const allScopes = ['read', 'comment', 'write', 'review', 'advance'];
const selectedScopes = ref<string[]>(['read', 'comment', 'write']);
const freshToken = ref('');

const savingLLM = ref(false);
const issuing = ref(false);
const pending = ref(false);
const tokenError = ref('');
const modelError = ref('');
const llm = reactive({
  name: 'default',
  base_url: 'https://api.openai.com/v1',
  api_key: '',
  has_api_key: false,
  model: 'gpt-4o-mini',
  enabled: true,
});

const mcpSnippet = computed(() =>
  JSON.stringify(
    {
      mcpServers: {
        devhub: {
          url: `${window.location.origin}/mcp`,
          headers: { Authorization: `Bearer ${freshToken.value}` },
        },
      },
    },
    null,
    2,
  ),
);

const skillInstallCmd = computed(
  () =>
    `curl -fsSL ${window.location.origin}/devhub-skill.zip -o /tmp/devhub-skill.zip && mkdir -p ~/.claude/skills && unzip -o /tmp/devhub-skill.zip -d ~/.claude/skills`,
);

function toggleScope(sc: string) {
  if (sc === 'read') return;
  if (selectedScopes.value.includes(sc)) {
    selectedScopes.value = selectedScopes.value.filter((s) => s !== sc);
  } else {
    selectedScopes.value.push(sc);
  }
}

async function load() {
  if (pending.value) return;
  pending.value = true;
  tokenError.value = modelError.value = '';
  const [list, model] = await Promise.allSettled([devhubApi.listMyTokens(), devhubApi.getLLMConfig()]);
  pending.value = false;
  if (list.status === 'fulfilled') tokens.value = list.value.items || [];
  else tokenError.value = list.reason?.message || '令牌列表加载失败';
  if (model.status === 'rejected') modelError.value = model.reason?.message || '模型设置加载失败';
  else if (model.value) {
    const lRes = model.value;
    llm.name = lRes.name || 'default';
    llm.base_url = lRes.base_url || 'https://api.openai.com/v1';
    llm.model = lRes.model || 'gpt-4o-mini';
    llm.enabled = lRes.enabled;
    llm.has_api_key = Boolean(lRes.has_api_key);
    llm.api_key = '';
  }
}

async function saveLLM() {
  savingLLM.value = true;
  try {
    const saved = await devhubApi.saveLLMConfig({
      name: llm.name,
      base_url: llm.base_url,
      api_key: llm.api_key,
      model: llm.model,
      enabled: llm.enabled,
    });
    llm.has_api_key = Boolean(saved.has_api_key);
    llm.api_key = '';
    app.notify('Web AI 模型配置已保存');
  } catch (e: any) {
    app.notify(e?.message || '保存失败', 'danger');
  } finally {
    savingLLM.value = false;
  }
}

async function createToken() {
  if (issuing.value || !tokenName.value.trim()) return;
  issuing.value = true;
  try {
    const res = await devhubApi.createToken({
      name: tokenName.value.trim(),
      scopes: selectedScopes.value,
    });
    freshToken.value = res.token;
    createOpen.value = false;
    tokenName.value = '';
    app.notify('PAT 签发成功');
    await load();
  } catch (e: any) {
    app.notify(e?.message || '签发失败', 'danger');
  } finally {
    issuing.value = false;
  }
}

async function revoke(id: string) {
  try {
    await devhubApi.revokeToken(id);
    app.notify('令牌已吊销');
    await load();
  } catch (e: any) {
    app.notify(e?.message || '吊销失败', 'danger');
  }
}

function copy(text: string) {
  navigator.clipboard?.writeText(text);
  app.notify('已复制到剪贴板');
}

onMounted(load);
</script>
<style scoped>
.access {
  padding: var(--page-pad);
  overflow-wrap: anywhere;
}
h2 {
  font-size: 18px;
  font-weight: 600;
}
label {
  font-size: 13px;
  color: var(--ink-2);
}
pre {
  max-width: 100%;
  overflow-x: auto;
}
.token-row {
  min-height: var(--row-height);
  border-top: 1px solid var(--rule);
  padding-top: 12px;
}
</style>
