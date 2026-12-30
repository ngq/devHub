<template>
  <fieldset class="role-picker">
    <legend class="sr-only">工作视角选择</legend>
    <button type="button" class="all" :aria-pressed="!value.selected.length" @click="chooseAll">
      <LayoutGrid :size="17" /><strong>全部功能</strong>
      <span>不按岗位筛选</span>
      <Check v-if="!value.selected.length" :size="17" class="ml-auto" />
    </button>
    <div class="section-title">
      <span>岗位视角 · 可多选</span>
      <span aria-live="polite">已选择 {{ value.selected.length }} 个</span>
    </div>
    <div class="roles">
      <label v-for="id in roleIds" :key="id" :class="{ picked: value.selected.includes(id) }">
        <input
          type="checkbox"
          :value="id"
          :checked="value.selected.includes(id)"
          :aria-label="profiles[id].label"
          @change="toggle(id)"
        />
        <span>
          <strong>{{ profiles[id].label }}</strong>
          <span v-if="value.primary === id" class="badge">主视角</span>
          <small>{{ details[id] }}</small>
        </span>
      </label>
    </div>
    <label v-if="value.selected.length" class="primary">
      主视角
      <select class="dh-select" aria-label="主视角" :value="value.primary" @change="setPrimary">
        <option v-for="id in value.selected" :key="id" :value="id">{{ profiles[id].label }}</option>
      </select>
    </label>
    <p v-if="value.primary" class="hint">
      点击需求标题将打开「{{ moduleLabels[profiles[value.primary].landing] }}」，推荐内容以主视角优先。
    </p>
  </fieldset>
</template>
<script setup lang="ts">
import { Check, LayoutGrid } from 'lucide-vue-next';
import { moduleLabels, profiles, roleIds, type Role, type RoleSelection } from '@/perspectives';
const value = defineModel<RoleSelection>({ required: true });
const details: Record<Role, string> = {
  product: '需求 · 澄清 · 验收',
  designer: '原型 · 交互 · 设计规范',
  architect: '架构 · 契约 · 技术风险',
  backend: '接口 · 数据 · 业务逻辑',
  frontend: '页面 · 组件 · 接口联调',
  qa: '用例 · 回归 · 质量',
  manager: '计划 · 进度 · 交付',
};
function chooseAll() {
  value.value = { selected: [], primary: null };
}
function toggle(role: Role) {
  const { selected, primary } = value.value;
  const next = selected.includes(role) ? selected.filter((r) => r !== role) : [...selected, role];
  value.value = { selected: next, primary: primary && next.includes(primary) ? primary : (next[0] ?? null) };
}
function setPrimary(event: Event) {
  const primary = (event.target as HTMLSelectElement).value as Role;
  value.value = { ...value.value, primary };
}
</script>
<style scoped>
.role-picker {
  min-width: 0;
  font-size: 13px;
}
.roles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(188px, 100%), 1fr));
  gap: 8px;
}
.roles label,
.all {
  cursor: pointer;
  display: flex;
  align-items: center;
  text-align: left;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid var(--rule-strong);
  border-radius: var(--radius);
  color: var(--ink);
  transition:
    background var(--motion),
    border-color var(--motion);
}
.roles label:hover,
.all:hover {
  background: var(--surface-1);
  border-color: var(--ink-4);
}
.all {
  width: 100%;
}
.all span,
.hint,
.section-title span:last-child,
small {
  color: var(--ink-3);
  font-size: 12px;
}
.all[aria-pressed='true'],
.roles .picked {
  border-color: var(--accent);
  color: var(--accent);
  background: var(--accent-soft);
}
.roles label:focus-within {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
input {
  width: 15px;
  height: 15px;
  flex-shrink: 0;
  cursor: pointer;
}
strong {
  font-weight: 600;
}
small {
  display: block;
  margin-top: 3px;
}
.section-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: 16px 0 9px;
  font-weight: 500;
}
.badge {
  margin-left: 7px;
  color: var(--accent);
  font-size: 11px;
  font-weight: 500;
  white-space: nowrap;
}
.primary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 16px;
  font-weight: 500;
}
.primary select {
  max-width: 70%;
  width: 240px;
  font-weight: 400;
}
.hint {
  margin-top: 6px;
}
@media (max-width: 470px) {
  .roles {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 6px;
  }
  .roles label {
    padding: 9px 7px;
    gap: 6px;
    align-items: flex-start;
  }
  .roles input {
    margin-top: 2px;
  }
  small {
    font-size: 11px;
  }
  .badge {
    display: block;
    margin: 0;
  }
}
</style>
