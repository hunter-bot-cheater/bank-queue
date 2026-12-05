<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { ElMessage, ElNotification } from 'element-plus'
import QueueCard from '@/components/QueueCard.vue'
import RingBufferView from '@/components/RingBufferView.vue'
import { takeNumber, insertTicket, getRingState } from '@/api/queue'
import type { RingSnapshot } from '@/api/queue'
import { useQueueStore } from '@/store/modules/queue'
import { useUserStore } from '@/store/modules/user'
import { ticketStatusLabel, windowStateLabel, windowStateTagType } from '@/utils/labels'

const queue = useQueueStore()
const user = useUserStore()

const waiting = computed(() => queue.totalWaiting)
const myTicket = computed(() => queue.myTicket)
const ring = ref<RingSnapshot | null>(null)

// loadRing 拉循环队列的底层数组布局，只做展示，失败时保留上一次结果。
async function loadRing(): Promise<void> {
  try {
    ring.value = await getRingState()
  } catch {
    // 演示面板拿不到数据不影响取号，静默保留旧值。
  }
}

// newRequestID 用浏览器随机源生成，取号重试时靠它保证幂等。
function newRequestID(): string {
  const bytes = new Uint8Array(16)
  crypto.getRandomValues(bytes)
  let result = ''
  for (let i = 0; i < bytes.length; i++) {
    result += bytes[i].toString(16).padStart(2, '0')
  }
  return result
}

async function take(): Promise<void> {
  try {
    const ticket = await takeNumber(newRequestID())
    queue.setMyTicket(ticket)
    await queue.refreshMyTicket()
    await loadRing()
    ElMessage.success(`取号成功：${ticket.ticket_no}`)
  } catch {
    // 错误提示由请求拦截器统一弹出。
  }
}

async function insert(): Promise<void> {
  if (!myTicket.value) {
    return
  }
  try {
    await insertTicket(myTicket.value.ticket_no)
    await queue.refreshMyTicket()
    await loadRing()
    ElMessage.success('插队成功，已排到 VIP 队头')
  } catch {
    // 错误提示由请求拦截器统一弹出。
  }
}

// 定向叫号事件每次都是一条新对象，watch 只会触发一次，不会重复弹窗。
// 命中自己的号票时提示，并立刻刷新号票让页面切到「已叫号」状态。
watch(
  () => queue.lastCalled,
  (called) => {
    if (!called) {
      return
    }
    if (myTicket.value && called.ticket_no === myTicket.value.ticket_no) {
      ElNotification({
        title: '您的号被叫到了',
        message: `请前往 ${called.window}`,
        type: 'success',
      })
      void queue.refreshMyTicket()
    }
  },
)

onMounted(() => {
  void queue.refresh()
  void queue.refreshMyTicket()
  void loadRing()
})
</script>

<template>
  <div class="page">
    <div class="toolbar">
      <el-button type="primary" :disabled="!user.isCustomer" @click="take">取号</el-button>
      <el-button
        v-if="myTicket && myTicket.kind === 'vip' && !myTicket.insert_used"
        type="warning"
        @click="insert"
      >
        VIP 插队
      </el-button>
      <el-tag type="info">当前共 {{ waiting }} 人等待</el-tag>
      <el-tag type="success">平均等待 {{ queue.snapshot.stats.avg_wait_seconds }} 秒</el-tag>
      <el-tag>已办理 {{ queue.snapshot.stats.served }} 人</el-tag>
    </div>

    <el-alert
      v-if="!user.token"
      title="游客只能查看排队情况，取号请先登录"
      type="info"
      :closable="false"
      class="login-tip"
    />

    <el-descriptions v-if="myTicket" title="我的号票" :column="4" border class="my-ticket">
      <el-descriptions-item label="号码">{{ myTicket.ticket_no }}</el-descriptions-item>
      <el-descriptions-item label="状态">{{ ticketStatusLabel(myTicket.status) }}</el-descriptions-item>
      <el-descriptions-item label="窗口">{{ myTicket.window_name || '待分配' }}</el-descriptions-item>
      <el-descriptions-item label="取号时间">{{ myTicket.created_at }}</el-descriptions-item>
    </el-descriptions>

    <div class="grid">
      <QueueCard title="普通队列" :queue="queue.snapshot.queues.normal" type="primary" />
      <QueueCard title="VIP 队列" :queue="queue.snapshot.queues.vip" type="success" />
    </div>

    <el-card class="ring-card" shadow="never">
      <template #header>
        <div class="ring-card-header">
          <span>循环队列内部结构</span>
          <el-button size="small" @click="loadRing">刷新布局</el-button>
        </div>
      </template>
      <template v-if="ring">
        <RingBufferView title="普通队列" :ring="ring.normal" />
        <RingBufferView title="VIP 队列" :ring="ring.vip" />
        <el-alert type="info" :closable="false" class="ring-tip"
          title="实线格子是有效数据，绿色描边的是队头 head；下标走到末尾会绕回 0，所以入队出队都是 O(1)" />
      </template>
      <div v-else>布局加载中</div>
    </el-card>

    <el-card class="window-card" shadow="never">
      <template #header>窗口状态</template>
      <el-table :data="queue.snapshot.windows" row-key="id" size="small">
        <el-table-column prop="id" label="窗口号" width="90" />
        <el-table-column prop="name" label="名称" />
        <el-table-column prop="state" label="状态" width="110">
          <template #default="{ row }">
            <el-tag :type="windowStateTagType(row.state)">
              {{ windowStateLabel(row.state) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="current_ticket" label="当前客户" />
      </el-table>
    </el-card>
  </div>
</template>

<style scoped>
.login-tip,
.my-ticket,
.ring-card,
.window-card {
  margin-bottom: 16px;
}

.ring-card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.ring-tip {
  margin-top: 4px;
}
</style>
