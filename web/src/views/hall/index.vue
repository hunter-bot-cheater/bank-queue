<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElNotification } from 'element-plus'
import QueueCard from '@/components/QueueCard.vue'
import RingBufferView from '@/components/RingBufferView.vue'
import { takeNumber, insertTicket, getRingState, getWindowHistory } from '@/api/queue'
import type { RingSnapshot, WindowLogView, WindowView } from '@/api/queue'
import { formatTime } from '@/utils/format'
import { useQueueStore } from '@/store/modules/queue'
import { useUserStore } from '@/store/modules/user'
import { ticketKindLabel, ticketStatusLabel, windowStateLabel } from '@/utils/labels'

const router = useRouter()
const queue = useQueueStore()
const user = useUserStore()

// ring 只在教学区展开时才用到，拉取失败不影响取号。
const ring = ref<RingSnapshot | null>(null)
const vipDialog = ref(false)
// 窗口历史用弹窗展示，任何角色都能看，接口是公开的。
const historyDialog = ref(false)
const historyLoading = ref(false)
const historyWindow = ref<WindowView | null>(null)
const windowHistory = ref<WindowLogView[]>([])
// pending 挡住取号按钮的连点，避免短时间内发出两条取号请求。
const pending = ref(false)

// 号票与等待人数都来自 queue store，store 由 WebSocket 快照驱动，
// 页面本身不维护第二份状态，避免两个来源不一致。
const myTicket = computed(() => queue.myTicket)
const waiting = computed(() => queue.totalWaiting)

// 正在办理的窗口，多个窗口同时叫号时按 id 排序展示，主位显示第一个。
// 一次叫号可能同时出现在多个窗口，主位取 id 最小的那个。
// 其余窗口在窗口区展示，主卡只强调一个号码，避免视线分散。
const busyWindows = computed(() => {
  const list = []
  for (const item of queue.snapshot.windows) {
    if (item.state === 'BUSY' && item.current_ticket) {
      list.push(item)
    }
  }
  return list
})
const primaryCall = computed(() => (busyWindows.value.length > 0 ? busyWindows.value[0] : null))

// 排队位置按快照里的号码顺序算，找不到时返回 0 表示位置未知。
// 快照每 5 秒更新一次，这个数字会跟着往前挪。
const position = computed(() => {
  const ticket = myTicket.value
  if (!ticket) {
    return 0
  }
  const list =
    ticket.kind === 'vip' ? queue.snapshot.queues.vip.tickets : queue.snapshot.queues.normal.tickets
  const index = list.indexOf(ticket.ticket_no)
  if (index < 0) {
    return 0
  }
  return index + 1
})

// 已经有等待中或办理中的号票时，右侧卡片会切成号票视图，
// 取号按钮只出现在没有号票的分支，这里不再额外维护禁用状态。
// 插队需要三个条件同时成立：本人是 VIP 票、机会没用过、票还在等待。
// 已经叫到的票不显示插队按钮，后端也会拒绝。
const canInsert = computed(() => {
  const ticket = myTicket.value
  if (!ticket) {
    return false
  }
  return ticket.kind === 'vip' && !ticket.insert_used && ticket.status === 'WAITING'
})

// openHistory 拉某个窗口最近 10 条叫号记录并打开弹窗。
// 失败时展示空列表，不弹错误提示，历史属于辅助信息。
async function openHistory(item: WindowView): Promise<void> {
  historyWindow.value = item
  windowHistory.value = []
  historyDialog.value = true
  historyLoading.value = true
  try {
    windowHistory.value = await getWindowHistory(item.id)
  } catch {
    windowHistory.value = []
  } finally {
    historyLoading.value = false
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

// loadRing 拉循环队列的底层数组布局，只做展示。
// 失败时保留上一次结果，教学面板短暂缺数据不影响取号主流程。
async function loadRing(): Promise<void> {
  try {
    ring.value = await getRingState()
  } catch {
    // 演示面板拿不到数据不影响取号，静默保留旧值。
  }
}

// take 在未登录时先引导登录，登录后回到大厅再点一次。
// 不做登录后自动取号，避免用户只是想看状态却被塞一张票。
function take(): void {
  if (!user.token) {
    void router.push({ path: '/login', query: { redirect: '/' } })
    return
  }
  if (!user.isCustomer) {
    ElMessage.warning('柜员与管理员账号不参与排队')
    return
  }
  void doTake()
}

async function doTake(): Promise<void> {
  if (pending.value) {
    return
  }
  pending.value = true
  try {
    const ticket = await takeNumber(newRequestID())
    queue.setMyTicket(ticket)
    await queue.refreshMyTicket()
    await loadRing()
    ElMessage.success(`取号成功，您的号码是 ${ticket.ticket_no}`)
  } catch {
    // 错误提示由请求拦截器统一弹出。
  } finally {
    pending.value = false
  }
}

// insert 调插队接口后刷新本人号票。
// 队列快照会由 WebSocket 推到，不需要手动改 store 里的队列顺序。
async function insert(): Promise<void> {
  if (!myTicket.value) {
    return
  }
  try {
    await insertTicket(myTicket.value.ticket_no)
    await queue.refreshMyTicket()
    await loadRing()
    ElMessage.success('插队成功，已排到队头')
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
      // duration 设为 0 表示不自动关闭，叫号通知必须由用户手动确认。
      ElNotification({
        title: '轮到您了',
        message: `请前往 ${called.window}`,
        type: 'success',
        duration: 0,
      })
      void queue.refreshMyTicket()
    }
  },
)

// 刷新页面时 profile 还没回来，等角色就绪后再决定要不要拉号票。
// 柜员与管理员不排队，请求 /tickets/mine 只会拿到 403，这里直接跳过。
// 游客不发这个请求，避免首页出现一条必然 401 的调用。
watch(
  () => user.role,
  (role) => {
    if (role === 'normal' || role === 'vip') {
      void queue.refreshMyTicket()
    }
  },
  { immediate: true },
)

// 首屏先拉一次 HTTP 快照，WebSocket 首包到达前页面不会空白。
// loadRing 只服务教学区，失败时静默。
onMounted(() => {
  void queue.refresh()
  void loadRing()
})

// waitText 把秒数换成人能读的时长，超过一分钟只保留整分钟。
function waitText(seconds: number): string {
  if (seconds <= 0) {
    return '—'
  }
  if (seconds < 60) {
    return `${seconds} 秒`
  }
  return `${Math.round(seconds / 60)} 分钟`
}
</script>

<template>
  <div class="q-page">
    <section class="hero">
      <div class="hero-main q-rise">
        <div class="hero-head">
          <span class="q-eyebrow">正在办理</span>
          <span class="pulse" :class="{ idle: !primaryCall }">
            <i />
            {{ primaryCall ? '叫号中' : '等待中' }}
          </span>
        </div>

        <div class="call-row">
          <div class="call-num q-num" :class="{ empty: !primaryCall }">
            {{ primaryCall ? primaryCall.current_ticket : '空闲' }}
          </div>
          <div class="call-meta">
            <div class="call-window">{{ primaryCall ? primaryCall.name : '暂无叫号' }}</div>
            <div class="call-hint">
              {{ primaryCall ? '请携带证件前往窗口' : '窗口空闲，取号后可在此查看进度' }}
            </div>
          </div>
        </div>

        <div class="stats">
          <div class="stat">
            <span class="stat-value q-num">{{ waiting }}</span>
            <span class="stat-label">人在等待</span>
          </div>
          <div class="stat">
            <span class="stat-value q-num">{{ waitText(queue.snapshot.stats.avg_wait_seconds) }}</span>
            <span class="stat-label">平均等待</span>
          </div>
          <div class="stat">
            <span class="stat-value q-num">{{ queue.snapshot.stats.served }}</span>
            <span class="stat-label">今日已办理</span>
          </div>
        </div>
      </div>

      <!-- 右侧卡：游客看引导，客户看自己的号票，柜员与管理员看角色说明 -->
      <aside class="hero-side q-rise q-rise-1">
        <template v-if="!user.token">
          <span class="q-eyebrow">无需登录</span>
          <h2 class="side-title">先看排队，再决定出门</h2>
          <p class="side-text">当前 {{ waiting }} 人等待，平均 {{ waitText(queue.snapshot.stats.avg_wait_seconds) }}。取号需要登录，浏览不需要。</p>
          <el-button type="primary" size="large" round class="side-btn" @click="router.push('/login?redirect=/')">
            登录后取号
          </el-button>
          <el-button text class="side-link" @click="router.push('/register')">
            还没有账号，去注册
          </el-button>
        </template>

        <template v-else-if="user.profile && !user.isCustomer">
          <span class="q-eyebrow">当前身份</span>
          <h2 class="side-title">{{ user.role === 'admin' ? '管理员' : '柜员' }}</h2>
          <p class="side-text">不参与排队，请进入工作台</p>
          <el-button
            type="primary"
            size="large"
            round
            class="side-btn"
            @click="router.push(user.isAdmin ? '/admin' : '/teller')"
          >
            进入{{ user.isAdmin ? '管理后台' : '叫号台' }}
          </el-button>
        </template>

        <template v-else-if="myTicket">
          <div class="ticket-head">
            <span class="q-eyebrow">我的号码</span>
            <span class="ticket-state" :class="myTicket.status.toLowerCase()">
              {{ ticketStatusLabel(myTicket.status) }}
            </span>
          </div>
          <div class="ticket-no q-num">{{ myTicket.ticket_no }}</div>
          <div class="ticket-line">
            <span v-if="myTicket.status === 'CALLED'">
              请前往 {{ myTicket.window_name || '窗口' }}
            </span>
            <span v-else-if="myTicket.status === 'WAITING'">
              前面还有 {{ position > 1 ? position - 1 : 0 }} 人
            </span>
            <span v-else>本次办理已结束</span>
          </div>
          <div class="ticket-actions">
            <el-button v-if="canInsert" type="primary" round class="side-btn" @click="insert">
              优先插队
            </el-button>
            <!-- 上一张票已结束，给一个直接再取的入口，否则用户得刷新页面 -->
            <el-button
              v-if="myTicket.status === 'DONE'"
              type="primary"
              round
              class="side-btn"
              :loading="pending"
              @click="take"
            >
              再取一个号
            </el-button>
            <el-button v-if="myTicket.kind === 'vip'" text class="side-link" @click="vipDialog = true">
              VIP 权益说明
            </el-button>
            <el-button v-else text class="side-link" @click="vipDialog = true">
              如何成为 VIP
            </el-button>
          </div>
        </template>

        <template v-else>
          <span class="q-eyebrow">已登录</span>
          <h2 class="side-title">现在取号</h2>
          <p class="side-text">当前 {{ waiting }} 人等待，取号后在此查看进度</p>
          <el-button type="primary" size="large" round class="side-btn" :loading="pending" @click="take">
            立即取号
          </el-button>
          <el-button text class="side-link" @click="vipDialog = true">如何成为 VIP</el-button>
        </template>
      </aside>
    </section>

    <!-- 两条队列并排，队头单独高亮；VIP 用暖色区分 -->
    <section class="queues q-rise q-rise-2">
      <QueueCard title="普通队列" :queue="queue.snapshot.queues.normal" tone="blue" />
      <QueueCard title="VIP 队列" :queue="queue.snapshot.queues.vip" tone="gold" />
    </section>

    <!-- 窗口卡只读快照，状态点颜色与标签文案都来自 labels 里的映射 -->
    <section class="windows q-rise q-rise-3">
      <div class="section-head">
        <h2 class="section-title">窗口状态</h2>
        <span class="q-muted">点击窗口查看最近叫号</span>
      </div>
      <div class="window-grid">
        <button
          v-for="item in queue.snapshot.windows"
          :key="item.id"
          type="button"
          class="window-card"
          :class="item.state.toLowerCase()"
          @click="openHistory(item)"
        >
          <div class="window-head">
            <span class="state-dot" />
            <span class="window-name">{{ item.name }}</span>
            <span class="window-state" :class="item.state.toLowerCase()">
              {{ windowStateLabel(item.state) }}
            </span>
          </div>
          <div class="window-num q-num" :class="{ empty: !item.current_ticket }">
            {{ item.current_ticket || '—' }}
          </div>
        </button>
      </div>
    </section>

    <!-- 教学区默认收起，答辩时展开讲角色体系与循环队列 -->
    <section class="teaching">
      <el-collapse class="q-card collapse">
        <!-- 角色说明放在页面里，用户不必翻文档就知道怎么变成 VIP 或柜员 -->
        <el-collapse-item name="roles" title="角色与权限，以及如何开通">
          <div class="role-grid">
            <div class="role-item">
              <div class="role-name">普通客户</div>
              <p>取号排队，注册即得</p>
            </div>
            <div class="role-item">
              <div class="role-name">VIP 客户</div>
              <p>取号后有一次优先插队机会，注册需 VIP 口令</p>
            </div>
            <div class="role-item">
              <div class="role-name">柜员</div>
              <p>在叫号台叫号与办理业务，注册需柜员口令</p>
            </div>
            <div class="role-item">
              <div class="role-name">管理员</div>
              <p>管理用户、窗口与队列容量，注册需管理员口令</p>
            </div>
          </div>
        </el-collapse-item>

        <el-collapse-item name="ring" title="循环队列内部结构">
          <template v-if="ring">
            <RingBufferView title="普通队列" :ring="ring.normal" />
            <RingBufferView title="VIP 队列" :ring="ring.vip" />

          </template>
          <div v-else class="q-muted">布局加载中</div>
        </el-collapse-item>
      </el-collapse>
    </section>

    <el-dialog
      v-model="historyDialog"
      :title="historyWindow ? historyWindow.name + ' · 最近叫号' : '最近叫号'"
      width="520px"
      align-center
    >
      <el-table v-loading="historyLoading" :data="windowHistory" size="small" row-key="called_at">
        <el-table-column prop="ticket_no" label="号码" width="100" />
        <el-table-column label="种类" width="90">
          <template #default="{ row }">{{ ticketKindLabel(row.ticket_kind) }}</template>
        </el-table-column>
        <el-table-column label="叫号时间">
          <template #default="{ row }">{{ formatTime(row.called_at) }}</template>
        </el-table-column>
        <el-table-column prop="wait_seconds" label="等待秒数" width="100" />
      </el-table>
      <div v-if="!historyLoading && windowHistory.length === 0" class="history-empty">
        这个窗口还没有叫号记录
      </div>
    </el-dialog>

    <el-dialog v-model="vipDialog" title="VIP 客户权益" width="440px" align-center>
      <div class="vip-body">
        <p>VIP 客户取号后有一次优先插队机会，可以把号码直接排到队头，之后恢复正常排队。</p>
        <p class="q-muted">开通方式有两种</p>
        <ol class="vip-list">
          <li>注册时角色选择 VIP 客户，输入部署者提供的 VIP 邀请口令</li>
          <li>已注册账号联系管理员，在管理后台把角色改为 VIP</li>
        </ol>
      </div>
      <template #footer>
        <el-button v-if="!user.token" type="primary" round @click="router.push('/register')">
          去注册
        </el-button>
        <el-button round @click="vipDialog = false">知道了</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.hero {
  display: grid;
  grid-template-columns: minmax(0, 1.55fr) minmax(0, 1fr);
  gap: 16px;
}

/* 主卡用深色渐变，叫号号码在深底上更醒目 */
.hero-main {
  background: linear-gradient(165deg, #1c1c1e 0%, #2c2c2e 55%, #1c1c1e 100%);
  border-radius: var(--qb-radius-lg);
  padding: 26px 28px 24px;
  color: #f5f5f7;
  box-shadow: var(--qb-shadow-md);
  animation: qb-rise 0.42s cubic-bezier(0.22, 0.61, 0.36, 1) both;
}

.hero-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.hero-main .q-eyebrow {
  color: rgba(245, 245, 247, 0.5);
}

.pulse {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 11px;
  color: var(--qb-green);
}

.pulse i {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
  box-shadow: 0 0 0 3px rgba(52, 199, 89, 0.18);
}

.pulse.idle {
  color: rgba(245, 245, 247, 0.45);
}

.pulse.idle i {
  box-shadow: none;
}

.call-row {
  display: flex;
  align-items: flex-end;
  gap: 22px;
  margin: 18px 0 4px;
}

.call-num {
  font-size: clamp(64px, 9vw, 104px);
  font-weight: 600;
  line-height: 0.92;
  letter-spacing: -0.04em;
  background: linear-gradient(180deg, #ffffff, #c7c7cc);
  -webkit-background-clip: text;
  background-clip: text;
  -webkit-text-fill-color: transparent;
}

/* 没有叫号时改成小字号文字，避免长横线被误认成分隔线 */
.call-num.empty {
  font-size: 34px;
  font-weight: 500;
  letter-spacing: 0.08em;
  padding-bottom: 0.3em;
  background: none;
  -webkit-text-fill-color: rgba(245, 245, 247, 0.3);
}

.call-meta {
  padding-bottom: 8px;
}

.call-window {
  font-size: 17px;
  font-weight: 500;
}

.call-hint {
  margin-top: 4px;
  font-size: 12px;
  color: rgba(245, 245, 247, 0.5);
}

.stats {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 12px;
  margin-top: 22px;
  padding-top: 18px;
  border-top: 1px solid rgba(255, 255, 255, 0.1);
}

.stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.stat-value {
  font-size: 20px;
  font-weight: 600;
  letter-spacing: -0.01em;
}

.stat-label {
  font-size: 11px;
  color: rgba(245, 245, 247, 0.48);
}

.hero-side {
  background: var(--qb-surface);
  border-radius: var(--qb-radius-lg);
  padding: 26px 24px;
  box-shadow: var(--qb-shadow-sm);
  display: flex;
  flex-direction: column;
  justify-content: center;
}

.side-title {
  margin: 8px 0 0;
  font-size: 22px;
  font-weight: 600;
  letter-spacing: -0.02em;
}

.side-text {
  margin: 8px 0 18px;
  font-size: 13px;
  line-height: 1.65;
  color: var(--qb-text-secondary);
}

.side-btn {
  width: 100%;
}

.side-link {
  margin-top: 8px;
  color: var(--qb-blue);
  font-size: 12px;
}

.ticket-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.ticket-state {
  font-size: 11px;
  padding: 3px 9px;
  border-radius: 980px;
  background: rgba(0, 0, 0, 0.05);
  color: var(--qb-text-secondary);
}

.ticket-state.waiting {
  background: var(--qb-blue-soft);
  color: var(--qb-blue);
}

.ticket-state.called {
  background: var(--qb-green-soft);
  color: #248a3d;
}

.ticket-no {
  margin: 10px 0 6px;
  font-size: 54px;
  font-weight: 600;
  line-height: 1;
  letter-spacing: -0.03em;
}

.ticket-line {
  font-size: 13px;
  color: var(--qb-text-secondary);
  margin-bottom: 16px;
}

.ticket-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
}

.queues {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
  margin-top: 16px;
}

.windows {
  margin-top: 16px;
}

.section-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  margin: 0 4px 12px;
}

.section-title {
  margin: 0;
  font-size: 17px;
  font-weight: 600;
  letter-spacing: -0.01em;
}

.window-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: 12px;
}

.window-card {
  width: 100%;
  border: none;
  background: var(--qb-surface);
  border-radius: var(--qb-radius-md);
  padding: 16px;
  box-shadow: var(--qb-shadow-sm);
  font-family: inherit;
  text-align: left;
  cursor: pointer;
  transition: transform 0.2s ease, box-shadow 0.2s ease;
}

.window-card:hover {
  transform: translateY(-2px);
  box-shadow: var(--qb-shadow-md);
}

.window-head {
  display: flex;
  align-items: center;
  gap: 7px;
}

.state-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--qb-text-tertiary);
}

.window-card.idle .state-dot {
  background: var(--qb-green);
  box-shadow: 0 0 0 3px var(--qb-green-soft);
}

.window-card.busy .state-dot {
  background: var(--qb-blue);
  box-shadow: 0 0 0 3px var(--qb-blue-soft);
}

.window-card.paused .state-dot {
  background: var(--qb-orange);
  box-shadow: 0 0 0 3px var(--qb-orange-soft);
}

.window-name {
  font-size: 12px;
  font-weight: 500;
  color: var(--qb-text-secondary);
}

/* 状态标签靠右，与窗口名同一行，省掉第三行重复文案 */
.window-state {
  margin-left: auto;
  font-size: 11px;
  color: var(--qb-text-tertiary);
}

.window-state.idle {
  color: #248a3d;
}

.window-state.busy {
  color: var(--qb-blue);
}

.window-state.paused {
  color: #b26a00;
}

.window-num {
  margin-top: 10px;
  font-size: 24px;
  font-weight: 600;
  letter-spacing: -0.02em;
}

/* 空窗口用短横线占位，避免和状态标签重复说「空闲」 */
.window-num.empty {
  color: var(--qb-text-tertiary);
  font-weight: 400;
}

.teaching {
  margin-top: 16px;
}

.collapse {
  padding: 4px 20px;
}

/* 固定两列，四个角色排成 2x2，避免一列三张一列一张的错位 */
.role-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 18px 28px;
  padding-bottom: 8px;
}

.role-name {
  font-size: 14px;
  font-weight: 600;
  margin-bottom: 4px;
}

.role-item p {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.6;
  color: var(--qb-text-secondary);
}

.history-empty {
  padding: 18px 0 4px;
  font-size: 13px;
  color: var(--qb-text-tertiary);
}

.vip-list {
  margin: 8px 0 0;
  padding-left: 18px;
  font-size: 13px;
  line-height: 1.8;
  color: var(--qb-text-secondary);
}

.vip-body p {
  margin: 0 0 8px;
  font-size: 13.5px;
  line-height: 1.65;
}

@media (max-width: 900px) {
  .hero {
    grid-template-columns: 1fr;
  }

  .queues {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 720px) {
  .role-grid {
    grid-template-columns: 1fr;
  }

  .call-row {
    gap: 14px;
  }

  .ticket-no {
    font-size: 44px;
  }
}
</style>
