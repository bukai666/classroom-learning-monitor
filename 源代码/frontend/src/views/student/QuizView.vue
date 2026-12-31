<template>
  <div class="page">
    <EmptyState
      v-if="loaded && !quiz"
      kicker="提示"
      title="没有进行中的测验"
      note="老师发布随堂测验后这里会出现试卷；也可以从「学情」页的测验卡片进入。"
      glyph="✎"
    />
    <template v-if="quiz">
      <article class="banner" :class="{ ended: quiz.status !== 'published' }">
        <div class="row">
          <span v-if="quiz.status === 'published'" class="tag-live"><i class="pulse" />答题中</span>
          <span v-else class="tag-mute">已收卷</span>
          <small v-if="quiz.status === 'published' && secondsLeft > 0">剩 {{ mmss(secondsLeft) }}</small>
        </div>
        <h2>{{ quiz.title }}</h2>
        <span>{{ quiz.course_name }} · {{ quiz.questions.length }} 题 · 满分 {{ quiz.full_score }} 分</span>
      </article>

      <!-- 结果态 -->
      <template v-if="submitted">
        <article class="paper score-card">
          <header><span class="tag-ok">已交卷</span></header>
          <p class="score">
            <b>{{ quiz.my_score }}</b> / {{ quiz.full_score }} 分
            <em v-if="quiz.my_percent != null">（{{ quiz.my_percent }}%）</em>
          </p>
          <p class="tip">客观题即时判分；答题详情见下方各题。</p>
        </article>
      </template>

      <!-- 题目 -->
      <article v-for="(q, qi) in quiz.questions" :key="q.id" class="paper q-card">
        <header>
          <b>第 {{ qi + 1 }} 题 <small>{{ typeText(q.type) }} · {{ q.score }} 分</small></b>
        </header>
        <p class="stem">{{ q.stem }}</p>

        <van-radio-group v-if="q.type === 'single' || q.type === 'judge'" :model-value="answers[q.id]" :disabled="locked" @update:model-value="setAnswer(q, $event)">
          <van-radio v-for="(opt, oi) in optsOf(q)" :key="oi" :name="String(oi)">{{ opt }}</van-radio>
        </van-radio-group>

        <van-checkbox-group v-else-if="q.type === 'multi'" :model-value="multiOf(q)" :disabled="locked" @update:model-value="setMulti(q, $event)">
          <van-checkbox v-for="(opt, oi) in optsOf(q)" :key="oi" :name="String(oi)" shape="square">{{ opt }}</van-checkbox>
        </van-checkbox-group>

        <van-field
          v-else
          :model-value="answers[q.id]"
          :disabled="locked"
          type="textarea"
          rows="3"
          placeholder="写下你的回答（主观题由老师课后评阅）"
          @update:model-value="setAnswer(q, $event)"
        />

        <!-- 交卷后的对错反馈 -->
        <p v-if="submitted && myCorrect(q) !== null" class="judge" :class="{ ok: myCorrect(q) === 1, bad: myCorrect(q) === 0 }">
          {{ myCorrect(q) === 1 ? '✓ 回答正确' : '✗ 回答错误' }}
        </p>
      </article>

      <div v-if="!submitted && quiz.status === 'published'" class="submit-bar paper">
        <span class="answered">{{ answeredCount }} / {{ quiz.questions.length }} 题已作答</span>
        <van-button type="primary" :loading="submitting" :disabled="!answeredCount" @click="doSubmit">
          交卷（每人限一次）
        </van-button>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { showFailToast, showSuccessToast } from 'vant'
import { useRoute } from 'vue-router'
import http from '../../api/http'
import EmptyState from '../../components/EmptyState.vue'

const route = useRoute()
const quiz = ref(null)
const loaded = ref(false)
const answers = ref({})
const submitting = ref(false)
const submitted = ref(false)
const secondsLeft = ref(0)
let timer

const locked = computed(() => submitted.value || quiz.value?.status !== 'published')
const answeredCount = computed(() => {
  if (!quiz.value) return 0
  return quiz.value.questions.filter((q) => (answers.value[q.id] ?? '') !== '').length
})

function typeText(t) {
  return { single: '单选', multi: '多选', judge: '判断', short: '简答' }[t] || t
}
function optsOf(q) {
  if (q.type === 'judge') return q.options?.length ? q.options : ['正确', '错误']
  return q.options || []
}
function multiOf(q) {
  const v = answers.value[q.id]
  return v ? String(v).split(',') : []
}
function setAnswer(q, v) {
  if (locked.value) return
  answers.value = { ...answers.value, [q.id]: String(v ?? '') }
}
function setMulti(q, list) {
  if (locked.value) return
  answers.value = { ...answers.value, [q.id]: [...list].sort().join(',') }
}
function myCorrect(q) {
  const v = quiz.value?.my_correct?.[String(q.id)]
  return v === undefined || v === null ? null : v
}
function mmss(s) {
  const m = Math.floor(s / 60)
  return m > 0 ? `${m} 分 ${s % 60} 秒` : `${s} 秒`
}

async function load() {
  const qid = Number(route.query.quiz_id || 0)
  try {
    quiz.value = qid ? await http.get(`/student/quizzes/${qid}`) : await http.get('/student/quiz/current')
    if (!quiz.value?.quiz_id) quiz.value = null
    if (quiz.value?.my_score != null) {
      submitted.value = true
      answers.value = { ...(quiz.value.my_answers || {}) }
    }
    secondsLeft.value = quiz.value?.seconds_left || 0
  } catch {
    quiz.value = null
  } finally {
    loaded.value = true
  }
}

async function doSubmit() {
  if (!quiz.value) return
  submitting.value = true
  try {
    const res = await http.post(`/student/quizzes/${quiz.value.quiz_id}/submit`, { answers: answers.value })
    quiz.value = res
    submitted.value = true
    answers.value = { ...(res.my_answers || {}) }
    showSuccessToast(`已交卷：${res.my_score} / ${res.full_score} 分`)
  } catch (e) {
    showFailToast(e.message)
    if (e.code === 19001 || e.code === 19002) load()
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  load()
  timer = setInterval(() => {
    if (secondsLeft.value > 0 && quiz.value?.status === 'published' && !submitted.value) {
      secondsLeft.value -= 1
      if (secondsLeft.value <= 0) load()
    }
  }, 1000)
})
onUnmounted(() => clearInterval(timer))
</script>

<style scoped>
.page { padding: 12px 16px 120px; display: grid; gap: 12px; }
.banner {
  background:
    radial-gradient(240px 120px at 100% 0%, rgba(255, 255, 255, 0.16), transparent 60%),
    linear-gradient(150deg, #1a5f7a, #14485c);
  color: #eaf4f8;
  padding: 16px 18px;
  border-radius: 12px;
}
.banner.ended { opacity: 0.85; }
.row { display: flex; justify-content: space-between; align-items: center; }
.row small { color: #ffd591; font-weight: 600; }
h2 { margin: 8px 0 4px; font-size: 19px; }
.banner span:not(.tag-live):not(.tag-mute) { color: rgba(234, 244, 248, 0.8); font-size: 13px; }
.score-card { padding: 16px; display: grid; gap: 6px; }
.score { margin: 0; font-size: 15px; }
.score b { font-size: 34px; color: var(--primary); font-family: var(--font-display); }
.score em { font-style: normal; color: var(--mute); }
.tip { color: var(--mute); font-size: 12px; }
.q-card { padding: 14px 16px; display: grid; gap: 8px; }
.q-card header small { color: var(--mute); font-weight: 400; font-size: 12px; }
.stem { margin: 0; line-height: 1.7; font-weight: 500; }
.q-card :deep(.van-radio), .q-card :deep(.van-checkbox) { margin-top: 8px; }
.judge { margin: 4px 0 0; font-size: 13px; }
.judge.ok { color: var(--ok); }
.judge.bad { color: var(--danger); }
.submit-bar {
  position: fixed;
  left: 16px;
  right: 16px;
  bottom: 76px;
  padding: 12px 16px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  border-radius: 12px;
  box-shadow: var(--shadow-md);
}
.answered { color: var(--mute); font-size: 12px; }
</style>
