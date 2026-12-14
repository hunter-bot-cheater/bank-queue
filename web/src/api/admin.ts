import request from '@/utils/request'

// 管理端接口，全部要求 admin 角色。
// 角色与状态修改会撤销目标用户的刷新链，调用方需要先做确认。

// AdminUser 是后台列表里的用户行，不包含密码哈希。
export interface AdminUser {
  id: number
  username: string
  role: string
  status: string
  created_at: string
}

// AdminWindow 与公开快照里的窗口结构一致，多一个 id 用于操作。
export interface AdminWindow {
  id: number
  name: string
  state: string
  current_ticket: string
}

// listUsers 返回全部用户。
export function listUsers(): Promise<AdminUser[]> {
  return request({ url: '/admin/users', method: 'GET' })
}

// updateRole 修改用户角色。
export function updateRole(id: number, role: string): Promise<AdminUser> {
  return request({ url: `/admin/users/${id}/role`, method: 'PATCH', data: { role } })
}

// updateStatus 启用或禁用账号。
export function updateStatus(id: number, status: string): Promise<AdminUser> {
  return request({ url: `/admin/users/${id}/status`, method: 'PATCH', data: { status } })
}

// AdminTicket 是号票记录，completed_at 为空表示还没办完。
// window_id 在未叫号时为 0，前端不直接展示这个字段。
// id 是表格 row-key 用的主键，号码按天重置，跨天查询时不能拿 ticket_no 当唯一键。
export interface AdminTicket {
  id: number
  ticket_no: string
  kind: string
  status: string
  seq: number
  window_id: number
  wait_seconds: number
  created_at: string
  called_at?: string
  completed_at?: string
}

// listTickets 返回号票记录，businessDate 为空时返回全部日期。
// limit 由后端截断，前端只负责传值，避免一次拉全表。
export function listTickets(businessDate: string, limit: number): Promise<AdminTicket[]> {
  return request({ url: '/admin/tickets', method: 'GET', params: { business_date: businessDate, limit } })
}

// listWindows 返回全部窗口，包含空闲与暂停的窗口。
// 与公开快照的区别是这里走 admin 分组，能看到完整字段。
export function listWindows(): Promise<AdminWindow[]> {
  return request({ url: '/admin/windows', method: 'GET' })
}

// addWindow 新增窗口，名称重复时后端返回冲突。
// 成功后返回完整窗口对象，调用方直接追加即可。
export function addWindow(name: string): Promise<AdminWindow> {
  return request({ url: '/admin/windows', method: 'POST', data: { name } })
}

// deleteWindow 删除窗口，忙碌或只剩一个时后端拒绝。
// 窗口历史记录会在同一个事务里一起清掉。
export function deleteWindow(id: number): Promise<unknown> {
  return request({ url: `/admin/windows/${id}`, method: 'DELETE' })
}

// QueueConfigView 是队列运行参数与当前人数。
// normal_waiting 与 vip_waiting 用于提示缩容下限。
export interface QueueConfigView {
  capacity: number
  history_limit: number
  normal_waiting: number
  vip_waiting: number
}

// getQueueConfig 读当前容量，页面打开时调用一次。
export function getQueueConfig(): Promise<QueueConfigView> {
  return request({ url: '/admin/settings/queue', method: 'GET' })
}

// setCapacity 调整每条队列的最大等待人数。
// 新值小于当前排队人数时后端返回冲突，前端把输入框还原。
export function setCapacity(capacity: number): Promise<QueueConfigView> {
  return request({ url: '/admin/settings/queue', method: 'PATCH', data: { capacity } })
}
