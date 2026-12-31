<template>
  <div>
    <PageHead kicker="教师端 · 预警" title="学情预警" note="连续低分、班级均分过低、测验得分率低、缺勤率高均可配置规则；触发时学生端实时收到提醒。" />

    <section class="paper filter-bar">
      <el-form-item label="课程">
        <el-select v-model="rule.course_id" placeholder="课程" style="width: 180px">
          <el-option v-for="c in courses" :key="c.id" :label="c.name" :value="c.id" />
        </el-select>
      </el-form-item>
      <el-form-item label="规则">
        <el-select v-model="rule.type" style="width: 190px" @change="onTypeChange">
          <el-option label="连续低分（课后反馈）" value="student_low_streak" />
          <el-option label="班级均分过低" value="class_avg_low" />
          <el-option label="测验得分率低" value="quiz_low" />
          <el-option label="缺勤率高" value="absence_high" />
        </el-select>
      </el-form-item>
      <el-form-item :label="thresholdLabel">
        <el-input-number v-model="rule.threshold_score" :min="thresholdMin" :max="thresholdMax" />
      </el-form-item>
      <el-form-item :label="streakLabel">
        <el-input-number v-model="rule.streak_n" :min="1" :max="10" />
      </el-form-item>
      <el-button type="primary" @click="saveRule">保存规则</el-button>
    </section>
    <p class="rule-hint">{{ ruleHint }}</p>

    <div class="paper table-wrap">
      <div class="toolbar">
        <el-radio-group v-model="tab" size="small">
          <el-radio-button label="all">全部</el-radio-button>
          <el-radio-button label="unread">未读</el-radio-button>
          <el-radio-button label="read">已读</el-radio-button>
          <el-radio-button label="handled">已处理</el-radio-button>
        </el-radio-group>
        <span>共 {{ shown.length }} 条 · 处理率 {{ handledRate }}</span>
      </div>
      <el-table :data="shown" stripe>
        <el-table-column prop="student_name" label="学生" width="90" />
        <el-table-column prop="student_no" label="学号" width="110" />
        <el-table-column label="来源" width="90">
          <template #default="{ row }">
            <span class="tag-mute">{{ row.kind === 'lesson' ? '课表课堂' : '课堂会话' }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="reason" label="原因" min-width="240" />
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <span :class="'tag-' + statusTone(row.status)">{{ statusLabel(row.status) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="处理" width="260">
          <template #default="{ row }">
            <el-button size="small" :disabled="row.status !== 'unread'" @click="mark(row, 'read')">已读</el-button>
            <el-button size="small" type="success" :disabled="row.status === 'handled'" @click="mark(row, 'handled')">已处理</el-button>
            <el-button size="small" type="primary" plain @click="drill(row)">看学情</el-button>
          </template>
        </el-table-column>
        <template #empty>暂无预警。规则保存后，满足条件才会出现记录。</template>
      </el-table>
    </div>

    <!-- 学生画像钻取 -->
    <el-drawer v-model="drillShow" :title="drilled ? `学情画像 · ${drilled.name}（${drilled.student_no || drilled.user_id}）` : '学情画像'" size="560px">
      <template v-if="drilled">
        <div class="d-kpis">
          <div class="d-kpi"><span>反馈均分</span><b>{{ drilled.overall.feedback_avg?.toFixed(2) ?? '—' }}</b></div>
          <div class="d-kpi"><span>测验得分率</span><b>{{ drilled.overall.quiz_avg_percent != null ? drilled.overall.quiz_avg_percent + '%' : '—' }}</b></div>
          <div class="d-kpi"><span>出勤率</span><b>{{ drilled.overall.attendance_rate != null ? drilled.overall.attendance_rate + '%' : '—' }}</b></div>
          <div class="d-kpi" :class="{ warn: drilled.overall.alert_total > 0 }"><span>累计预警</span><b>{{ drilled.overall.alert_total }}</b></div>
        </div>
        <h4>分课程表现</h4>
        <div v-for="c in drilled.courses" :key="c.course_name" class="d-course">
          <b>{{ c.course_name }}</b>
          <span>反馈 {{ c.feedback_avg ?? '—' }} 分/{{ c.feedback_count }} 次 · 测验 {{ c.quiz_avg_percent ?? '—' }} · 出勤 {{ c.attendance.total ? c.attendance.rate + '%' : '—' }} · 预警 {{ c.alert_count }}</span>
        </div>
        <h4>最近动态</h4>
        <ul class="d-tl">
          <li v-for="(t, i) in drilled.timeline.slice(0, 12)" :key="i">
            <time>{{ t.date }}</time>
            <span>{{ t.course_name }} · {{ t.title }}<template v-if="t.score"> · {{ t.score }}</template></span>
          </li>
        </ul>
      </template>
    </el-drawer>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import http from '../../api/http'
import PageHead from '../../components/PageHead.vue'
import { statusLabel, statusTone } from '../../utils/format'

const courses = ref([])
const records = ref([])
const tab = ref('all')
const rule = reactive({
  course_id: null, type: 'student_low_streak', threshold_score: 2, streak_n: 2, cooldown_windows: 2, enabled: 1,
})
const drillShow = ref(false)
const drilled = ref(null)

const shown = computed(() => tab.value === 'all' ? records.value : records.value.filter((r) => r.status === tab.value))
const handledRate = computed(() => {
  if (!records.value.length) return '—'
  return Math.round((records.value.filter((r) => r.status === 'handled').length / records.value.length) * 100) + '%'
})
const thresholdLabel = computed(() =>
  rule.type === 'quiz_low' || rule.type === 'absence_high' ? '阈值(%)' : '阈值(分)')
const thresholdMin = computed(() => (rule.type === 'quiz_low' || rule.type === 'absence_high' ? 0 : 1))
const thresholdMax = computed(() => (rule.type === 'quiz_low' || rule.type === 'absence_high' ? 100 : 6))
const streakLabel = computed(() =>
  rule.type === 'quiz_low' ? '连续次数' : rule.type === 'absence_high' ? '统计课数' : '连续窗口')
const ruleHint = computed(() => ({
  student_low_streak: '课后反馈连续 N 次不超过阈值分 → 预警该学生（课表课堂与手动开课都生效）。',
  class_avg_low: '单个时段 / 单堂课的全班反馈均分低于阈值 → 全班预警。',
  quiz_low: '随堂测验得分率连续 N 次低于阈值百分比 → 预警该学生（测验收卷时检测）。',
  absence_high: '最近 N 次签到中缺勤占比超过阈值百分比 → 预警该学生（签到截止时检测）。',
}[rule.type] || ''))

function onTypeChange() {
  if (rule.type === 'quiz_low') {
    rule.threshold_score = 60
    rule.streak_n = 1
  } else if (rule.type === 'absence_high') {
    rule.threshold_score = 30
    rule.streak_n = 5
  } else if (rule.type === 'student_low_streak') {
    rule.threshold_score = 2
    rule.streak_n = 2
  } else {
    rule.threshold_score = 3
    rule.streak_n = 2
  }
}

async function load() {
  try {
    courses.value = (await http.get('/teacher/courses')).items || []
    const rules = (await http.get('/teacher/alert-rules')).items || []
    const hit = rules.find((r) => r.course_id === rule.course_id && r.type === rule.type) || rules[0]
    if (hit) {
      rule.course_id = hit.course_id
      rule.type = hit.type
      rule.threshold_score = hit.threshold_score
      rule.streak_n = hit.streak_n
      rule.cooldown_windows = hit.cooldown_windows
      rule.enabled = hit.enabled
    } else if (courses.value[0] && !rule.course_id) {
      rule.course_id = courses.value[0].id
    }
    records.value = (await http.get('/teacher/alerts')).items || []
  } catch (e) {
    ElMessage.error(e.message || '加载预警失败')
  }
}
async function saveRule() {
  try {
    await http.post('/teacher/alert-rules', rule)
    ElMessage.success('规则已更新（同课程同类型只保留一条）')
  } catch (e) {
    ElMessage.error(e.message || '保存失败')
  }
}
async function mark(row, status) {
  try {
    await http.post(`/teacher/alerts/${row.id}/status`, { status, kind: row.kind })
    await load()
  } catch (e) {
    ElMessage.error(e.message || '更新失败')
  }
}
async function drill(row) {
  if (!row.student_user_id) {
    ElMessage.info('全班预警没有单个学生画像')
    return
  }
  try {
    drilled.value = await http.get(`/teacher/students/${row.student_user_id}/analytics`)
    drillShow.value = true
  } catch (e) {
    ElMessage.error(e.message)
  }
}
onMounted(load)
</script>

<style scoped>
.table-wrap { padding: 0 0 8px; }
.toolbar { display: flex; justify-content: space-between; align-items: center; padding: 12px 16px; }
.toolbar span { color: var(--mute); font-size: 13px; }
.rule-hint { margin: -12px 4px 14px; color: var(--mute); font-size: 12px; }
.d-kpis { display: grid; grid-template-columns: repeat(4, 1fr); gap: 8px; }
.d-kpi { display: grid; gap: 2px; padding: 10px; border: 1px solid var(--line); border-radius: 10px; background: var(--card-2); }
.d-kpi span { font-size: 11px; color: var(--mute); }
.d-kpi b { font-size: 18px; font-family: var(--font-display); }
.d-kpi.warn b { color: var(--danger); }
h4 { margin: 18px 0 8px; }
.d-course { display: grid; gap: 2px; padding: 8px 0; border-top: 1px dashed var(--line); }
.d-course span { font-size: 12px; color: var(--mute); }
.d-tl { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
.d-tl li { display: flex; gap: 10px; font-size: 12px; }
.d-tl time { color: var(--mute); flex: none; }
</style>
