<template>
  <div class="page">
    <EmptyState
      v-if="loaded && !data"
      kicker="提示"
      title="还没有学情数据"
      note="上课提交反馈、参加签到与随堂测验后，这里会形成你的个人学情曲线。"
      glyph="◔"
    />
    <template v-if="data">
      <section class="kpi-grid">
        <div class="paper kpi">
          <span>课堂反馈均分</span>
          <strong>{{ data.overall.feedback_avg?.toFixed(2) ?? '—' }}</strong>
          <small>1–6 分 · {{ fbTotal }} 次</small>
        </div>
        <div class="paper kpi">
          <span>测验平均得分率</span>
          <strong>{{ data.overall.quiz_avg_percent != null ? data.overall.quiz_avg_percent + '%' : '—' }}</strong>
          <small>{{ quizTotal }} 次交卷</small>
        </div>
        <div class="paper kpi">
          <span>出勤率</span>
          <strong>{{ data.overall.attendance_rate != null ? data.overall.attendance_rate + '%' : '—' }}</strong>
          <small>{{ attTotal }} 次签到场次</small>
        </div>
        <div class="paper kpi" :class="{ warn: data.overall.alert_total > 0 }">
          <span>学情预警</span>
          <strong>{{ data.overall.alert_total }}</strong>
          <small>{{ data.overall.alert_total > 0 ? '请关注老师提醒' : '暂无预警，保持状态' }}</small>
        </div>
      </section>

      <section class="paper chart-card">
        <header>
          <h3>反馈趋势</h3>
          <select v-model="courseIdx" class="course-pick">
            <option :value="-1">全部课程（按时间）</option>
            <option v-for="(c, i) in data.courses" :key="c.course_name" :value="i">{{ c.course_name }}</option>
          </select>
        </header>
        <div ref="trendEl" class="trend"></div>
        <p v-if="!trendPoints.length" class="hint">暂无反馈记录：下课后的 1–6 分反馈会画进这条曲线。</p>
      </section>

      <section v-if="data.courses.length" class="paper course-card">
        <h3>分课程表现</h3>
        <div v-for="c in data.courses" :key="c.course_name" class="course-row">
          <b>{{ c.course_name }}</b>
          <div class="course-stats">
            <span>反馈 {{ c.feedback_avg?.toFixed(2) ?? '—' }} 分 / {{ c.feedback_count }} 次</span>
            <span>测验 {{ c.quiz_count ? (c.quiz_avg_percent?.toFixed(0) ?? '—') + '%' : '—' }}</span>
            <span>出勤 {{ c.attendance.total ? c.attendance.rate + '%' : '—' }}</span>
            <span :class="{ warn: c.alert_count > 0 }">预警 {{ c.alert_count }}</span>
          </div>
        </div>
      </section>

      <section class="paper tl-card">
        <h3>学情时间线</h3>
        <ul class="tl">
          <li v-for="(t, i) in data.timeline" :key="i" :class="t.type">
            <i>{{ iconOf(t.type) }}</i>
            <div>
              <p>
                <b>{{ t.course_name }}</b>
                <time>{{ t.date }}</time>
              </p>
              <span>{{ t.title }}<template v-if="t.type === 'feedback'"> · {{ t.score }} 分</template><template v-else-if="t.type === 'quiz'"> · {{ t.score }}%</template></span>
              <small v-if="t.detail">{{ t.detail }}</small>
            </div>
          </li>
        </ul>
        <p v-if="!data.timeline.length" class="hint">暂无记录</p>
      </section>

      <section class="paper tl-card">
        <h3>收到的预警</h3>
        <ul class="tl">
          <li v-for="a in alerts" :key="a.kind + a.id" class="alert">
            <i>⚑</i>
            <div>
              <p><b>{{ a.course_name || '课堂' }}</b><time>{{ shortTime(a.created_at) }}</time></p>
              <span>{{ a.reason }}</span>
            </div>
          </li>
        </ul>
        <p v-if="!alerts.length" class="hint">暂无预警记录</p>
      </section>
    </template>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import http from '../../api/http'
import EmptyState from '../../components/EmptyState.vue'
import { isDark } from '../../stores/theme'

const data = ref(null)
const loaded = ref(false)
const alerts = ref([])
const courseIdx = ref(-1)
const trendEl = ref()
let chart

const fbTotal = computed(() => data.value?.courses?.reduce((s, c) => s + c.feedback_count, 0) || 0)
const quizTotal = computed(() => data.value?.courses?.reduce((s, c) => s + c.quiz_count, 0) || 0)
const attTotal = computed(() => data.value?.courses?.reduce((s, c) => s + c.attendance.total, 0) || 0)

const trendPoints = computed(() => {
  if (!data.value) return []
  if (courseIdx.value >= 0) {
    const c = data.value.courses[courseIdx.value]
    return c.feedback_trend || []
  }
  const all = []
  for (const c of data.value.courses) {
    for (const p of c.feedback_trend || []) all.push({ ...p, label: c.course_name })
  }
  all.sort((a, b) => (a.date < b.date ? -1 : 1))
  return all
})

function iconOf(t) {
  return { feedback: '☺', quiz: '✎', attendance: '✔', alert: '⚑' }[t] || '·'
}
function shortTime(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  return `${d.getMonth() + 1}-${String(d.getDate()).padStart(2, '0')}`
}

function draw() {
  if (!trendEl.value || !trendPoints.value.length) return
  chart = chart || echarts.init(trendEl.value)
  const pts = trendPoints.value
  chart.setOption({
    grid: { left: 30, right: 14, top: 18, bottom: 24 },
    tooltip: {
      trigger: 'axis',
      formatter: (ps) => {
        const p = ps[0]
        const src = pts[p.dataIndex]
        return `${src.label || '反馈'}<br/>${p.name}：${p.value} 分`
      },
    },
    xAxis: {
      type: 'category',
      data: pts.map((p) => p.date.slice(5)),
      axisTick: { show: false },
      axisLabel: { color: '#8aa', fontSize: 10 },
    },
    yAxis: {
      type: 'value',
      min: 0,
      max: 6,
      interval: 1,
      axisLabel: { color: '#8aa', fontSize: 10 },
      splitLine: { lineStyle: { color: 'rgba(128,128,128,0.15)' } },
    },
    series: [{
      type: 'line',
      data: pts.map((p) => p.score),
      smooth: true,
      symbol: 'circle',
      symbolSize: 7,
      lineStyle: { width: 3, color: '#2f9e6e' },
      itemStyle: { color: '#2f9e6e' },
      areaStyle: {
        color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
          { offset: 0, color: 'rgba(47,158,110,0.3)' },
          { offset: 1, color: 'rgba(47,158,110,0.02)' },
        ]),
      },
    }],
  })
}

async function load() {
  try {
    data.value = await http.get('/student/analytics')
  } catch {
    data.value = null
  } finally {
    loaded.value = true
  }
  try {
    alerts.value = (await http.get('/student/alerts')).items || []
  } catch {
    alerts.value = []
  }
  await nextTick()
  draw()
}

watch(courseIdx, () => nextTick(draw))
watch(isDark, () => draw)

onMounted(load)
onUnmounted(() => chart?.dispose())
</script>

<style scoped>
.page { padding: 12px 16px 24px; display: grid; gap: 12px; }
.kpi-grid { display: grid; grid-template-columns: repeat(2, 1fr); gap: 10px; }
.kpi { padding: 14px; display: grid; gap: 4px; }
.kpi span { font-size: 12px; color: var(--mute); }
.kpi strong { font-size: 26px; font-family: var(--font-display); color: var(--ink); }
.kpi small { font-size: 11px; color: var(--mute); }
.kpi.warn { border-color: rgba(226, 85, 99, 0.5); }
.kpi.warn strong { color: var(--danger); }
.chart-card, .course-card, .tl-card { padding: 14px 16px; }
.chart-card header { display: flex; justify-content: space-between; align-items: center; }
.chart-card h3, .course-card h3, .tl-card h3 { margin: 0 0 10px; font-size: 15px; }
.course-pick {
  border: 1px solid var(--line);
  background: var(--card);
  color: var(--ink);
  border-radius: 8px;
  padding: 4px 8px;
  font-size: 12px;
}
.trend { height: 190px; }
.course-row { padding: 10px 0; border-top: 1px dashed var(--line); }
.course-row:first-of-type { border-top: 0; }
.course-row b { font-size: 14px; }
.course-stats { display: flex; flex-wrap: wrap; gap: 6px 14px; margin-top: 6px; }
.course-stats span { font-size: 12px; color: var(--mute); }
.course-stats .warn { color: var(--danger); }
.tl { list-style: none; margin: 0; padding: 0; display: grid; gap: 10px; }
.tl li { display: flex; gap: 10px; }
.tl li > i {
  width: 30px;
  height: 30px;
  flex: none;
  border-radius: 10px;
  display: grid;
  place-items: center;
  font-style: normal;
  font-size: 13px;
  background: var(--primary-soft);
  color: var(--primary);
}
.tl li.quiz > i { background: rgba(255, 213, 145, 0.25); color: #b3541e; }
.tl li.attendance > i { background: rgba(43, 138, 62, 0.12); color: var(--ok); }
.tl li.alert > i { background: rgba(226, 85, 99, 0.12); color: var(--danger); }
.tl p { margin: 0; display: flex; justify-content: space-between; gap: 8px; font-size: 13px; }
.tl p time { color: var(--mute); font-size: 11px; }
.tl span { font-size: 12px; color: var(--mute); }
.tl small { display: block; color: var(--mute); font-size: 11px; margin-top: 2px; }
.hint { color: var(--mute); text-align: center; font-size: 12px; }
</style>
