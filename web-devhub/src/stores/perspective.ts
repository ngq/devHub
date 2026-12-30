import { computed, onScopeDispose, ref, shallowRef } from 'vue';
import { defineStore } from 'pinia';
import { ApiError, currentSession } from '@/api/client';
import { perspectiveApi, type PerspectivePatch, type PerspectiveRecord } from '@/api/perspective';
import { combinedProfile, type Perspective, type RoleSelection } from '@/perspectives';

type Status = 'idle' | 'loading' | 'ready' | 'saving' | 'unsaved' | 'error' | 'conflict';

// Drop acknowledged fields only. Changes made while a request was in flight
// must survive its response, including a switch back to the original value.
function outstanding(intent: PerspectivePatch, saved: PerspectiveRecord): PerspectivePatch {
  const remaining = { ...intent };
  // Never split a selection and its primary, or a startup mode and its defaults.
  if (
    intent.primary_perspective === saved.primary_perspective &&
    intent.selected_perspectives?.join() === saved.selected_perspectives.join()
  ) {
    delete remaining.primary_perspective;
    delete remaining.selected_perspectives;
  }
  if (
    intent.startup_mode === saved.startup_mode &&
    intent.default_primary === saved.default_primary &&
    intent.default_perspectives?.join() === saved.default_perspectives.join()
  ) {
    delete remaining.startup_mode;
    delete remaining.default_primary;
    delete remaining.default_perspectives;
  }
  if (intent.onboarding_completed === saved.onboarding_completed) delete remaining.onboarding_completed;
  return remaining;
}

export const usePerspectiveStore = defineStore('perspective', () => {
  const selection = shallowRef<RoleSelection>({ selected: [], primary: null });
  const active = computed<Perspective>(() => selection.value.primary ?? 'all');
  const ordered = computed(() => {
    const { selected, primary } = selection.value;
    return primary ? [primary, ...selected.filter((id) => id !== primary)] : [];
  });
  const profile = computed(() => combinedProfile(ordered.value));
  const status = ref<Status>('idle');
  const message = ref('');
  const committed = shallowRef<PerspectiveRecord>();
  const edits = shallowRef<PerspectivePatch>({});
  const settings = computed(() => ({ ...committed.value, ...edits.value }));
  const pending = computed(() => Object.keys(edits.value).length !== 0);
  const onboard = computed(() => status.value === 'ready' && settings.value.onboarding_completed === false);
  let owner: number | undefined;
  let login: AbortSignal | undefined;
  let controller: AbortController | undefined;

  function reset() {
    controller?.abort();
    controller = undefined;
    login?.removeEventListener('abort', reset);
    login = undefined;
    owner = undefined;
    selection.value = { selected: [], primary: null };
    committed.value = undefined;
    edits.value = {};
    status.value = 'idle';
    message.value = '';
  }
  onScopeDispose(reset);

  function valid(session: AbortController) {
    const current = currentSession();
    return controller === session && login === current && !session.signal.aborted;
  }

  function adopt() {
    const record = committed.value;
    if (!record) return;
    edits.value = {};
    selection.value =
      record.startup_mode === 'fixed'
        ? { selected: record.default_perspectives, primary: record.default_primary }
        : { selected: record.selected_perspectives, primary: record.primary_perspective };
    status.value = 'ready';
    message.value = '';
  }

  async function read(reason: 'load' | 'retry' | 'conflict') {
    const session = controller;
    if (!session || !valid(session)) return;
    const previous = committed.value;
    status.value = 'loading';
    message.value = '';
    try {
      const remote = await perspectiveApi.get(AbortSignal.any([session.signal, AbortSignal.timeout(10000)]));
      if (!valid(session)) return;
      committed.value = remote;
      if (!pending.value) {
        adopt();
        return;
      }
      // A timeout may have occurred after commit. Check the server before
      // reissuing any write; never interpret a failed read as a new account.
      edits.value = outstanding(edits.value, remote);
      if (!pending.value) {
        status.value = 'ready';
      } else if (reason === 'conflict' || (previous && remote.revision !== previous.revision)) {
        status.value = 'conflict';
      } else if (reason === 'retry' && previous) {
        await save();
      } else {
        status.value = 'unsaved';
      }
    } catch (err) {
      if (!valid(session)) return;
      status.value = 'error';
      message.value = err instanceof ApiError ? err.message : '未能读取工作视角，请检查连接';
    }
  }

  function start(userId: number, auth: AbortSignal) {
    if (auth.aborted || (owner === userId && login === auth)) return;
    if (login) reset();
    login = auth;
    owner = userId;
    controller = new AbortController();
    auth.addEventListener('abort', reset, { once: true });
    return read('load');
  }

  async function save() {
    const session = controller;
    if (!session || !valid(session) || !committed.value) return;
    status.value = 'saving';
    message.value = '';
    try {
      while (pending.value) {
        if (!valid(session)) return;
        const result = await perspectiveApi.update(
          edits.value,
          committed.value.revision,
          AbortSignal.any([session.signal, AbortSignal.timeout(10000)]),
        );
        if (!valid(session)) return;
        committed.value = result;
        edits.value = outstanding(edits.value, result);
      }
      status.value = 'ready';
    } catch (err) {
      if (!valid(session)) return;
      if (err instanceof ApiError && err.status === 409) {
        await read('conflict');
      } else {
        status.value = 'error';
        message.value = err instanceof ApiError ? err.message : '服务器尚未确认保存，请检查连接';
      }
    }
  }

  function apply(next: RoleSelection, startup?: 'last' | 'fixed') {
    selection.value = next;
    const intent: PerspectivePatch = {
      ...edits.value,
      selected_perspectives: next.selected,
      primary_perspective: next.primary,
    };
    if (startup) {
      intent.startup_mode = startup;
      intent.default_perspectives = startup === 'fixed' ? next.selected : [];
      intent.default_primary = startup === 'fixed' ? next.primary : null;
    }
    if (!settings.value.onboarding_completed) intent.onboarding_completed = true;
    // While awaiting a write, compare with the eventual acknowledgement,
    // not with the older committed state (e.g. all → product → all).
    const ready = status.value === 'ready' && committed.value;
    edits.value = ready ? outstanding(intent, ready) : intent;
    if (ready && pending.value) return save();
  }

  function retry() {
    if (status.value === 'loading' || status.value === 'saving') return;
    if (status.value === 'conflict' || status.value === 'unsaved') return save();
    return read('retry');
  }

  return {
    selection,
    active,
    ordered,
    profile,
    status,
    message,
    committed,
    settings,
    onboard,
    pending,
    start,
    apply,
    retry,
    adopt,
  };
});
