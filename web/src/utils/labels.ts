// 界面上的中文标签与标签色集中在这里。
// 后端只返回稳定英文常量，展示层统一翻译，改文案不用动多个页面。
// 新增状态时先加到这里；未知值会原样显示，便于发现前后端没有同步。

export type TagType = 'success' | 'info' | 'warning' | 'danger' | 'primary'

// 号票状态，与 internal/model/ticket.go 的常量一一对应。
const TICKET_STATUS: Record<string, string> = {
  WAITING: '等待中',
  CALLED: '办理中',
  DONE: '已完成',
}

// 窗口状态，与 internal/model/window.go 的常量一一对应。
const WINDOW_STATE: Record<string, string> = {
  IDLE: '空闲',
  BUSY: '忙碌',
  PAUSED: '暂停',
}

// 窗口状态对应的标签色。
// 空闲用绿色表示可以叫号，忙碌用红色表示正在办理，暂停用橙色提示需要恢复。
const WINDOW_STATE_TAG: Record<string, TagType> = {
  IDLE: 'success',
  BUSY: 'danger',
  PAUSED: 'warning',
}

// 号票种类，normal 对应 A 开头，vip 对应 V 开头。
const TICKET_KIND: Record<string, string> = {
  normal: '普通号',
  vip: 'VIP 号',
}

// 未识别的值原样返回，方便发现后端新增了状态却忘了同步前端。
function labelOf(dict: Record<string, string>, value: string): string {
  const hit = dict[value]
  if (hit === undefined) {
    return value
  }
  return hit
}

export function ticketStatusLabel(status: string): string {
  return labelOf(TICKET_STATUS, status)
}

export function windowStateLabel(state: string): string {
  return labelOf(WINDOW_STATE, state)
}

// windowStateTagType 决定 el-tag 的颜色，未知状态用中性色。
export function windowStateTagType(state: string): TagType {
  const hit = WINDOW_STATE_TAG[state]
  if (hit === undefined) {
    return 'info'
  }
  return hit
}

export function ticketKindLabel(kind: string): string {
  return labelOf(TICKET_KIND, kind)
}
