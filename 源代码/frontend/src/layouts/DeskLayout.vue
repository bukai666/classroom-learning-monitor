<template>
  <div class="desk">
    <header class="top">
      <div class="brand">
        <BrandMark />
        <div>
          <strong>课堂学情监控</strong>
          <p>{{ auth.role === 'teacher' ? '教师工作台' : '管理员控制台' }}</p>
        </div>
      </div>
      <div class="who">
        <button
          type="button"
          class="theme-btn"
          :title="isDark ? '切换到浅色模式' : '切换到暗色模式'"
          :aria-label="isDark ? '切换到浅色模式' : '切换到暗色模式'"
          @click="toggleTheme"
        >
          <i :class="{ dark: isDark }">{{ isDark ? '☀' : '☾' }}</i>
        </button>
        <span class="avatar">{{ initial }}</span>
        <span class="who-name">{{ auth.role === 'teacher' ? '教师' : '管理员' }} · {{ auth.user?.name }}</span>
        <button type="button" @click="out">退出</button>
      </div>
    </header>
      <div class="body">
        <aside>
          <p class="role">{{ auth.role === 'teacher' ? '教学' : '系统' }}</p>
          <nav v-if="auth.role === 'teacher'">
            <router-link to="/teacher/dashboard">
              <i aria-hidden="true">▣</i>实时学情
            </router-link>
            <router-link to="/teacher/sessions">
              <i aria-hidden="true">▦</i>我的课堂
            </router-link>
            <router-link to="/teacher/history">
              <i aria-hidden="true">▤</i>历史查询
            </router-link>
            <p class="role">互动与测验</p>
            <router-link to="/teacher/discuss">
              <i aria-hidden="true">✉</i>课后讨论
            </router-link>
            <router-link to="/teacher/quiz">
              <i aria-hidden="true">✎</i>随堂测验
            </router-link>
            <p class="role">教学管理</p>
            <router-link to="/teacher/notes">
              <i aria-hidden="true">✦</i>笔记共享
            </router-link>
            <router-link to="/teacher/alerts">
              <i aria-hidden="true">⚑</i>学情预警
            </router-link>
            <p class="role">账号</p>
            <router-link to="/teacher/profile">
              <i aria-hidden="true">☺</i>个人中心
            </router-link>
          </nav>
        <nav v-else>
          <router-link to="/admin/users">
            <i aria-hidden="true">☺</i>用户管理
          </router-link>
          <router-link to="/admin/org">
            <i aria-hidden="true">⌂</i>课程班级
          </router-link>
          <router-link to="/admin/settings">
            <i aria-hidden="true">⚙</i>统计周期
          </router-link>
          <p class="role">账号</p>
          <router-link to="/admin/profile">
            <i aria-hidden="true">☺</i>个人中心
          </router-link>
        </nav>
        <p class="side-foot">校园中后台<br />数据不出校</p>
      </aside>
      <section class="work"><router-view /></section>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAuth } from '../stores/auth'
import { isDark, toggleTheme } from '../stores/theme'
import BrandMark from '../components/BrandMark.vue'

const auth = useAuth()
const router = useRouter()
const initial = computed(() => (auth.user?.name || '师').slice(0, 1))

// 教师端全局通知通道：签到/预警等实时事件以 window 事件分发给当前页面
let ws
let retry
function connectNotify() {
  if (auth.role !== 'teacher') return
  const token = localStorage.getItem('cm_token')
  if (!token) return
  const proto = location.protocol === 'https:' ? 'wss' : 'ws'
  const base = import.meta.env.VITE_API_BASE || '/api/v1'
  try {
    ws = new WebSocket(`${proto}://${location.host}${base}/notify/ws?token=${encodeURIComponent(token)}`)
  } catch {
    return
  }
  ws.onmessage = (ev) => {
    try {
      const msg = JSON.parse(ev.data)
      window.dispatchEvent(new CustomEvent('cm-notify', { detail: msg }))
      if (msg.type === 'attendance_signed') {
        ElMessage({ message: '有学生完成签到', type: 'info', duration: 1500 })
      } else if (msg.type === 'alert_new') {
        ElMessage({ message: msg.reason || '产生新的学情预警', type: 'warning' })
      }
    } catch { /* 忽略非 JSON 消息 */ }
  }
  ws.onclose = () => {
    retry = setTimeout(connectNotify, 10000)
  }
}
function out() {
  auth.logout()
  router.push('/login')
}
onMounted(connectNotify)
onUnmounted(() => {
  clearTimeout(retry)
  ws?.close()
})
</script>

<style scoped>
.desk {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background:
    radial-gradient(1200px 420px at 0% -10%, rgba(26, 95, 122, 0.08), transparent 55%),
    linear-gradient(180deg, var(--card-2) 0%, var(--page) 180px);
}
.top {
  height: 60px;
  background: var(--panel);
  backdrop-filter: blur(8px);
  border-bottom: 1px solid var(--line);
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 22px;
  position: sticky;
  top: 0;
  z-index: 10;
}
.brand { display: flex; align-items: center; gap: 10px; }
.brand strong { letter-spacing: 0.02em; }
.brand p { margin: 2px 0 0; color: var(--mute); font-size: 12px; }
.who { display: flex; align-items: center; gap: 10px; color: var(--mute); font-size: 13px; }
.who .theme-btn {
  width: 30px;
  height: 30px;
  border: 1px solid var(--line);
  background: var(--card);
  border-radius: 50%;
  cursor: pointer;
  display: grid;
  place-items: center;
  padding: 0;
  transition: border-color 140ms var(--ease-out), transform 140ms var(--ease-out);
}
.who .theme-btn i {
  font-style: normal;
  font-size: 15px;
  line-height: 1;
  color: var(--mute);
  display: block;
  transition: transform 240ms var(--ease-out), color 140ms var(--ease-out);
}
.who .theme-btn i.dark { transform: rotate(40deg); color: var(--warn); }
@media (hover: hover) and (pointer: fine) {
  .who .theme-btn:hover { border-color: var(--primary); }
  .who .theme-btn:hover i { color: var(--primary); }
  .who .theme-btn:hover i.dark { color: var(--warn); }
}
.who .theme-btn:active { transform: scale(0.92); }
.avatar {
  width: 30px;
  height: 30px;
  border-radius: 50%;
  background: linear-gradient(150deg, #1a5f7a, #14485c);
  color: #eaf4f8;
  display: grid;
  place-items: center;
  font-weight: 600;
  box-shadow: 0 2px 8px rgba(20, 72, 92, 0.3);
}
.who button {
  border: 1px solid var(--line);
  background: var(--card);
  color: var(--ink);
  border-radius: 8px;
  padding: 5px 12px;
  cursor: pointer;
  transition: border-color 140ms var(--ease-out), color 140ms var(--ease-out), transform 140ms var(--ease-out);
}
.who button:hover { border-color: var(--primary); color: var(--primary); }
.who button:active { transform: scale(0.96); }
.body { flex: 1; display: grid; grid-template-columns: 224px minmax(0, 1fr); min-width: 0; min-height: 0; }
aside {
  background: var(--panel-2);
  backdrop-filter: blur(6px);
  border-right: 1px solid var(--line);
  padding: 18px 12px;
  display: flex;
  flex-direction: column;
}
.role { margin: 18px 10px 8px; color: var(--mute); font-size: 12px; letter-spacing: 0.1em; }
.role:first-child { margin-top: 0; }
nav { display: grid; gap: 4px; }
a {
  text-decoration: none;
  padding: 10px 12px;
  border-radius: 8px;
  color: var(--ink);
  display: flex;
  align-items: center;
  gap: 10px;
  position: relative;
  transition: background 140ms var(--ease-out), color 140ms var(--ease-out);
}
a:active { transform: scale(0.98); }
@media (hover: hover) and (pointer: fine) {
  a:hover { background: rgba(26, 95, 122, 0.06); }
}
[data-theme='dark'] a:hover { background: rgba(77, 158, 187, 0.12); }
a i { width: 1.1em; color: var(--mute); font-style: normal; transition: color 140ms var(--ease-out); }
a.router-link-active {
  background: var(--primary-soft);
  color: var(--primary);
  font-weight: 600;
}
a.router-link-active::before {
  content: '';
  position: absolute;
  left: -12px;
  top: 8px;
  bottom: 8px;
  width: 3px;
  border-radius: 2px;
  background: var(--primary);
}
a.router-link-active i { color: var(--primary); }
.side-foot {
  margin: auto 10px 4px;
  padding-top: 14px;
  border-top: 1px dashed var(--line);
  color: var(--mute);
  font-size: 11px;
  line-height: 1.7;
  letter-spacing: 0.08em;
}
.work { min-width: 0; padding: 26px 30px 44px; overflow-x: auto; }
@media (max-width: 900px) {
  .body { grid-template-columns: 1fr; }
  aside { display: none; }
}
</style>
