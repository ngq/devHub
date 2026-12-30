import { onMounted, onUnmounted, ref, shallowRef } from 'vue';
import { ApiError, http } from '@/api/client';
import { docsApi, type DocPerson, type DocSelection } from '@/api/documents';

export type ReviewKind = 'comment' | 'suggestion';
export type ReviewAction = 'resolve' | 'reopen' | 'reject';

export interface ReviewPost {
  body: string;
  mentions: string[];
}

interface ReviewContent {
  kind: ReviewKind;
  anchor?: DocSelection;
  base_rev: number;
}

interface NewReview extends ReviewPost, ReviewContent {
  proposal?: string;
}

export interface Review extends ReviewContent {
  proposal: string;
  id: string;
  state: 'open' | 'resolved' | 'accepted' | 'rejected';
  decided_by: string;
  change_id: number;
  updated_at: string;
  messages: (ReviewPost & { id: number; actor_id: string; created_at: string })[];
}

interface ReviewPage {
  me: string;
  items: Review[];
  more: boolean;
}

export function useDocReviews(docId: string) {
  const url = `/devhub/docs/${encodeURIComponent(docId)}/reviews`;
  const items = shallowRef<Review[]>([]);
  const people = shallowRef<DocPerson[]>([]);
  const me = ref('');
  const loading = ref(true);
  const error = ref('');
  const peopleError = ref('');
  let cursor = 0;
  let timer: number;
  let pending: Promise<void> | undefined;
  let active = true;

  async function loadPeople() {
    try {
      people.value = await docsApi.people();
      peopleError.value = '';
    } catch (err) {
      peopleError.value = err instanceof Error ? err.message : '成员列表加载失败';
    }
  }

  async function fetchChanges() {
    try {
      let page: ReviewPage;
      do {
        page = await http.get<ReviewPage>(url, { since: cursor });
        if (!active) return;
        me.value = page.me;
        if (page.items.length) {
          // A page replaces changed threads, not individual messages. This also
          // keeps drafts and filters independent from incoming replies.
          const changed = new Set(page.items.map((item) => item.id));
          cursor = page.items[page.items.length - 1].change_id;
          items.value = page.items.reverse().concat(items.value.filter((item) => !changed.has(item.id)));
        }
      } while (page.more);
      error.value = '';
    } catch (err) {
      if (err instanceof ApiError && [401, 403, 404].includes(err.status)) {
        items.value = [];
        cursor = 0;
      }
      error.value = err instanceof Error ? err.message : '讨论同步失败';
    } finally {
      loading.value = false;
    }
  }

  // A write may complete after an in-flight poll took its snapshot. In that
  // case always request another delta, but never race two cursor advances.
  async function refresh() {
    if (pending) await pending;
    if (active && !pending) pending = fetchChanges().finally(() => { pending = undefined; });
    await pending;
  }

  function poll() {
    if (!document.hidden && !pending) void refresh();
  }

  onMounted(() => {
    void loadPeople();
    void refresh();
    timer = window.setInterval(poll, 2500);
    document.addEventListener('visibilitychange', poll);
  });
  onUnmounted(() => {
    active = false;
    window.clearInterval(timer);
    document.removeEventListener('visibilitychange', poll);
  });

  return {
    items, me, people, loading, error, peopleError, refresh, loadPeople,
    create: (input: NewReview) => http.post<{ id: string }>(url, input),
    reply: (id: string, post: ReviewPost) => http.post(`${url}/${id}/replies`, post),
    decide: (id: string, action: ReviewAction) => http.post(`${url}/${id}`, { action }),
  };
}
