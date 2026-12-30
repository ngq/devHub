<template>
  <main class="login-bg">
    <header class="flex items-center justify-between gap-4">
      <span class="inline-flex items-center gap-2.5 text-[17px] font-semibold tracking-tight">
        <span class="brand"><Layers :size="20" /></span>DevHub
      </span>
      <AppearanceButton label />
    </header>
    <section class="login-box">
      <h1>登录工作台</h1>
      <p class="mt-2 text-[var(--ink-3)]">使用团队账号继续协作</p>
      <form class="flex flex-col gap-5 mt-7" @submit.prevent="handleLogin">
        <div v-if="errorMsg" class="dh-alert dh-alert--danger" role="alert">{{ errorMsg }}</div>

        <div class="flex flex-col gap-1.5">
          <label for="u">账号</label>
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
          <label for="p">密码</label>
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

        <button type="submit" class="dh-btn dh-btn--primary w-full mt-1" :disabled="loading">
          {{ loading ? '登录中…' : '登录' }}<ArrowRight v-if="!loading" :size="16" />
        </button>
      </form>
    </section>
  </main>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { Layers, ArrowRight } from 'lucide-vue-next';
import AppearanceButton from '@/components/AppearanceButton.vue';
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
  if (loading.value) return;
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
  min-height: 100dvh;
  display: grid;
  grid-template-rows: auto 1fr;
  padding: clamp(16px, 3vw, 40px);
}
.brand {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  background: var(--accent);
  color: var(--accent-fg);
  border-radius: 9px;
}
.login-box {
  align-self: center;
  margin: 36px auto clamp(36px, 10vh, 112px);
  width: min(100%, 414px);
  padding: clamp(22px, 5vw, 36px);
  background: var(--surface-0);
  border: 1px solid var(--rule);
  border-radius: 16px;
}
h1 {
  font-size: 25px;
  font-weight: 600;
  letter-spacing: -0.025em;
}
label {
  font-weight: 500;
  font-size: 13px;
  color: var(--ink-body);
}
form .dh-input,
form .dh-btn {
  font-size: 14px;
  height: 44px;
}
</style>
