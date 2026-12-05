import { createRouter, createWebHistory } from 'vue-router'
import type { RouteRecordRaw } from 'vue-router'
import { isAdminLogin, isLogin } from '../utils/auth'

const routes: RouteRecordRaw[] = [
  {
    path: '/',
    name: 'home',
    component: () => import('../views/HomeView.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/login',
    name: 'login',
    component: () => import('../views/LoginView.vue'),
    meta: { public: true },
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
        path: 'settings',
        name: 'admin-settings',
        component: () => import('../views/admin/SettingView.vue'),
      },
      {
        path: 'users',
        name: 'admin-users',
        component: () => import('../views/admin/UsersView.vue'),
        meta: { requiresAdmin: true },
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

// 除登录页外，所有页面（含主页与后台）都需要先登录
router.beforeEach((to) => {
  if (to.meta.public) {
    // 已登录时不必再看登录页，回到原本要访问的页面
    if (to.name === 'login' && isLogin()) {
      const redirect = to.query.redirect
      const safe = typeof redirect === 'string' && redirect.startsWith('/') && !redirect.startsWith('//')
      return { path: safe ? redirect : '/' }
    }
    return true
  }
  if (!isLogin()) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  // 用户管理仅管理员可进入；普通用户直接访问时退回工具管理
  if (to.meta.requiresAdmin && !isAdminLogin()) {
    return { path: '/admin/tools' }
  }
  return true
})

export default router