import MarkdownIt from 'markdown-it';
import {
  ClipboardCheck, FilePenLine, ListChecks, MessageSquarePlus,
  PenLine, ScanSearch, Sparkles, Workflow,
} from 'lucide-vue-next';
import { http } from '@/api/client';
import type { DocDetail, DocSelection } from '@/api/documents';

export const assistantModes = [
  { id: 'draft', label: '起草需求', icon: FilePenLine, hint: '例如：为门店设计批量退款流程，包括角色、范围和异常场景' },
  { id: 'polish', label: '润色文字', icon: PenLine, hint: '例如：保留字段名，减少重复，改为简明的操作说明' },
  { id: 'complete', label: '补全内容', icon: ListChecks, hint: '例如：接着写失败重试和状态流转，不重复上文' },
  { id: 'quality', label: '质量检查', icon: ScanSearch, hint: '例如：重点检查权限边界、需求冲突和验收指标' },
  { id: 'rules', label: '提取业务规则', icon: Workflow, hint: '例如：按角色提取触发条件、约束和例外' },
  { id: 'acceptance', label: '生成验收项', icon: ClipboardCheck, hint: '例如：覆盖正常流程、边界值和失败恢复' },
  { id: 'clarify', label: 'AI 选文澄清', icon: Sparkles, hint: '例如：找出选文中的歧义，给出可选方案' },
  { id: 'manual', label: '手动澄清', icon: MessageSquarePlus, hint: '针对选文，写下需要产品确认的问题（必填）' },
] as const;

export type AssistantAction = (typeof assistantModes)[number]['id'];
export type SuggestionTarget = 'clarification' | 'decision' | 'test_case';

export interface SuggestionReceipt {
  target: SuggestionTarget;
  entry_id?: string;
  decision_id?: string;
  artifact_id?: string;
  code: string;
  replayed: boolean;
}

export interface Suggestion {
  text: string;
  title: string;
  target: SuggestionTarget;
  receipt?: SuggestionReceipt;
}

interface AssistResponse {
  rev: number;
  req_id?: string;
  model?: string;
  truncated: boolean;
  items: string[];
}

export interface SuggestionPreview extends Omit<AssistResponse, 'items'> {
  action: AssistantAction;
  selection?: DocSelection;
  items: Suggestion[];
}

// Avoid fetching remote images or making generated links clickable in a preview.
const previewMarkdown = new MarkdownIt({ html: false, breaks: true }).disable(['image', 'link', 'autolink']);
export function renderSuggestion(text: string) {
  return previewMarkdown.render(text);
}

export async function generateSuggestions(
  doc: DocDetail, action: AssistantAction, instruction: string, selection?: DocSelection,
): Promise<SuggestionPreview> {
  const response = await http.post<AssistResponse>(`/devhub/docs/${encodeURIComponent(doc.id)}/assist`, {
    rev: doc.rev, action, instruction, selection: selection?.text,
  });
  const target = action === 'rules' ? 'decision' : action === 'acceptance' ? 'test_case' : 'clarification';
  return {
    ...response, action, selection,
    items: response.items.map((text) => ({
      text, target,
      title: (action === 'manual' ? instruction : text).trim().split('\n', 1)[0]
        .replace(/^[#>*\s-]+|\*+$/g, '').slice(0, 80),
    })),
  };
}

export function transferSuggestion(doc: DocDetail, preview: SuggestionPreview, item: Suggestion) {
  return http.post<SuggestionReceipt>(`/devhub/docs/${encodeURIComponent(doc.id)}/assist/transfer`, {
    rev: preview.rev, req_id: preview.req_id, action: preview.action,
    title: item.title, markdown: item.text, target: item.target,
  });
}
