<script setup lang="ts">
import { computed } from 'vue'
import type { RingView } from '@/api/queue'
import { buildRingCells, ringTail } from '@/utils/ring'

// 循环队列的可视化。
// 用一条横向轨道按真实下标铺开格子，队头单独高亮，
// 空位保持虚线框，一眼能看出有效区间与绕回位置。
const props = defineProps<{
  title: string
  ring: RingView
}>()

// 格子数量恒等于容量，空队列时全部为虚线框。
// 有效区间的判断完全由纯函数算，便于单测覆盖绕回逻辑。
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
  <div class="ring">
    <div class="ring-head">
      <span class="ring-title">{{ title }}</span>
      <div class="ring-meta">
        <span>长度 <b class="q-num">{{ ring.size }}</b> / {{ ring.capacity }}</span>
        <span>head <b class="q-num">{{ ring.size === 0 ? '-' : ring.head }}</b></span>
        <span>tail <b class="q-num">{{ tail }}</b></span>
      </div>
    </div>

    <div class="track">
      <div
        v-for="cell in cells"
        :key="cell.index"
        class="cell"
        :class="{ filled: cell.occupied, head: cell.isHead }"
        :title="`下标 ${cell.index}${cell.occupied ? '' : '（空）'}`"
      >
        <span class="idx q-num">{{ cell.index }}</span>
        <span class="val q-num">{{ cell.value || '空' }}</span>
        <span v-if="cell.isHead" class="mark">HEAD</span>
      </div>
    </div>

    <div class="legend">
      <span><i class="dot filled" />有效数据</span>
      <span><i class="dot" />空位</span>
      <span><i class="dot head" />队头，出队从这里取</span>
    </div>
  </div>
</template>

<style scoped>
.ring {
  padding: 4px 0 14px;
}

.ring-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 10px;
}

.ring-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--qb-text);
}

.ring-meta {
  display: flex;
  gap: 14px;
  font-size: 12px;
  color: var(--qb-text-tertiary);
}

.ring-meta b {
  color: var(--qb-text-secondary);
  font-weight: 600;
}

/* 轨道按容量自动分列，容量大时格子变窄但仍保持一行内可读 */
.track {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(52px, 1fr));
  gap: 8px;
}

.cell {
  position: relative;
  height: 58px;
  border-radius: 12px;
  border: 1px dashed var(--qb-line-strong);
  background: var(--qb-surface-muted);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  transition: border-color 0.2s ease, background 0.2s ease, transform 0.2s ease;
}

.cell.filled {
  border-style: solid;
  border-color: rgba(0, 113, 227, 0.35);
  background: var(--qb-blue-soft);
}

.cell.head {
  border-color: var(--qb-blue);
  background: var(--qb-blue);
  transform: translateY(-2px);
  box-shadow: 0 6px 16px rgba(0, 113, 227, 0.28);
}

.idx {
  font-size: 10px;
  color: var(--qb-text-tertiary);
}

.cell.filled .idx {
  color: rgba(0, 113, 227, 0.7);
}

.cell.head .idx {
  color: rgba(255, 255, 255, 0.65);
}

.val {
  font-size: 13px;
  font-weight: 600;
  color: var(--qb-text-tertiary);
}

.cell.filled .val {
  color: var(--qb-blue);
}

.cell.head .val {
  color: #fff;
}

/* HEAD 标签贴在格子右上角，比单独一行图例更直观 */
.mark {
  position: absolute;
  top: -7px;
  right: 6px;
  padding: 1px 5px;
  border-radius: 6px;
  background: var(--qb-text);
  color: #fff;
  font-size: 8px;
  letter-spacing: 0.06em;
}

.legend {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
  margin-top: 12px;
  font-size: 11px;
  color: var(--qb-text-tertiary);
}

.legend span {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.dot {
  width: 9px;
  height: 9px;
  border-radius: 3px;
  border: 1px dashed var(--qb-line-strong);
  background: var(--qb-surface-muted);
}

.dot.filled {
  border: 1px solid rgba(0, 113, 227, 0.35);
  background: var(--qb-blue-soft);
}

.dot.head {
  border: 1px solid var(--qb-blue);
  background: var(--qb-blue);
}
</style>
