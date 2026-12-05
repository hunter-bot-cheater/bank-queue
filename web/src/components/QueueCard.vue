<script setup lang="ts">
import type { QueueView } from '@/api/queue'

// 一条队列的展示卡片，内部全部由 Element Plus 组件拼成。
defineProps<{
  title: string
  queue: QueueView
  type?: 'primary' | 'success'
}>()
</script>

<template>
  <el-card shadow="never">
    <template #header>
      <div class="card-title">
        {{ title }}
        <el-tag :type="type || 'primary'" size="small">{{ queue.waiting }} 人等待</el-tag>
      </div>
    </template>
    <div v-if="queue.tickets.length === 0">当前无人排队</div>
    <el-tag
      v-for="ticket in queue.tickets"
      :key="ticket"
      class="ticket-tag"
      :type="type || 'primary'"
      effect="plain"
    >
      {{ ticket }}
    </el-tag>
  </el-card>
</template>

<style scoped>
.card-title {
  display: flex;
  align-items: center;
  gap: 8px;
}

.ticket-tag {
  margin-right: 8px;
  margin-bottom: 8px;
}
</style>
