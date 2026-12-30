import { computed, reactive, shallowRef, watch, type Ref } from 'vue';
import { docsApi, type DocSummary } from '@/api/documents';

interface Source {
  workspace: string;
  params?: Parameters<typeof docsApi.list>[1];
  omit?: string;
}

interface Page {
  workspace: string;
  items: DocSummary[];
  more: boolean;
  loading: boolean;
  error: string;
  readonly label: string;
  load: () => Promise<void>;
}

function documentPage(source?: Source): Page {
  const seen = new Set<string>();
  let offset = 0;
  const page = reactive({
    workspace: source?.workspace || '',
    items: [] as DocSummary[],
    more: !!source?.workspace,
    loading: false,
    error: '',
    get label(): string {
      if (this.error) return `${this.error} · 重试`;
      return this.loading ? '读取中…' : '加载更多';
    },
    async load() {
      if (!source || !page.more || page.loading) return;
      page.loading = true;
      page.error = '';
      try {
        const result = await docsApi.list(source.workspace, { limit: 40, ...source.params, offset });
        // A concurrent update may move a row across the offset. Advance by server
        // rows, not rendered rows, even when the whole page was filtered out.
        offset += result.items.length;
        for (const item of result.items) {
          if (item.id === source.omit || seen.has(item.id)) continue;
          seen.add(item.id);
          page.items.push(item);
        }
        page.more = result.more;
      } catch (e) {
        page.error = e instanceof Error ? e.message : '读取失败';
      } finally {
        page.loading = false;
      }
    },
  });
  return page;
}

// Replace the page rather than mutating it on a filter change: responses from
// an older query or workspace can only append to their detached page.
export function useDocumentPage(source: () => Source | undefined, refresh?: Ref<number>) {
  const current = shallowRef<Page>(documentPage());
  watch(
    () => [source(), refresh?.value] as const,
    ([input], _, cleanup) => {
      const page = documentPage(input);
      current.value = page;
      if (!input?.workspace) return;
      if (!input.params?.q) {
        void page.load();
        return;
      }
      page.loading = true;
      const timer = setTimeout(() => {
        page.loading = false;
        void page.load();
      }, 220);
      cleanup(() => clearTimeout(timer));
    },
    { immediate: true },
  );
  return current;
}

interface DirectoryRow {
  key: string;
  depth: number;
  item?: DocSummary;
  next?: Page;
}

export function useDocumentDirectory(root: Ref<Page>) {
  const expanded = reactive(new Set<string>());
  const children = reactive(new Map<string, Page>());
  watch(root, () => {
    expanded.clear();
    children.clear();
  });
  function toggle(id: string) {
    if (expanded.delete(id)) return;
    expanded.add(id);
    if (children.has(id)) return;
    const page = documentPage({ workspace: root.value.workspace, params: { view: 'tree', parent_id: id } });
    children.set(id, page);
    void page.load();
  }
  const rows = computed(() => {
    const result: DirectoryRow[] = [];
    function visit(page: Page, parent: string, depth: number) {
      for (const item of page.items) {
        result.push({ key: item.id, depth, item });
        if (expanded.has(item.id)) visit(children.get(item.id)!, item.id, depth + 1);
      }
      if (page.more) result.push({ key: `more:${parent}`, depth, next: page });
    }
    visit(root.value, '', 0);
    return result;
  });
  return { expanded, rows, toggle };
}
