<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useExpress } from './expressData'

const props = defineProps<{ field: string; display?: string }>()
const { data, editable, change } = useExpress()
const draft = ref<string>()
const live = computed(() => data.value[props.field] ?? '')
const model = computed({
  get: () => draft.value ?? props.display ?? live.value,
  set: (value: string) => {
    if (!editable.value) return
    const previous = draft.value ?? live.value
    draft.value = value
    change({ [props.field]: value }, { [props.field]: previous })
  },
})
watch([() => props.field, editable], () => { draft.value = undefined })
</script>

<template>
  <input v-model="model" :readonly="!editable" :title="live" autocomplete="off"
    @focus="draft = live" @blur="draft = undefined" @keydown.enter.prevent="($event.target as HTMLInputElement).blur()" />
</template>
