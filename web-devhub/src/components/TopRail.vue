<template>
  <header
    class="h-[var(--rail-height)] sticky top-0 z-30 flex items-center justify-between gap-3 px-4"
    style="background: var(--surface-0); border-bottom: 1px solid var(--rule)"
  >
    <div class="flex items-center gap-2 min-w-0">
      <router-link to="/" class="flex items-center gap-2 font-semibold text-[14px] pr-2 whitespace-nowrap">
        <span
          class="inline-flex items-center justify-center w-[23px] h-[23px] mono text-[11px] font-bold"
          style="background: var(--accent); color: var(--accent-fg); border-radius: var(--radius-sm)"
        >
          DH
        </span>
        <span>DevHub</span>
      </router-link>

      <span class="w-px h-4 shrink-0" style="background: var(--rule)" />

      <nav class="flex items-center gap-1" aria-label="全局导航">
        <router-link
          to="/"
          class="dh-btn dh-btn--ghost dh-btn--sm"
          :class="{ 'is-nav-active': route.path === '/' || route.path.startsWith('/reqs/') }"
        >
          <LayoutGrid :size="14" />
          <span>需求与待办</span>
        </router-link>
        <router-link
          to="/workspace"
          class="dh-btn dh-btn--ghost dh-btn--sm"
          :class="{ 'is-nav-active': route.path === '/workspace' }"
        >
          <GitBranch :size="14" />
          <span>工作区与仓库</span>
        </router-link>
        <router-link
          to="/tokens"
          class="dh-btn dh-btn--ghost dh-btn--sm"
          :class="{ 'is-nav-active': route.path === '/tokens' }"
        >
          <KeyRound :size="14" />
          <span>PAT &amp; MCP</span>
        </router-link>
      </nav>
    </div>

    <div class="flex items-center gap-1.5 shrink-0">
      <!-- A/B Visual Style Switcher -->
      <button
        type="button"
        class="dh-btn dh-btn--sm"
        :title="app.uiStyle === 'mono' ? '当前：A 极简黑白风（点击切至 B 现代协作风）' : '当前：B 现代协作风（点击切至 A 极简黑白风）'"
        @click="app.toggleUiStyle()"
      >
        <Sparkles :size="13" />
        <span>{{ app.uiStyle === 'mono' ? 'A · 极简黑白' : 'B · 现代协作' }}</span>
      </button>

      <!-- Light / Dark / System Theme Toggle -->
      <button
        type="button"
        class="dh-btn dh-btn--ghost dh-btn--sm"
        :title="`明暗外观：${schemeLabel}（点击切换）`"
        @click="app.cycleColorScheme()"
      >
        <Moon v-if="app.colorScheme === 'dark'" :size="14" />
        <Sun v-else-if="app.colorScheme === 'light'" :size="14" />
        <Monitor v-else :size="14" />
      </button>

      <a
        :href="adminUrl"
        target="_blank"
        rel="noopener"
        class="dh-btn dh-btn--ghost dh-btn--sm"
        title="打开独立系统管理后台（用户 / 角色 / 权限 / 审计日志）"
      >
        <span>管理后台</span>
        <ExternalLink :size="12" />
      </a>

      <span class="w-px h-4 mx-0.5 shrink-0" style="background: var(--rule)" />

      <span class="text-[12px] px-1" style="color: var(--ink-3)">
        {{ app.user?.nickname || app.user?.username || '用户' }}
      </span>
      <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" title="退出登录" @click="app.logout()">
        <LogOut :size="14" />
      </button>
    </div>
  </header>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import {
  ExternalLink,
  GitBranch,
  KeyRound,
  LayoutGrid,
  LogOut,
  Monitor,
  Moon,
  Sparkles,
  Sun,
} from 'lucide-vue-next';
import { useAppStore } from '@/stores/app';

const route = useRoute();
const app = useAppStore();

const adminUrl = computed(() => `${window.location.protocol}//${window.location.hostname}:13001`);
const schemeLabel = computed(() =>
  app.colorScheme === 'dark' ? '深色' : app.colorScheme === 'light' ? '浅色' : '跟随系统',
);
</script>

<style scoped>
.is-nav-active {
  background: var(--accent-soft) !important;
  color: var(--accent) !important;
  font-weight: 600;
}
</style>
