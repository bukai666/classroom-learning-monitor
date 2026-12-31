<template>
  <div class="page">
    <EmptyState
      v-if="empty"
      kicker="提示"
      title="现在没有课"
      note="到课表上的上课时间，这里会显示正在上的课；下课后即可提交学情反馈。"
      glyph="◎"
    />
    <template v-else-if="lesson">
      <article class="banner" :class="{ collecting: lesson.status === 'collecting' }">
        <div class="row">
          <span v-if="lesson.status === 'ongoing'" class="tag-live"><i class="pulse" />正在上课</span>
          <span v-else-if="lesson.status === 'collecting'" class="tag-ok">下课了 · 收集中</span>
          <span v-else class="tag-mute">已结束</span>
          <span v-if="lesson.ended_early" class="tag-mute">老师提前下课</span>
        </div>
        <h2>{{ lesson.course_name }}</h2>
        <span>{{ lesson.start_hm }} ~ {{ lesson.end_hm }}<template v-if="lesson.place"> · {{ lesson.place }}</template><template v-if="lesson.teacher_name"> · {{ lesson.teacher_name }}</template></span>
        <p v-if="lesson.status === 'ongoing'" class="count">
          距下课 <b>{{ countdown }}</b>，下课后解锁学情反馈
        </p>
      </article>

      <!-- 当堂签到 -->
      <article v-if="att" class="paper sign-card" :class="{ done: att.my_status }">
        <header>
          <span class="tag-live"><i class="pulse" />签到进行中</span>
          <small v-if="att.seconds_left > 0">剩 {{ att.seconds_left }} 秒</small>
        </header>
        <template v-if="!att.my_status">
          <p class="tip">老师发起了本节课签到，输入大屏幕上的 6 位数字验证码。</p>
          <div class="sign-row">
            <input
              v-model="signCode"
              inputmode="numeric"
              maxlength="6"
              placeholder="6 位验证码"
              :disabled="signing"
              @keyup.enter="doSign"
            />
            <van-button type="primary" size="small" :loading="signing" @click="doSign">签到</van-button>
          </div>
        </template>
        <template v-else>
          <p class="tip ok">
            <b>{{ att.my_status === 'present' ? '已签到' : '迟到签到' }}</b>
            · 《{{ att.course_name }}》出勤已记录，可在「我的学情」看出勤率。
          </p>
        </template>
      </article>

      <!-- 进行中的随堂测验 -->
      <article v-if="quiz && quiz.status === 'published'" class="paper sign-card quiz-card">
        <header>
          <span class="tag-live"><i class="pulse" />随堂测验</span>
          <small v-if="quiz.seconds_left > 0">剩 {{ Math.ceil(quiz.seconds_left / 60) }} 分钟</small>
        </header>
        <h3>{{ quiz.title }}</h3>
        <p class="tip">{{ quiz.question_count || quiz.questions?.length || 0 }} 题 · 满分 {{ quiz.full_score }} 分 · 每人限交一次</p>
        <template v-if="quiz.my_score === null || quiz.my_score === undefined">
          <van-button type="primary" size="small" block @click="$router.push(`/student/quiz?quiz_id=${quiz.quiz_id}`)">
            {{ quiz.seconds_left > 0 ? '进入答题' : '查看结果' }}
          </van-button>
        </template>
        <p v-else class="tip ok">已交卷：{{ quiz.my_score }} / {{ quiz.full_score }} 分（{{ quiz.my_percent }}%）</p>
      </article>

      <template v-if="lesson.status === 'collecting'">
        <p class="tip">4 分及以上点选即提交。3 分及以下请再选原因，至少一项，可多选，之后仍可改。</p>
        <div class="faces">
          <button
            v-for="item in FACES"
            :key="item.score"
            :class="{ on: picked === item.score }"
            type="button"
            @click="pick(item.score)"
          >
            <strong>{{ item.face }}</strong>
            <em>{{ item.score }} 分</em>
            <small>{{ item.label }}</small>
            <b>{{ item.hint }}</b>
          </button>
        </div>
        <article v-if="needsReason" class="paper reason-card">
          <p class="tip">这档偏低，原因是？（至少选一项）</p>
          <div class="tags">
            <button
              v-for="tag in REASON_TAGS"
              :key="tag.code"
              type="button"
              class="tag"
              :class="{ on: reasons.includes(tag.code) }"
              @click="toggleReason(tag.code)"
            >{{ tag.label }}</button>
          </div>
          <van-button
            type="primary"
            size="small"
            block
            :loading="submitting"
            :disabled="!reasons.length || !dirty"
            @click="confirmLow"
          >{{ mine === picked ? '更新反馈' : '提交反馈' }}</van-button>
        </article>
        <p v-if="msg" class="ok">{{ msg }}</p>
      </template>
      <template v-else-if="lesson.status === 'closed'">
        <p class="tip closed">
          <template v-if="mine !== null">本节课已提交 {{ mine }} 分，感谢反馈。</template>
          <template v-else>本节课收集已结束。</template>
        </p>
      </template>
      <div v-else class="lock">
        <div class="lock-box">
          <i>🔒</i>
          <p>上课中 · 反馈未解锁</p>
          <small>到下课时间或老师提前下课后，这里会自动开放</small>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { showFailToast, showSuccessToast } from 'vant'
import http from '../../api/http'
import { FACES, LOW_SCORE_MAX, REASON_TAGS } from '../../constants'
import EmptyState from '../../components/EmptyState.vue'

const lesson = ref(null)
const empty = ref(true)
const mine = ref(null)
const picked = ref(null)
const reasons = ref([])
const savedReasons = ref([])
const submitting = ref(false)
const msg = ref('')
const nowTs = ref(Date.now())
const att = ref(null)
const quiz = ref(null)
const signCode = ref('')
const signing = ref(false)
let timer
let poll
let pollFast

const needsReason = computed(() => picked.value != null && picked.value <= LOW_SCORE_MAX)
const dirty = computed(() => {
  if (picked.value !== mine.value) return true
  return !sameReasons(reasons.value, savedReasons.value)
})
const countdown = computed(() => {
  const s = Math.max(0, (lesson.value?.seconds_left ?? 0) - Math.floor((Date.now() - nowTs.value) / 1000))
  const m = Math.floor(s / 60)
  return m > 0 ? `${m} 分 ${s % 60} 秒` : `${s} 秒`
})

async function load() {
  try {
    lesson.value = await http.get('/student/live-lesson')
    empty.value = false
    mine.value = lesson.value?.my_score ?? null
    const incoming = lesson.value?.my_reasons || []
    if (!dirty.value || picked.value == null) {
      picked.value = mine.value
      savedReasons.value = [...incoming]
      reasons.value = [...incoming]
    } else {
      savedReasons.value = [...incoming]
    }
    if (lesson.value?.status === 'collecting' && !msg.value && mine.value !== null && !dirty.value) {
      msg.value = needsReason.value && reasons.value.length
        ? `已记录 ${mine.value} 分 · ${reasonText(reasons.value)}，可随时修改`
        : '已记录，可改选'
    }
  } catch {
    empty.value = true
    lesson.value = null
  }
}

async function loadAtt() {
  try {
    att.value = await http.get('/student/attendance/current')
  } catch {
    att.value = null
  }
}

async function loadQuiz() {
  try {
    const q = await http.get('/student/quiz/current')
    quiz.value = q.quiz_id ? q : null
  } catch {
    quiz.value = null
  }
}

async function doSign() {
  if (!att.value || !signCode.value.trim()) return
  signing.value = true
  try {
    const res = await http.post('/student/attendance/sign', {
      slot_id: att.value.slot_id,
      code: signCode.value.trim(),
    })
    att.value = { ...att.value, my_status: res.my_status }
    showSuccessToast(res.my_status === 'present' ? '签到成功' : '已补签（迟到）')
    signCode.value = ''
  } catch (e) {
    showFailToast(e.message)
    loadAtt()
  } finally {
    signing.value = false
  }
}

function sameReasons(a, b) {
  if (a.length !== b.length) return false
  const left = [...a].sort()
  const right = [...b].sort()
  return left.every((code, i) => code === right[i])
}

function reasonText(codes) {
  return codes
    .map((code) => REASON_TAGS.find((tag) => tag.code === code)?.label)
    .filter(Boolean)
    .join('、')
}

function toggleReason(code) {
  reasons.value = reasons.value.includes(code)
    ? reasons.value.filter((item) => item !== code)
    : [...reasons.value, code]
}

async function pick(score) {
  picked.value = score
  if (score > LOW_SCORE_MAX) {
    reasons.value = []
    await submit(score, [])
  }
}

async function confirmLow() {
  if (!reasons.value.length) {
    showFailToast('请至少选一项原因')
    return
  }
  await submit(picked.value, reasons.value)
}

async function submit(score, tags) {
  submitting.value = true
  try {
    await http.post('/student/live-lesson/feedback', { score, reasons: tags })
    mine.value = score
    savedReasons.value = [...tags]
    reasons.value = [...tags]
    picked.value = score
    msg.value = tags.length
      ? `已记录 ${score} 分 · ${reasonText(tags)}，可随时修改`
      : '已记录本节课学情，可随时改选'
  } catch (e) {
    showFailToast(e.message)
    if (e.status === 404 || e.code === 17002) load()
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  load()
  loadAtt()
  loadQuiz()
  timer = setInterval(() => { nowTs.value = Date.now() }, 1000)
  poll = setInterval(() => { load(); loadAtt(); loadQuiz() }, 30000)
  // 有进行中的签到时加快轮询，保证倒计时与截止状态及时
  pollFast = setInterval(() => {
    if (att.value && !att.value.my_status) loadAtt()
  }, 5000)
})
onUnmounted(() => {
  clearInterval(timer)
  clearInterval(poll)
  clearInterval(pollFast)
})
</script>

<style scoped>
.page { padding: 12px 16px 20px; display: grid; gap: 14px; }
.banner {
  position: relative;
  overflow: hidden;
  background:
    radial-gradient(240px 120px at 100% 0%, rgba(255, 255, 255, 0.16), transparent 60%),
    linear-gradient(150deg, #1a5f7a, #14485c);
  color: #eaf4f8;
  padding: 18px;
  border: 0;
  border-radius: 12px;
  box-shadow: 0 10px 24px rgba(20, 72, 92, 0.24);
}
.banner.collecting {
  background:
    radial-gradient(240px 120px at 100% 0%, rgba(255, 255, 255, 0.2), transparent 60%),
    linear-gradient(150deg, #2f7d52, #22603e);
}
.row { display: flex; justify-content: space-between; gap: 8px; }
h2 { margin: 10px 0 4px; font-size: 20px; }
.banner span { color: rgba(234, 244, 248, 0.8); }
.banner .count { margin: 12px 0 0; font-size: 13px; color: rgba(234, 244, 248, 0.9); }
.banner .count b { font-size: 16px; }
.tip { color: var(--mute); line-height: 1.6; }
.tip.closed { color: var(--muted); }
.tip.ok { color: var(--ok); }
.sign-card { padding: 14px 16px; display: grid; gap: 10px; }
.sign-card header { display: flex; justify-content: space-between; align-items: center; }
.sign-card header small { color: var(--warn); font-weight: 600; }
.sign-card h3 { margin: 0; font-size: 16px; }
.sign-card.done { border-color: var(--ok); }
.sign-row { display: flex; gap: 10px; }
.sign-row input {
  flex: 1;
  min-width: 0;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--card);
  padding: 8px 12px;
  font-size: 18px;
  letter-spacing: 0.4em;
  text-align: center;
  color: var(--ink);
}
.sign-row input:focus {
  outline: none;
  border-color: var(--primary);
  box-shadow: 0 0 0 3px rgba(26, 95, 122, 0.14);
}
.faces { display: grid; grid-template-columns: repeat(2, 1fr); gap: 10px; }
.faces > button {
  border: 1px solid var(--line);
  background: var(--card);
  border-radius: 12px;
  padding: 16px 10px 12px;
  display: grid;
  gap: 2px;
  cursor: pointer;
  min-height: 112px;
  transition: transform 140ms var(--ease-out), box-shadow 140ms var(--ease-out), border-color 140ms var(--ease-out), background 140ms var(--ease-out);
}
.faces > button:active { transform: scale(0.96); }
.faces > button.on {
  border-color: var(--primary);
  background: var(--primary-soft);
  box-shadow: inset 0 0 0 1px var(--primary), 0 6px 16px rgba(26, 95, 122, 0.18);
}
.sign-row :deep(.van-button),
.reason-card :deep(.van-button) {
  min-width: 88px;
  background: var(--primary);
  border-color: var(--primary);
  color: #fff;
}
strong { font-size: 28px; }
em, small, b { font-style: normal; font-weight: 400; }
small { letter-spacing: 0.06em; }
b { font-size: 11px; color: var(--mute); }
.ok { color: var(--ok); }
.reason-card { padding: 14px 16px; display: grid; gap: 12px; }
.tags { display: flex; flex-wrap: wrap; gap: 8px; }
.tags button {
  min-height: 0;
  padding: 8px 12px;
  border-radius: 999px;
  font-size: 13px;
  color: var(--ink);
  border: 1px solid var(--line);
  background: var(--card);
  cursor: pointer;
}
.tags button.on {
  color: var(--primary);
  border-color: var(--primary);
  background: var(--primary-soft);
}
.lock { display: grid; place-items: center; padding: 26px 0 10px; }
.lock-box {
  display: grid;
  justify-items: center;
  gap: 6px;
  padding: 26px 30px;
  border: 1px dashed var(--line);
  border-radius: 14px;
  background: var(--panel);
  color: var(--muted);
}
.lock-box i { font-size: 30px; font-style: normal; opacity: 0.7; }
.lock-box p { margin: 0; font-weight: 600; color: var(--ink); }
.lock-box small { font-size: 12px; }
</style>
