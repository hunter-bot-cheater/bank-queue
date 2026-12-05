<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { controlWindow, getWindowHistory } from '@/api/queue'
import type { WindowLogView, WindowView } from '@/api/queue'
import { useQueueStore } from '@/store/modules/queue'
import { ticketKindLabel, windowStateLabel, windowStateTagType } from '@/utils/labels'

const queue = useQueueStore()
const windows = computed<WindowView[]>(() => queue.snapshot.windows)
const selected = ref<number>(0)
const history = ref<WindowLogView[]>([])

// loadHistory 拉当前窗口最近若干条记录。
// 未选窗口时清空列表，避免把上一个窗口的记录留在页面上。
async function loadHistory(): Promise<void> {
  if (!selected.value) {
    history.value = []
    return
  }
  try {
    history.value = await getWindowHistory(selected.value)
  } catch {
    history.value = []
  }
}

// onMounted 直接拉一份快照：WebSocket 首包到达前页面也有数据。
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

async function act(action: 'call' | 'complete' | 'pause' | 'resume'): Promise<void> {
  if (!selected.value) {
    ElMessage.warning('请先选择窗口')
    return
  }
  try {
    await controlWindow(selected.value, action)
    await queue.refresh()
    await loadHistory()
    ElMessage.success('操作成功')
  } catch {
    // 错误提示由请求拦截器统一弹出。
  }
}
</script>

<template>
  <div class="page">
    <div class="toolbar">
      <el-select v-model="selected" placeholder="请选择窗口" style="width: 200px">
        <el-option v-for="window in windows" :key="window.id" :label="window.name" :value="window.id" />
      </el-select>
      <el-button type="primary" @click="act('call')">叫号</el-button>
      <el-button type="success" @click="act('complete')">完成</el-button>
      <el-button type="warning" @click="act('pause')">暂停</el-button>
      <el-button @click="act('resume')">恢复</el-button>
    </div>

    <div class="grid">
      <el-card v-for="window in windows" :key="window.id" shadow="never">
        <template #header>
          <div class="card-title">
            <span>{{ window.name }}</span>
            <el-tag :type="windowStateTagType(window.state)">
              {{ windowStateLabel(window.state) }}
            </el-tag>
          </div>
        </template>
        <el-descriptions :column="1" size="small">
          <el-descriptions-item label="当前客户">
            {{ window.current_ticket || '暂无' }}
          </el-descriptions-item>
        </el-descriptions>
      </el-card>
    </div>

    <el-card shadow="never" class="history-card">
      <template #header>最近叫号记录</template>
      <el-table :data="history" size="small">
        <el-table-column prop="ticket_no" label="号码" />
        <el-table-column label="种类" width="100">
          <template #default="{ row }">{{ ticketKindLabel(row.ticket_kind) }}</template>
        </el-table-column>
        <el-table-column prop="called_at" label="叫号时间" />
        <el-table-column prop="wait_seconds" label="等待秒数" />
      </el-table>
    </el-card>
  </div>
</template>

<style scoped>
.card-title {
  display: flex;
  align-items: center;
  gap: 8px;
}

.history-card {
  margin-top: 16px;
}
</style>
