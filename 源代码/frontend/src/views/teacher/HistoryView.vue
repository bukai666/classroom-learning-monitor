<template>
  <div>
    <PageHead kicker="教师端 · 课堂报告" title="历史学情" note="按课表课堂汇总。低分原因来自学生提交的标签，导出范围与当前列表一致。" />

    <el-form class="paper filter-bar" @submit.prevent="load">
      <el-form-item label="课程名">
        <el-input v-model="courseName" clearable placeholder="全部课程" style="width: 180px" />
      </el-form-item>
      <el-form-item label="上课时间">
        <el-date-picker
          v-model="range"
          type="datetimerange"
          start-placeholder="开始"
          end-placeholder="结束"
          style="width: 360px"
        />
      </el-form-item>
      <div class="chip-row">
        <button v-for="c in chips" :key="c.id" type="button" class="chip" :class="{ on: chip === c.id }" @click="pickChip(c.id)">
          {{ c.label }}
        </button>
      </div>
      <el-form-item>
        <el-button type="primary" @click="load">查询</el-button>
        <el-button @click="reset">重置</el-button>
        <el-button @click="exp">导出 Excel</el-button>
      </el-form-item>
    </el-form>

    <div class="paper table-wrap">
      <div class="toolbar">
        <span>共 {{ items.length }} 条课堂报告</span>
      </div>
      <el-table :data="items" style="width: 100%" stripe table-layout="auto">
        <el-table-column prop="course_name" label="课程" min-width="140" show-overflow-tooltip />
        <el-table-column prop="class_name" label="地点" min-width="160" show-overflow-tooltip />
        <el-table-column label="上课时间" min-width="168">
          <template #default="{ row }"><span class="nowrap">{{ slotText(row) }}</span></template>
        </el-table-column>
        <el-table-column prop="submit_count" label="提交" width="72" />
        <el-table-column prop="avg" label="均分" width="72" />
        <el-table-column prop="variance" label="方差" width="72" />
        <el-table-column prop="reason_summary" label="低分原因" min-width="160" show-overflow-tooltip />
        <el-table-column label="课程库" width="100">
          <template #default="{ row }">
            <span v-if="row.course_matched" class="tag-ok">已入库</span>
            <span v-else class="tag-warn">未入库</span>
          </template>
        </el-table-column>
        <el-table-column label="窗口" width="90">
          <template #default="{ row }">
            <span v-if="row.is_current" class="tag-live"><i class="pulse" />当前</span>
            <span v-else class="tag-mute">已归档</span>
          </template>
        </el-table-column>
        <template #empty>还没有课表课堂记录。到上课时间后这里会留下每堂课的学情。</template>
      </el-table>
    </div>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import http from '../../api/http'
import PageHead from '../../components/PageHead.vue'
import { daysAgo, endOfToday, formatTime } from '../../utils/format'

const chips = [
  { id: '7', label: '近7天' },
  { id: '30', label: '近30天' },
  { id: 'all', label: '全部' },
]
const courseName = ref('')
const range = ref([daysAgo(30), endOfToday()])
const chip = ref('30')
const items = ref([])

function slotText(row) {
  const start = String(row.session_start || '')
  const end = String(row.window_end || '')
  const day = start.slice(5, 10)
  const a = start.slice(11, 16)
  const b = end.slice(11, 16)
  if (!day || !a) return formatTime(row.session_start)
  return b ? `${day} ${a}–${b}` : `${day} ${a}`
}
function pickChip(id) {
  chip.value = id
  if (id === 'all') {
    range.value = null
    return
  }
  range.value = [daysAgo(Number(id)), endOfToday()]
}
function reset() {
  courseName.value = ''
  pickChip('30')
  load()
}
function iso(v) {
  if (!v) return ''
  const d = v instanceof Date ? v : new Date(v)
  if (Number.isNaN(d.getTime())) return ''
  return d.toISOString()
}
function qs() {
  const p = new URLSearchParams()
  if (courseName.value) p.set('course_name', courseName.value)
  const a = iso(range.value?.[0])
  const b = iso(range.value?.[1])
  if (a) p.set('from', a)
  if (b) p.set('to', b)
  const s = p.toString()
  return s ? `?${s}` : ''
}
async function load() {
  try {
    items.value = (await http.get(`/teacher/lesson-reports${qs()}`)).items || []
  } catch (e) {
    items.value = []
    ElMessage.error(e.message || '查询失败')
  }
}
async function exp() {
  try {
    const res = await http.get(`/teacher/lesson-reports/export${qs()}`, { responseType: 'blob' })
    const blob = res.data instanceof Blob ? res.data : new Blob([res.data || res])
    const head = await blob.slice(0, 16).text()
    if (head.startsWith('{') || head.startsWith('<')) {
      throw new Error('导出失败，请重新登录后再试')
    }
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = 'history.xlsx'
    a.click()
    URL.revokeObjectURL(url)
    ElMessage.success('已开始下载')
  } catch (e) {
    ElMessage.error(e.message || '导出失败')
  }
}
onMounted(load)
</script>

<style scoped>
.table-wrap { padding: 0 0 8px; overflow-x: auto; }
.nowrap { white-space: nowrap; }
.toolbar span { color: var(--mute); font-size: 13px; }
</style>
