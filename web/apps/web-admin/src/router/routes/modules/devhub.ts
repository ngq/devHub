import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    name: 'DevHub',
    path: '/devhub',
    redirect: '/devhub/reqs',
    meta: {
      icon: 'lucide:git-branch',
      order: 1,
      title: '研发协同 (DevHub)',
    },
    children: [
      {
        name: 'DevHubReqs',
        path: 'reqs',
        component: () => import('#/views/devhub/reqs/index.vue'),
        meta: {
          icon: 'lucide:list-checks',
          title: '大需求列表',
        },
      },
      {
        name: 'DevHubClarify',
        path: 'reqs/:id/clarify',
        component: () => import('#/views/devhub/clarify/index.vue'),
        meta: {
          hideInMenu: true,
          title: '三栏澄清工作台',
        },
      },
      {
        name: 'DevHubArtifacts',
        path: 'reqs/:id/artifacts',
        component: () => import('#/views/devhub/artifact/index.vue'),
        meta: {
          hideInMenu: true,
          title: '产物与契约详情',
        },
      },
      {
        name: 'DevHubPlan',
        path: 'reqs/:id/plan',
        component: () => import('#/views/devhub/plan/index.vue'),
        meta: {
          hideInMenu: true,
          title: '实施计划',
        },
      },
      {
        name: 'DevHubWorkItems',
        path: 'workitems',
        component: () => import('#/views/devhub/workitem/index.vue'),
        meta: {
          icon: 'lucide:hammer',
          title: '开发工位与 AC 矩阵',
        },
      },
      {
        name: 'DevHubWorkspaces',
        path: 'workspaces',
        component: () => import('#/views/devhub/workspace/index.vue'),
        meta: {
          icon: 'lucide:folder-git-2',
          title: '工作区与仓库',
        },
      },
      {
        name: 'DevHubTokens',
        path: 'tokens',
        component: () => import('#/views/devhub/tokens/index.vue'),
        meta: {
          icon: 'lucide:key-round',
          title: 'PAT 令牌与 MCP',
        },
      },
    ],
  },
];

export default routes;
