// 路由守卫的纯逻辑，单独成文件便于单测。
// 只判断登录态，角色不在守卫里判断：刷新页面时 profile 尚未拉回，
// 那时候按角色跳转会把真正的柜员和管理员弹回大厅。

const AUTH_PAGES = ['Login', 'Register']

export type GuardTarget = true | string | { path: string; query: { redirect: string } }

// guardTarget 输入目标路由与 token，返回放行或改道。
export function guardTarget(
  to: { name?: unknown; meta: { public?: boolean }; fullPath: string },
  token: string,
): GuardTarget {
  const isPublic = to.meta.public === true

  if (!token) {
    // 记下原地址，登录后可回到用户想去的地方。
    return isPublic ? true : { path: '/login', query: { redirect: to.fullPath } }
  }

  // 已登录时不该再停在登录或注册页。
  if (AUTH_PAGES.includes(String(to.name))) {
    return '/'
  }
  return true
}
