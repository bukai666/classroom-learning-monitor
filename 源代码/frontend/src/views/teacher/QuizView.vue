<template>
  <div>
    <PageHead kicker="教师端 · 测验" title="随堂测验" note="当堂建卷、限时收卷，客观题即时判分；成绩单与逐题正确率可导出 Excel。">
      <div style="display: flex; gap: 8px">
        <button class="btn-ghost" type="button" @click="load">刷新</button>
        <button class="btn" type="button" @click="openCreate">新建测验</button>
      </div>
    </PageHead>

    <EmptyState
      v-if="loaded && !quizzes.length"
      title="还没有测验"
      note="点「新建测验」为当堂课出一份小卷；发布后学生会收到推送。"
      glyph="✎"
    >
      <button class="btn" type="button" @click="openCreate">新建测验</button>
    </EmptyState>

    <div v-else class="paper table-wrap">
      <el-table :data="quizzes" stripe>
        <el-table-column label="测验" min-width="200">
          <template #default="{ row }">
            <b>{{ row.title }}</b>
            <small class="sub">{{ row.course_name }} · {{ row.lesson_date }}</small>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <span :class="'tag-' + statusTone(row.status)">{{ statusText(row.status) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="交卷" width="90">
          <template #default="{ row }">{{ row.submitted_count }} / {{ row.roster_count }}</template>
        </el-table-column>
        <el-table-column label="平均" width="110">
          <template #default="{ row }">
            {{ row.avg_percent != null ? row.avg_percent + '%' : '—' }}
            <small class="sub" v-if="row.avg_score != null">（{{ row.avg_score }} 分）</small>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="230">
          <template #default="{ row }">
            <el-button size="small" @click="openDetail(row)">详情</el-button>
            <el-button v-if="row.status === 'draft'" size="small" type="primary" @click="publish(row)">发布</el-button>
            <el-button v-if="row.status !== 'draft'" size="small" @click="exportXlsx(row)">导出</el-button>
          </template>
        </el-table-column>
        <template #empty>暂无测验</template>
      </el-table>
    </div>

    <!-- 建卷弹窗 -->
    <el-dialog v-model="creating" title="新建随堂测验" width="720px" :close-on-click-modal="false">
      <div class="create-body">
        <div class="create-meta">
          <el-input v-model="draft.title" placeholder="测验标题，如：第三周课堂小测" maxlength="60" />
          <el-select v-if="lesson" :model-value="lesson.id" disabled style="width: 220px">
            <el-option :label="`当堂课：${lesson.course_name}`" :value="lesson.id" />
          </el-select>
          <el-input-number v-model="draft.duration_sec" :min="30" :max="3600" :step="30" />
          <small class="sub">限时（秒）</small>
        </div>

        <section v-for="(q, qi) in draft.questions" :key="qi" class="q-edit">
          <header>
            <b>第 {{ qi + 1 }} 题</b>
            <el-select v-model="q.type" size="small" style="width: 96px" @change="onTypeChange(q)">
              <el-option label="单选" value="single" />
              <el-option label="多选" value="multi" />
              <el-option label="判断" value="judge" />
            </el-select>
            <el-input-number v-model="q.score" :min="0.5" :max="100" :step="0.5" size="small" style="width: 110px" />
            <small class="sub">分值</small>
            <el-button size="small" text type="danger" style="margin-left: auto" @click="draft.questions.splice(qi, 1)">删除</el-button>
          </header>
          <el-input v-model="q.stem" placeholder="题干（必填）" maxlength="500" />
          <template v-if="q.type !== 'judge'">
            <div v-for="(opt, oi) in q.options" :key="oi" class="opt-row">
              <input
                type="radio"
                :checked="isSingleAnswer(q, oi)"
                @change="setSingleAnswer(q, oi)"
              >
              <input
                v-if="q.type === 'multi'"
                type="checkbox"
                :checked="isMultiAnswer(q, oi)"
                @change="toggleMultiAnswer(q, oi)"
              >
              <el-input :model-value="opt" size="small" @update:model-value="q.options[oi] = $event" :placeholder="`选项 ${oi + 1}`" />
              <el-button size="small" text type="danger" :disabled="q.options.length <= 2" @click="q.options.splice(oi, 1)">×</el-button>
            </div>
            <el-button size="small" text type="primary" @click="q.options.push('')">+ 加选项</el-button>
          </template>
          <div v-else class="opt-row">
            <input type="radio" :checked="q.answer === '0'" @change="q.answer = '0'"> 正确
            <input type="radio" :checked="q.answer === '1'" @change="q.answer = '1'"> 错误
          </div>
        </section>

        <el-button plain style="width: 100%" @click="addQuestion">+ 加一道题</el-button>
        <p v-if="createErr" class="err">{{ createErr }}</p>
      </div>
      <template #footer>
        <el-button @click="creating = false">存为草稿并关闭</el-button>
        <el-button type="primary" :loading="saving" @click="save(true)">保存并发布</el-button>
      </template>
    </el-dialog>

    <!-- 详情抽屉 -->
    <el-drawer v-model="detailShow" :title="detail?.title || '测验详情'" size="620px">
      <template v-if="detail">
        <div class="d-meta">
          <span :class="'tag-' + statusTone(detail.status)">{{ statusText(detail.status) }}</span>
          <span>交卷 {{ detail.submitted_count }} / {{ detail.roster_count }}</span>
          <span>均分 {{ detail.avg_score ?? '—' }}（{{ detail.avg_percent ?? '—' }}%）</span>
          <span>限时 {{ Math.round(detail.duration_sec / 60) }} 分钟</span>
        </div>

        <h4>逐题正确率</h4>
        <div class="qstats">
          <div v-for="st in detail.question_stats" :key="st.seq" class="qstat">
            <span class="qstat-head">第 {{ st.seq }} 题 · {{ typeText(st.type) }}</span>
            <el-progress :percentage="st.correct_rate" :stroke-width="10" :color="barColor(st.correct_rate)" />
            <small>正确率 {{ st.correct_rate }}% · 平均 {{ st.avg_score }} 分</small>
          </div>
        </div>

        <h4>成绩单</h4>
        <el-table :data="detail.submissions" size="small" stripe>
          <el-table-column prop="student_no" label="学号" width="110" />
          <el-table-column prop="name" label="姓名" width="90" />
          <el-table-column label="得分" width="120">
            <template #default="{ row }">{{ row.score }} / {{ detail.full_score }}（{{ row.percent }}%）</template>
          </el-table-column>
          <el-table-column prop="submitted_at" label="交卷时间" min-width="150">
            <template #default="{ row }">{{ fmtTime(row.submitted_at) }}</template>
          </el-table-column>
          <template #empty>还没有人交卷</template>
        </el-table>
      </template>
    </el-drawer>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import http from '../../api/http'
import PageHead from '../../components/PageHead.vue'
import EmptyState from '../../components/EmptyState.vue'
import { statusTone } from '../../utils/format'
import { useAuth } from '../../stores/auth'

const auth = useAuth()
const quizzes = ref([])
const loaded = ref(false)
const lesson = ref(null)
const creating = ref(false)
const saving = ref(false)
const createErr = ref('')
const detail = ref(null)
const detailShow = ref(false)
const draft = reactive({ title: '', duration_sec: 300, questions: [] })

function statusText(s) {
  return { draft: '草稿', published: '进行中', ended: '已收卷' }[s] || s
}
function typeText(t) {
  return { single: '单选', multi: '多选', judge: '判断', short: '简答' }[t] || t
}
function barColor(v) {
  if (v >= 70) return '#2b8a3e'
  if (v >= 40) return '#d9a968'
  return '#e25563'
}
function fmtTime(iso) {
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}

async function load() {
  try {
    quizzes.value = (await http.get('/teacher/quizzes')).items || []
    loaded.value = true
  } catch (e) {
    ElMessage.error(e.message || '加载测验失败')
  }
}
async function loadLesson() {
  try {
    lesson.value = await http.get('/teacher/live-lesson')
  } catch {
    lesson.value = null
  }
}
function addQuestion() {
  draft.questions.push({ type: 'single', stem: '', options: ['', ''], answer: '', score: 2 })
}
function onTypeChange(q) {
  if (q.type === 'judge') {
    q.answer = '0'
  } else {
    q.answer = ''
    if (!q.options || q.options.length < 2) q.options = ['', '']
  }
}
function isSingleAnswer(q, oi) {
  return q.type === 'single' && String(q.answer) === String(oi)
}
function setSingleAnswer(q, oi) {
  if (q.type === 'multi') {
    toggleMultiAnswer(q, oi)
    return
  }
  q.answer = String(oi)
}
function isMultiAnswer(q, oi) {
  if (q.type !== 'multi') return false
  return String(q.answer || '').split(',').includes(String(oi))
}
function toggleMultiAnswer(q, oi) {
  const cur = String(q.answer || '').split(',').filter(Boolean)
  const i = cur.indexOf(String(oi))
  if (i >= 0) cur.splice(i, 1)
  else cur.push(String(oi))
  q.answer = cur.sort().join(',')
}
function openCreate() {
  if (!lesson.value) {
    ElMessage.warning('当前没有进行中的课堂，无法新建测验（测验挂在当堂课上）')
    return
  }
  draft.title = ''
  draft.duration_sec = 300
  draft.questions = []
  addQuestion()
  createErr.value = ''
  creating.value = true
}
async function save(publish) {
  createErr.value = ''
  if (!draft.title.trim()) {
    createErr.value = '请填写测验标题'
    return
  }
  if (!draft.questions.length) {
    createErr.value = '至少一道题'
    return
  }
  for (let i = 0; i < draft.questions.length; i++) {
    const q = draft.questions[i]
    if (!q.stem.trim()) {
      createErr.value = `第 ${i + 1} 题题干不能为空`
      return
    }
    if (q.type === 'multi' && String(q.answer || '').split(',').filter(Boolean).length < 2) {
      createErr.value = `第 ${i + 1} 题请勾选至少两个正确选项`
      return
    }
    if (q.type === 'single' && q.answer === '') {
      createErr.value = `第 ${i + 1} 题请点选项前圆圈设置正确答案`
      return
    }
    if (q.type !== 'judge' && q.options.filter((o) => o.trim()).length < 2) {
      createErr.value = `第 ${i + 1} 题至少两个非空选项`
      return
    }
  }
  saving.value = true
  try {
    await http.post('/teacher/quizzes', {
      lesson_id: lesson.value.id,
      title: draft.title,
      duration_sec: draft.duration_sec,
      publish,
      questions: draft.questions.map((q) => ({
        type: q.type,
        stem: q.stem,
        options: q.type === 'judge' ? [] : q.options.filter((o) => o.trim()),
        answer: q.answer,
        score: q.score,
      })),
    })
    creating.value = false
    ElMessage.success(publish ? '已发布，学生收到推送' : '已存为草稿')
    load()
  } catch (e) {
    createErr.value = e.message
  } finally {
    saving.value = false
  }
}
async function publish(row) {
  try {
    await http.post(`/teacher/quizzes/${row.id}/publish`)
    ElMessage.success('已发布')
    load()
  } catch (e) {
    ElMessage.error(e.message)
  }
}
async function openDetail(row) {
  try {
    detail.value = await http.get(`/teacher/quizzes/${row.id}`)
    detailShow.value = true
  } catch (e) {
    ElMessage.error(e.message)
  }
}
function exportXlsx(row) {
  window.open(
    `/api/v1/teacher/quizzes/${row.id}/export?token=${auth.token}`,
    '_blank',
  )
}
onMounted(() => {
  loadLesson()
  load()
})
</script>

<style scoped>
.table-wrap { padding: 0 0 8px; }
.sub { display: block; color: var(--mute); font-size: 11px; font-weight: 400; }
.create-body { display: grid; gap: 14px; max-height: 62vh; overflow: auto; padding-right: 6px; }
.create-meta { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
.q-edit {
  display: grid;
  gap: 8px;
  padding: 12px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--card-2);
}
.q-edit header { display: flex; gap: 10px; align-items: center; }
.opt-row { display: flex; gap: 8px; align-items: center; }
.err { color: var(--danger); margin: 0; }
.d-meta { display: flex; gap: 14px; flex-wrap: wrap; color: var(--mute); font-size: 13px; margin-bottom: 10px; }
h4 { margin: 18px 0 8px; }
.qstats { display: grid; gap: 10px; }
.qstat { display: grid; gap: 2px; }
.qstat-head { font-size: 13px; }
.qstat small { color: var(--mute); }
</style>
