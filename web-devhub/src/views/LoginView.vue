<template>
  <div class="login-bg min-h-dvh flex items-center justify-center p-6">
    <div class="dh-card w-full max-w-[400px] flex flex-col gap-6 p-8" style="box-shadow: var(--shadow-modal)">
      <div class="flex items-start justify-between">
        <div>
          <div class="flex items-center gap-2.5">
            <span
              class="inline-flex items-center justify-center w-8 h-8 mono text-[12px] font-bold shadow-xs"
              style="background: var(--accent-grad); color: var(--accent-fg); border-radius: var(--radius)"
            >
              DH
            </span>
            <h1 class="m-0 text-[19px] font-semibold tracking-tight">DevHub</h1>
          </div>
          <p class="mt-2.5 mb-0 text-[13px]" style="color: var(--ink-3)">
            中大型需求多角色研发协同工作台
          </p>
        </div>
        <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" @click="app.toggleUiStyle()">
          {{ app.uiStyle === 'modern' ? '现代' : '极简' }}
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

<style scoped>
.login-bg {
  background:
    radial-gradient(600px circle at 20% 15%, var(--accent-soft), transparent 60%),
    radial-gradient(500px circle at 85% 85%, var(--accent-soft), transparent 55%),
    var(--canvas);
}
</style>
