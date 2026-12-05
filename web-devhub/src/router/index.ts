import { createRouter, createWebHistory } from 'vue-router';
import { getToken } from '@/api/client';

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', name: 'login', component: () => import('@/views/LoginView.vue'), meta: { public: true } },
    { path: '/', redirect: '/clarify' },
    { path: '/reqs', name: 'reqs', component: () => import('@/views/ReqsView.vue') },
    { path: '/clarify', name: 'clarify', component: () => import('@/views/ClarifyView.vue') },
    { path: '/artifacts', name: 'artifacts', component: () => import('@/views/ArtifactView.vue') },
    { path: '/plan', name: 'plan', component: () => import('@/views/PlanView.vue') },
    { path: '/workitems', name: 'workitems', component: () => import('@/views/WorkItemView.vue') },
    { path: '/workspace', name: 'workspace', component: () => import('@/views/WorkspaceView.vue') },
    { path: '/tokens', name: 'tokens', component: () => import('@/views/TokensView.vue') },
  ],
});

router.beforeEach((to) => {
  if (!to.meta.public && !getToken()) {
    return { path: '/login', query: { redirect: to.fullPath } };
  }
  if (to.path === '/login' && getToken()) {
    return { path: '/clarify' };
  }
  return true;
});

export default router;
