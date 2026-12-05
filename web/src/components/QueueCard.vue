<script setup lang="ts">
import { computed } from 'vue'
import type { QueueView } from '@/api/queue'

// 一条队列的展示卡。
// 队头（数组第一个号码）单独高亮，后面的号码按顺序排成胶囊，超出容器自动换行。
const props = defineProps<{
  title: string
  hint: string
  queue: QueueView
  tone: 'blue' | 'gold'
}>()

// 队列为空时展示空态文案，不渲染空的号码容器。
const empty = computed(() => props.queue.tickets.length === 0)
</script>

<template>
  <div class="queue-card" :class="tone">
    <header class="queue-head">
      <div class="queue-title">
        <span class="dot" />
        {{ title }}
      </div>
      <div class="queue-count q-num">{{ queue.waiting }} 人</div>
    </header>

    <p class="queue-hint">{{ hint }}</p>

    <div v-if="empty" class="queue-empty">暂时无人排队</div>
    <div v-else class="tickets">
      <span
        v-for="(ticket, index) in queue.tickets"
        :key="ticket"
        class="ticket q-num"
        :class="{ head: index === 0 }"
      >
        {{ ticket }}
      </span>
    </div>
  </div>
</template>

<style scoped>
.queue-card {
  background: var(--qb-surface);
  border-radius: var(--qb-radius-lg);
  padding: 22px 24px;
  box-shadow: var(--qb-shadow-sm);
}

.queue-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.queue-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 600;
  letter-spacing: -0.01em;
}

.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--qb-blue);
}

.queue-card.gold .dot {
  background: var(--qb-orange);
}

.queue-count {
  font-size: 13px;
  color: var(--qb-text-secondary);
}

.queue-hint {
  margin: 6px 0 16px;
  font-size: 12px;
  color: var(--qb-text-tertiary);
}

.tickets {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

/* 号码胶囊，队头用实色，其余为浅底 */
.ticket {
  padding: 7px 13px;
  border-radius: 980px;
  font-size: 14px;
  font-weight: 500;
  color: var(--qb-text-secondary);
  background: rgba(0, 0, 0, 0.04);
}

.ticket.head {
  color: #fff;
  background: var(--qb-blue);
  box-shadow: 0 2px 10px rgba(0, 113, 227, 0.28);
}

.queue-card.gold .ticket.head {
  background: var(--qb-orange);
  box-shadow: 0 2px 10px rgba(255, 159, 10, 0.3);
}

.queue-empty {
  padding: 8px 0 2px;
  font-size: 13px;
  color: var(--qb-text-tertiary);
}
</style>
