<template>
  <header class="top-rail">
    <div class="top-rail__left">
      <router-link to="/clarify" class="brand">
        <span class="brand__mark">DH</span>
        <span>DevHub</span>
      </router-link>

      <select
        v-if="appStore.reqs.length"
        class="rail-select mono"
        :value="appStore.activeReqId"
        title="切换当前需求"
        @change="onReqChange"
      >
        <option v-for="r in appStore.reqs" :key="r.id" :value="r.id">
          {{ r.key }} · {{ r.title }} [{{ stageLabel(r.current_stage) }}]
        </option>
      </select>
      <router-link v-else to="/reqs" class="btn btn--sm">
        + 新建需求
      </router-link>

      <span class="rail-sep" />

      <nav class="rail-nav" aria-label="主导航">
        <router-link
          v-for="item in navItems"
          :key="item.to"
          :to="item.to"
          class="rail-nav__link"
          active-class="is-active"
        >
          {{ item.label }}
        </router-link>
      </nav>
    </div>

    <div class="top-rail__right">
      <router-link to="/tokens" class="rail-nav__link" active-class="is-active">
        PAT 令牌
      </router-link>
      <a
        :href="adminUrl"
        target="_blank"
        rel="noopener"
        class="rail-nav__link"
        title="打开独立系统管理后台（用户/角色/权限/日志）"
      >
        管理后台 ↗
      </a>
      <button
        type="button"
        class="btn btn--ghost btn--sm"
        :title="`外观：${themeText}（点击切换）`"
        @click="appStore.cycleTheme()"
      >
        {{ themeIcon }}
      </button>
      <span class="rail-sep" />
      <span class="muted" style="font-size: 12px">
        {{ appStore.user?.nickname || appStore.user?.username || '用户' }}
      </span>
      <button type="button" class="btn btn--ghost btn--sm" @click="appStore.logout()">
        退出
      </button>
    </div>
  </header>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { appStore } from '@/stores/app';
import { STAGES } from '@/api/devhub';

const navItems = [
  { to: '/clarify', label: '澄清工作台' },
  { to: '/reqs', label: '需求与门禁' },
  { to: '/artifacts', label: '产物与评审' },
  { to: '/plan', label: '实施计划' },
  { to: '/workitems', label: '工位看板' },
  { to: '/workspace', label: '仓库与漂移' },
];

const adminUrl = computed(() => {
  const host = window.location.hostname;
  return `${window.location.protocol}//${host}:13001`;
});

const themeIcon = computed(() =>
  appStore.theme === 'dark' ? '☾' : appStore.theme === 'light' ? '☀' : '◐',
);
const themeText = computed(() =>
  appStore.theme === 'dark' ? '深色' : appStore.theme === 'light' ? '浅色' : '跟随系统',
);

function stageLabel(key: string) {
  return STAGES.find((s) => s.key === key)?.label || key;
}

function onReqChange(e: Event) {
  const val = (e.target as HTMLSelectElement).value;
  appStore.setActiveReq(val);
}
</script>
