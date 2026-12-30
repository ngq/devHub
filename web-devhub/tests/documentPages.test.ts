import { effectScope, nextTick, ref } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { docsApi, type DocSummary } from '@/api/documents';
import { useDocumentDirectory, useDocumentPage } from '@/components/docs/documentPages';

function item(id: string, parent_id?: string): DocSummary {
  return {
    id,
    title: id,
    workspace_id: 'space',
    parent_id,
    has_children: !parent_id,
    kind: 'doc',
    owner_id: 'u:1',
    role: 'owner',
    rev: 1,
    published_rev: 0,
    source_rev: 0,
    updated_at: '2026-01-01T00:00:00Z',
    favorite: false,
    trashed: false,
  };
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe('document directory', () => {
  it('pages the expanded branch independently of its siblings and retains it while collapsed', async () => {
    vi.spyOn(docsApi, 'list').mockImplementation(async (_, params) => {
      const parent = params?.parent_id;
      if (!parent) return { items: [item('a'), item('b')], more: false };
      return { items: [item(`${parent}-${params.offset}`, parent)], more: params.offset === 0 };
    });
    const scope = effectScope();
    try {
      const directory = scope.run(() => {
        const root = useDocumentPage(() => ({ workspace: 'space', params: { view: 'tree' } }));
        return useDocumentDirectory(root);
      })!;
      await nextTick();
      const visible = () => directory.rows.value.map(({ key, depth }) => `${depth}:${key}`);
      expect(visible()).toEqual(['0:a', '0:b']);
      directory.toggle('a');
      directory.toggle('b');
      await nextTick();
      expect(visible()).toEqual(['0:a', '1:a-0', '1:more:a', '0:b', '1:b-0', '1:more:b']);
      await directory.rows.value[2].next!.load();
      directory.toggle('a');
      expect(visible()).toEqual(['0:a', '0:b', '1:b-0', '1:more:b']);
      directory.toggle('a');
      expect(visible()).toEqual(['0:a', '1:a-0', '1:a-1', '0:b', '1:b-0', '1:more:b']);
    } finally {
      scope.stop();
    }
  });

  it('does not append late results after a workspace or search change', async () => {
    vi.useFakeTimers();
    const workspace = ref('old');
    const search = ref('');
    const old = Promise.withResolvers<{ items: DocSummary[]; more: boolean }>();
    vi.spyOn(docsApi, 'list').mockImplementation((space, params) => {
      if (space === 'old') return old.promise;
      return Promise.resolve({ items: [item(params?.q || 'all')], more: false });
    });
    const scope = effectScope();
    try {
      const page = scope.run(() => useDocumentPage(() => ({
        workspace: workspace.value,
        params: { q: search.value },
      })))!;
      workspace.value = 'new';
      search.value = '审批';
      await nextTick();
      await vi.runAllTimersAsync();
      old.resolve({ items: [item('old private')], more: true });
      await nextTick();
      expect(page.value.items.map((row) => row.id)).toEqual(['审批']);
      expect(page.value.more).toBe(false);
    } finally {
      scope.stop();
    }
  });

  it('advances by server rows despite self-exclusion and overlap, retrying the failed page only', async () => {
    let failed = false;
    vi.spyOn(docsApi, 'list').mockImplementation(async (_, params) => {
      if (params?.offset === 0) return { items: [item('self'), item('a')], more: true };
      if (params?.offset === 2 && !failed) {
        failed = true;
        throw new Error('网络中断');
      }
      if (params?.offset === 2) return { items: [item('a'), item('b')], more: true };
      return { items: [item(`last-${params?.offset}`)], more: false };
    });
    const scope = effectScope();
    try {
      const page = scope.run(() => useDocumentPage(() => ({ workspace: 'space', omit: 'self' })))!;
      await nextTick();
      await page.value.load();
      expect(page.value.error).toBe('网络中断');
      expect(page.value.more).toBe(true);
      await page.value.load();
      await page.value.load();
      expect(page.value.items.map((row) => row.id)).toEqual(['a', 'b', 'last-4']);
      expect(page.value.more).toBe(false);
    } finally {
      scope.stop();
    }
  });
});
