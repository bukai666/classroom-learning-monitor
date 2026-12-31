<template>
  <div>
    <PageHead kicker="教师端 · 工作台" title="实时学情" note="当前课堂来自你的课表；下课后自动进入反馈收集，也可提前下课立即收集。">
      <button class="btn-ghost" type="button" @click="loadAll">刷新</button>
    </PageHead>

    <article v-if="live" class="paper live-card">
      <div class="live-top">
        <div class="live-title">
          <span v-if="live.status === 'ongoing'" class="tag-live"><i class="pulse" />正在上课</span>
          <span v-else-if="live.status === 'collecting'" class="tag-ok">反馈收集中</span>
          <span v-else class="tag-mute">已结束</span>
          <h2>{{ live.course_name }}</h2>
          <p>{{ live.start_hm }} ~ {{ live.end_hm }}<template v-if="live.place"> · {{ live.place }}</template></p>
        </div>
        <div class="live-ops">
          <template v-if="live.status === 'ongoing'">
            <p class="count">距下课 {{ liveCountdown }}</p>
            <div class="ops-row">
              <button class="btn-sign" type="button" :disabled="attLoading" @click="startAttendance">
                {{ attLoading ? '发起中…' : '发起签到' }}
              </button>
              <router-link class="btn-ghost tiny-op" to="/teacher/quiz">随堂测验</router-link>
              <router-link class="btn-ghost tiny-op" to="/teacher/discuss">课后讨论</router-link>
            </div>
            <button class="btn-warn" type="button" :disabled="ending" @click="endEarly">
              {{ ending ? '处理中…' : '提前下课' }}
            </button>
          </template>
          <template v-else-if="live.status === 'collecting'">
            <p class="count">已提交 {{ live.submit_count }} / {{ live.expected_count }} 人<template v-if="live.avg"> · 均分 {{ live.avg.toFixed(2) }}</template></p>
            <button class="btn-ghost" type="button" @click="closeLesson">结束收集</button>
          </template>
        </div>
      </div>
      <p v-if="live.course_matched === false" class="unmatched">
        这门课的名称还没写进课程库，学情预警不会触发。请管理员在「课程班级」里建同名课程。
      </p>
      <div v-if="live.status === 'ongoing' || live.status === 'collecting'" class="dm-strip">
        <DanmakuOverlay ref="dmLayer" />
      </div>
      <div v-if="reasonChips.length" class="reason-strip">
        <span>低分原因</span>
        <b v-for="chip in reasonChips" :key="chip.code">{{ chip.label }} {{ chip.count }}</b>
      </div>
    </article>

    <EmptyState
      v-if="empty && !live"
      kicker="提示"
      title="当前没有进行中的课堂"
      note="到课表上的上课时间，这里会显示正在上的课；也可在「我的课堂」查看课程表。"
      glyph="▦"
    >
      <router-link class="btn" to="/teacher/sessions">看我的课表</router-link>
    </EmptyState>

    <template v-if="showCharts">
      <article class="paper hero">
        <div class="hero-top">
          <div class="hero-title">
            <h2>本堂理解分布</h2>
            <p>学生提交后在这里看人数、均分和六档。</p>
          </div>
          <div class="hero-side">
            <small>自动刷新 {{ tick }}s</small>
          </div>
        </div>

        <div class="kpis">
          <div v-for="(k, i) in kpis" :key="k.label" class="kpi-chip" :style="{ '--d': `${i * 60}ms` }">
            <span>{{ k.label }}</span>
            <strong><CountUp :value="k.value" /></strong>
            <small>{{ k.hint }}</small>
          </div>
        </div>
        <div ref="curveEl" class="curve"></div>
      </article>

      <div class="stream">
        <span v-for="(f, i) in FACES" :key="f.score" class="paper face" :style="{ '--d': `${i * 50}ms` }">
          <i>{{ f.face }}</i>
          <em>{{ f.score }} 分 · {{ f.label }}</em>
          <strong><CountUp :value="distOf(f.score)" /></strong>
          <b class="track"><b class="fill" :style="{ width: pctOf(f.score) }" /></b>
        </span>
      </div>

      <div class="paper dist">
        <h3>理解分布</h3>
        <div class="dist-body">
          <div class="pie-wrap">
            <div ref="pieEl" class="pie"></div>
            <div class="pie-center">
              <strong><CountUp :value="data.submit_count ?? 0" /></strong>
              <span>已提交</span>
            </div>
          </div>
          <ul class="legend">
            <li v-for="(f, i) in FACES" :key="f.score" :style="{ '--d': `${i * 50}ms` }">
              <i :style="{ background: pieColors[i] }" />
              <span>{{ f.face }} {{ f.label }}</span>
              <strong><CountUp :value="distOf(f.score)" /></strong>
              <em>{{ pctOf(f.score) }}</em>
            </li>
          </ul>
        </div>
      </div>
    </template>

    <!-- 签到面板 -->
    <el-dialog v-model="attShow" :title="`签到 · ${live?.course_name || ''}`" width="560px" @closed="stopAttPoll">
      <div v-if="att" class="att-body">
        <div class="att-top">
          <div class="att-code">
            <small>请学生输入验证码</small>
            <strong>{{ att.code }}</strong>
            <span v-if="att.seconds_left > 0">剩 {{ att.seconds_left }} 秒</span>
            <span v-else>时间到，可补签（宽限 5 分钟内记迟到）</span>
          </div>
          <ul class="att-kpis">
            <li><b>{{ att.present_count }}</b><span>已到</span></li>
            <li><b>{{ att.late_count }}</b><span>迟到</span></li>
            <li><b>{{ Math.max(0, att.roster_size - att.present_count - att.late_count) }}</b><span>未签</span></li>
            <li><b>{{ att.roster_size }}</b><span>名册</span></li>
          </ul>
        </div>
        <el-scrollbar max-height="220px">
          <table class="att-table">
            <thead><tr><th>学生</th><th>学号</th><th>状态</th><th>时间</th></tr></thead>
            <tbody>
              <tr v-for="r in att.signed" :key="r.student_user_id">
                <td>{{ r.name }}</td>
                <td>{{ r.student_no || '—' }}</td>
                <td><span :class="'tag-' + (r.status === 'present' ? 'ok' : r.status === 'late' ? 'warn' : 'mute')">{{ attText(r.status) }}</span></td>
                <td>{{ r.signed_at ? new Date(r.signed_at).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', second: '2-digit' }) : '—' }}</td>
              </tr>
            </tbody>
          </table>
        </el-scrollbar>
        <div class="att-foot">
          <el-button :disabled="att.status === 'closed'" @click="refreshAtt">刷新</el-button>
          <el-button type="danger" :disabled="att.status === 'closed'" @click="closeAtt">截止并结算缺勤</el-button>
        </div>
      </div>
    </el-dialog>
  </div>
</template>

<script setup>
import { showFailToast } from 'vant'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import http from '../../api/http'
import { useAuth } from '../../stores/auth'
import DanmakuOverlay from '../../components/DanmakuOverlay.vue'
import { FACES, REASON_TAGS } from '../../constants'
import { isDark } from '../../stores/theme'
import PageHead from '../../components/PageHead.vue'
import EmptyState from '../../components/EmptyState.vue'
import CountUp from '../../components/CountUp.vue'

const auth = useAuth()
const data = ref({})
const dmLayer = ref()
let lessonWs
const empty = ref(true)
const live = ref(null)
const ending = ref(false)
const nowTs = ref(Date.now())
const curveEl = ref()
const pieEl = ref()
const tick = ref(30)
const reasonChips = computed(() => {
  const dist = live.value?.reason_dist || {}
  return REASON_TAGS
    .map((tag) => ({ ...tag, count: Number(dist[tag.code] || 0) }))
    .filter((tag) => tag.count > 0)
})
const attShow = ref(false)
const att = ref(null)
const attLoading = ref(false)
let attTimer
let timer
let curve
let pie

const liveCountdown = computed(() => {
  const s = Math.max(0, (live.value?.seconds_left ?? 0) - Math.floor((Date.now() - nowTs.value) / 1000))
  const m = Math.floor(s / 60)
  return m > 0 ? `${m} 分 ${s % 60} 秒` : `${s} 秒`
})

// 学生签到时实时刷新面板
function onNotify(e) {
  if (e.detail?.type === 'attendance_signed' && attShow.value) refreshAtt()
}

async function startAttendance() {
  if (!live.value?.id) return
  attLoading.value = true
  try {
    att.value = await http.post('/teacher/attendance/start', { lesson_id: live.value.id, duration_sec: 120 })
    attShow.value = true
    stopAttPoll()
    attTimer = setInterval(refreshAtt, 3000)
  } catch (e) {
    showFailToast(e.message || '发起失败')
  } finally {
    attLoading.value = false
  }
}
async function refreshAtt() {
  if (!att.value?.id) return
  try {
    att.value = await http.get(`/teacher/attendance/slots/${att.value.id}`)
  } catch { /* 场次可能已结算 */ }
}
function stopAttPoll() {
  clearInterval(attTimer)
  attTimer = null
}
async function closeAtt() {
  if (!att.value?.id) return
  try {
    att.value = await http.post(`/teacher/attendance/slots/${att.value.id}/close`)
    stopAttPoll()
  } catch (e) {
    showFailToast(e.message || '结算失败')
  }
}
function attText(s) {
  return { present: '已到', late: '迟到', absent: '缺勤' }[s] || s
}

async function loadLive() {
  try {
    live.value = await http.get('/teacher/live-lesson')
  } catch {
    live.value = null
  }
}

async function endEarly() {
  if (!live.value?.id || !confirm('确定提前下课并开始收集学生反馈吗？')) return
  ending.value = true
  try {
    await http.post(`/teacher/live-lesson/${live.value.id}/end-early`)
    await loadLive()
  } catch (e) {
    showFailToast(e.message || '操作失败')
  } finally {
    ending.value = false
  }
}

async function closeLesson() {
  if (!live.value?.id) return
  try {
    await http.post(`/teacher/live-lesson/${live.value.id}/close`)
    await loadLive()
  } catch (e) {
    showFailToast(e.message || '操作失败')
  }
}

function connectDanmaku() {
  lessonWs?.close()
  lessonWs = null
  if (!live.value?.id || !auth.token) return
  if (live.value.status !== 'ongoing' && live.value.status !== 'collecting') return
  const proto = location.protocol === 'https:' ? 'wss' : 'ws'
  lessonWs = new WebSocket(`${proto}://${location.host}/api/v1/lesson-ws?token=${auth.token}&lesson_id=${live.value.id}`)
  lessonWs.onmessage = (ev) => {
    const msg = JSON.parse(ev.data)
    if (msg.event !== 'discuss.message') return
    const m = msg.data
    if (m.type !== 'text' || m.parent_id) return
    dmLayer.value?.push(m.content, { question: !!m.is_question, teacher: m.sender_role === 'teacher' })
  }
}

async function loadAll() {
  await loadLive()
  await load()
  connectDanmaku()
}

const FONT = '"PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
const PIE_LIGHT = ['#14485c', '#1a5f7a', '#3d8aa3', '#6aadc2', '#2b8a3e', '#8a9aa5']
const PIE_DARK = ['#2c6a85', '#4d9ebb', '#6fb9d3', '#93cfe0', '#4cb06a', '#7d8890']

const pieColors = computed(() => (isDark.value ? PIE_DARK : PIE_LIGHT))

const showCharts = computed(() => {
  const src = live.value
  if (!src) return false
  return src.status === 'collecting' || Number(src.submit_count || 0) > 0
})

const kpis = computed(() => [
  { label: '提交人数', value: data.value.submit_count ?? 0, hint: '本堂已反馈' },
  { label: '班级均分', value: data.value.avg ?? '—', hint: '1–6 分' },
  { label: '方差', value: data.value.variance ?? '—', hint: '离散越大越分化' },
  { label: '最高分段', value: topFace.value, hint: '当前最多的理解档' },
])

const topFace = computed(() => {
  const dist = data.value.score_dist || {}
  let best = '—'
  let n = -1
  for (const f of FACES) {
    const c = Number(dist[String(f.score)] || 0)
    if (c > n) {
      n = c
      best = `${f.score}分`
    }
  }
  return n <= 0 ? '—' : best
})

function distOf(score) {
  return data.value.score_dist?.[String(score)] || 0
}

function pctOf(score) {
  const total = data.value.submit_count || 0
  if (!total) return '0%'
  return `${Math.round((distOf(score) / total) * 100)}%`
}

function cssVar(name, fallback) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback
}

async function load() {
  const src = live.value
  if (!src) {
    data.value = {}
    empty.value = true
    return
  }
  data.value = {
    course_name: src.course_name,
    class_name: src.place || '课表课堂',
    is_current: src.status === 'ongoing' || src.status === 'collecting',
    window_start: `${src.date}T${src.start_hm}:00`,
    window_end: `${src.date}T${src.end_hm}:00`,
    submit_count: src.submit_count,
    avg: src.avg,
    variance: src.variance,
    score_dist: src.score_dist || {},
  }
  empty.value = false
  tick.value = 30
  if (!showCharts.value) {
    curve?.dispose()
    pie?.dispose()
    curve = null
    pie = null
    return
  }
  await nextTick()
  draw()
}

function draw() {
  const dist = FACES.map((f) => distOf(f.score))
  // 理解曲线：hero 深底上用浅色样式，双主题通用
  if (curveEl.value) {
    curve = curve || echarts.init(curveEl.value)
    curve.setOption({
      textStyle: { fontFamily: FONT },
      grid: { left: 34, right: 16, top: 24, bottom: 26 },
      tooltip: { trigger: 'axis' },
      xAxis: {
        type: 'category',
        data: FACES.map((f) => `${f.score}分`),
        axisTick: { show: false },
        axisLine: { lineStyle: { color: 'rgba(234, 244, 248, 0.25)' } },
        axisLabel: { color: 'rgba(234, 244, 248, 0.75)' },
      },
      yAxis: {
        type: 'value',
        minInterval: 1,
        axisLabel: { color: 'rgba(234, 244, 248, 0.6)' },
        splitLine: { lineStyle: { color: 'rgba(234, 244, 248, 0.08)' } },
      },
      series: [{
        type: 'line',
        data: dist,
        smooth: true,
        symbol: 'circle',
        symbolSize: 9,
        lineStyle: { width: 3, color: '#7cd4e8' },
        itemStyle: { color: '#7cd4e8', borderColor: '#0e3546', borderWidth: 2 },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(124, 212, 232, 0.35)' },
            { offset: 1, color: 'rgba(124, 212, 232, 0.02)' },
          ]),
        },
        animationDuration: 600,
      }],
    })
  }
  // 甜甜圈：在卡片上，跟随主题
  if (pieEl.value) {
    pie = pie || echarts.init(pieEl.value)
    pie.setOption({
      color: pieColors.value,
      textStyle: { fontFamily: FONT },
      tooltip: { trigger: 'item' },
      series: [{
        type: 'pie',
        radius: ['52%', '74%'],
        center: ['50%', '50%'],
        data: FACES.map((f, i) => ({ name: f.label, value: dist[i] })),
        label: { show: false },
        itemStyle: { borderColor: cssVar('--card', '#ffffff'), borderWidth: 2 },
        animationDuration: 600,
      }],
    })
  }
}

function onResize() {
  curve?.resize()
  pie?.resize()
}

watch(isDark, () => draw())

onMounted(() => {
  loadAll()
  window.addEventListener('resize', onResize)
  window.addEventListener('cm-notify', onNotify)
  timer = setInterval(() => {
    tick.value -= 1
    nowTs.value = Date.now()
    if (tick.value <= 0) loadAll()
  }, 1000)
})
onUnmounted(() => {
  lessonWs?.close()
  clearInterval(timer)
  clearInterval(attTimer)
  window.removeEventListener('resize', onResize)
  window.removeEventListener('cm-notify', onNotify)
  curve?.dispose()
  pie?.dispose()
})
</script>

<style scoped>
.live-card { padding: 18px 22px; display: grid; gap: 14px; position: relative; }
.unmatched { margin: 0; padding: 8px 12px; border-radius: 8px; background: #fff4ec; color: #9a4b16; font-size: 13px; }
.dm-strip { position: relative; height: 72px; overflow: hidden; border-radius: 10px; background: #14485c; }
.live-top { display: flex; justify-content: space-between; gap: 16px; align-items: flex-start; }
.live-title h2 { margin: 8px 0 4px; font-size: 21px; }
.live-title p { margin: 0; color: var(--muted); font-size: 13px; }
.live-ops { display: grid; gap: 8px; justify-items: end; }
.live-ops .count { margin: 0; color: var(--muted); font-size: 13px; }
.ops-row { display: flex; gap: 8px; align-items: center; }
.btn-sign {
  border: 1px solid #1f6e8c;
  background: var(--primary);
  color: #fff;
  border-radius: 8px;
  padding: 8px 16px;
  cursor: pointer;
  font-size: 13.5px;
}
.btn-sign:hover { background: #17506a; }
.btn-sign:disabled { opacity: 0.55; cursor: not-allowed; }
.tiny-op {
  padding: 7px 12px;
  font-size: 13px;
  text-decoration: none;
  border: 1px solid var(--line);
  border-radius: 8px;
  color: var(--ink);
  background: var(--card);
}
.tiny-op:hover { border-color: var(--primary); color: var(--primary); }
.att-body { display: grid; gap: 14px; }
.att-top { display: flex; gap: 18px; align-items: stretch; justify-content: space-between; flex-wrap: wrap; }
.att-code {
  display: grid;
  justify-items: center;
  gap: 4px;
  padding: 14px 26px;
  border-radius: 12px;
  background: linear-gradient(150deg, #1a5f7a, #14485c);
  color: #eaf4f8;
}
.att-code small { font-size: 12px; opacity: 0.8; }
.att-code strong {
  font-size: 44px;
  letter-spacing: 0.28em;
  font-family: var(--font-display);
  text-indent: 0.28em;
}
.att-code span { font-size: 12px; color: #ffd591; }
.att-kpis { list-style: none; display: flex; gap: 10px; margin: 0; padding: 0; align-items: center; }
.att-kpis li {
  display: grid;
  justify-items: center;
  gap: 2px;
  padding: 10px 14px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--card);
}
.att-kpis b { font-size: 20px; font-family: var(--font-display); }
.att-kpis span { font-size: 11px; color: var(--mute); }
.att-table { width: 100%; border-collapse: collapse; font-size: 13px; }
.att-table th { text-align: left; color: var(--mute); font-weight: 500; padding: 6px 8px; border-bottom: 1px solid var(--line); }
.att-table td { padding: 6px 8px; border-bottom: 1px dashed var(--line); }
.att-foot { display: flex; justify-content: flex-end; gap: 10px; }
.btn-warn {
  border: 1px solid #b3541e;
  background: #c9632a;
  color: #fff;
  border-radius: 8px;
  padding: 8px 16px;
  cursor: pointer;
  font-size: 13.5px;
}
.btn-warn:hover { background: #b3541e; }
.btn-warn:disabled { opacity: 0.55; cursor: not-allowed; }
.reason-strip { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
.reason-strip span { font-size: 12px; color: var(--mute); }
.reason-strip b {
  font-weight: 500;
  font-size: 12px;
  padding: 4px 10px;
  border-radius: 999px;
  background: #fff4ec;
  color: #9a4b16;
}
.live-dist { display: flex; gap: 8px; flex-wrap: wrap; }
.live-dist .chip {
  display: flex;
  align-items: center;
  gap: 8px;
  border: 1px solid var(--line);
  border-radius: 999px;
  padding: 6px 14px;
  background: var(--card);
  animation: pop 0.25s var(--ease-out) both;
  animation-delay: var(--d, 0ms);
}
.live-dist .chip i { font-style: normal; font-size: 16px; }
.live-dist .chip b { font-size: 15px; }
@keyframes pop { from { opacity: 0; transform: translateY(4px); } }
.hero {
  padding: 22px 26px 18px;
  position: relative;
  overflow: hidden;
  border: 0;
  color: #eaf4f8;
  background:
    radial-gradient(360px 160px at 100% 0%, rgba(255, 255, 255, 0.14), transparent 60%),
    linear-gradient(150deg, #1a5f7a 0%, #14485c 60%, #0e3546 100%);
  box-shadow: 0 14px 32px rgba(20, 72, 92, 0.22);
  animation: rise 0.4s var(--ease-out) both;
}
@keyframes rise {
  from { opacity: 0; transform: translateY(10px); }
}
.hero::after {
  content: '';
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(rgba(255, 255, 255, 0.05) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 255, 255, 0.05) 1px, transparent 1px);
  background-size: 32px 32px;
  mask-image: radial-gradient(420px 240px at 90% 10%, #000 20%, transparent 70%);
  pointer-events: none;
}
.hero-top { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; }
.hero-title { display: grid; gap: 6px; justify-items: start; }
.hero-title h2 { margin: 2px 0 0; font-size: 24px; letter-spacing: 0.02em; }
.hero-title p { margin: 0; color: rgba(234, 244, 248, 0.8); font-size: 13px; }
.hero .tag-mute { background: rgba(255, 255, 255, 0.14); color: #eaf4f8; }
.hero-side { display: grid; justify-items: end; gap: 10px; }
.hero-side small { color: rgba(234, 244, 248, 0.75); }
.quick { display: flex; gap: 8px; }
.quick a {
  text-decoration: none;
  border-color: rgba(255, 255, 255, 0.35);
  background: rgba(255, 255, 255, 0.1);
  color: #eaf4f8;
  padding: 7px 14px;
  font-size: 13px;
}
.quick a:hover { background: rgba(255, 255, 255, 0.2); }
.hint { margin: 10px 0 0; font-size: 13px; color: rgba(234, 244, 248, 0.85); }

.kpis {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  margin: 14px 0 6px;
}
.kpi-chip {
  min-width: 0;
  padding: 10px 14px 9px;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.1);
  border: 1px solid rgba(255, 255, 255, 0.22);
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
  animation: rise 0.4s var(--ease-out) both;
  animation-delay: var(--d);
}
.kpi-chip span { display: block; font-size: 12px; color: rgba(234, 244, 248, 0.75); }
.kpi-chip strong { display: block; margin: 4px 0 2px; font-size: 24px; line-height: 1; font-family: var(--font-display); }
.kpi-chip small { display: block; font-size: 11px; color: rgba(234, 244, 248, 0.55); }
.curve { height: 240px; margin: 0 -8px -4px; }

.stream {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: minmax(150px, 1fr);
  gap: 10px;
  margin-top: 14px;
  overflow-x: auto;
  scroll-snap-type: x proximity;
  padding-bottom: 4px;
}
.face {
  scroll-snap-align: start;
  display: grid;
  justify-items: center;
  gap: 3px;
  padding: 14px 10px 12px;
  background: var(--card);
  animation: rise 0.4s var(--ease-out) both;
  animation-delay: var(--d);
  transition: transform 160ms var(--ease-out), box-shadow 160ms var(--ease-out);
}
@media (hover: hover) and (pointer: fine) {
  .face:hover { transform: translateY(-2px); box-shadow: var(--shadow-md); }
}
.face i { font-size: 22px; font-style: normal; }
.face em { font-style: normal; font-size: 12px; color: var(--mute); text-align: center; }
.face strong { font-size: 18px; color: var(--primary); font-family: var(--font-display); }
.face .track {
  width: 100%;
  height: 4px;
  margin-top: 4px;
  border-radius: 2px;
  background: var(--card-2);
  overflow: hidden;
}
.face .fill {
  display: block;
  height: 100%;
  border-radius: 2px;
  background: linear-gradient(90deg, var(--primary), #3d8aa3);
  transition: width 480ms var(--ease-out);
}

.dist { margin-top: 14px; padding: 18px 22px 14px; animation: rise 0.4s var(--ease-out) 0.1s both; }
.dist h3 { margin: 0 0 6px; font-size: 16px; }
.dist-body { display: grid; grid-template-columns: 300px minmax(0, 1fr); gap: 20px; align-items: center; }
.pie-wrap { position: relative; }
.pie { height: 260px; }
.pie-center {
  position: absolute;
  inset: 0;
  display: grid;
  place-content: center;
  justify-items: center;
  pointer-events: none;
}
.pie-center strong { font-size: 30px; font-family: var(--font-display); line-height: 1.1; }
.pie-center span { font-size: 12px; color: var(--mute); }
.legend { list-style: none; margin: 0; padding: 0; display: grid; gap: 4px; }
.legend li {
  display: grid;
  grid-template-columns: 10px minmax(0, 1fr) auto 44px;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: 8px;
  animation: rise 0.35s var(--ease-out) both;
  animation-delay: var(--d);
  transition: background 140ms var(--ease-out);
}
@media (hover: hover) and (pointer: fine) {
  .legend li:hover { background: var(--card-2); }
}
.legend i { width: 10px; height: 10px; border-radius: 3px; }
.legend span { font-size: 13px; }
.legend strong { font-size: 15px; font-family: var(--font-display); }
.legend em { font-style: normal; font-size: 12px; color: var(--mute); text-align: right; }

@media (max-width: 1100px) {
  .dist-body { grid-template-columns: 1fr; }
  .pie { height: 220px; }
}
@media (max-width: 760px) {
  .kpis { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .curve { height: 200px; }
}
</style>
