<template>
  <div class="page">
    <EmptyState
      v-if="!entries.length && !loading"
      kicker="还没有课表"
      title="导入中国科大课表"
      note="使用统一身份认证（学号 + 密码）一键导入课表。密码只在本次导入中使用，不会被保存。"
      glyph="Timetable"
    />
    <div v-if="!entries.length && !loading" class="import-row">
      <button type="button" class="primary" @click="dialog = true">从科大导入</button>
    </div>

    <template v-if="entries.length">
      <nav class="week-nav">
        <div class="nav-center">
          <button type="button" class="arrow" :disabled="week <= 1" @click="week--" aria-label="上一周">‹</button>
          <div class="week-label">
            <b>第 {{ week }} 周</b>
            <button v-if="week !== defaultW" type="button" class="back-today" @click="week = defaultW">回到本周</button>
          </div>
          <button type="button" class="arrow" :disabled="week >= maxWeek" @click="week++" aria-label="下一周">›</button>
        </div>
        <div class="nav-ops">
          <button type="button" class="ghost mini" @click="askClear">清空</button>
          <button type="button" class="primary mini" @click="dialog = true">导入</button>
        </div>
      </nav>

      <div class="table-wrap">
        <div class="grid-table">
          <div class="gh gcorner"><span class="month">{{ cornerMonth }}</span></div>
          <div
            v-for="d in 7"
            :key="'h' + d"
            class="gh"
            :class="{ today: d === todayWD && week === defaultW }"
          >
            <span>{{ CN_DAYS[d - 1] }}</span>
            <span class="daynum">{{ dayNum(d) }}</span>
          </div>
          <div
            v-for="p in PERIOD_COUNT"
            :key="'p' + p"
            class="pcell"
            :style="{ gridColumn: 1, gridRow: p + 1 }"
          >
            <b>{{ p }}</b>
            <i>{{ PERIOD_CLOCK[p][0] }}</i>
            <i>{{ PERIOD_CLOCK[p][1] }}</i>
          </div>
          <div
            v-for="c in bgCells"
            :key="'bg' + c.d + '-' + c.p"
            class="bgcell"
            :class="{ today: c.d === todayWD && week === defaultW }"
            :style="{ gridColumn: c.d + 1, gridRow: c.p + 1 }"
          ></div>
          <div
            v-for="(c, i) in cards"
            :key="'c' + i"
            class="lesson"
            :class="'tint-' + tintOf(c.entry.course_name)"
            :style="{ gridColumn: c.col + 1, gridRow: `${c.rowStart + 1} / span ${c.rowSpan}` }"
          >
            <p class="name">{{ c.entry.course_name }}</p>
            <p class="meta">{{ c.entry.start_hm }}~{{ c.entry.end_hm }}</p>
            <p class="meta place" v-if="c.entry.place">{{ c.entry.place }}</p>
            <p class="meta" v-if="c.entry.teacher_name">{{ c.entry.teacher_name }}</p>
          </div>
        </div>
      </div>
    </template>

    <div v-if="dialog" class="mask" @click.self="dialog = false">
      <div class="sheet">
        <h3>导入中国科大课表</h3>
        <p class="note">使用统一身份认证登录学校教务系统，拉取当前学期课表。密码仅用于本次登录，不会保存或记录。</p>
        <label class="field">
          <span>教务系统</span>
          <select v-model="identity">
            <option value="undergraduate">综合教务系统（jw，推荐）</option>
            <option value="postgraduate">研究生系统（yjs1）</option>
          </select>
        </label>
        <label class="field">
          <span>学号 / GID</span>
          <input v-model.trim="username" placeholder="学工号或 GID（字母大写）" autocomplete="username" />
        </label>
        <label class="field">
          <span>统一身份认证密码</span>
          <input v-model="password" type="password" placeholder="密码" autocomplete="current-password" @keyup.enter="doImport" />
        </label>
        <p v-if="err" class="err">{{ err }}</p>
        <div class="row">
          <button type="button" class="ghost" :disabled="busy" @click="dialog = false">取消</button>
          <button type="button" class="primary" :disabled="busy || !username || !password" @click="doImport">
            {{ busy ? '导入中…' : '开始导入' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import http from '../../api/http'
import EmptyState from '../../components/EmptyState.vue'

const CN_DAYS = ['周一', '周二', '周三', '周四', '周五', '周六', '周日']
const PERIOD_CLOCK = {
  1: ['07:50', '08:35'], 2: ['08:40', '09:25'],
  3: ['09:45', '10:30'], 4: ['10:35', '11:20'],
  5: ['11:25', '12:10'], 6: ['14:00', '14:45'],
  7: ['14:50', '15:35'], 8: ['15:55', '16:40'],
  9: ['16:45', '17:30'], 10: ['17:35', '18:20'],
  11: ['19:30', '20:15'], 12: ['20:20', '21:05'],
  13: ['21:10', '21:55'],
}
const PERIOD_COUNT = 13

const entries = ref([])
const loading = ref(false)
const dialog = ref(false)
const busy = ref(false)
const err = ref('')
const username = ref('')
const password = ref('')
const identity = ref('undergraduate')
const semester = ref('')

const todayWD = new Date().getDay() === 0 ? 7 : new Date().getDay()

// ---- 周次推算与切换 ----
// 秋季学期第 1 周 = 9 月 1 日所在周（周一为一周开始，2026 秋即 8 月 31 日）；
// 春季近似取 2 月 15 日后的第一个周一。
function firstMondayAfter(y, m, d) {
  const date = new Date(y, m - 1, d)
  const dow = date.getDay() === 0 ? 7 : date.getDay()
  date.setDate(date.getDate() + (dow === 1 ? 0 : 8 - dow))
  return new Date(date.getFullYear(), date.getMonth(), date.getDate())
}

function week1OfFall(y) {
  const sep1 = new Date(y, 8, 1)
  const dow = sep1.getDay() === 0 ? 7 : sep1.getDay()
  return new Date(y, 8, 2 - dow)
}

function weekAnchor() {
  const now = new Date()
  const y = now.getFullYear()
  const m = now.getMonth() + 1
  if (m >= 8) return week1OfFall(y)
  if (m >= 2) return firstMondayAfter(y, 2, 15)
  return week1OfFall(y - 1)
}

function defaultWeek() {
  const now = new Date()
  const week1 = weekAnchor()
  const diff = Math.floor((Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())
    - Date.UTC(week1.getFullYear(), week1.getMonth(), week1.getDate())) / 604800000) + 1
  return Math.min(Math.max(diff, 1), 25)
}
const defaultW = defaultWeek()
const week = ref(defaultW)

// 选中周的周一 → 左上角月份与各天日期
const weekMonday = computed(() => {
  const monday = weekAnchor()
  monday.setDate(monday.getDate() + (week.value - 1) * 7)
  return monday
})
const cornerMonth = computed(() => `${weekMonday.value.getMonth() + 1}月`)
function dayNum(d) {
  const day = new Date(weekMonday.value)
  day.setDate(day.getDate() + (d - 1))
  return day.getDate()
}

const maxWeek = computed(() => {
  let max = 20
  for (const e of entries.value) {
    for (const w of parseWeeks(e.weeks)) if (w > max) max = w
  }
  return max
})

function parseWeeks(text) {
  if (!text) return []
  const set = new Set()
  for (const part of text.split(/[,，;；]/)) {
    const m = part.trim().match(/^(\d+)\s*[~～\-—]\s*(\d+)$/)
    if (m) {
      const a = +m[1], b = +m[2]
      for (let w = Math.min(a, b); w <= Math.max(a, b) && w <= 60; w++) set.add(w)
    } else if (/^\d+$/.test(part.trim())) {
      set.add(+part.trim())
    }
  }
  return [...set]
}

function activeInWeek(entry, w) {
  if (!entry.weeks) return true
  return parseWeeks(entry.weeks).includes(w)
}

// ---- 网格构建（节次 × 星期） ----
function hmToMin(hm) {
  const [h, m] = hm.split(':').map(Number)
  return h * 60 + m
}
function spanFromHM(startHM, endHM) {
  const s = hmToMin(startHM), e = hmToMin(endHM)
  let first = 0, last = 0
  for (let p = 1; p <= PERIOD_COUNT; p++) {
    const [a, b] = PERIOD_CLOCK[p].map(hmToMin)
    if (a < e && b > s) { if (!first) first = p; last = p }
  }
  return [first, last]
}

// 课程卡：col=星期列，rowStart=起始节次行，rowSpan=跨节数
const cards = computed(() => {
  const list = []
  for (const e of entries.value) {
    if (!activeInWeek(e, week.value)) continue
    let ps = e.period_start || 0, pe = e.period_end || 0
    if (!ps || !pe || ps > pe) [ps, pe] = spanFromHM(e.start_hm, e.end_hm)
    if (!ps || !pe || ps > pe) continue
    list.push({ entry: e, col: e.weekday, rowStart: ps, rowSpan: pe - ps + 1 })
  }
  return list
})

// 底格（画格线用）：7 天 × 13 节
const bgCells = (() => {
  const cells = []
  for (let d = 1; d <= 7; d++) {
    for (let p = 1; p <= PERIOD_COUNT; p++) cells.push({ d, p })
  }
  return cells
})()

function tintOf(name) {
  let h = 0
  for (const ch of name) h = (h * 31 + ch.codePointAt(0)) >>> 0
  return h % 5
}

// ---- 数据操作 ----
async function load() {
  loading.value = true
  try {
    const data = await http.get('/student/timetable')
    entries.value = data.items || []
  } catch {
    entries.value = []
  } finally {
    loading.value = false
  }
}

async function doImport() {
  busy.value = true
  err.value = ''
  try {
    const result = await http.post('/student/timetable/import-ustc', {
      username: username.value,
      password: password.value,
      identity: identity.value,
    })
    semester.value = result.semester
    await load()
    dialog.value = false
    password.value = ''
    week.value = Math.min(week.value, maxWeek.value)
  } catch (e) {
    err.value = e.message || '导入失败，请稍后再试'
  } finally {
    busy.value = false
  }
}

async function askClear() {
  if (!confirm('确定清空当前学期的课表吗？')) return
  try {
    await http.delete('/student/timetable')
    await load()
  } catch (e) {
    err.value = e.message || '清空失败'
  }
}

onMounted(load)
</script>

<style scoped>
.page {
  padding: 8px 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  /* 学生端顶栏(≈68) + 底部标签栏预留(76) + 自身边距(8) */
  min-height: calc(100dvh - 152px);
}
button {
  border: 1px solid var(--line);
  background: var(--card);
  color: var(--ink);
  border-radius: 8px;
  padding: 8px 14px;
  cursor: pointer;
}
button.primary { background: var(--primary); border-color: var(--primary); color: #fff; }
button:disabled { opacity: 0.5; cursor: not-allowed; }

.week-nav {
  position: relative;
  display: flex;
  justify-content: center;
  align-items: center;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 12px;
  padding: 8px 104px 8px 12px;
}
.nav-center { display: flex; align-items: center; gap: 8px; }
.week-nav .arrow { font-size: 20px; line-height: 1; padding: 4px 10px; }
.week-label { display: flex; align-items: center; gap: 10px; }
.week-label b { font-size: 15px; }
.back-today { padding: 3px 10px; font-size: 12px; color: var(--primary); border-color: var(--primary); }
.nav-ops {
  position: absolute;
  right: 12px;
  top: 50%;
  transform: translateY(-50%);
  display: flex;
  gap: 8px;
}
.week-nav .mini { padding: 5px 12px; font-size: 12.5px; }
.import-row { display: flex; justify-content: center; }

.table-wrap {
  flex: 1;
  min-width: 0;
  max-width: 100%;
  overflow: auto;
  display: flex;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 12px;
  -webkit-overflow-scrolling: touch;
}
.grid-table {
  display: grid;
  grid-template-columns: 48px repeat(7, minmax(80px, 1fr));
  grid-template-rows: 36px repeat(13, minmax(44px, 1fr));
  min-width: 660px;
  flex: 1;
}
@media (max-width: 899px) {
  .page { padding: 8px; min-width: 0; }
  .week-nav { padding: 8px 96px 8px 8px; }
  .grid-table {
    min-width: 0;
    width: 100%;
    grid-template-columns: 28px repeat(7, minmax(0, 1fr));
    grid-template-rows: 30px repeat(13, minmax(40px, auto));
  }
  .gh { font-size: 11px; }
  .gh span:first-child { font-size: 11px; }
  .pcell { padding: 2px 0; }
  .pcell b { font-size: 11px; }
  .pcell i { font-size: 8px; }
  .lesson { margin: 1px; padding: 3px 2px; font-size: 10px; }
  .lesson .name {
    font-size: 10px;
    display: -webkit-box;
    -webkit-line-clamp: 4;
    -webkit-box-orient: vertical;
  }
  .lesson .meta { font-size: 9px; }
}
.gh {
  display: grid;
  place-items: center;
  align-content: center;
  gap: 1px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--muted);
  border-bottom: 1px solid var(--line);
}
.gh.today { color: var(--primary); }
.gh .daynum {
  font-size: 10px;
  font-weight: 400;
  color: var(--faint);
  line-height: 1;
}
.gh.today .daynum { color: var(--primary); }
.gcorner { border-bottom: 1px solid var(--line); }
.gcorner .month {
  font-size: 11px;
  font-weight: 600;
  color: var(--muted);
  line-height: 1;
}
.pcell {
  display: grid;
  place-items: center;
  align-content: center;
  gap: 1px;
  border-bottom: 1px dashed var(--line);
  padding: 4px 2px;
}
.pcell b { font-size: 13px; }
.pcell i { font-style: normal; font-size: 10px; color: var(--faint); }
.bgcell { border-bottom: 1px dashed var(--line); border-left: 1px dashed var(--line); }
.bgcell.today { background: rgba(26, 95, 122, 0.05); }
.lesson {
  margin: 2px;
  border-radius: 8px;
  padding: 6px 7px;
  font-size: 11.5px;
  line-height: 1.45;
  overflow: hidden;
  min-width: 0;
  z-index: 1;
  animation: pop 0.25s var(--ease-out) both;
}
@keyframes pop { from { opacity: 0; transform: translateY(4px); } }
.lesson .name { margin: 0; font-weight: 700; font-size: 12px; }
.lesson .meta { margin: 2px 0 0; opacity: 0.85; }
.lesson .meta.place { word-break: break-all; }
.tint-0 { background: rgba(26, 95, 122, 0.16); color: var(--primary); }
.tint-1 { background: rgba(52, 133, 86, 0.16); color: #2f7d52; }
.tint-2 { background: rgba(160, 108, 58, 0.18); color: #96602f; }
.tint-3 { background: rgba(122, 82, 158, 0.17); color: #6d4b95; }
.tint-4 { background: rgba(178, 86, 86, 0.16); color: #a05252; }

.mask {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.45);
  display: grid;
  place-items: center;
  z-index: 40;
  padding: 20px;
}
.sheet {
  width: min(420px, 100%);
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: 14px;
  padding: 20px;
  display: grid;
  gap: 12px;
}
.sheet h3 { margin: 0; }
.note { margin: 0; font-size: 12.5px; color: var(--muted); line-height: 1.6; }
.field { display: grid; gap: 4px; font-size: 13px; }
.field span { color: var(--muted); }
.field input, .field select {
  border: 1px solid var(--line);
  background: var(--card);
  color: var(--ink);
  border-radius: 8px;
  padding: 9px 11px;
  font-size: 14px;
}
.field input:focus, .field select:focus { outline: none; border-color: var(--primary); }
.err { margin: 0; color: #c0504d; font-size: 13px; }
.row { display: flex; justify-content: flex-end; gap: 8px; }
</style>
