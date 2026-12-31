<template>
  <div>
    <PageHead kicker="教师端 · 讨论" title="课后讨论" note="课上的短弹幕在「实时学情」主页飘过。这里用来课后回看、回复和标记提问。">
      <button class="btn-ghost" type="button" @click="loadAll">刷新</button>
    </PageHead>

    <EmptyState
      v-if="!lesson"
      title="当前没有进行中的课堂"
      note="下课后这里会打开最近一堂课表课堂，用来回看和回复。"
      glyph="✉"
    />

    <template v-else>
      <section class="paper screen-wrap">
        <header class="screen-head discuss-head">
          <div>
            <b>{{ lesson.course_name }}</b>
            <small>{{ lesson.start_hm }} ~ {{ lesson.end_hm }}<template v-if="lesson.place"> · {{ lesson.place }}</template></small>
          </div>
          <span v-if="lesson.status === 'ongoing'" class="tag-live">课上进行中 · 弹幕在实时学情</span>
          <span v-else class="tag-ok">可课后讨论</span>
        </header>

        <div class="panes">
          <!-- 消息列表 -->
          <section class="pane">
            <header class="pane-head">
              <h3>全部消息</h3>
              <el-radio-group v-model="tab" size="small">
                <el-radio-button label="all">全部</el-radio-button>
                <el-radio-button label="q">提问 ({{ questions.length }})</el-radio-button>
              </el-radio-group>
            </header>
            <el-scrollbar max-height="420px" class="board">
              <article
                v-for="m in shown"
                :key="m.id"
                class="bubble"
                :class="[m.sender_role, { q: m.is_question, done: m.resolved, pin: m.pinned }]"
              >
                <header>
                  <b>{{ m.sender_name }}</b>
                  <small>{{ m.sender_role === 'teacher' ? '教师' : '学生' }}</small>
                  <span v-if="m.is_question" class="qtag" :class="{ done: m.resolved }">{{ m.resolved ? '已答' : '待答' }}</span>
                  <span v-if="m.pinned" class="ptag">置顶</span>
                  <time>{{ shortTime(m.created_at) }}</time>
                </header>
                <p v-if="m.parent_name" class="reply-to">回复 <b>@{{ m.parent_name }}</b></p>
                <p class="content">{{ m.content }}</p>
                <footer class="acts">
                  <button type="button" class="act" :class="{ on: m.liked }" @click="toggleLike(m)">
                    <i>{{ m.liked ? '♥' : '♡' }}</i>{{ m.like_count || '' }}
                  </button>
                  <button v-if="m.is_question" type="button" class="act" @click="flag(m, 'resolve')">
                    {{ m.resolved ? '取消已答' : '标记已答' }}
                  </button>
                  <button type="button" class="act" @click="flag(m, 'pin')">{{ m.pinned ? '取消置顶' : '置顶' }}</button>
                  <button type="button" class="act" @click="startReply(m)">回复</button>
                </footer>
              </article>
              <p v-if="!shown.length" class="hint">还没有发言。学生可以在手机端发弹幕或提问。</p>
            </el-scrollbar>
          </section>

          <!-- 提问榜 -->
          <section class="pane">
            <header class="pane-head">
              <h3>提问热度榜</h3>
              <small>按 ♥ 排序，处理完点「已答」</small>
            </header>
            <el-scrollbar max-height="420px" class="board">
              <article v-for="m in questions" :key="m.id" class="qrow" :class="{ done: m.resolved }">
                <div class="qrow-main">
                  <p>{{ m.content }}</p>
                  <small>{{ m.sender_name }} · {{ shortTime(m.created_at) }} · ♥ {{ m.like_count }}</small>
                </div>
                <div class="qrow-ops">
                  <el-button size="small" :type="m.resolved ? 'success' : 'primary'" plain @click="flag(m, 'resolve')">
                    {{ m.resolved ? '已答' : '标记已答' }}
                  </el-button>
                </div>
              </article>
              <p v-if="!questions.length" class="hint">暂无提问。鼓励学生勾选「提问」发言。</p>
            </el-scrollbar>
          </section>
        </div>

        <div v-if="replyTo" class="reply-bar">
          <span>回复 <b>@{{ replyTo.sender_name }}</b>：{{ replyTo.content?.slice(0, 32) }}</span>
          <button type="button" @click="replyTo = null">取消</button>
        </div>

        <footer class="composer">
          <el-input
            v-model="text"
            type="textarea"
            :rows="2"
            maxlength="500"
            show-word-limit
            :placeholder="replyTo ? `回复 @${replyTo.sender_name}（1–500 字）` : '对本堂学生发言（1–500 字，会以金色弹幕飘出）'"
            @keydown.enter.ctrl.prevent="send"
          />
          <div class="row">
            <small>Ctrl+Enter 发送</small>
            <el-button type="primary" :loading="sending" @click="send">{{ replyTo ? '回复' : '发送' }}</el-button>
          </div>
        </footer>
      </section>
    </template>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import http from '../../api/http'
import PageHead from '../../components/PageHead.vue'
import EmptyState from '../../components/EmptyState.vue'
import { useAuth } from '../../stores/auth'

const auth = useAuth()
const lesson = ref(null)
const items = ref([])
const text = ref('')
const replyTo = ref(null)
const tab = ref('all')
const sending = ref(false)
let ws

const shown = computed(() => tab.value === 'all' ? items.value : items.value.filter((m) => m.is_question))
const questions = computed(() =>
  items.value.filter((m) => m.is_question).slice().sort((a, b) => b.like_count - a.like_count))

function shortTime(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}
function upsert(m) {
  const i = items.value.findIndex((x) => x.id === m.id)
  if (i >= 0) items.value[i] = m
  else items.value.push(m)
}
async function loadAll() {
  try {
    lesson.value = await http.get('/teacher/live-lesson')
  } catch {
    try {
      const items = (await http.get('/teacher/lesson-reports')).items || []
      const row = items[0]
      lesson.value = row ? {
        id: row.lesson_id,
        course_name: row.course_name,
        start_hm: String(row.session_start || '').slice(11, 16),
        end_hm: String(row.window_end || '').slice(11, 16),
        place: row.class_name,
        status: 'closed',
      } : null
    } catch {
      lesson.value = null
    }
    if (!lesson.value) {
      ws?.close()
      return
    }
  }
  items.value = (await http.get(`/lessons/${lesson.value.id}/messages`)).items || []
  connect()
}
function connect() {
  ws?.close()
  const proto = location.protocol === 'https:' ? 'wss' : 'ws'
  ws = new WebSocket(`${proto}://${location.host}/api/v1/lesson-ws?token=${auth.token}&lesson_id=${lesson.value.id}`)
  ws.onmessage = (ev) => {
    const msg = JSON.parse(ev.data)
    if (msg.event === 'discuss.message') {
      upsert(msg.data)
    } else if (msg.event === 'discuss.like' || msg.event === 'discuss.update') {
      upsert(msg.data)
    }
  }
}
async function send() {
  if (!text.value.trim() || sending.value) return
  sending.value = true
  try {
    await http.post(`/lessons/${lesson.value.id}/messages`, {
      type: 'text',
      content: text.value,
      parent_id: replyTo.value?.id || undefined,
    })
    text.value = ''
    replyTo.value = null
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    sending.value = false
  }
}
function startReply(m) {
  replyTo.value = m
}
async function toggleLike(m) {
  try {
    upsert(await http.post(`/messages/${m.id}/like`))
  } catch (e) {
    ElMessage.error(e.message)
  }
}
async function flag(m, action) {
  try {
    upsert(await http.post(`/messages/${m.id}/flag`, { action }))
  } catch (e) {
    ElMessage.error(e.message)
  }
}
onMounted(loadAll)
onUnmounted(() => ws?.close())
</script>

<style scoped>
.screen-wrap { display: grid; gap: 14px; padding: 16px 18px; }
.screen {
  position: relative;
  min-height: 230px;
  border-radius: 14px;
  overflow: hidden;
  background:
    radial-gradient(520px 240px at 100% 0%, rgba(255, 255, 255, 0.08), transparent 60%),
    linear-gradient(160deg, #102f3b, #0b1f28 75%);
  box-shadow: 0 14px 32px rgba(8, 26, 34, 0.45);
}
.screen-head {
  position: relative;
  z-index: 6;
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  padding: 14px 18px;
  color: #eaf4f8;
}
.screen-head b { display: block; font-size: 18px; }
.screen-head small { color: rgba(234, 244, 248, 0.6); }
.screen-off {
  position: absolute;
  left: 18px;
  bottom: 14px;
  color: rgba(234, 244, 248, 0.5);
  font-size: 12px;
}
.panes { display: grid; grid-template-columns: 1.25fr 1fr; gap: 14px; }
@media (max-width: 980px) { .panes { grid-template-columns: 1fr; } }
.pane { display: grid; grid-template-rows: auto 1fr; min-width: 0; border: 1px solid var(--line); border-radius: 12px; overflow: hidden; background: var(--card-2); }
.pane-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--line);
  background: var(--card);
}
.pane-head h3 { margin: 0; font-size: 15px; }
.pane-head small { color: var(--mute); font-size: 12px; }
.board { padding: 12px; }
.bubble {
  padding: 10px 12px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--card);
  margin-bottom: 8px;
  animation: pop 0.22s var(--ease-out) both;
}
.bubble.q { border-left: 3px solid #e25563; }
.bubble.done { border-left-color: var(--ok); }
.bubble.pin { border-color: #d9a968; box-shadow: 0 0 0 1px #d9a96855; }
@keyframes pop { from { opacity: 0; transform: translateY(6px); } }
.bubble.teacher { background: var(--primary-soft); }
.bubble header { display: flex; gap: 8px; align-items: baseline; font-size: 12px; color: var(--mute); flex-wrap: wrap; }
.bubble header time { margin-left: auto; font-size: 11px; }
.qtag { font-size: 11px; padding: 1px 8px; border-radius: 999px; background: rgba(226, 85, 99, 0.12); color: #e25563; }
.qtag.done { background: rgba(43, 138, 62, 0.12); color: var(--ok); }
.ptag { font-size: 11px; padding: 1px 8px; border-radius: 999px; background: rgba(255, 213, 145, 0.2); color: #b3541e; }
.reply-to { margin: 6px 0 0; font-size: 12px; color: var(--mute); }
.reply-to b { color: var(--primary); }
.content { margin: 6px 0 0; line-height: 1.6; }
.acts { display: flex; gap: 12px; margin-top: 8px; flex-wrap: wrap; }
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
.act:hover { color: var(--primary); }
.act.on { color: #e25563; }
.act i { font-style: normal; }
.qrow {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid var(--line);
  border-left: 3px solid #e25563;
  border-radius: 10px;
  background: var(--card);
  margin-bottom: 8px;
}
.qrow.done { border-left-color: var(--ok); opacity: 0.75; }
.qrow-main { flex: 1; min-width: 0; }
.qrow-main p { margin: 0; font-size: 13px; line-height: 1.5; }
.qrow-main small { color: var(--mute); font-size: 11px; }
.reply-bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
  padding: 8px 16px;
  font-size: 12px;
  color: var(--mute);
  border-radius: 8px;
  background: var(--primary-soft);
}
.reply-bar button { border: 0; background: none; color: var(--primary); cursor: pointer; }
.composer footer, .composer { background: var(--card); }
.composer .row { display: flex; justify-content: space-between; align-items: center; margin-top: 8px; }
.composer small { color: var(--mute); }
.hint { color: var(--mute); text-align: center; padding: 16px 0; }
</style>
