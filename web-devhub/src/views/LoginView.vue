<template>
  <div class="min-h-dvh flex items-center justify-center p-6" style="background: var(--surface-1)">
    <div class="dh-card w-full max-w-[390px] flex flex-col gap-5 p-7">
      <div class="flex items-start justify-between">
        <div>
          <div class="flex items-center gap-2">
            <span
              class="inline-flex items-center justify-center w-7 h-7 mono text-[12px] font-bold"
              style="background: var(--accent); color: var(--accent-fg); border-radius: var(--radius-sm)"
            >
              DH
            </span>
            <h1 class="m-0 text-[18px] font-semibold">DevHub 研发协同工作台</h1>
          </div>
          <p class="mt-2 mb-0 text-[13px]" style="color: var(--ink-3)">
            中大型需求澄清 · 代码接地 · 契约评审 · 切片交付
          </p>
        </div>
        <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" @click="app.toggleUiStyle()">
          {{ app.uiStyle === 'mono' ? 'A' : 'B' }}
        </button>
      </div>

      <form class="flex flex-col gap-3.5" @submit.prevent="handleLogin">
        <div v-if="errorMsg" class="dh-alert dh-alert--danger">{{ errorMsg }}</div>

        <div class="flex flex-col gap-1.5">
          <label for="u" class="text-[12px] font-medium" style="color: var(--ink-2)">账号</label>
          <input
            id="u"
            v-model="username"
            class="dh-input"
            type="text"
            autocomplete="username"
            placeholder="请输入用户名（如 admin）"
            required
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="p" class="text-[12px] font-medium" style="color: var(--ink-2)">密码</label>
          <input
            id="p"
            v-model="password"
            class="dh-input"
            type="password"
            autocomplete="current-password"
            placeholder="请输入密码"
            required
          />
        </div>

        <button
          type="submit"
          class="dh-btn dh-btn--primary w-full h-9 mt-1"
          :disabled="loading"
        >
          {{ loading ? '登录中…' : '登录工作台' }}
        </button>
      </form>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { authApi } from '@/api/devhub';
import { setTokens } from '@/api/client';
import { useAppStore } from '@/stores/app';

const router = useRouter();
const route = useRoute();
const app = useAppStore();
const username = ref('admin');
const password = ref('');
const loading = ref(false);
const errorMsg = ref('');

async function handleLogin() {
  errorMsg.value = '';
  loading.value = true;
  try {
    const res = await authApi.login(username.value.trim(), password.value);
    setTokens(res.access_token, res.refresh_token);
    await app.bootstrap();
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/';
    router.replace(redirect);
  } catch (e: any) {
    errorMsg.value = e?.message || '登录失败，请检查账号或密码';
  } finally {
    loading.value = false;
  }
}
</script>
