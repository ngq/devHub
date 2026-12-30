<template>
  <DialogRoot :open="open" @update:open="(v) => emit('update:open', v)">
    <DialogPortal>
      <DialogOverlay class="dh-overlay fixed inset-0 z-[100] bg-black/40" />
      <DialogContent
        :aria-describedby="undefined"
        @open-auto-focus="rememberFocus"
        @close-auto-focus="restoreFocus"
        class="dh-dialog fixed left-1/2 top-1/2 z-[101] -translate-x-1/2 -translate-y-1/2 overflow-y-auto flex flex-col gap-4"
        :class="wide ? 'max-w-[820px]' : 'max-w-[540px]'"
        style="
          background: var(--surface-0);
          border: 1px solid var(--rule-strong);
          border-radius: var(--radius-modal);
          box-shadow: var(--shadow-modal);
        "
      >
        <div class="flex items-center justify-between gap-3">
          <DialogTitle class="m-0 min-w-0 text-[17px] font-semibold wrap-anywhere" style="color: var(--ink)">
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

// Dialogs here are controlled from outside DialogRoot, so Reka's built-in
// DialogTrigger is absent. Remember the opener for keyboard navigation.
let opener: HTMLElement | null = null;
function rememberFocus() {
  opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
}
function restoreFocus(event: Event) {
  if (opener?.isConnected) {
    event.preventDefault();
    opener.focus({ preventScroll: true });
  }
  opener = null;
}

const emit = defineEmits<{
  (e: 'update:open', v: boolean): void;
}>();
</script>
