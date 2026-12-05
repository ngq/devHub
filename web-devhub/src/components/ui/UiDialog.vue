<template>
  <DialogRoot :open="open" @update:open="(v) => emit('update:open', v)">
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-50 bg-black/50 backdrop-blur-[1px]" />
      <DialogContent
        class="fixed left-1/2 top-1/2 z-50 -translate-x-1/2 -translate-y-1/2 w-[calc(100%-32px)] max-h-[88dvh] overflow-y-auto flex flex-col gap-3.5 p-5"
        :class="wide ? 'max-w-[820px]' : 'max-w-[540px]'"
        style="
          background: var(--surface-0);
          border: 1px solid var(--rule-strong);
          border-radius: var(--radius-lg);
          box-shadow: var(--shadow-modal);
        "
      >
        <div
          class="flex items-center justify-between pb-2.5"
          style="border-bottom: 1px solid var(--rule)"
        >
          <DialogTitle class="m-0 text-[15px] font-semibold" style="color: var(--ink)">
            {{ title }}
          </DialogTitle>
          <DialogClose as-child>
            <button type="button" class="dh-btn dh-btn--ghost dh-btn--sm" aria-label="关闭">
              <X :size="15" />
            </button>
          </DialogClose>
        </div>
        <slot />
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<script setup lang="ts">
import { DialogClose, DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui';
import { X } from 'lucide-vue-next';

defineProps<{
  open: boolean;
  title: string;
  wide?: boolean;
}>();

const emit = defineEmits<{
  (e: 'update:open', v: boolean): void;
}>();
</script>
