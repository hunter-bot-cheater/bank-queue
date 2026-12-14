<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElNotification } from 'element-plus'
import QueueCard from '@/components/QueueCard.vue'
import RingBufferView from '@/components/RingBufferView.vue'
import { takeNumber, insertTicket, getWindowHistory } from '@/api/queue'
import type { WindowLogView, WindowView } from '@/api/queue'
import { formatTime } from '@/utils/format'
import { useQueueStore } from '@/store/modules/queue'
import { useUserStore } from '@/store/modules/user'
import { ticketKindLabel, ticketStatusLabel, windowStateLabel } from '@/utils/labels'

const router = useRouter()
const queue = useQueueStore()
const user = useUserStore()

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

// 所有正在办理的窗口，按快照顺序遍历，不合并成单个号码。
// 多个窗口同时叫号时，每位客户都要能看到自己该去哪个窗口。
const busyWindows = computed<WindowView[]>(() => {
  const list: WindowView[] = []
  for (const item of queue.snapshot.windows) {
    if (item.state === 'BUSY' && item.current_ticket) {
      list.push(item)
    }
  }
  return list
})

// 叫号板把本人的号排在最前，方便一眼找到自己；其余保持窗口顺序。
// 排序用显式循环完成，不依赖 sort 的比较函数闭包。
const callBoard = computed<WindowView[]>(() => {
  const mine = myTicket.value
  if (!mine || mine.status !== 'CALLED') {
    return busyWindows.value
  }
  const first: WindowView[] = []
  const rest: WindowView[] = []
  for (const item of busyWindows.value) {
    if (item.current_ticket === mine.ticket_no) {
      first.push(item)
    } else {
      rest.push(item)
    }
  }
  const result: WindowView[] = []
  for (const item of first) {
    result.push(item)
  }
  for (const item of rest) {
    result.push(item)
  }
  return result
})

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

// take 在未登录时先引导登录，登录后回到大厅再点一次。
// 不做登录后自动取号，避免用户只是想看状态却被塞一张票。
// token 在而资料为空时先补一次 /users/me：账号被禁用会在这里拿到 403，
// 提示交给请求拦截器统一弹出，不能按「角色不是客户」处理。
async function take(): Promise<void> {
  if (!user.token) {
    void router.push({ path: '/login', query: { redirect: '/' } })
    return
  }
  if (!user.profile) {
    const profile = await user.fetchMe()
    if (!profile) {
      ElMessage.warning('无法确认账号状态，请重新登录')
      return
    }
  }
  if (!user.isCustomer) {
    ElMessage.warning('柜员与管理员账号不参与排队')
    return
  }
  await doTake()
}

// relogin 清掉失效票据再回登录页。
// 资料拉不回来时页面不该显示「现在取号」，否则点下去只会再报一次错。
function relogin(): void {
  user.resetToken()
  void router.push({ path: '/login', query: { redirect: '/' } })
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
      // 提示条 8 秒后自动消失，不要求客户去点关闭。
      // 页面中间的号票卡与叫号板仍然保留号码，提示消失也不影响找人。
      ElNotification({
        title: '轮到您了',
        message: `请前往 ${called.window}`,
        type: 'success',
        duration: 8000,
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

// 快照每次变化都同步一次本人号票。
// 被叫号、被办结都由后台推送触发，页面不必等人手动刷新。
// 号票已结束或还没有号票时不再请求，省掉每 5 秒一次的无效调用。
watch(
  () => queue.version,
  () => {
    if (user.role !== 'normal' && user.role !== 'vip') {
      return
    }
    const ticket = myTicket.value
    if (!ticket || ticket.status === 'DONE') {
      return
    }
    void queue.refreshMyTicket()
  },
)

// 首屏先拉一次 HTTP 快照，WebSocket 首包到达前页面不会空白。
onMounted(() => {
  void queue.refresh()
})

// waitText 把等待秒数直接显示成秒。
// 取整到分钟会把 49 秒和 111 秒都显示成 1、2 分钟，客户看不出差别。
function waitText(seconds: number): string {
  if (seconds <= 0) {
    return '—'
  }
  return `${seconds} 秒`
}
</script>

<template>
  <div class="q-page">
    <section class="hero">
      <div class="hero-main q-rise">
        <div class="hero-head">
          <span class="q-eyebrow">正在办理</span>
          <span class="pulse" :class="{ idle: busyWindows.length === 0 }">
            <i />
            {{ busyWindows.length > 0 ? busyWindows.length + ' 个窗口叫号中' : '等待中' }}
          </span>
        </div>

        <!-- 多个窗口同时叫号时逐个列出，号码与窗口一一对应，不合并成一条 -->
        <div v-if="callBoard.length > 0" class="call-board" :class="{ single: callBoard.length === 1 }">
          <div
            v-for="item in callBoard"
            :key="item.id"
            class="call-item"
            :class="{ mine: myTicket !== null && myTicket.ticket_no === item.current_ticket }"
          >
            <div class="call-num q-num">{{ item.current_ticket }}</div>
            <div class="call-window">{{ item.name }}</div>
          </div>
        </div>

        <div v-else class="call-row">
          <div class="call-num empty q-num">空闲</div>
          <div class="call-meta">
            <div class="call-window">暂无叫号</div>
            <div class="call-hint">窗口空闲，取号后可在此查看进度</div>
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

        <!-- token 还在但资料拉不回来：账号被禁用或登录失效，先让用户重新登录 -->
        <template v-else-if="!user.profile">
          <span class="q-eyebrow">账号状态未确认</span>
          <h2 class="side-title">请重新登录</h2>
          <p class="side-text">登录信息已失效或账号已被禁用，重新登录后才能取号</p>
          <el-button type="primary" size="large" round class="side-btn" @click="relogin">
            重新登录
          </el-button>
        </template>

        <template v-else-if="myTicket">
          <!-- 被叫到时整张卡片换成醒目的叫号提示，而不是只弹一条角落通知 -->
          <template v-if="myTicket.status === 'CALLED'">
            <div class="ticket-head">
              <span class="q-eyebrow">叫号通知</span>
              <span class="ticket-state called">轮到您了</span>
            </div>
            <h2 class="called-title">请前往 {{ myTicket.window_name || '窗口' }}</h2>
            <div class="ticket-no q-num">{{ myTicket.ticket_no }}</div>
            <p class="side-text">号码保留在当前窗口，办理完成后本卡片会更新为已结束</p>
          </template>

          <template v-else>
            <div class="ticket-head">
              <span class="q-eyebrow">我的号码</span>
              <span class="ticket-state" :class="myTicket.status.toLowerCase()">
                {{ ticketStatusLabel(myTicket.status) }}
              </span>
            </div>
            <div class="ticket-no q-num">{{ myTicket.ticket_no }}</div>
            <div class="ticket-line">
              <span v-if="myTicket.status === 'WAITING'">
                前面还有 {{ position > 1 ? position - 1 : 0 }} 人
              </span>
              <span v-else>本次办理已结束</span>
            </div>
          </template>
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
          <div class="window-wait">平均等待 {{ waitText(item.avg_wait_seconds) }}</div>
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
          <RingBufferView title="普通队列" :ring="queue.snapshot.ring.normal" />
          <RingBufferView title="VIP 队列" :ring="queue.snapshot.ring.vip" />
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

/* 多个窗口同时叫号：号码与窗口成对铺开，本人号码用绿色边框突出 */
/* 每排两个窗口，四个窗口刚好两排，号码不会被挤窄而截断 */
.call-board {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  margin: 16px 0 2px;
}

/* 只有一个窗口在叫号时占满整行，不留下半格空白 */
.call-board.single {
  grid-template-columns: 1fr;
}

.call-item {
  min-width: 0;
  padding: 10px 16px 12px;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.06);
  border: 1px solid rgba(255, 255, 255, 0.08);
}

.call-item.mine {
  background: rgba(52, 199, 89, 0.14);
  border-color: rgba(52, 199, 89, 0.55);
}

.call-board .call-num {
  font-size: clamp(30px, 3.4vw, 46px);
}

.call-board .call-window {
  margin-top: 2px;
  font-size: 12px;
  color: rgba(245, 245, 247, 0.55);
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

/* 被叫到时用整行标题，比号码更醒目，避免只剩一条角落通知 */
.called-title {
  margin: 10px 0 0;
  font-size: 24px;
  font-weight: 600;
  letter-spacing: -0.02em;
  color: #248a3d;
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
.window-wait {
  margin-top: 6px;
  font-size: 11px;
  color: var(--qb-text-tertiary);
}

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
