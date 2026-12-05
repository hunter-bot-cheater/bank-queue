import request from '@/utils/request'

export interface AdminUser {
  id: number
  username: string
  role: string
  status: string
  created_at: string
}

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

export interface AdminTicket {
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
export function listTickets(businessDate: string, limit: number): Promise<AdminTicket[]> {
  return request({ url: '/admin/tickets', method: 'GET', params: { business_date: businessDate, limit } })
}

// listWindows 返回全部窗口。
export function listWindows(): Promise<AdminWindow[]> {
  return request({ url: '/admin/windows', method: 'GET' })
}

// addWindow 新增窗口。
export function addWindow(name: string): Promise<AdminWindow> {
  return request({ url: '/admin/windows', method: 'POST', data: { name } })
}
