<template>
  <div class="page">
    <EmptyState
      v-if="!lesson"
      kicker="提示"
      title="当前没有可互动的课"
      note="上课时在这里发弹幕；下课后本页变成讨论列表，用来回看和回复。"
      glyph="✉"
    />
    <template v-else>
      <!-- 上课：弹幕剧场。课后：讨论列表 -->
      <section v-if="inClass" class="stage" :class="{ off: !dmOn }">
        <DanmakuOverlay ref="dmLayer" :dense="true" :paused="!dmOn" />
        <header class="stage-head">
          <div>
            <b>{{ lesson.course_name }}</b>
            <small>{{ lesson.start_hm }} ~ {{ lesson.end_hm }}<template v-if="lesson.place"> · {{ lesson.place }}</template></small>
          </div>
          <button class="dm-switch" type="button" :class="{ on: dmOn }" @click="dmOn = !dmOn">
            {{ dmOn ? '弹幕 开' : '弹幕 关' }}
          </button>
        </header>
        <p v-if="!dmOn" class="stage-off-tip">弹幕已关闭。下课后可在本页回看发言</p>
      </section>

      <p v-if="!inClass" class="after-note">课后讨论。发言、提问和回复都留在这条列表里。</p>

      <div v-if="!inClass" class="chips">
        <button type="button" :class="{ on: onlyQuestion }" @click="onlyQuestion = !onlyQuestion">
          只看提问
        </button>
        <span class="chip-hint">发言间隔 2 秒，防刷屏</span>
      </div>

      <div v-if="!inClass" class="list">
        <article
          v-for="m in shown"
          :key="m.id"
          class="paper bubble"
          :class="{ mine: isMine(m), reply: m.parent_id, q: m.is_question, done: m.resolved }"
        >
          <header>
            <b>{{ m.sender_name }}</b>
            <small>{{ roleText(m.sender_role) }}</small>
            <span v-if="m.is_question" class="qtag" :class="{ done: m.resolved }">{{ m.resolved ? '已答' : '提问' }}</span>
            <span v-if="m.pinned" class="ptag">置顶</span>
            <time>{{ shortTime(m.created_at) }}</time>
          </header>
          <p v-if="m.parent_name" class="reply-to">回复 <b>@{{ m.parent_name }}</b></p>
          <p class="content">{{ m.content }}</p>
          <footer class="acts">
            <button type="button" class="act" :class="{ on: m.liked }" @click="toggleLike(m)">
              <i>{{ m.liked ? '♥' : '♡' }}</i>{{ m.like_count || '' }}
            </button>
            <button type="button" class="act" @click="startReply(m)">回复</button>
          </footer>
        </article>
        <p v-if="!shown.length" class="hint">还没有人发言。第一次提问可以勾选「提问」，老师会优先看到。</p>
      </div>

      <div v-if="replyTo" class="reply-bar paper">
        <span>回复 <b>@{{ replyTo.sender_name }}</b>：{{ replyTo.content?.slice(0, 24) }}</span>
        <button type="button" @click="replyTo = null">取消</button>
      </div>

      <footer class="paper inputbar">
        <van-field
          v-model="text"
          :placeholder="replyTo ? `回复 @${replyTo.sender_name}（1-500字）` : (inClass ? '发一条弹幕（1-500字）' : '参与课后讨论（1-500字）')"
          maxlength="500"
        />
        <div class="opts">
          <label><input v-model="asQuestion" type="checkbox" />提问</label>
          <label><input v-model="asAnonymous" type="checkbox" />匿名</label>
          <van-button type="primary" size="small" :loading="sending" @click="sendText">
            {{ replyTo ? '回复' : '发送' }}
          </van-button>
        </div>
      </footer>
    </template>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { showFailToast } from 'vant'
import http from '../../api/http'
import { useAuth } from '../../stores/auth'
import EmptyState from '../../components/EmptyState.vue'
import DanmakuOverlay from '../../components/DanmakuOverlay.vue'

const auth = useAuth()
const lesson = ref(null)
const items = ref([])
const text = ref('')
const replyTo = ref(null)
const dmOn = ref(true)
const onlyQuestion = ref(false)
const asQuestion = ref(false)
const asAnonymous = ref(false)
const sending = ref(false)
const dmLayer = ref()
let ws

const inClass = computed(() => lesson.value?.status === 'ongoing')

const shown = computed(() => {
  if (!onlyQuestion.value) return items.value
  return items.value.filter((m) => m.is_question)
})

function roleText(r) {
  if (r === 'teacher') return '教师'
  if (r === 'student') return '学生'
  return r
}
function isMine(m) {
  return m.sender_id === auth.user?.id
}
function shortTime(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}
function feedDanmaku(m) {
  if (!dmOn.value || m.type !== 'text' || m.parent_id) return
  dmLayer.value?.push(m.content, { question: !!m.is_question, teacher: m.sender_role === 'teacher' })
}
function scrollBottom() {
  nextTick(() => {
    window.scrollTo({ top: document.body.scrollHeight, behavior: 'smooth' })
  })
}
async function loadLesson() {
  try {
    lesson.value = await http.get('/student/live-lesson')
    items.value = (await http.get(`/lessons/${lesson.value.id}/messages`)).items || []
    connect()
    scrollBottom()
  } catch {
    lesson.value = null
  }
}
function connect() {
  const proto = location.protocol === 'https:' ? 'wss' : 'ws'
  ws = new WebSocket(`${proto}://${location.host}/api/v1/lesson-ws?token=${auth.token}&lesson_id=${lesson.value.id}`)
  ws.onmessage = (ev) => {
    const msg = JSON.parse(ev.data)
    if (msg.event === 'discuss.message') {
      items.value.push(msg.data)
      feedDanmaku(msg.data)
      scrollBottom()
    } else if (msg.event === 'discuss.like' || msg.event === 'discuss.update') {
      const i = items.value.findIndex((x) => x.id === msg.data.id)
      if (i >= 0) items.value[i] = msg.data
      else items.value.push(msg.data)
    }
  }
}
async function sendText() {
  if (!text.value.trim() || sending.value) return
  sending.value = true
  try {
    await http.post(`/lessons/${lesson.value.id}/messages`, {
      type: 'text',
      content: text.value,
      parent_id: replyTo.value?.id || undefined,
      is_question: asQuestion.value,
      anonymous: asAnonymous.value,
    })
    text.value = ''
    replyTo.value = null
  } catch (e) {
    showFailToast(e.message)
  } finally {
    sending.value = false
  }
}
function startReply(m) {
  replyTo.value = m
}
async function toggleLike(m) {
  try {
    const dto = await http.post(`/messages/${m.id}/like`)
    const i = items.value.findIndex((x) => x.id === m.id)
    if (i >= 0) items.value[i] = dto
  } catch (e) {
    showFailToast(e.message)
  }
}
onMounted(loadLesson)
onUnmounted(() => ws?.close())
</script>

<style scoped>
.page { padding: 8px 14px 140px; display: grid; gap: 10px; }
.stage {
  position: relative;
  min-height: 168px;
  border-radius: 14px;
  overflow: hidden;
  background:
    radial-gradient(320px 160px at 100% 0%, rgba(255, 255, 255, 0.1), transparent 60%),
    linear-gradient(160deg, #12333f, #0e2630 70%);
  box-shadow: 0 10px 26px rgba(10, 30, 40, 0.4);
}
.stage.off { min-height: 84px; }
.stage-head {
  position: relative;
  z-index: 6;
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  padding: 12px 14px;
  color: #eaf4f8;
}
.stage-head b { display: block; font-size: 16px; }
.stage-head small { color: rgba(234, 244, 248, 0.65); }
.dm-switch {
  border: 1px solid rgba(255, 255, 255, 0.3);
  background: rgba(255, 255, 255, 0.1);
  color: #eaf4f8;
  border-radius: 999px;
  padding: 4px 12px;
  font-size: 12px;
  cursor: pointer;
}
.dm-switch.on { background: var(--primary); border-color: var(--primary); }
.stage-off-tip {
  position: absolute;
  left: 14px;
  bottom: 12px;
  color: rgba(234, 244, 248, 0.5);
  font-size: 12px;
}
.chips { display: flex; align-items: center; gap: 10px; }
.chips button {
  border: 1px solid var(--line);
  background: var(--card);
  color: var(--mute);
  border-radius: 999px;
  padding: 4px 14px;
  font-size: 12px;
  cursor: pointer;
}
.chips button.on {
  border-color: var(--primary);
  color: var(--primary);
  background: var(--primary-soft);
}
.chip-hint { color: var(--mute); font-size: 11px; }
.after-note { margin: 0; color: var(--mute); font-size: 13px; }
.list { display: grid; gap: 10px; }
.bubble {
  padding: 12px 14px;
  border-radius: 12px;
  animation: pop 0.22s var(--ease-out) both;
}
.bubble.q { border-left: 3px solid #e25563; }
.bubble.done { border-left-color: var(--ok); }
@keyframes pop {
  from { opacity: 0; transform: translateY(6px) scale(0.98); }
}
.bubble.mine { background: var(--primary-soft); }
.bubble.reply { margin-left: 20px; position: relative; }
.bubble.reply::before {
  content: '';
  position: absolute;
  left: -14px;
  top: 18px;
  width: 10px;
  height: 1px;
  background: var(--line);
}
header { display: flex; gap: 8px; align-items: baseline; font-size: 12px; color: var(--primary); flex-wrap: wrap; }
header time { margin-left: auto; color: var(--mute); font-size: 11px; }
.qtag {
  font-size: 11px;
  padding: 1px 8px;
  border-radius: 999px;
  background: rgba(226, 85, 99, 0.12);
  color: #e25563;
}
.qtag.done { background: rgba(43, 138, 62, 0.12); color: var(--ok); }
.ptag {
  font-size: 11px;
  padding: 1px 8px;
  border-radius: 999px;
  background: rgba(255, 213, 145, 0.2);
  color: #b3541e;
}
.reply-to { margin: 6px 0 0; font-size: 12px; color: var(--mute); }
.reply-to b { color: var(--primary); }
.content { margin: 6px 0 0; line-height: 1.6; }
.acts { display: flex; gap: 14px; margin-top: 8px; }
.act {
  border: 0;
  background: transparent;
  color: var(--mute);
  font-size: 12px;
  padding: 2px 4px;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.act:active { transform: scale(0.94); }
.act.on { color: #e25563; }
.act i { font-style: normal; }
.reply-bar {
  position: sticky;
  bottom: 128px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  font-size: 12px;
  color: var(--mute);
  border-left: 3px solid var(--primary);
}
.reply-bar button { border: 0; background: none; color: var(--primary); cursor: pointer; }
.inputbar {
  position: sticky;
  bottom: 64px;
  padding: 8px 10px 10px;
  border-radius: 12px;
  box-shadow: var(--shadow-md);
}
.opts { display: flex; align-items: center; gap: 14px; margin-top: 6px; }
.opts label { font-size: 12px; color: var(--mute); display: flex; align-items: center; gap: 4px; }
.opts .van-button { margin-left: auto; }
.hint { color: var(--mute); text-align: center; }
</style>
