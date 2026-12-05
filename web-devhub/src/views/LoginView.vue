<template>
  <div class="login-stage">
    <div class="login-card">
      <div class="login-head">
        <div class="row">
          <span class="brand__mark" style="width: 26px; height: 26px; font-size: 12px">DH</span>
          <h1>DevHub 研发协同工作台</h1>
        </div>
        <p class="muted" style="margin: 6px 0 0; font-size: 13px">
          面向中大型复杂需求 · 澄清 / 代码接地 / 契约评审 / 切片交付
        </p>
      </div>

      <form class="login-form" @submit.prevent="handleLogin">
        <div v-if="errorMsg" class="alert alert--danger">{{ errorMsg }}</div>

        <div class="field">
          <label for="u">账号</label>
          <input
            id="u"
            v-model="username"
            class="input"
            type="text"
            autocomplete="username"
            placeholder="请输入用户名（如 admin）"
            required
          />
        </div>

        <div class="field">
          <label for="p">密码</label>
          <input
            id="p"
            v-model="password"
            class="input"
            type="password"
            autocomplete="current-password"
            placeholder="请输入密码"
            required
          />
        </div>

        <button type="submit" class="btn btn--primary" style="width: 100%; height: 36px" :disabled="loading">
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
import { appStore } from '@/stores/app';

const router = useRouter();
const route = useRoute();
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
    await appStore.bootstrap();
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/clarify';
    router.replace(redirect);
  } catch (e: any) {
    errorMsg.value = e?.message || '登录失败，请检查账号或密码';
  } finally {
    loading.value = false;
  }
}
</script>

<style scoped>
.login-stage {
  min-height: 100dvh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: var(--surface-1);
}
.login-card {
  width: 100%;
  max-width: 380px;
  background: var(--surface-0);
  border: 1px solid var(--rule-strong);
  border-radius: var(--radius);
  padding: 28px 24px;
  display: flex;
  flex-direction: column;
  gap: 20px;
}
.login-head h1 {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
}
.login-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
</style>
