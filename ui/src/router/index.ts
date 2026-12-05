import { createRouter, createWebHistory } from 'vue-router'
import type { RouteRecordRaw } from 'vue-router'
import { useAuthStore } from '../stores/auth'

const routes: RouteRecordRaw[] = [
  {
    path: '/',
    name: 'home',
    component: () => import('../views/HomeView.vue'),
    // 主页也需要登录后再访问
    meta: { requiresAuth: true },
  },
  {
    path: '/login',
    name: 'login',
    component: () => import('../views/LoginView.vue'),
  },
  {
    path: '/about',
    name: 'about',
    component: () => import('../views/AboutView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/admin',
    component: () => import('../views/admin/AdminLayout.vue'),
    meta: { requiresAuth: true },
    children: [
      {
        path: '',
        redirect: '/admin/tools',
      },
      {
        path: 'tools',
        name: 'admin-tools',
        component: () => import('../views/admin/ToolsView.vue'),
      },
      {
        path: 'categories',
        name: 'admin-categories',
        component: () => import('../views/admin/CatelogView.vue'),
      },
      {
        path: 'search-engines',
        name: 'admin-search-engines',
        component: () => import('../views/admin/SearchEngineView.vue'),
      },
      {
        path: 'api-token',
        name: 'admin-api-token',
        component: () => import('../views/admin/ApiTokenView.vue'),
      },
      {
        path: 'users',
        name: 'admin-users',
        component: () => import('../views/admin/UsersView.vue'),
        // 用户管理只有管理员能进
        meta: { requiresAdmin: true },
      },
      {
        path: 'settings',
        name: 'admin-settings',
        component: () => import('../views/admin/SettingView.vue'),
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/',
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

// 所有页面（登录页除外）都需要登录；/admin/users 只有管理员能进
router.beforeEach(async (to) => {
  const token = window.localStorage.getItem('_token')
  if (to.meta.requiresAuth && !token) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  // 已登录时不再显示登录页
  if (to.path === '/login' && token) {
    return { path: '/' }
  }
  if (to.meta.requiresAuth) {
    const auth = useAuthStore()
    await auth.load()
    // 登录态失效（token 过期 / 用户被删除）：回登录页
    if (!auth.user) {
      window.localStorage.removeItem('_token')
      return { path: '/login', query: { redirect: to.fullPath } }
    }
    if (to.meta.requiresAdmin && !auth.isAdmin) {
      return { path: '/admin/tools' }
    }
  }
  return true
})

export default router
