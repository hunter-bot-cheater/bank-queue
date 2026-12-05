<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import {
  listUsers,
  listWindows,
  listTickets,
  addWindow,
  updateRole,
  updateStatus,
  type AdminTicket,
  type AdminUser,
  type AdminWindow,
} from '@/api/admin'
import { ticketKindLabel, ticketStatusLabel, windowStateLabel } from '@/utils/labels'

const users = ref<AdminUser[]>([])
const windows = ref<AdminWindow[]>([])
const tickets = ref<AdminTicket[]>([])
const newWindow = reactive({ name: '' })
const loading = ref(false)
// 号票查询条件。日期默认为空表示不过滤，条数上限默认 50。
const ticketQuery = reactive({ date: '', limit: 50 })

const roleOptions = [
  { label: '普通用户', value: 'normal' },
  { label: 'VIP 用户', value: 'vip' },
  { label: '柜员', value: 'teller' },
  { label: '管理员', value: 'admin' },
]

// loadAll 拉取用户与窗口列表。
async function loadAll(): Promise<void> {
  loading.value = true
  try {
    users.value = await listUsers()
    windows.value = await listWindows()
    tickets.value = await listTickets(ticketQuery.date, ticketQuery.limit)
  } catch {
    // 错误提示由请求拦截器统一弹出。
  } finally {
    loading.value = false
  }
}

// changeRole 修改角色后会撤销该用户全部刷新链。
async function changeRole(user: AdminUser, role: string): Promise<void> {
  try {
    const updated = await updateRole(user.id, role)
    user.role = updated.role
    ElMessage.success('角色已更新')
  } catch {
    // 错误提示由请求拦截器统一弹出。
  }
}

async function changeStatus(user: AdminUser, status: string): Promise<void> {
  try {
    const updated = await updateStatus(user.id, status)
    user.status = updated.status
    ElMessage.success('状态已更新')
  } catch {
    // 错误提示由请求拦截器统一弹出。
  }
}

async function createWindow(): Promise<void> {
  if (!newWindow.name) {
    ElMessage.warning('请输入窗口名称')
    return
  }
  try {
    const created = await addWindow(newWindow.name)
    windows.value.push(created)
    newWindow.name = ''
    ElMessage.success('窗口已添加')
  } catch {
    // 错误提示由请求拦截器统一弹出。
  }
}

// loadTickets 按当前筛选条件重新拉号票记录。
async function loadTickets(): Promise<void> {
  try {
    tickets.value = await listTickets(ticketQuery.date, ticketQuery.limit)
  } catch {
    // 错误提示由请求拦截器统一弹出。
  }
}

onMounted(() => {
  void loadAll()
})
</script>

<template>
  <div class="page">
    <el-card shadow="never" class="panel">
      <template #header>用户管理</template>
      <el-table :data="users" v-loading="loading" size="small" row-key="id">
        <el-table-column prop="id" label="ID" width="70" />
        <el-table-column prop="username" label="用户名" />
        <el-table-column label="角色" width="180">
          <template #default="{ row }">
            <el-select :model-value="row.role" size="small" @change="(value: unknown) => changeRole(row, String(value))">
              <el-option v-for="option in roleOptions" :key="option.value" :label="option.label" :value="option.value" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="140">
          <template #default="{ row }">
            <el-switch
              :model-value="row.status === 'active'"
              active-text="启用"
              inactive-text="禁用"
              @change="(value: unknown) => changeStatus(row, value ? 'active' : 'disabled')"
            />
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card shadow="never" class="panel">
      <template #header>窗口管理</template>
      <div class="toolbar">
        <el-input v-model="newWindow.name" placeholder="窗口名称" style="width: 200px" />
        <el-button type="primary" @click="createWindow">添加窗口</el-button>
      </div>
      <el-table :data="windows" size="small" row-key="id">
        <el-table-column prop="id" label="ID" width="70" />
        <el-table-column prop="name" label="名称" />
        <el-table-column label="状态" width="110">
          <template #default="{ row }">{{ windowStateLabel(row.state) }}</template>
        </el-table-column>
        <el-table-column prop="current_ticket" label="当前客户" />
      </el-table>
    </el-card>

    <el-card shadow="never" class="panel">
      <template #header>号票记录</template>
      <div class="toolbar">
        <el-date-picker
          v-model="ticketQuery.date"
          type="date"
          value-format="YYYY-MM-DD"
          placeholder="按日期筛选"
          style="width: 200px"
        />
        <el-button type="primary" @click="loadTickets">查询</el-button>
      </div>
      <el-table :data="tickets" size="small" row-key="ticket_no">
        <el-table-column prop="ticket_no" label="号码" width="100" />
        <el-table-column label="种类" width="100">
          <template #default="{ row }">{{ ticketKindLabel(row.kind) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">{{ ticketStatusLabel(row.status) }}</template>
        </el-table-column>
        <el-table-column prop="wait_seconds" label="等待秒数" width="110" />
        <el-table-column prop="created_at" label="取号时间" />
        <el-table-column prop="called_at" label="叫号时间" />
      </el-table>
    </el-card>
  </div>
</template>

<style scoped>
.panel {
  margin-bottom: 16px;
}
</style>
