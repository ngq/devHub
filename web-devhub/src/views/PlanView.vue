<template>
  <div class="max-w-[1200px] w-full mx-auto px-6 py-6 flex flex-col gap-5">
    <div class="flex items-center justify-between flex-wrap gap-3 pb-3.5" style="border-bottom: 1px solid var(--rule)">
      <div>
        <h2 class="m-0 text-[18px] font-semibold">实施切片计划（s4_plan）与依赖波次</h2>
        <p class="mt-1 mb-0 text-[13px]" style="color: var(--ink-3)">
          按依赖层级自动分层（Wave 0 可直接并行，Wave N 需等待前置切片），确保非 reuse 变更点 100% 覆盖。
        </p>
      </div>
      <div class="flex items-center gap-2">
        <button type="button" class="dh-btn" @click="crOpen = true">
          <GitPullRequestDraft :size="14" />
          <span>变更请求 (v1.0→v1.1)</span>
        </button>
        <button type="button" class="dh-btn dh-btn--primary" @click="taskOpen = true">
          <Plus :size="14" />
          <span>新增垂直切片</span>
        </button>
      </div>
    </div>

    <div v-if="uncovered.length" class="dh-alert dh-alert--warn">
      <strong>尚有 {{ uncovered.length }} 个非 reuse 变更点未被任何实施切片覆盖：</strong>
      <ul class="mt-1.5 mb-0 pl-5 text-[12.5px]">
        <li v-for="cp in uncovered" :key="cp.cp_id">
          <span class="mono font-semibold">{{ cp.cp_id }}</span> [{{ cp.cp_type }}] {{ cp.summary }}
        </li>
      </ul>
    </div>

    <!-- Wave Dependency Columns -->
    <div v-if="!tasks.length" class="dh-card text-center py-14" style="color: var(--ink-3)">
      <div class="mono text-[26px] font-semibold mb-1" style="color: var(--ink-4)">0</div>
      <p class="m-0">暂无实施切片，点击右上角「+ 新增垂直切片」或让 AI 执行 `devhub plan` 生成。</p>
    </div>

    <div v-else class="grid grid-cols-1 md:grid-cols-3 gap-4 items-start">
      <div
        v-for="wave in waves"
        :key="wave.level"
        class="dh-card dh-card--muted p-3.5 flex flex-col gap-2.5"
      >
        <div class="flex items-center justify-between pb-2" style="border-bottom: 1px solid var(--rule)">
          <span class="mono text-[12px] font-semibold">Wave {{ wave.level }}</span>
          <span class="dh-tag mono">{{ wave.items.length }} 切片</span>
        </div>

        <div v-for="t in wave.items" :key="t.code" class="dh-card p-3 flex flex-col gap-1.5">
          <div class="flex items-center justify-between gap-1">
            <span class="mono text-[12px] font-semibold" style="color: var(--accent)">{{ t.code }}</span>
            <div class="flex items-center gap-1">
              <span class="dh-tag">{{ t.role }}</span>
              <span class="dh-tag">{{ t.status || 'planned' }}</span>
            </div>
          </div>
          <div class="text-[13.5px] font-medium leading-snug">{{ t.title }}</div>
          <div v-if="t.depends_on?.length" class="text-[11.5px] mono" style="color: var(--ink-3)">
            依赖：{{ t.depends_on.join(', ') }}
          </div>
          <div
            v-if="t.verify_cmd"
            class="mono text-[11px] px-2 py-1 rounded truncate"
            style="background: var(--surface-code); color: var(--ink-2)"
            :title="t.verify_cmd"
          >
            $ {{ t.verify_cmd }}
          </div>
        </div>
      </div>
    </div>

    <!-- Change Requests -->
    <div class="dh-card flex flex-col gap-2.5">
      <span class="text-[12px] font-semibold uppercase tracking-wide" style="color: var(--ink-3)">
        冻结后变更请求 ({{ changeRequests.length }})
      </span>
      <div v-if="!changeRequests.length" class="text-[13px]" style="color: var(--ink-3)">暂无变更请求。</div>
      <div
        v-for="cr in changeRequests"
        :key="cr.id"
        class="flex items-center justify-between gap-3 p-3 border"
        style="border-color: var(--rule); border-radius: var(--radius)"
      >
        <div>
          <span class="mono text-[12px] font-semibold mr-2">{{ cr.id }}</span>
          <span class="text-[13px]">{{ cr.reason }}</span>
        </div>
        <div class="flex items-center gap-2 shrink-0">
          <span class="dh-tag">{{ cr.status }}</span>
          <button
            v-if="cr.status === 'open'"
            type="button"
            class="dh-btn dh-btn--primary dh-btn--sm"
            @click="acceptCR(cr.id)"
          >
            批准升版
          </button>
        </div>
      </div>
    </div>

    <!-- Add Task Dialog -->
    <UiDialog :open="taskOpen" title="新增垂直切片" @update:open="taskOpen = $event">
      <div class="flex flex-col gap-3">
        <div class="grid grid-cols-2 gap-2.5">
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">切片编号 (code)</label>
            <input v-model="newTask.code" class="dh-input mono" placeholder="t_01" />
          </div>
          <div class="flex flex-col gap-1">
            <label class="text-[12px] font-medium" style="color: var(--ink-2)">负责角色</label>
            <select v-model="newTask.role" class="dh-select">
              <option value="be">be（后端）</option>
              <option value="fe">fe（前端）</option>
              <option value="qa">qa（测试）</option>
            </select>
          </div>
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">切片标题</label>
          <input v-model="newTask.title" class="dh-input" placeholder="如：实现订单结算幂等扣款接口" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">前置依赖（逗号分隔，选填）</label>
          <input v-model="newTask.depsText" class="dh-input mono" placeholder="t_01,t_02" />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-[12px] font-medium" style="color: var(--ink-2)">验证命令 (verify_cmd)</label>
          <input v-model="newTask.verify_cmd" class="dh-input mono" placeholder="go test ./internal/module/order/..." />
        </div>
        <div class="flex justify-end gap-2 mt-1">
          <button type="button" class="dh-btn" @click="taskOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" @click="saveTask">保存切片</button>
        </div>
      </div>
    </UiDialog>

    <!-- Create CR Dialog -->
    <UiDialog :open="crOpen" title="发起冻结后变更请求" @update:open="crOpen = $event">
      <div class="flex flex-col gap-3">
        <textarea v-model="crReason" class="dh-textarea" rows="4" placeholder="说明为何需要修订已冻结基线及影响范围…" />
        <div class="flex justify-end gap-2">
          <button type="button" class="dh-btn" @click="crOpen = false">取消</button>
          <button type="button" class="dh-btn dh-btn--primary" @click="submitCR">提交</button>
        </div>
      </div>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { GitPullRequestDraft, Plus } from 'lucide-vue-next';
import { devhubApi, type ChangeRequestItem, type ImplTaskItem, type UncoveredCP } from '@/api/devhub';
import { useAppStore } from '@/stores/app';
import UiDialog from '@/components/ui/UiDialog.vue';

const route = useRoute();
const app = useAppStore();
const reqId = computed(() => String(route.params.reqId || ''));

const tasks = ref<ImplTaskItem[]>([]);
const uncovered = ref<UncoveredCP[]>([]);
const changeRequests = ref<ChangeRequestItem[]>([]);

const taskOpen = ref(false);
const newTask = reactive({ code: '', title: '', role: 'be', depsText: '', verify_cmd: '' });
const crOpen = ref(false);
const crReason = ref('');

const waves = computed(() => {
  const levelMap = new Map<string, number>();
  const byCode = new Map(tasks.value.map((t) => [t.code, t]));

  function getLevel(code: string, visited = new Set<string>()): number {
    if (levelMap.has(code)) return levelMap.get(code)!;
    if (visited.has(code)) return 0;
    visited.add(code);
    const t = byCode.get(code);
    if (!t || !t.depends_on?.length) {
      levelMap.set(code, 0);
      return 0;
    }
    const maxDep = Math.max(...t.depends_on.map((d) => getLevel(d, visited)));
    const lv = maxDep + 1;
    levelMap.set(code, lv);
    return lv;
  }

  const grouped = new Map<number, ImplTaskItem[]>();
  for (const t of tasks.value) {
    const lv = getLevel(t.code);
    const list = grouped.get(lv) || [];
    list.push(t);
    grouped.set(lv, list);
  }
  return Array.from(grouped.entries())
    .sort((a, b) => a[0] - b[0])
    .map(([level, items]) => ({ level, items }));
});

async function load() {
  if (!reqId.value) return;
  const [tRes, cRes] = await Promise.all([
    devhubApi.listImplTasks(reqId.value).catch(() => ({ tasks: [], uncovered_change_points: [] })),
    devhubApi.listChangeRequests(reqId.value).catch(() => ({ items: [] })),
  ]);
  tasks.value = tRes.tasks || [];
  uncovered.value = tRes.uncovered_change_points || [];
  changeRequests.value = cRes.items || [];
}

async function saveTask() {
  if (!reqId.value || !newTask.code.trim() || !newTask.title.trim()) return;
  try {
    await devhubApi.upsertImplTasks(reqId.value, [
      ...tasks.value,
      {
        code: newTask.code.trim(),
        title: newTask.title.trim(),
        role: newTask.role,
        depends_on: newTask.depsText
          .split(',')
          .map((s) => s.trim())
          .filter(Boolean),
        verify_cmd: newTask.verify_cmd.trim(),
      },
    ]);
    taskOpen.value = false;
    newTask.code = '';
    newTask.title = '';
    newTask.depsText = '';
    newTask.verify_cmd = '';
    app.notify('已保存实施切片');
    await load();
  } catch (e: any) {
    app.notify(e?.message || '保存失败（请检查依赖是否成环）', 'danger');
  }
}

async function submitCR() {
  if (!reqId.value || !crReason.value.trim()) return;
  try {
    await devhubApi.createChangeRequest(reqId.value, crReason.value.trim());
    crOpen.value = false;
    crReason.value = '';
    app.notify('已提交变更请求');
    await load();
  } catch (e: any) {
    app.notify(e?.message || '提交失败', 'danger');
  }
}

async function acceptCR(id: string) {
  try {
    await devhubApi.acceptChangeRequest(id);
    app.notify('已批准升版');
    await Promise.all([load(), app.refreshReqs()]);
  } catch (e: any) {
    app.notify(e?.message || '批准失败', 'danger');
  }
}

watch(reqId, load);
onMounted(load);
</script>
