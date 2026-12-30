import type { ReqSummary, STAGES } from '@/api/devhub';
import type { AssistantAction } from '@/components/docs/assistant';

export const roleIds = ['product', 'designer', 'architect', 'backend', 'frontend', 'qa', 'manager'] as const;
export type Role = (typeof roleIds)[number];
export type Perspective = Role | 'all';
export interface RoleSelection {
  selected: Role[];
  primary: Role | null;
}
export type ReqRoute = 'req-prd' | 'req-clarify' | 'req-artifacts' | 'req-plan' | 'req-workitems' | 'req-drift';
export type ModuleKey = 'documents' | 'req-new' | 'workspace' | 'tokens' | ReqRoute;

export const moduleLabels: Record<ModuleKey, string> = {
  documents: '文档空间',
  'req-new': '新建需求',
  workspace: '工作区与仓库',
  tokens: 'AI 与访问令牌',
  'req-prd': '需求文档',
  'req-clarify': '澄清工作台',
  'req-artifacts': '产物与评审',
  'req-plan': '实施切片',
  'req-workitems': '工位看板',
  'req-drift': '漂移与验收',
};

interface Profile {
  label: string;
  summary: string;
  primary: readonly ModuleKey[];
  shortcuts: readonly ModuleKey[];
  more: readonly ModuleKey[];
  landing: ReqRoute;
  stages: readonly (typeof STAGES)[number]['key'][];
  prioritize?: 'risk' | 'clarify' | 'review';
  worker?: 'fe' | 'be' | 'qa';
  artifacts: readonly string[];
  ai: readonly { action: AssistantAction; instruction: string }[];
}

// These identifiers select presentation only. They are not IAM or assignee roles.
export const profiles: Record<Perspective, Profile> = {
  all: {
    shortcuts: [],
    label: '全部功能',
    summary: '按原有顺序查看所有可用模块',
    landing: 'req-prd',
    primary: [],
    more: [],
    stages: [],
    artifacts: [],
    ai: [],
  },
  product: {
    shortcuts: ['req-new', 'documents', 'req-clarify'],
    label: '产品经理',
    summary: '关注需求澄清、冻结和产品验收',
    landing: 'req-prd',
    primary: ['documents', 'req-new', 'req-prd', 'req-clarify', 'req-drift'],
    more: ['workspace', 'req-plan'],
    stages: ['s1_clarify', 's2_freeze', 's8_accept'],
    prioritize: 'clarify',
    artifacts: ['req_spec'],
    ai: [
      { action: 'draft', instruction: '按用户、目标、范围、核心流程和例外场景起草需求，标出待确认的问题。' },
      { action: 'clarify', instruction: '找出这段描述的业务歧义，给出产品需要确认的选项和影响。' },
      { action: 'acceptance', instruction: '把业务目标拆成可观察、可验证的验收标准，覆盖失败分支。' },
    ],
  },
  designer: {
    shortcuts: ['req-artifacts', 'req-prd', 'documents'],
    label: 'UI/UX 设计师',
    summary: '关注页面流程、交互状态与设计评审',
    landing: 'req-artifacts',
    primary: ['documents', 'req-artifacts', 'req-prd'],
    more: ['workspace', 'tokens', 'req-plan', 'req-workitems', 'req-drift'],
    stages: ['s3_design', 's6_impl_fe'],
    artifacts: ['ui_contract'],
    ai: [
      { action: 'quality', instruction: '按操作路径检查页面状态，补充空态、等待、错误反馈和无障碍交互。' },
      { action: 'clarify', instruction: '指出所选内容中不明确的交互触发条件、反馈和撤销方式。' },
    ],
  },
  architect: {
    shortcuts: ['req-artifacts', 'req-plan', 'req-drift'],
    label: '技术负责人',
    summary: '优先核对高风险需求、技术契约和依赖',
    landing: 'req-artifacts',
    primary: ['workspace', 'req-artifacts', 'req-clarify', 'req-plan', 'req-drift'],
    more: ['req-new'],
    stages: ['s2_freeze', 's3_design', 's4_plan'],
    prioritize: 'risk',
    artifacts: ['api_contract', 'data_contract', 'ui_contract'],
    ai: [
      { action: 'quality', instruction: '检查模块边界、跨服务依赖、兼容性、容量和回退方案。' },
      { action: 'rules', instruction: '提取跨模块调用的前置条件、数据约束与失败处理规则。' },
    ],
  },
  backend: {
    shortcuts: ['req-workitems', 'req-artifacts', 'workspace'],
    label: '后端开发',
    summary: '关注后端实现、接口契约和数据约束',
    landing: 'req-workitems',
    primary: ['workspace', 'tokens', 'req-workitems', 'req-artifacts', 'req-plan'],
    more: ['req-new'],
    stages: ['s5_impl_be'],
    worker: 'be',
    artifacts: ['api_contract', 'data_contract'],
    ai: [
      { action: 'rules', instruction: '提取接口输入输出、数据校验、事务边界与幂等规则。' },
      { action: 'quality', instruction: '检查并发更新、重复提交、重试和异常回滚时的数据一致性。' },
    ],
  },
  frontend: {
    shortcuts: ['req-workitems', 'req-artifacts', 'req-prd'],
    label: '前端开发',
    summary: '关注前端实现、页面交互与接口联调',
    landing: 'req-workitems',
    primary: ['workspace', 'tokens', 'req-workitems', 'req-artifacts'],
    more: ['req-new'],
    stages: ['s6_impl_fe'],
    worker: 'fe',
    artifacts: ['ui_contract', 'api_contract'],
    ai: [
      { action: 'quality', instruction: '检查表单校验、异步页面状态、接口联调和异常提示是否完整。' },
      { action: 'acceptance', instruction: '为页面交互和接口联调列出可操作的前端验收步骤与预期结果。' },
    ],
  },
  qa: {
    shortcuts: ['req-drift', 'req-artifacts', 'req-workitems'],
    label: '测试工程师',
    summary: '关注测试验证、回归范围和验收覆盖',
    landing: 'req-drift',
    primary: ['req-drift', 'req-artifacts', 'req-clarify'],
    more: ['req-new'],
    stages: ['s7_test', 's8_accept'],
    prioritize: 'review',
    worker: 'qa',
    artifacts: ['req_spec', 'test_case'],
    ai: [
      { action: 'acceptance', instruction: '按正常路径、边界值、权限差异和异常恢复生成可执行的验收项。' },
      { action: 'quality', instruction: '分析当前需求的回归范围，指出可能遗漏的测试场景和依据。' },
    ],
  },
  manager: {
    shortcuts: ['req-plan', 'req-workitems', 'req-drift'],
    label: '项目经理',
    summary: '关注高风险事项、实施计划和交付进度',
    landing: 'req-plan',
    primary: ['req-plan', 'req-workitems', 'req-drift'],
    more: ['tokens'],
    stages: ['s4_plan', 's5_impl_be', 's6_impl_fe', 's7_test', 's8_accept'],
    prioritize: 'risk',
    artifacts: [],
    ai: [
      { action: 'quality', instruction: '根据需求范围识别交付风险、前置依赖和需要协调的事项，不推测人员或日期。' },
      { action: 'clarify', instruction: '列出所选范围中尚未明确的依赖、责任边界和需要确认的里程碑。' },
    ],
  },
};

export function perspectiveTarget(active: Perspective, reqId: string) {
  return reqId ? { name: profiles[active].landing, params: { reqId } } : { name: 'home' };
}

export function combinedProfile(ordered: readonly Role[]) {
  const base = profiles[ordered[0] ?? 'all'];
  if (ordered.length < 2) return base;
  const members = ordered.map((id) => profiles[id]);
  const stages = new Set(members.flatMap((p) => p.stages));
  return {
    ...base,
    label: `${base.label} +${ordered.length - 1}`,
    summary: `同时关注：${members.slice(1).map((p) => p.label).join('、')}`,
    primary: [...new Set(members.flatMap((p) => p.primary))],
    // Low-priority links stay folded only if every selected role folds them.
    more: base.more.filter((key) => members.every((p) => p.more.includes(key))),
    shortcuts: [...new Set(members.flatMap((p) => p.shortcuts))],
    artifacts: [...new Set(members.flatMap((p) => p.artifacts))],
    stages: [...stages].sort(),
  };
}

export function prioritizeRequirements(rows: ReqSummary[], ordered: readonly Role[]): ReqSummary[] {
  if (!ordered.length) return rows;
  // Primary urgent, primary stages, other roles' urgent/stages, then the rest.
  // Keep the service's order within a bucket, including search results.
  const buckets: ReqSummary[][] = [[], [], [], [], []];
  for (const row of rows) {
    const review = row.reaudit_hint === '建议复审';
    let bucket = 4;
    for (const id of ordered) {
      const { stages, prioritize } = profiles[id];
      const urgent =
        (prioritize === 'clarify' && row.residual_count > 0) ||
        (prioritize === 'risk' && row.risk_level === 'strict') ||
        (!!prioritize && review);
      if (urgent || stages.some((stage) => stage === row.current_stage)) {
        bucket = Math.min(bucket, (id === ordered[0] ? 0 : 2) + (urgent ? 0 : 1));
        if (bucket <= 2) break;
      }
    }
    buckets[bucket].push(row);
  }
  return buckets.flat();
}

export function groupNavigation<T extends { name: ModuleKey }>(
  links: readonly T[],
  { primary, more }: Pick<Profile, 'primary' | 'more'>,
  current: unknown,
) {
  const main: T[] = [],
    secondary: T[] = [];
  for (const link of links) {
    if (link.name !== current && more.includes(link.name)) secondary.push(link);
    else main.push(link);
  }
  // A link promoted because it is open should not permanently change the user's profile.
  const ordered = primary.flatMap((name) => main.filter((link) => link.name === name));
  return { visible: ordered.concat(main.filter((link) => !primary.includes(link.name))), more: secondary };
}
