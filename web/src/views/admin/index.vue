<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  listUsers,
  listWindows,
  listTickets,
  addWindow,
  deleteWindow,
  getQueueConfig,
  setCapacity,
  updateRole,
  updateStatus,
  type AdminTicket,
  type AdminUser,
  type AdminWindow,
  type QueueConfigView,
} from '@/api/admin'
import { useUserStore } from '@/store/modules/user'
import { ticketKindLabel, ticketStatusLabel, windowStateLabel } from '@/utils/labels'
import { formatDate, formatTime } from '@/utils/format'
import router from '@/router'

const user = useUserStore()

const users = ref<AdminUser[]>([])
const windows = ref<AdminWindow[]>([])
const tickets = ref<AdminTicket[]>([])
const newWindow = reactive({ name: '' })
// queueConfig 是队列运行参数，容量修改后由接口返回新值覆盖。
const queueConfig = ref<QueueConfigView | null>(null)
// capacityInput 是输入框的临时值，保存成功后才与 queueConfig 对齐。
const capacityInput = ref(1)
// loading 覆盖三张表的初次加载，pending 只挡新增窗口的连点。
const loading = ref(false)
const pending = ref(0)

// 号票查询条件。日期默认当天，页面上的「当日号票」才不会把历史记录算进来。
// 改成其它日期后，概览数字与表格一起变成那一天的记录。
// 条数上限 200 只影响表格一次能看到多少，不影响当天的排队业务量。
const ticketQuery = reactive({ date: formatDate(new Date()), limit: 200 })

// ticketScopeLabel 让概览卡的字面跟着筛选日期走。
// 查历史日期时仍写「当日号票」会误导，改成「该日号票」。
const ticketScopeLabel = computed<string>(() => {
  if (ticketQuery.date === formatDate(new Date())) {
    return '当日号票'
  }
  return '所选日期号票'
})

// 号票表每页 10 条，后端已按最新在前返回，前端只负责切片。
const TICKET_PAGE_SIZE = 10
const ticketPage = ref(1)

// ticketRows 是号票表当前页的数据，页码越界时返回空列表。
const ticketRows = computed<AdminTicket[]>(() => {
  const rows: AdminTicket[] = []
  const start = (ticketPage.value - 1) * TICKET_PAGE_SIZE
  for (let i = start; i < start + TICKET_PAGE_SIZE && i < tickets.value.length; i++) {
    rows.push(tickets.value[i])
  }
  return rows
})

const roleOptions = [
  { label: '普通用户', value: 'normal' },
  { label: 'VIP 用户', value: 'vip' },
  { label: '柜员', value: 'teller' },
  { label: '管理员', value: 'admin' },
]

// 只有管理员能进这个页面，其余角色看到提示而不是一堆会 403 的请求。
const allowed = computed(() => user.isAdmin)

// 管理员不能改自己的角色或状态。
// 后端会返回冲突错误，前端提前置灰，省一次失败请求与一条报错提示。
function isSelf(row: AdminUser): boolean {
  return user.profile !== null && row.id === user.profile.id
}

// loadAll 一次拉齐三张表的数据。
// 三个请求串行发出，任一失败都会被拦截器提示，页面保留上一份数据不清空。
// 三个请求按顺序发，失败时停在当次并保留已拿到的数据。
// 页面不做局部骨架屏，用整表 loading 覆盖，避免三块区域各自闪烁。
async function loadAll(): Promise<void> {
  loading.value = true
  try {
    users.value = await listUsers()
    windows.value = await listWindows()
    tickets.value = await listTickets(ticketQuery.date, ticketQuery.limit)
    await loadQueueConfig()
  } catch {
    // 错误提示由请求拦截器统一弹出。
  } finally {
    loading.value = false
  }
}

// loadQueueConfig 拉容量与当前排队人数。
// 单独抽出来，删除窗口或改容量后可以只刷新这一块。
async function loadQueueConfig(): Promise<void> {
  try {
    queueConfig.value = await getQueueConfig()
    capacityInput.value = queueConfig.value.capacity
  } catch {
    // 读失败时保留上一次的值，容量卡退化成只读展示。
  }
}

// saveCapacity 保存新容量。
// 缩到小于当前排队人数时后端拒绝，这里只负责把错误交给拦截器提示。
async function saveCapacity(): Promise<void> {
  try {
    queueConfig.value = await setCapacity(capacityInput.value)
    capacityInput.value = queueConfig.value.capacity
    ElMessage.success('容量已更新，立即生效')
  } catch {
    // 错误提示由请求拦截器统一弹出。
  }
}

// removeWindow 删除窗口，忙碌与最后一个窗口由后端拒绝。
// 前端提前禁用按钮，用户仍可能在快照更新前点到，所以错误提示要保留。
async function removeWindow(row: AdminWindow): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `删除 ${row.name}？该窗口的历史叫号记录会一并清除。`,
      '删除窗口',
      { confirmButtonText: '删除', cancelButtonText: '取消', type: 'warning' },
    )
  } catch {
    return
  }
  try {
    await deleteWindow(row.id)
    windows.value = windows.value.filter((item) => item.id !== row.id)
    ElMessage.success('窗口已删除')
    await loadQueueConfig()
  } catch {
    // 错误提示由请求拦截器统一弹出。
  }
}

// changeRole 会撤销目标用户的全部刷新链，先确认再提交。
// 下拉框用 model-value 受控，失败时把行数据改回旧值即可恢复显示。
// 用户确认后调用接口，失败时把下拉框还原成旧值，避免界面与库不一致。
async function changeRole(row: AdminUser, next: string): Promise<void> {
  const previous = row.role
  if (next === previous) {
    return
  }
  try {
    await ElMessageBox.confirm(
      `把 ${row.username} 的角色改为「${roleLabel(next)}」？该用户需要重新登录。`,
      '修改角色',
      { confirmButtonText: '确认修改', cancelButtonText: '取消', type: 'warning' },
    )
  } catch {
    return
  }
  try {
    const updated = await updateRole(row.id, next)
    row.role = updated.role
    ElMessage.success('角色已更新')
  } catch {
    row.role = previous
  }
}

// changeStatus 启用或禁用账号，禁用后该用户无法登录与取号。
// 开关是受控的，请求失败时行数据不变，界面会自动回到原状态。
async function changeStatus(row: AdminUser, next: boolean): Promise<void> {
  // next 是开关的布尔值，接口只接受 active 与 disabled 两个字符串。
  const target = next ? 'active' : 'disabled'
  try {
    const updated = await updateStatus(row.id, target)
    row.status = updated.status
    ElMessage.success(next ? '账号已启用' : '账号已禁用')
  } catch {
    // 失败时开关状态由 el-switch 的受控绑定自动回退。
  }
}

// createWindow 新增窗口，成功后直接追加到列表。
// 不重新拉全量列表是为了保持表格滚动位置与筛选条件。
async function createWindow(): Promise<void> {
  if (newWindow.name.trim() === '') {
    ElMessage.warning('请输入窗口名称')
    return
  }
  pending.value = 1
  try {
    const created = await addWindow(newWindow.name.trim())
    windows.value.push(created)
    newWindow.name = ''
    ElMessage.success('窗口已添加')
  } catch {
    // 错误提示由请求拦截器统一弹出。
  } finally {
    pending.value = 0
  }
}

// loadTickets 按当前筛选条件重新拉号票记录。
// 只在点击查询时调用，不在筛选值变化时自动请求，避免日期选择中间态打接口。
async function loadTickets(): Promise<void> {
  try {
    tickets.value = await listTickets(ticketQuery.date, ticketQuery.limit)
  } catch {
    // 错误提示由请求拦截器统一弹出。
  }
  // 重新查询后回到第一页，避免停在新结果里不存在的页码。
  ticketPage.value = 1
}

// relogin 清掉失效票据再回登录页，供账号状态未确认时使用。
function relogin(): void {
  user.resetToken()
  void router.push({ path: '/login', query: { redirect: '/admin' } })
}

// roleLabel 把角色常量换成中文，用于确认弹窗文案。
function roleLabel(role: string): string {
  for (const item of roleOptions) {
    if (item.value === role) {
      return item.label
    }
  }
  return role
}

// 首屏只在有权限时拉数据。
// 普通用户误入 /admin 时不发请求，页面直接显示无权限提示。
// allowed 依赖 profile，刷新页面时 profile 可能还没回来。
// 用 watch 加 immediate 代替 onMounted，角色就绪后再拉数据，避免首屏三张表都是空的。
const loaded = ref(false)
watch(allowed, (ok) => {
  if (ok && !loaded.value) {
    loaded.value = true
    void loadAll()
  }
}, { immediate: true })

</script>

<template>
  <div class="q-page">
    <header class="page-head">
      <div>
        <span class="q-eyebrow">管理员</span>
        <h1 class="q-title">管理后台</h1>
      </div>

    </header>

    <section v-if="!allowed" class="no-access q-card">
      <!-- 有 token 却拿不到资料，说明账号被禁用或登录已失效，
           这时说「没有管理员权限」会让人以为要重新申请角色 -->
      <template v-if="user.token && !user.profile">
        <h2>账号状态未确认</h2>
        <p class="q-muted">登录信息已失效或账号已被禁用，重新登录后再进入管理后台</p>
        <el-button type="primary" round @click="relogin">重新登录</el-button>
      </template>
      <template v-else>
        <h2>当前账号没有管理员权限</h2>
        <p class="q-muted">
          管理后台需要管理员角色。如需开通，请使用管理员邀请口令注册新账号，或联系现有管理员调整角色。
        </p>
      </template>
    </section>

    <template v-else>
      <!-- 三个数字只做概览，口径与后端返回的列表长度一致，不做额外统计 -->
      <section class="summary">
        <div class="summary-item q-card">
          <span class="summary-value q-num">{{ users.length }}</span>
          <span class="summary-label">注册用户</span>
        </div>
        <div class="summary-item q-card">
          <span class="summary-value q-num">{{ windows.length }}</span>
          <span class="summary-label">服务窗口</span>
        </div>
        <div class="summary-item q-card">
          <span class="summary-value q-num">{{ tickets.length }}</span>
          <span class="summary-label">{{ ticketScopeLabel }}</span>
        </div>
      </section>

      <!-- 队列容量：改的是每条队列能容纳的等待人数，改完立即生效 -->
      <section class="q-card panel">
        <div class="panel-head">
          <h2 class="panel-title">队列容量</h2>
          <span class="q-muted">每条队列上限</span>
        </div>
        <div class="capacity-row">
          <div class="capacity-stat">
            <span class="capacity-value q-num">{{ queueConfig ? queueConfig.capacity : '—' }}</span>
            <span class="capacity-label">当前容量</span>
          </div>
          <div class="capacity-stat">
            <span class="capacity-value q-num">{{ queueConfig ? queueConfig.normal_waiting : '—' }}</span>
            <span class="capacity-label">普通队列等待</span>
          </div>
          <div class="capacity-stat">
            <span class="capacity-value q-num">{{ queueConfig ? queueConfig.vip_waiting : '—' }}</span>
            <span class="capacity-label">VIP 队列等待</span>
          </div>
          <div class="capacity-form">
            <el-input-number v-model="capacityInput" :min="1" :max="10000" :step="10" />
            <el-button type="primary" round @click="saveCapacity">保存</el-button>
          </div>
        </div>
        <p class="capacity-hint">新容量不能小于当前排队人数，缩容前请等队列消化</p>
      </section>

      <section class="q-card panel">
        <div class="panel-head">
          <h2 class="panel-title">用户管理</h2>
          <span class="q-muted">改角色后该用户需重新登录</span>
        </div>
        <el-table :data="users" v-loading="loading" size="small" row-key="id">
          <el-table-column prop="id" label="ID" width="70" />
          <el-table-column prop="username" label="用户名" />
          <el-table-column label="角色" width="180">
            <template #default="{ row }">
              <el-select
                :model-value="row.role"
                size="small"
                :disabled="isSelf(row)"
                @change="(value: unknown) => changeRole(row, String(value))"
              >
                <el-option
                  v-for="option in roleOptions"
                  :key="option.value"
                  :label="option.label"
                  :value="option.value"
                />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column label="状态" width="110">
            <template #default="{ row }">
              <el-switch
                :model-value="row.status === 'active'"
                :disabled="isSelf(row)"
                inline-prompt
                active-text="启用"
                inactive-text="禁用"
                @change="(value: unknown) => changeStatus(row, value === true)"
              />
            </template>
          </el-table-column>
          <el-table-column label="说明" width="120">
            <template #default="{ row }">
              <span v-if="isSelf(row)" class="q-muted">当前账号</span>
            </template>
          </el-table-column>
        </el-table>
      </section>

      <section class="q-card panel">
        <div class="panel-head">
          <h2 class="panel-title">窗口管理</h2>
          <span class="q-muted">窗口名称不可重复</span>
        </div>
        <div class="inline-form">
          <el-input
            v-model="newWindow.name"
            placeholder="例如 5号窗口"
            class="inline-input"
            @keyup.enter="createWindow"
          />
          <el-button type="primary" round :loading="pending === 1" @click="createWindow">
            添加窗口
          </el-button>
        </div>
        <el-table :data="windows" size="small" row-key="id">
          <el-table-column prop="id" label="ID" width="70" />
          <el-table-column prop="name" label="名称" />
          <el-table-column label="状态" width="110">
            <template #default="{ row }">
              <span class="q-muted">{{ windowStateLabel(row.state) }}</span>
            </template>
          </el-table-column>
          <el-table-column prop="current_ticket" label="当前客户" />
          <el-table-column label="操作" width="90" align="right">
            <template #default="{ row }">
              <el-button
                link
                type="danger"
                :disabled="row.state === 'BUSY' || windows.length <= 1"
                @click="removeWindow(row)"
              >
                删除
              </el-button>
            </template>
          </el-table-column>
        </el-table>
      </section>

      <section class="q-card panel">
        <div class="panel-head">
          <h2 class="panel-title">号票记录</h2>
          <span class="q-muted">最新在前，最多 {{ ticketQuery.limit }} 条</span>
        </div>
        <div class="inline-form">
          <el-date-picker
            v-model="ticketQuery.date"
            type="date"
            value-format="YYYY-MM-DD"
            placeholder="按日期筛选"
            class="inline-input"
          />
          <el-button type="primary" round @click="loadTickets">查询</el-button>
        </div>
        <el-table :data="ticketRows" size="small" row-key="ticket_no">
          <el-table-column prop="ticket_no" label="号码" width="110" />
          <el-table-column label="种类" width="100">
            <template #default="{ row }">{{ ticketKindLabel(row.kind) }}</template>
          </el-table-column>
          <el-table-column label="状态" width="100">
            <template #default="{ row }">{{ ticketStatusLabel(row.status) }}</template>
          </el-table-column>
          <el-table-column prop="wait_seconds" label="等待秒数" width="110" />
          <el-table-column label="取号时间">
            <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
          </el-table-column>
          <el-table-column label="叫号时间">
            <template #default="{ row }">{{ formatTime(row.called_at) }}</template>
          </el-table-column>
        </el-table>
        <!-- 记录默认最新在前分页展示，页大小 10 条 -->
        <el-pagination
          v-if="tickets.length > TICKET_PAGE_SIZE"
          v-model:current-page="ticketPage"
          class="table-pager"
          :page-size="TICKET_PAGE_SIZE"
          :total="tickets.length"
          layout="total, prev, pager, next"
          small
        />
      </section>
    </template>
  </div>
</template>

<style scoped>
.page-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  margin-bottom: 20px;
  gap: 16px;
}

.summary {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 16px;
  margin-bottom: 16px;
}

.summary-item {
  padding: 20px 22px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.summary-value {
  font-size: 30px;
  font-weight: 600;
  letter-spacing: -0.02em;
}

.summary-label {
  font-size: 12px;
  color: var(--qb-text-secondary);
}

.panel {
  padding: 22px 24px;
  margin-bottom: 16px;
}

.panel-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  margin-bottom: 14px;
  gap: 12px;
}

.panel-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  letter-spacing: -0.01em;
}

.inline-form {
  display: flex;
  gap: 10px;
  margin-bottom: 14px;
}

.inline-input {
  width: 220px;
}

.table-pager {
  margin-top: 12px;
  justify-content: flex-end;
}

.no-access {
  padding: 40px;
  text-align: center;
}

.no-access h2 {
  margin: 0 0 8px;
  font-size: 18px;
  font-weight: 600;
}

.capacity-row {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr)) auto;
  gap: 20px;
  align-items: center;
}

.capacity-stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.capacity-value {
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.02em;
}

.capacity-label {
  font-size: 12px;
  color: var(--qb-text-secondary);
}

.capacity-form {
  display: flex;
  align-items: center;
  gap: 10px;
}

.capacity-hint {
  margin: 14px 0 0;
  font-size: 12px;
  color: var(--qb-text-tertiary);
}

@media (max-width: 720px) {
  .page-head {
    flex-direction: column;
    align-items: flex-start;
  }

  .summary {
    grid-template-columns: 1fr;
  }

  .capacity-row {
    grid-template-columns: 1fr 1fr;
  }

  .capacity-form {
    grid-column: 1 / -1;
  }

  .inline-form {
    flex-direction: column;
  }

  .inline-input {
    width: 100%;
  }
}
</style>
