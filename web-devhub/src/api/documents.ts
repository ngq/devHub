import { http } from './client';

export type DocRole = 'owner' | 'editor' | 'commenter' | 'viewer';
export const roleNames = { owner: '所有者', editor: '可编辑', commenter: '可评论', viewer: '仅查看' };
export interface DocSummary {
  id: string;
  workspace_id: string;
  title: string;
  kind: 'doc' | 'folder' | 'template';
  owner_id: string;
  req_id?: string;
  role: DocRole;
  rev: number;
  published_rev: number;
  source_rev: number;
  updated_at: string;
  parent_id?: string;
  has_children?: boolean;
  trashed: boolean;
  favorite: boolean;
  visited_at?: string;
}
export interface DocDetail extends DocSummary {
  epoch: number;
  file_sources?: string[];
  markdown: string;
  y_state: string;
}
export interface DocVersion {
  id: string;
  doc_id: string;
  rev: number;
  name: string;
  title: string;
  actor_id: string;
  created_at: string;
}
export interface DocPerson {
  id: string;
  name: string;
}
export interface DocMember extends DocPerson {
  role: DocRole;
  source: string;
}
export interface DocSelection {
  startRel?: string;
  endRel?: string;
  epoch?: number;
  prefix?: string;
  suffix?: string;
  startBlockId?: string;
  endBlockId?: string;
  blockId: string;
  text: string;
  from: number;
  to: number;
}
export interface DocBridge {
  flush(): Promise<DocDetail>;
  hasPendingChanges(): boolean;
  markdown(): string;
  insertMarkdown(text: string): void;
  insertHTML(html: string): void;
  replace(selection: DocSelection, text: string, decisionId?: string): boolean;
  locate(selection: DocSelection): boolean;
  insertLink(title: string, url: string): void;
  html(): string;
}
export interface MarkdownPatch { prefix: number; suffix: number; text: string }
interface DocDelta { rev: number; delta: string; patch: MarkdownPatch }
interface DocSync {
  rev: number;
  epoch: number;
  client: string;
  awareness?: string;
  delta?: string;
  patch?: MarkdownPatch;
  decision_id?: string;
}
interface PageParams { limit?: number; offset?: number }
interface DocFilter extends PageParams {
  q?: string; backlink?: string; mentioned?: number; req_id?: string;
  view?: string; parent_id?: string; kind?: string; owned?: number;
}
interface Page<T> { items: T[]; more: boolean }
interface DocUpdate {
  action: 'move' | 'rename' | 'trash' | 'restore' | 'favorite' | 'share';
  value?: string;
  user_id?: string;
  previous?: string;
}
export interface CreateDoc {
  workspace_id: string;
  title: string;
  kind: DocSummary['kind'];
  parent_id?: string;
  copy_id?: string;
  markdown?: string;
  req_id?: string;
}

const base = '/devhub/docs';
export const docsApi = {
  list: (workspace_id: string, params: DocFilter = {}) =>
    http.get<Page<DocSummary>>(base, { workspace_id, ...params }),
  get: (id: string, version?: string) => http.get<DocDetail>(`${base}/${id}`, { version }),
  create: (input: CreateDoc) => http.post<DocDetail>(base, input),
  update: (id: string, input: DocUpdate) => http.post<boolean>(`${base}/${id}/update`, input),
  sync: (id: string, input: DocSync) =>
    http.post<
      Pick<DocDetail, 'rev' | 'epoch' | 'updated_at' | 'title' | 'role' | 'req_id' | 'source_rev' | 'published_rev'> & {
        updates?: DocDelta[];
        saved: boolean;
        head?: DocDetail;
        peers: string[];
      }
    >(`${base}/${id}/sync`, input, false, AbortSignal.timeout(15000)),
  people: () => http.get<DocPerson[]>(`${base}/people`),
  members: (id: string) => http.get<DocMember[]>(`${base}/${id}/members`),
  versions: (id: string, params: PageParams = {}) => http.get<Page<DocVersion>>(`${base}/${id}/versions`, params),
  restore: (id: string, version: string, expect_rev: number) =>
    http.post<DocDetail>(`${base}/${id}/versions/${version}/restore`, { expect_rev }),
  nameVersion: (id: string, name: string, rev: number) =>
    http.post<boolean>(`${base}/${id}/versions`, { name, rev }),
  upload: async (id: string, file: File): Promise<{ url: string }> => {
    if (!/^image\/(png|jpeg|gif|webp)$/.test(file.type)) throw new Error('请选择 PNG、JPG、WebP 或 GIF 图片');
    if (file.size > 25 * 1024 * 1024) throw new Error('单张图片限 25 MiB');
    const item = await docsApi.attach(id, file);
    if (!/^image\/(png|jpeg|gif|webp)$/.test(item.content_type)) throw new Error('请选择有效的 PNG、JPG、WebP 或 GIF 图片');
    return { url: `/docs/${id}/files/${item.id}` };
  },
  attach: (id: string, file: File) => {
    const data = new FormData();
    data.append('file', file);
    return http.upload<{ id: string; name: string; content_type: string }>(`${base}/${id}/files`, data);
  },
  file: (id: string, file: string) => http.get<{ id: string; name: string; content: string; content_type: string }>(`${base}/${id}/files/${file}`),
};
