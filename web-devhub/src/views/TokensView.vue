<template>
  <div class="page-wrap">
    <div class="page-head">
      <div>
        <h1>个人访问令牌（PAT）与 MCP 接入</h1>
        <p class="muted" style="margin: 4px 0 0; font-size: 13px">
          用于 `devhub-cli` 或 Claude / Cursor / Antigravity 远程 `/mcp` 接入；明文令牌仅签发时展示一次。
        </p>
      </div>
      <button type="button" class="btn btn--primary" @click="createOpen = true">+ 签发新令牌</button>
    </div>

    <div v-if="freshToken" class="alert alert--ok" style="margin-bottom: 18px">
      <div class="row row--between" style="margin-bottom: 6px">
        <strong>新 PAT 已签发（请立即复制，刷新后将不可再见）</strong>
        <button type="button" class="btn btn--sm" @click="copy(freshToken)">复制令牌</button>
      </div>
      <pre class="code-box">{{ freshToken }}</pre>
      <div style="margin-top: 10px">
        <div class="section-label">MCP 客户端接入配置（直接复制到 mcp_config.json）</div>
        <pre class="code-box">{{ mcpSnippet }}</pre>
      </div>
    </div>

    <div class="card" style="padding: 0; overflow: hidden">
      <table class="grid-table">
        <thead>
          <tr>
            <th>令牌名称</th>
            <th>权限范围 (scopes)</th>
            <th style="width: 170px">创建时间</th>
            <th style="width: 100px">状态</th>
            <th style="width: 100px">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="!tokens.length">
            <td colspan="5" class="empty-box">暂无个人访问令牌。</td>
          </tr>
          <tr v-for="t in tokens" :key="t.id">
            <td style="font-weight: 500">{{ t.name }} <span class="mono muted">({{ t.id }})</span></td>
            <td>
              <div class="row row--wrap" style="gap: 4px">
                <span v-for="s in t.scopes" :key="s" class="tag mono">{{ s }}</span>
              </div>
            </td>
            <td class="mono muted" style="font-size: 12px">{{ (t.created_at || '').slice(0, 19).replace('T', ' ') }}</td>
            <td>
              <span class="tag" :class="t.revoked_at ? 'tag--sev-blocking' : 'tag--applied'">
                {{ t.revoked_at ? '已吊销' : '有效' }}
              </span>
            </td>
            <td>
              <button v-if="!t.revoked_at" type="button" class="btn btn--sm btn--danger" @click="revoke(t.id)">
                吊销
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Create Token Modal -->
    <div v-if="createOpen" class="modal-backdrop" @click.self="createOpen = false">
      <div class="modal-box">
        <div class="modal-head">
          <h3>签发个人访问令牌</h3>
          <button type="button" class="btn btn--ghost btn--sm" @click="createOpen = false">×</button>
        </div>
        <div class="field">
          <label>令牌名称</label>
          <input v-model="tokenName" class="input" placeholder="如：cursor-mcp-local" />
        </div>
        <div class="field">
          <label>权限范围（最终取 令牌 scopes ∩ 账号角色 ∩ actor_kind 限制）</label>
          <div class="row row--wrap" style="gap: 10px; margin-top: 4px">
            <label v-for="sc in allScopes" :key="sc" class="row" style="gap: 5px; cursor: pointer">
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
        <div class="row" style="justify-content: flex-end">
          <button type="button" class="btn" @click="createOpen = false">取消</button>
          <button type="button" class="btn btn--primary" @click="createToken">签发</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { devhubApi, type PATRecord } from '@/api/devhub';
import { appStore } from '@/stores/app';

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
    appStore.notify('PAT 签发成功');
    await load();
  } catch (e: any) {
    appStore.notify(e?.message || '签发失败', 'danger');
  }
}

async function revoke(id: string) {
  try {
    await devhubApi.revokeToken(id);
    appStore.notify('令牌已吊销');
    await load();
  } catch (e: any) {
    appStore.notify(e?.message || '吊销失败', 'danger');
  }
}

function copy(text: string) {
  navigator.clipboard?.writeText(text);
  appStore.notify('已复制到剪贴板');
}

onMounted(load);
</script>
