<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useUserStore } from '@/store/modules/user'
import { useQueueStore } from '@/store/modules/queue'
import { connectWS, disconnectWS, isWSConnected } from '@/utils/ws'

const router = useRouter()
const user = useUserStore()
const queue = useQueueStore()

// 首屏补齐用户资料：只影响菜单展示，权限仍由后端判定。
onMounted(() => {
  void user.fetchMe()
  void queue.refresh()

  // 游客也建立公开订阅。快照由 store 按版本更新，取号仍走 HTTP 加 JWT。
  connectWS(
    (snapshot, version) => queue.applyQueueSnapshot(snapshot, version),
    (data, eventVersion) => queue.handleCalledEvent(data, user.profile?.id ?? 0, eventVersion),
  )
})

// 定时轮询只在 WebSocket 断开时生效，避免两种通道同时打接口。
const timer = window.setInterval(() => {
  if (!isWSConnected()) {
    void queue.refresh()
  }
}, 5000)

// leave 在应用销毁时清掉兜底定时器与连接。
function leave(): void {
  window.clearInterval(timer)
  disconnectWS()
}

onBeforeUnmount(leave)

// 退出登录时断开连接并重连成游客，保证定向事件不再送达。
async function logout(): Promise<void> {
  await user.logout()
  disconnectWS()
  connectWS(
    (snapshot, version) => queue.applyQueueSnapshot(snapshot, version),
    (data, eventVersion) => queue.handleCalledEvent(data, 0, eventVersion),
  )
  void router.replace('/')
}
</script>

<template>
  <el-container class="app-shell">
    <el-header class="app-header">
      <div class="brand">银行排队叫号系统</div>
      <el-menu mode="horizontal" :default-active="router.currentRoute.value.path" router>
        <el-menu-item index="/">排队大厅</el-menu-item>
        <el-menu-item v-if="user.isTeller" index="/teller">叫号台</el-menu-item>
        <el-menu-item v-if="user.isAdmin" index="/admin">管理后台</el-menu-item>
      </el-menu>
      <div class="header-actions">
        <template v-if="user.token">
          <span>{{ user.username }}</span>
          <el-button size="small" type="danger" @click="logout">退出</el-button>
        </template>
        <template v-else>
          <el-button size="small" @click="router.push('/login')">登录</el-button>
          <el-button size="small" type="primary" @click="router.push('/register')">注册</el-button>
        </template>
      </div>
    </el-header>
    <el-main>
      <router-view />
    </el-main>
  </el-container>
</template>

<style scoped>
.app-shell {
  min-height: 100vh;
}

.app-header {
  display: flex;
  align-items: center;
  gap: 24px;
  height: 60px;
  padding: 0 20px;
  border-bottom: 1px solid var(--el-border-color);
}

.brand {
  font-size: 18px;
  font-weight: 600;
  white-space: nowrap;
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}
</style>
