<template>
  <div class="max-w-[1160px] w-full mx-auto px-6 py-6 flex flex-col gap-5">
    <div class="flex items-center justify-between flex-wrap gap-3 pb-3.5" style="border-bottom: 1px solid var(--rule)">
      <div>
        <h1 class="m-0 text-[20px] font-semibold">个人访问令牌（PAT）与 MCP 接入</h1>
        <p class="mt-1 mb-0 text-[13px]" style="color: var(--ink-3)">
          用于 `devhub-cli` 或 Claude / Cursor / Antigravity 远程 `/mcp` 接入；明文仅签发时展示一次。
        </p>
      </div>
      <button type="button" class="dh-btn dh-btn--primary" @click="createOpen = true">+ 签发新令牌</button>
    </div>

    <div v-if="freshToken" class="dh-alert dh-alert--ok flex flex-col gap-2.5">
      <div class="flex items-center justify-between">
        <strong>新 PAT 已签发（请立即复制，刷新后不可再见）</strong>
        <div class="flex gap-1.5">
          <button type="button" class="dh-btn dh-btn--sm" @click="copy(freshToken)">复制令牌</button>
          <button type="button" class="dh-btn dh-btn--sm" @click="copy(mcpSnippet)">复制 MCP 配置</button>
        </div>
      </div>
      <pre class="mono text-[12px] p-2.5 m-0 rounded" style="background: var(--surface-0); border: 1px solid var(--rule)">{{ freshToken }}</pre>
      <pre class="mono text-[12px] p-2.5 m-0 rounded" style="background: var(--surface-0); border: 1px solid var(--rule)">{{ mcpSnippet }}</pre>
    </div>

    <div class="dh-card flex flex-col gap-2.5">
      <span class="text-[12px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
        我的令牌 ({{ tokens.length }})
      </span>
      <div v-if="!tokens.length" class="text-[13px]" style="color: var(--ink-3)">暂无个人访问令牌。</div>
      <div
        v-for="t in tokens"
        :key="t.id"
        class="p-3 border flex items-center justify-between flex-wrap gap-2"
        style="border-color: var(--rule); border-radius: var(--radius)"
      >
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
          <button v-if="!t.revoked_at" type="button" class="dh-btn dh-btn--sm dh-btn--danger" @click="revoke(t.id)">
            吊销
          </button>
        </div>
      </div>
    </div>

    <UiDialog :open="createOpen" title="签发个人访问令牌" @update:open="createOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">令牌名称</label>
          <input v-model="tokenName" class="dh-input" placeholder="如：cursor-mcp-local" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">
            权限范围（最终生效 = scopes ∩ 账号角色 ∩ actor_kind 限制）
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
          <button type="button" class="dh-btn dh-btn--primary" @click="createToken">签发</button>
        </div>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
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

function toggleScope(sc: string) {
  if (sc === 'read') return;
  if (selectedScopes.value.includes(sc)) {
    selectedScopes.value = selectedScopes.value.filter((s) => s !== sc);
  } else {
    selectedScopes.value.push(sc);
  }
}

async function load() {
  const res = await devhubApi.listMyTokens();
  tokens.value = res.items || [];
}

async function createToken() {
  if (!tokenName.value.trim()) return;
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
