<template>
  <div>
    <PageHead kicker="教师端 · 课表" title="我的课堂" note="课堂来自课表，不用另建。下面是这门课已在课表里的学生；少人时按学号补进同一批时段。" />

    <div v-if="ttTotal > 0" class="paper table-wrap tt">
      <h3 class="tt-title">本周课程表<span v-if="ttWeek" class="tt-week">第 {{ ttWeek }} 周</span></h3>
      <div v-if="ttGroups.length" class="tt-days">
        <section v-for="g in weekDays" :key="g.weekday" class="tt-day" :class="{ off: !g.items.length }">
          <h4>{{ g.label }}</h4>
          <article v-for="(it, i) in g.items" :key="i" class="tt-item" :class="{ now: isNow(it) }">
            <b>{{ it.start_hm }}~{{ it.end_hm }}</b>
            <strong>{{ it.course_name }}</strong>
            <span v-if="it.place">{{ it.place }}</span>
            <span v-if="it.weeks" class="weeks">{{ it.weeks }} 周</span>
          </article>
          <p v-if="!g.items.length" class="tt-free">—</p>
        </section>
      </div>
      <p v-else class="tt-free big">本周（第 {{ ttWeek }} 周）没有排课：当前教学周不在任何课程的周次范围内。</p>
    </div>

    <div class="paper table-wrap">
      <div class="toolbar">
        <el-select v-model="courseName" placeholder="选择课程" style="width: 280px" @change="loadRoster">
          <el-option v-for="name in courseNames" :key="name" :label="name" :value="name" />
        </el-select>
        <el-input v-model="studentNo" placeholder="补入学号" style="width: 160px" @keyup.enter="enroll" />
        <el-button type="primary" :disabled="!courseName || !studentNo.trim()" @click="enroll">加入这门课</el-button>
        <span>课表内 {{ students.length }} 人</span>
      </div>
      <el-table :data="students" style="width: 100%" stripe>
        <el-table-column prop="student_no" label="学号" min-width="180" />
        <el-table-column prop="name" label="姓名" min-width="180" />
        <el-table-column prop="slots" label="课表时段" min-width="220" />
        <template #empty>这门课的课表里还没有学生。用学号把人补进来，时段与你的课表相同。</template>
      </el-table>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import http from '../../api/http'
import PageHead from '../../components/PageHead.vue'

const ttGroups = ref([])
const ttWeek = ref(0)
const ttTotal = ref(0)
const courseNames = ref([])
const courseName = ref('')
const students = ref([])
const studentNo = ref('')

const CN_DAYS = ['周一', '周二', '周三', '周四', '周五', '周六', '周日']
const weekDays = computed(() => CN_DAYS.map((label, i) => {
  const found = ttGroups.value.find((g) => g.weekday === i + 1)
  return { weekday: i + 1, label, items: found?.items || [] }
}))
const nowHM = () => new Date().toTimeString().slice(0, 5)
const nowWD = () => (new Date().getDay() === 0 ? 7 : new Date().getDay())

function isNow(it) {
  return it.weekday === nowWD() && it.start_hm <= nowHM() && nowHM() < it.end_hm
}

async function loadTimetable() {
  try {
    const data = await http.get('/teacher/timetable-lessons')
    ttGroups.value = data.groups || []
    ttWeek.value = data.week || 0
    ttTotal.value = data.total || 0
  } catch {
    ttGroups.value = []
    ttTotal.value = 0
  }
}

async function loadRoster() {
  try {
    const data = await http.get('/teacher/course-roster', { params: { course_name: courseName.value } })
    courseNames.value = data.courses || []
    if (!courseName.value && courseNames.value[0]) courseName.value = courseNames.value[0]
    students.value = data.students || []
  } catch (e) {
    ElMessage.error(e.message || '名册加载失败')
  }
}
async function enroll() {
  try {
    const res = await http.post('/teacher/course-roster', {
      course_name: courseName.value,
      student_no: studentNo.value.trim(),
    })
    ElMessage.success(res.added > 0 ? `已补入 ${res.added} 个时段` : '该生已在这门课的课表里')
    studentNo.value = ''
    await loadRoster()
  } catch (e) {
    ElMessage.error(e.message || '补入失败')
  }
}
onMounted(() => {
  loadRoster()
  loadTimetable()
})
</script>

<style scoped>
.table-wrap { padding: 0 0 8px; }
.tt { padding: 16px 18px; margin-bottom: 14px; }
.tt-title { margin: 0 0 12px; font-size: 15px; display: flex; align-items: center; gap: 10px; }
.tt-week {
  font-size: 12px;
  font-weight: 500;
  color: var(--primary);
  background: var(--primary-soft);
  border-radius: 999px;
  padding: 2px 10px;
}
.tt-free.big { padding: 18px 0 10px; font-size: 13px; }
.tt-days { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 10px; }
.tt-day.off { background: var(--card-2); border-radius: 10px; padding: 0 8px 8px; }
@media (max-width: 1100px) {
  .tt-days { grid-template-columns: repeat(4, minmax(0, 1fr)); }
}
.tt-day h4 {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--muted);
  border-bottom: 1px solid var(--line);
  padding-bottom: 6px;
}
.tt-item {
  display: grid;
  gap: 2px;
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 8px 10px;
  margin-bottom: 8px;
  background: var(--card);
}
.tt-item.now { border-color: var(--primary); box-shadow: inset 0 0 0 1px var(--primary); }
.tt-item b { font-size: 12px; color: var(--muted); font-weight: 600; }
.tt-item strong { font-size: 13.5px; }
.tt-item span { font-size: 12px; color: var(--muted); }
.tt-item .weeks { color: var(--faint); }
.tt-free { text-align: center; color: var(--faint); margin: 4px 0; }
.done { color: var(--mute); font-size: 13px; }
</style>
