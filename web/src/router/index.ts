import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { getToken } from '@/utils/auth'
import { guardTarget } from '@/router/guard'

// 大厅是公开页，游客也能看排队情况；取号接口本身要求登录。
const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/login/index.vue'),
    meta: { title: '登录', public: true },
  },
  {
    path: '/register',
    name: 'Register',
    component: () => import('@/views/register/index.vue'),
    meta: { title: '注册', public: true },
  },
  {
    path: '/',
    name: 'Hall',
    component: () => import('@/views/hall/index.vue'),
    meta: { title: '排队大厅', public: true },
  },
  {
    path: '/teller',
    name: 'Teller',
    component: () => import('@/views/teller/index.vue'),
    meta: { title: '叫号台' },
  },
  {
    path: '/admin',
    name: 'Admin',
    component: () => import('@/views/admin/index.vue'),
    meta: { title: '管理后台' },
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

// 守卫只判断有没有 token。角色权限由后端分组中间件兜底，
// 前端菜单按角色展示，避免刷新瞬间资料未到位就误跳。
router.beforeEach((to) => {
  const target = guardTarget(
    {
      name: to.name,
      meta: to.meta as { public?: boolean },
      fullPath: to.fullPath,
    },
    getToken(),
  )
  if (target === true) {
    return true
  }
  if (typeof target === 'string') {
    return target
  }
  return target
})

export default router
