<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useUserStore } from '@/store/modules/user'
import { useQueueStore } from '@/store/modules/queue'
import { connectWS, disconnectWS, isWSConnected } from '@/utils/ws'
import { releaseAccount, touchAccount } from '@/utils/auth'

const router = useRouter()
const route = useRoute()
const user = useUserStore()
const queue = useQueueStore()

// live 只用于导航上的连接指示，不参与业务判定。
// 5 秒检查一次连接状态，断线时同时触发一次轮询兜底。
const live = ref(false)
let timer = 0

// roleLabel 把角色常量翻成中文，显示在用户 chip 的第二行。
// 未识别的角色返回空串，chip 只显示用户名。
const roleLabel = computed(() => {
  if (user.role === 'admin') {
    return '管理员'
  }
  if (user.role === 'teller') {
    return '柜员'
  }
  if (user.role === 'vip') {
    return 'VIP 客户'
  }
  if (user.role === 'normal') {
    return '普通客户'
  }
  return ''
})

// 导航项按角色显示，权限判定仍在后端，这里只做入口收敛。
// 普通客户只看得到大厅，柜员多一个叫号台，管理员再多一个后台。
const navItems = computed(() => {
  const items = [{ path: '/', label: '排队大厅' }]
  if (user.isTeller) {
    items.push({ path: '/teller', label: '叫号台' })
  }
  if (user.isAdmin) {
    items.push({ path: '/admin', label: '管理后台' })
  }
  return items
})

// 首屏补齐用户资料：只影响菜单展示，权限仍由后端判定。
// 同时建立游客级 WebSocket 订阅，登录后再由 store 重连成登录身份。
onMounted(() => {
  void user.fetchMe()
  void queue.refresh()

  // 游客也建立公开订阅。快照由 store 按版本更新，取号仍走 HTTP 加 JWT。
  connectWS(
    (snapshot, version) => queue.applyQueueSnapshot(snapshot, version),
    (data) => queue.handleCalledEvent(data, user.profile?.id ?? 0),
  )

  // 标签页关掉时浏览器不会通知其它标签页，关闭前主动释放一次占用。
  // 没来得及执行也没关系，占用表 20 秒没有心跳就会自动过期。
  // 事件对象会被当成第一个参数传进来，这里包一层，避免被误认成用户名。
  window.addEventListener('beforeunload', handleUnload)

  timer = window.setInterval(() => {
    live.value = isWSConnected()
    // 定时轮询只在 WebSocket 断开时生效，避免两种通道同时打接口。
    if (!live.value) {
      void queue.refresh()
    }
    // 心跳让登录页知道这个标签页还开着，同角色自动分配才不会撞到同一个人。
    touchAccount()
  }, 5000)
  live.value = isWSConnected()
})

// handleUnload 在标签页关闭时释放账号占用。
function handleUnload(): void {
  releaseAccount()
}

// leave 在应用销毁时清掉兜底定时器与连接。
function leave(): void {
  window.clearInterval(timer)
  window.removeEventListener('beforeunload', handleUnload)
  releaseAccount()
  disconnectWS()
}

onBeforeUnmount(leave)

// logout 先撤销刷新链，再以游客身份重连。
// 不重连的话旧连接仍带着已登录身份，服务端还会继续推定向事件。
// 退出即使接口失败也要清本地状态，user.logout 内部已经吞掉网络异常。
async function logout(): Promise<void> {
  await user.logout()
  connectWS(
    (snapshot, version) => queue.applyQueueSnapshot(snapshot, version),
    (data) => queue.handleCalledEvent(data, 0),
  )
  void router.replace('/')
}

// handleCommand 处理用户菜单。
// 下拉项的命令值直接写成路由路径，跳转与退出用同一个回调，减少分支。
// 菜单命令只有两种：以斜杠开头的是路由路径，logout 是退出。
// 这里不做权限判断，路由守卫与后端接口各自会拦。
function handleCommand(command: string): void {
  if (command === 'logout') {
    void logout()
    return
  }
  void router.push(command)
}
</script>

<template>
  <div class="shell">
    <header class="nav">
      <div class="nav-inner">
        <router-link to="/" class="brand">
          <span class="brand-mark">Q</span>
          <span class="brand-text">银行叫号</span>
        </router-link>

        <nav class="nav-links">
          <router-link
            v-for="item in navItems"
            :key="item.path"
            :to="item.path"
            class="nav-link"
            :class="{ active: route.path === item.path }"
          >
            {{ item.label }}
          </router-link>
        </nav>

        <div class="nav-actions">
          <span class="live" :class="{ on: live }">
            <i class="live-dot" />
            {{ live ? '实时' : '轮询' }}
          </span>

          <el-dropdown v-if="user.token" trigger="click" @command="handleCommand">
            <button class="user-chip" type="button">
              <!-- 有 token 但资料拉不回来（账号被禁用或登录失效）时，
                   胶囊不能空着，否则页头看起来像坏了 -->
              <span class="avatar">
                {{ user.username ? user.username.slice(0, 1).toUpperCase() : '?' }}
              </span>
              <span class="user-meta">
                <span class="user-name">{{ user.username || '身份待确认' }}</span>
                <span class="user-role">{{ user.profile ? roleLabel : '请重新登录' }}</span>
              </span>
              <el-icon class="chevron"><ArrowDown /></el-icon>
            </button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="/">排队大厅</el-dropdown-item>
                <el-dropdown-item v-if="user.isTeller" command="/teller">叫号台</el-dropdown-item>
                <el-dropdown-item v-if="user.isAdmin" command="/admin">管理后台</el-dropdown-item>
                <el-dropdown-item command="logout" divided>退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>

          <template v-else>
            <el-button text class="nav-auth" @click="router.push('/login')">登录</el-button>
            <el-button type="primary" round @click="router.push('/register')">注册</el-button>
          </template>
        </div>
      </div>
    </header>

    <!-- 路由内容在导航下方滚动，导航用 sticky 保持可见 -->
    <main class="main">
      <router-view />
    </main>
  </div>
</template>

<style scoped>
.shell {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
}

/* 悬浮磨砂导航，滚动时内容从下方穿过 */
.nav {
  position: sticky;
  top: 0;
  z-index: 100;
  background: rgba(245, 245, 247, 0.72);
  backdrop-filter: saturate(180%) blur(20px);
  -webkit-backdrop-filter: saturate(180%) blur(20px);
  border-bottom: 1px solid rgba(0, 0, 0, 0.06);
}

.nav-inner {
  max-width: 1120px;
  margin: 0 auto;
  height: 56px;
  padding: 0 24px;
  display: flex;
  align-items: center;
  gap: 28px;
}

.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  text-decoration: none;
  color: var(--qb-text);
}

.brand-mark {
  width: 28px;
  height: 28px;
  border-radius: 9px;
  display: grid;
  place-items: center;
  font-size: 15px;
  font-weight: 700;
  color: #fff;
  background: linear-gradient(160deg, #2f8bf5, #0066cc);
  box-shadow: 0 2px 8px rgba(0, 113, 227, 0.32);
}

.brand-text {
  font-size: 15px;
  font-weight: 600;
  letter-spacing: -0.01em;
}

.nav-links {
  display: flex;
  align-items: center;
  gap: 4px;
}

.nav-link {
  padding: 6px 12px;
  border-radius: 980px;
  font-size: 13px;
  color: var(--qb-text-secondary);
  text-decoration: none;
  transition: background 0.2s ease, color 0.2s ease;
}

.nav-link:hover {
  background: rgba(0, 0, 0, 0.04);
  color: var(--qb-text);
}

.nav-link.active {
  background: rgba(0, 0, 0, 0.06);
  color: var(--qb-text);
  font-weight: 500;
}

.nav-actions {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 10px;
}

.live {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--qb-text-tertiary);
}

.live-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--qb-text-tertiary);
}

.live.on .live-dot {
  background: var(--qb-green);
  box-shadow: 0 0 0 3px var(--qb-green-soft);
}

.user-chip {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 10px 4px 4px;
  border: none;
  border-radius: 980px;
  background: rgba(255, 255, 255, 0.72);
  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.06);
  cursor: pointer;
  font-family: inherit;
  transition: background 0.2s ease;
}

.user-chip:hover {
  background: #fff;
}

.avatar {
  width: 26px;
  height: 26px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: var(--qb-blue-soft);
  color: var(--qb-blue);
  font-size: 12px;
  font-weight: 600;
}

.user-meta {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  line-height: 1.2;
}

.user-name {
  font-size: 12px;
  font-weight: 500;
  color: var(--qb-text);
}

.user-role {
  font-size: 10px;
  color: var(--qb-text-tertiary);
}

.chevron {
  font-size: 12px;
  color: var(--qb-text-tertiary);
}

.nav-auth {
  color: var(--qb-text-secondary);
  font-size: 13px;
}

.main {
  flex: 1;
}

@media (max-width: 720px) {
  .nav-inner {
    padding: 0 16px;
    gap: 12px;
  }

  .brand-text,
  .live,
  .user-meta {
    display: none;
  }

  .nav-links {
    gap: 0;
  }

  .nav-link {
    padding: 6px 8px;
    font-size: 12px;
  }
}
</style>
