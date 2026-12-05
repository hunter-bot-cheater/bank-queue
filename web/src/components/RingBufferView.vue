<script setup lang="ts">
import { computed } from 'vue'
import type { RingView } from '@/api/queue'
import { buildRingCells, ringTail } from '@/utils/ring'

// 循环队列的底层数组可视化。
// 按真实下标渲染每个格子，head 起点与绕回关系一眼可见，答辩讲 O(1) 入队出队时直接指着讲。
const props = defineProps<{
  title: string
  ring: RingView
}>()

// 棋盘与队尾位置都由纯函数算，便于单测覆盖绕回逻辑。
// 格子数量恒等于容量，空队列时全部为虚线框，队头与队尾标签显示占位横线。
const cells = computed(() => buildRingCells(props.ring))

// tail 为空时返回 -1，模板里显示成横线，不显示 0 以免被当成真实下标。
const tail = computed(() => {
  const value = ringTail(props.ring)
  if (value < 0) {
    return '-'
  }
  return String(value)
})
</script>

<template>
  <div class="ring-block">
    <div class="ring-head">
      <span class="ring-title">{{ title }}</span>
      <el-tag size="small">长度 {{ ring.size }} / {{ ring.capacity }}</el-tag>
      <el-tag size="small" type="success">head {{ ring.size === 0 ? '-' : ring.head }}</el-tag>
      <el-tag size="small" type="warning">tail {{ tail }}</el-tag>
    </div>

    <div class="ring-grid">
      <div
        v-for="cell in cells"
        :key="cell.index"
        class="ring-cell"
        :class="{ occupied: cell.occupied, head: cell.isHead }"
        :title="`下标 ${cell.index}${cell.occupied ? '' : '（空）'}`"
      >
        <span class="ring-index">{{ cell.index }}</span>
        <span class="ring-value">{{ cell.value || '·' }}</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.ring-block {
  margin-bottom: 12px;
}

.ring-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

.ring-title {
  font-weight: 600;
}

.ring-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(64px, 1fr));
  gap: 8px;
}

.ring-cell {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 7px 4px;
  border: 1px dashed var(--qb-line-strong);
  border-radius: var(--qb-radius-sm);
  color: var(--el-text-color-placeholder);
  background: var(--el-fill-color-blank);
  font-size: 12px;
  line-height: 1.4;
  transition: border-color 0.2s ease, background 0.2s ease;
}

.ring-cell.occupied {
  border-style: solid;
  border-color: var(--el-color-primary);
  color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
}

.ring-cell.head {
  box-shadow: 0 0 0 2px var(--el-color-success) inset;
}

.ring-index {
  font-size: 10px;
  opacity: 0.7;
}

.ring-value {
  font-weight: 600;
}
</style>
