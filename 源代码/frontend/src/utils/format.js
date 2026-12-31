export function formatTime(s) {
  if (!s) return '—'
  const d = new Date(s)
  if (Number.isNaN(d.getTime())) return s
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

export function daysAgo(n) {
  const d = new Date()
  d.setDate(d.getDate() - n)
  d.setHours(0, 0, 0, 0)
  return d
}

export function endOfToday() {
  const d = new Date()
  d.setHours(23, 59, 59, 999)
  return d
}

export function statusLabel(s) {
  if (s === 'pending') return '待开课'
  if (s === 'ongoing') return '进行中'
  if (s === 'ended') return '已结束'
  if (s === 'unread') return '未读'
  if (s === 'read') return '已读'
  if (s === 'handled') return '已处理'
  if (s === 'student') return '学生'
  if (s === 'teacher') return '教师'
  if (s === 'admin') return '管理员'
  return s || '—'
}

export function statusTone(s) {
  if (s === 'ongoing' || s === 'handled' || s === 'ok') return 'ok'
  if (s === 'pending' || s === 'read') return 'warn'
  if (s === 'unread' || s === 'danger') return 'danger'
  return 'mute'
}
