// 时间展示格式化。
// 后端统一返回 RFC3339，直接放进表格会显示成 2026-12-06T00:11:34.53+08:00，
// 这里转成本地时区的 MM-DD HH:mm，秒级精度对排队场景没有意义。

// formatTime 把 ISO 时间串转成短格式。
// 空值返回占位横线，解析失败时原样返回，避免页面出现 Invalid Date。
export function formatTime(value?: string): string {
  if (!value) {
    return '—'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  const month = pad(date.getMonth() + 1)
  const day = pad(date.getDate())
  const hour = pad(date.getHours())
  const minute = pad(date.getMinutes())
  return `${month}-${day} ${hour}:${minute}`
}

// pad 补齐两位，保证表格里的时间宽度一致。
function pad(value: number): string {
  return String(value).padStart(2, '0')
}

// formatDate 把日期对象转成本地时区的 YYYY-MM-DD。
// 后端按 business_date 过滤号票，参数格式必须与它一致，不能带时间与斜杠。
export function formatDate(value: Date): string {
  const year = String(value.getFullYear())
  const month = pad(value.getMonth() + 1)
  const day = pad(value.getDate())
  return `${year}-${month}-${day}`
}
