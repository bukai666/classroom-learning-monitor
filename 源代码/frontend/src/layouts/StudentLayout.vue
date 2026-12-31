<template>
  <div class="app">
    <header class="top">
      <div class="brand">
        <BrandMark />
        <div>
          <strong>课堂学情监控</strong>
          <p>学生工作台</p>
        </div>
      </div>
      <div class="desk-who">
        <button type="button" class="theme-btn" :aria-label="isDark ? '切换到浅色模式' : '切换到暗色模式'" @click="toggleTheme">
          <i :class="{ dark: isDark }">{{ isDark ? '☀' : '☾' }}</i>
        </button>
        <span class="avatar">{{ initial }}</span>
        <span>学生 · {{ auth.user?.name || '同学' }}</span>
        <button type="button" @click="out">退出</button>
      </div>
    </header>
    <div class="body">
      <aside>
        <p class="role">学习</p>
        <nav>
          <router-link to="/student/feedback"><i aria-hidden="true">▣</i>学情</router-link>
          <router-link to="/student/timetable"><i aria-hidden="true">▦</i>课表</router-link>
          <router-link to="/student/discuss"><i aria-hidden="true">✉</i>互动</router-link>
          <router-link to="/student/notes"><i aria-hidden="true">✦</i>笔记</router-link>
          <router-link to="/student/analytics"><i aria-hidden="true">▤</i>我的学情</router-link>
          <router-link to="/student/quiz"><i aria-hidden="true">✎</i>随堂测验</router-link>
          <p class="role">账号</p>
          <router-link to="/student/profile"><i aria-hidden="true">☺</i>个人中心</router-link>
        </nav>
        <p class="side-foot">校园中后台<br />数据不出校</p>
      </aside>
      <div class="phone">
    <header class="phone-bar">
      <div class="who">
        <BrandMark />
        <div>
          <p class="kicker">学生端</p>
          <h1>{{ auth.user?.name || '同学' }}</h1>
        </div>
      </div>
      <div class="actions">
        <button
          type="button"
          class="theme-btn"
          :aria-label="isDark ? '切换到浅色模式' : '切换到暗色模式'"
          @click="toggleTheme"
        >
          <i :class="{ dark: isDark }">{{ isDark ? '☀' : '☾' }}</i>
        </button>
        <router-link to="/student/profile">我的</router-link>
        <button type="button" @click="out">退出</button>
      </div>
    </header>
    <main class="work"><router-view /></main>
    <van-tabbar route safe-area-inset-bottom>
      <van-tabbar-item replace to="/student/feedback" icon="smile-o">学情</van-tabbar-item>
      <van-tabbar-item replace to="/student/timetable" icon="calendar-o">课表</van-tabbar-item>
      <van-tabbar-item replace to="/student/discuss" icon="chat-o">互动</van-tabbar-item>
      <van-tabbar-item replace to="/student/notes" icon="notes-o">笔记</van-tabbar-item>
      <van-tabbar-item replace to="/student/analytics" icon="bar-chart-o">我的学情</van-tabbar-item>
    </van-tabbar>
      </div>
    </div>
  </div>
</template>

<script setup>
import { onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { showNotify, showSuccessToast } from 'vant'
import { useAuth } from '../stores/auth'
import { isDark, toggleTheme } from '../stores/theme'
import BrandMark from '../components/BrandMark.vue'

const auth = useAuth()
const router = useRouter()
const initial = (auth.user?.name || '学').slice(0, 1)
let ws
let retry

function connectNotify() {
  const token = localStorage.getItem('cm_token')
  if (!token) return
  const proto = location.protocol === 'https:' ? 'wss' : 'ws'
  const base = import.meta.env.VITE_API_BASE || '/api/v1'
  const url = `${proto}://${location.host}${base}/notify/ws?token=${encodeURIComponent(token)}`
  try {
    ws = new WebSocket(url)
  } catch {
    return
  }
  ws.onmessage = (ev) => {
    try {
      const msg = JSON.parse(ev.data)
      if (msg.type === 'lesson_end') {
        showNotify({
          type: 'success',
          message: `《${msg.course_name}》已下课，请填写学情反馈`,
          duration: 6000,
        })
        router.push('/student/feedback')
      } else if (msg.type === 'attendance_open') {
        showNotify({
          type: 'primary',
          message: `《${msg.course_name}》开始签到（${msg.duration_sec} 秒内），请到「学情」页输码签到`,
          duration: 8000,
        })
        router.push('/student/feedback')
      } else if (msg.type === 'quiz_start') {
        showNotify({
          type: 'primary',
          message: `随堂测验「${msg.title}」开始，限时 ${Math.round(msg.duration_sec / 60)} 分钟`,
          duration: 8000,
        })
        router.push(`/student/quiz?quiz_id=${msg.quiz_id}`)
      } else if (msg.type === 'alert_new') {
        showSuccessToast(msg.reason || '收到一条学情预警')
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
.app {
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
  border-bottom: 1px solid var(--line);
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 22px;
}
.brand { display: flex; align-items: center; gap: 10px; }
.brand strong { letter-spacing: 0.02em; }
.brand p { margin: 2px 0 0; color: var(--mute); font-size: 12px; }
.desk-who { display: flex; align-items: center; gap: 10px; color: var(--mute); font-size: 13px; }
.avatar {
  width: 30px; height: 30px; border-radius: 50%;
  background: linear-gradient(150deg, #1a5f7a, #14485c);
  color: #eaf4f8; display: grid; place-items: center; font-weight: 600;
}
.desk-who .theme-btn, .desk-who button {
  border: 1px solid var(--line); background: var(--card); color: var(--ink);
  border-radius: 8px; padding: 5px 12px; cursor: pointer;
}
.desk-who .theme-btn { width: 30px; height: 30px; border-radius: 50%; padding: 0; }
.body { flex: 1; display: grid; grid-template-columns: 224px minmax(0, 1fr); min-height: 0; }
aside {
  background: var(--panel-2); border-right: 1px solid var(--line);
  padding: 18px 12px; display: flex; flex-direction: column;
}
.role { margin: 18px 10px 8px; color: var(--mute); font-size: 12px; letter-spacing: 0.1em; }
.role:first-child { margin-top: 0; }
aside nav { display: grid; gap: 4px; }
aside a {
  text-decoration: none; padding: 10px 12px; border-radius: 8px; color: var(--ink);
  display: flex; align-items: center; gap: 10px; position: relative;
}
aside a i { width: 1.1em; color: var(--mute); font-style: normal; }
aside a.router-link-active { background: var(--primary-soft); color: var(--primary); font-weight: 600; }
aside a.router-link-active i { color: var(--primary); }
.side-foot {
  margin: auto 10px 4px; padding-top: 14px; border-top: 1px dashed var(--line);
  color: var(--mute); font-size: 11px; line-height: 1.7;
}
.work { min-width: 0; }
.phone { min-width: 0; min-height: 100%; }
@media (max-width: 899px) {
  .top, aside { display: none; }
  .app { background: #d7e2e8; }
  .body { display: flex; justify-content: center; }
  .phone {
    width: 100%;
    max-width: 430px;
    min-height: 100vh;
    padding-bottom: 76px;
    background: var(--page);
    box-shadow: 0 0 0 1px rgba(20, 40, 50, 0.06);
    transform: translateZ(0);
  }
  .work { padding: 0; }
}
.phone-bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 14px 16px;
  background: var(--panel);
  backdrop-filter: blur(8px);
  border-bottom: 1px solid var(--line);
  position: sticky;
  top: 0;
  z-index: 10;
}
.who { display: flex; align-items: center; gap: 10px; }
h1 { margin: 2px 0 0; font-size: 18px; }
.actions { display: flex; align-items: center; gap: 8px; }
.actions a, button {
  border: 1px solid var(--line);
  background: var(--card);
  color: var(--ink);
  border-radius: 8px;
  padding: 6px 12px;
  text-decoration: none;
  transition: border-color 140ms var(--ease-out), color 140ms var(--ease-out), transform 140ms var(--ease-out), background 140ms var(--ease-out);
}
.actions a:active, .actions button:active { transform: scale(0.96); }
@media (hover: hover) and (pointer: fine) {
  .actions a:hover, .actions button:hover { border-color: var(--primary); color: var(--primary); }
}
.actions a.router-link-active {
  border-color: var(--primary);
  color: var(--primary);
  background: var(--primary-soft);
}
.actions .theme-btn {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  padding: 0;
  display: grid;
  place-items: center;
}
.actions .theme-btn i {
  font-style: normal;
  font-size: 15px;
  line-height: 1;
  display: block;
  transition: transform 240ms var(--ease-out);
}
.actions .theme-btn i.dark { transform: rotate(40deg); }
@media (min-width: 900px) {
  .phone-bar, .phone :deep(.van-tabbar) { display: none; }
  .work { padding: 26px 30px 44px; }
}
</style>
