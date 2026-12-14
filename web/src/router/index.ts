import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { getToken } from '@/utils/auth'
import { guardTarget } from '@/router/guard'

// 路由表。
// meta.public 为 true 的页面游客可进，登录页与注册页也在公开组里，
// 这样未登录用户被重定向到登录页时不会形成循环。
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
    // 大厅是游客入口，排队状态走公开 WebSocket，取号才需要登录
    path: '/',
    name: 'Hall',
    component: () => import('@/views/hall/index.vue'),
    meta: { title: '排队大厅', public: true },
  },
  {
    // 叫号台与后台只做登录拦截，角色由页面内部判断并提示，
    // 避免刷新时用户资料还没拉回来就被误判成无权限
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
  {
    // 手输错误的地址时回到大厅，避免顶栏还在、内容区一片空白。
    path: '/:pathMatch(.*)*',
    redirect: '/',
  },
]

// history 模式去掉地址栏的井号。
// 组件全部按路由懒加载，首屏只下载大厅与公共依赖。
// 刷新任意路径时依赖服务端回落到 index.html，部署时要配这一条。
const router = createRouter({
  history: createWebHistory(),
  routes,
})

// 守卫只判断有没有 token，角色判断留给页面与后端。
// 这样刷新 /admin 时不会因为 profile 尚未拉回而被弹回大厅。
// 具体跳转规则抽在 guard.ts，便于单测覆盖。
// 返回 true 放行，返回字符串改道，返回带 query 的对象会保留原地址。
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
