<template>
  <UiDialog :open="true" :title="`分享 · ${doc.title}`" @update:open="emit('close')">
    <div class="flex gap-2">
      <input
        class="dh-input flex-1"
        readonly
        :value="link"
        @focus="($event.target as HTMLInputElement).select()"
      />
      <button class="dh-btn" @click="copyLink"><Link2 :size="14" />复制链接</button>
    </div>
    <p class="text-xs text-[var(--ink-2)]">
      链接仅限已授权账号访问。对子文档的直接授权优先于上级授权；取消直接授权后恢复继承。
    </p>
    <template v-if="doc.role === 'owner'">
      <form class="flex flex-wrap gap-2" @submit.prevent="grant(person, role)">
        <select v-model="person" class="dh-select flex-1 min-w-28" required>
          <option value="">选择协作者</option>
          <option v-for="p in people.filter((p) => p.id !== doc.owner_id)" :key="p.id" :value="p.id">
            {{ p.name }}
          </option>
        </select>
        <select v-model="role" class="dh-select w-auto">
          <option v-for="r in roles" :key="r" :value="r">{{ roleNames[r] }}</option>
        </select>
        <button class="dh-btn dh-btn--primary" :disabled="busy || !person">授权</button>
      </form>
      <p v-if="!members.length" class="text-sm text-[var(--ink-3)]">尚未分享，只有你可以访问。</p>
      <div v-for="m in members" :key="m.id + m.source" class="flex items-center gap-2 text-sm">
        <span class="flex-1 truncate">{{ m.name }}</span>
        <template v-if="m.source === doc.id">
          <select
            class="dh-select w-auto"
            :value="m.role"
            :disabled="busy"
            @change="grant(m.id, ($event.target as HTMLSelectElement).value)"
          >
            <option v-for="r in roles" :key="r" :value="r">{{ roleNames[r] }}</option>
          </select>
          <button class="dh-btn dh-btn--sm" :disabled="busy" @click="grant(m.id, '')">移除</button>
        </template>
        <span v-else class="text-xs text-[var(--ink-3)]">上级授权 · {{ roleNames[m.role] }}</span>
      </div>
    </template>
    <p v-else>你的权限：{{ roleNames[doc.role] }}。仅所有者可以修改授权。</p>
    <p v-if="error" class="text-sm text-[var(--dot-danger)]">{{ error }}</p>
  </UiDialog>
</template>
<script setup lang="ts">
import { ref, onMounted } from 'vue';
import { Link2 } from 'lucide-vue-next';
import UiDialog from '@/components/ui/UiDialog.vue';
import { docsApi, roleNames, type DocSummary, type DocPerson, type DocMember } from '@/api/documents';
import { useAppStore } from '@/stores/app';
const props = defineProps<{ doc: DocSummary }>();
const emit = defineEmits<{ close: [] }>();
const link = `${location.origin}/docs/${props.doc.id}`;
const app = useAppStore();
const person = ref('');
const role = ref('viewer');
const roles = ['viewer', 'commenter', 'editor'] as const;
const people = ref<DocPerson[]>([]);
const members = ref<DocMember[]>([]);
const error = ref('');
const busy = ref(false);
async function copyLink() {
  try {
    await navigator.clipboard.writeText(link);
    app.notify('链接已复制');
  } catch {
    error.value = '请选中上方链接手动复制';
  }
}
async function grant(user_id: string, value: string) {
  busy.value = true;
  error.value = '';
  try {
    await docsApi.update(props.doc.id, { action: 'share', user_id, value });
    person.value = '';
    members.value = await docsApi.members(props.doc.id);
  } catch (e: any) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
onMounted(async () => {
  if (props.doc.role !== 'owner') return;
  try {
    [people.value, members.value] = await Promise.all([docsApi.people(), docsApi.members(props.doc.id)]);
  } catch (e: any) {
    error.value = e.message;
  }
});
</script>
