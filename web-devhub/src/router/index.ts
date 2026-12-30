import { createRouter, createWebHistory } from 'vue-router';
import { getToken } from '@/api/client';

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: () => import('@/views/LoginView.vue'),
      meta: { public: true },
    },
    {
      path: '/',
      name: 'home',
      component: () => import('@/views/HomeView.vue'),
    },
    {
      path: '/docs/:docId?',
      name: 'documents',
      component: () => import('@/views/DocumentsView.vue'),
    },
    {
      path: '/docs/:docId/versions/:versionId',
      name: 'document-version',
      component: () => import('@/views/DocVersionView.vue'),
    },
    {
      path: '/docs/:docId/files/:fileId',
      name: 'doc-file',
      component: () => import('@/views/DocFileView.vue'),
    },
    {
      path: '/workspace',
      name: 'workspace',
      component: () => import('@/views/WorkspaceView.vue'),
    },
    {
      path: '/tokens',
      name: 'tokens',
      component: () => import('@/views/TokensView.vue'),
    },
    {
      path: '/guide',
      name: 'guide',
      component: () => import('@/views/GuideView.vue'),
    },
    {
      path: '/reqs/new',
      name: 'req-new',
      component: () => import('@/views/NewReqView.vue'),
    },
    {
      path: '/reqs/:reqId',
      component: () => import('@/views/ReqLayout.vue'),
      redirect: (to) => `/reqs/${to.params.reqId}/prd`,
      children: [
        {
          path: 'prd',
          name: 'req-prd',
          component: () => import('@/views/PrdDocView.vue'),
        },
        {
          path: 'clarify',
          name: 'req-clarify',
          component: () => import('@/views/ClarifyView.vue'),
        },
        {
          path: 'artifacts',
          name: 'req-artifacts',
          component: () => import('@/views/ArtifactView.vue'),
        },
        {
          path: 'plan',
          name: 'req-plan',
          component: () => import('@/views/PlanView.vue'),
        },
        {
          path: 'workitems',
          name: 'req-workitems',
          component: () => import('@/views/WorkItemView.vue'),
        },
        {
          path: 'drift',
          name: 'req-drift',
          component: () => import('@/views/DriftView.vue'),
        },
      ],
    },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
});

router.beforeEach((to) => {
  if (!to.meta.public && !getToken()) {
    return { path: '/login', query: { redirect: to.fullPath } };
  }
  if (to.path === '/login' && getToken()) {
    return { path: '/' };
  }
  return true;
});

export default router;
