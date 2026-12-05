<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { controlWindow, getWindowHistory } from '@/api/queue'
import type { WindowLogView, WindowView } from '@/api/queue'
import { useQueueStore } from '@/store/modules/queue'
import { useUserStore } from '@/store/modules/user'
import { ticketKindLabel, windowStateLabel } from '@/utils/labels'
import { formatTime } from '@/utils/format'

const queue = useQueueStore()
const user = useUserStore()

const windows = computed<WindowView[]>(() => queue.snapshot.windows)
// selected 是当前操作的窗口 id，0 表示还没选。
// 快照到达后会自动选中第一个窗口，之后不再覆盖用户的手动选择。
const selected = ref<number>(0)
const history = ref<WindowLogView[]>([])
// pending 记录正在执行的动作名，对应按钮显示 loading，其余按钮同时置灰。
const pending = ref('')

// 当前选中的窗口，用于控制台的号码与状态展示。
const current = computed(() => {
  for (const item of windows.value) {
    if (item.id === selected.value) {
      return item
    }
  }
  return null
})

// 只有柜员与管理员可以操作本页。
// 后端接口有 RBAC 兜底，前端这层判断是为了让普通用户看到明确提示而不是连续 403。
const allowed = computed(() => user.isTeller)

// loadHistory 拉当前窗口最近若干条记录。
// 未选窗口时清空列表，避免把上一个窗口的记录留在页面上。
async function loadHistory(): Promise<void> {
  if (!selected.value) {
    history.value = []
    return
  }
  // 历史记录失败时清空列表，不保留上一个窗口的数据，避免误导柜员。
  try {
    history.value = await getWindowHistory(selected.value)
  } catch {
    history.value = []
  }
}

onMounted(() => {
  void queue.refresh()
  void loadHistory()
})

// 切换窗口后同步刷新历史，避免把上一个窗口的记录显示在当前窗口下。
watch(selected, () => {
  void loadHistory()
})

// 快照到达后默认选中第一个窗口，柜员打开页面就能直接操作。
// 只在未选中时赋值，避免覆盖柜员手动选择的窗口。
watch(
  windows,
  (list) => {
    if (selected.value === 0 && list.length > 0) {
      selected.value = list[0].id
    }
  },
  { immediate: true },
)

// act 执行一个窗口动作，执行期间按钮置灰防止连点。
// 成功后刷新快照与历史，失败提示交给请求拦截器。
async function act(action: 'call' | 'complete' | 'pause' | 'resume'): Promise<void> {
  if (!selected.value) {
    ElMessage.warning('请先选择窗口')
    return
  }
  if (pending.value !== '') {
    return
  }
  pending.value = action
  try {
    await controlWindow(selected.value, action)
    await queue.refresh()
    await loadHistory()
    ElMessage.success('操作成功')
  } catch {
    // 错误提示由请求拦截器统一弹出。
  } finally {
    pending.value = ''
  }
}

// selectWindow 供窗口列表点击切换，选中态由 selected 驱动。
function selectWindow(id: number): void {
  selected.value = id
}
</script>

<template>
  <div class="q-page">
    <header class="page-head">
      <div>
        <span class="q-eyebrow">柜员工作台</span>
        <h1 class="q-title">叫号台</h1>
      </div>
      <span class="q-muted">共 {{ windows.length }} 个窗口</span>
    </header>

    <section v-if="!allowed" class="no-access q-card">
      <h2>当前账号没有柜员权限</h2>
      <p class="q-muted">
        叫号操作需要柜员或管理员角色。如需开通，请使用柜员邀请口令注册新账号，或联系管理员调整角色。
      </p>
    </section>

    <template v-else>
      <div class="console-grid">
        <section class="console">
          <div class="console-head">
            <div class="console-title">
              <span class="state-dot" :class="current ? current.state.toLowerCase() : 'idle'" />
              {{ current ? current.name : '未选择窗口' }}
            </div>
            <span class="console-state">{{ current ? windowStateLabel(current.state) : '' }}</span>
          </div>

          <div class="console-num q-num">
            {{ current && current.current_ticket ? current.current_ticket : '—' }}
          </div>
          <p class="console-hint">
            {{ current && current.current_ticket ? '正在办理，完成后可叫下一位' : '点击叫号，从队头取一位客户' }}
          </p>

          <div class="console-actions">
            <el-button
              type="primary"
              size="large"
              round
              :loading="pending === 'call'"
              @click="act('call')"
            >
              叫号
            </el-button>
            <el-button
              type="success"
              size="large"
              round
              plain
              :loading="pending === 'complete'"
              @click="act('complete')"
            >
              完成
            </el-button>
            <el-button size="large" round plain :loading="pending === 'pause'" @click="act('pause')">
              暂停
            </el-button>
            <el-button size="large" round plain :loading="pending === 'resume'" @click="act('resume')">
              恢复
            </el-button>
          </div>
        </section>

        <section class="window-panel q-card">
          <div class="panel-head">
            <h2 class="panel-title">窗口列表</h2>
            <span class="q-muted">点击切换</span>
          </div>
          <div class="window-list">
            <button
              v-for="item in windows"
              :key="item.id"
              type="button"
              class="window-item"
              :class="{ active: item.id === selected }"
              @click="selectWindow(item.id)"
            >
              <span class="state-dot" :class="item.state.toLowerCase()" />
              <span class="window-name">{{ item.name }}</span>
              <span class="window-ticket q-num">{{ item.current_ticket || '空闲' }}</span>
            </button>
          </div>
        </section>
      </div>

      <section class="history q-card">
        <div class="panel-head">
          <h2 class="panel-title">最近叫号记录</h2>
          <span class="q-muted">{{ history.length }} 条</span>
        </div>
        <el-table :data="history" size="small" row-key="ticket_no">
          <el-table-column prop="ticket_no" label="号码" width="110" />
          <el-table-column label="种类" width="100">
            <template #default="{ row }">{{ ticketKindLabel(row.ticket_kind) }}</template>
          </el-table-column>
          <el-table-column label="叫号时间">
            <template #default="{ row }">{{ formatTime(row.called_at) }}</template>
          </el-table-column>
          <el-table-column prop="wait_seconds" label="等待秒数" width="110" />
          <el-table-column label="状态" width="110">
            <template #default="{ row }">
              <span class="q-muted">{{ row.completed_at ? '已结束' : '办理中' }}</span>
            </template>
          </el-table-column>
        </el-table>
        <div v-if="history.length === 0" class="empty">这个窗口还没有叫号记录</div>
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
}

.console-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr);
  gap: 16px;
}

/* 控制台用深色底，与大厅的主卡保持同一套视觉语言 */
.console {
  background: linear-gradient(165deg, #1c1c1e 0%, #2c2c2e 60%, #1c1c1e 100%);
  border-radius: var(--qb-radius-lg);
  padding: 26px 28px;
  color: #f5f5f7;
  box-shadow: var(--qb-shadow-md);
}

.console-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.console-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
  color: rgba(245, 245, 247, 0.72);
}

.state-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--qb-text-tertiary);
}

.state-dot.idle {
  background: var(--qb-green);
  box-shadow: 0 0 0 3px rgba(52, 199, 89, 0.18);
}

.state-dot.busy {
  background: #4a9ae9;
  box-shadow: 0 0 0 3px rgba(74, 154, 233, 0.18);
}

.state-dot.paused {
  background: var(--qb-orange);
  box-shadow: 0 0 0 3px rgba(255, 159, 10, 0.18);
}

.console-state {
  font-size: 12px;
  color: rgba(245, 245, 247, 0.5);
}

.console-num {
  margin: 22px 0 6px;
  font-size: clamp(56px, 8vw, 88px);
  font-weight: 600;
  line-height: 0.95;
  letter-spacing: -0.04em;
  background: linear-gradient(180deg, #ffffff, #c7c7cc);
  -webkit-background-clip: text;
  background-clip: text;
  -webkit-text-fill-color: transparent;
}

.console-hint {
  margin: 0 0 24px;
  font-size: 12px;
  color: rgba(245, 245, 247, 0.5);
}

.console-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.window-panel {
  padding: 22px 20px;
}

.panel-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  margin-bottom: 12px;
}

.panel-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  letter-spacing: -0.01em;
}

.window-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

/* 窗口行用按钮实现，整行可点，选中态用浅蓝底 */
.window-item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 12px 14px;
  border: none;
  border-radius: var(--qb-radius-md);
  background: transparent;
  cursor: pointer;
  font-family: inherit;
  text-align: left;
  transition: background 0.18s ease;
}

.window-item:hover {
  background: rgba(0, 0, 0, 0.035);
}

.window-item.active {
  background: var(--qb-blue-soft);
}

.window-name {
  font-size: 13px;
  color: var(--qb-text);
}

.window-ticket {
  margin-left: auto;
  font-size: 13px;
  color: var(--qb-text-secondary);
}

.window-item.active .window-ticket {
  color: var(--qb-blue);
  font-weight: 600;
}

.history {
  margin-top: 16px;
}

.empty {
  padding: 18px 0 4px;
  font-size: 13px;
  color: var(--qb-text-tertiary);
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

@media (max-width: 900px) {
  .console-grid {
    grid-template-columns: 1fr;
  }
}
</style>
