<template>
  <div class="profile">
    <PageHead :kicker="kicker" title="个人中心" note="资料由管理员维护，这里只能查看、绑定邮箱 / 第三方和修改自己的密码。" />

    <div class="layout">
      <section class="paper block identity">
        <div class="block-head">
          <h2>本人资料</h2>
          <span class="role-tag">{{ roleLabel }}</span>
        </div>
        <div class="id-card">
          <div class="avatar">{{ initial }}</div>
          <div class="id-main">
            <strong>{{ profile.name || '—' }}</strong>
            <span>{{ profile.login_name }}</span>
          </div>
        </div>
        <dl>
          <div v-for="row in fields" :key="row.label">
            <dt>{{ row.label }}</dt>
            <dd>{{ displayValue(row.value) }}</dd>
          </div>
        </dl>
      </section>

      <div class="actions">
      <section class="paper block">
        <div class="block-head">
          <h2>邮箱登录</h2>
        </div>
        <p class="note">绑定或换绑成功后，同一条验证码在倒计时内可直接用来登录，不用再获取一次。</p>
        <p v-if="profile.email" class="bound">已绑定 {{ profile.email }}</p>
        <form class="stack" @submit.prevent="onBindEmail">
          <label>
            邮箱
            <input v-model="email" type="email" autocomplete="email" placeholder="name@school.edu" />
          </label>
          <label>
            验证码
            <span class="split">
              <input v-model="emailCode" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="请输入验证码" />
              <CodeSendBtn :disabled="!email.trim()" :cooldown-key="emailWaitKey" :send="onSendEmail" />
            </span>
          </label>
          <p v-if="emailMock" class="note">演示验证码 {{ emailMock }}</p>
          <div class="row">
            <button class="btn" type="submit">{{ profile.email ? '换绑' : '绑定' }}</button>
            <button v-if="profile.email" type="button" class="btn-ghost" @click="onUnbindEmail">解绑</button>
          </div>
        </form>
      </section>

      <section class="paper block">
        <div class="block-head">
          <h2>第三方账号</h2>
        </div>
        <p class="note">点绑定会跳转到微信/QQ 授权页。配置了开放平台即官方扫码；演示环境填写你自己的微信号/QQ 号确认。</p>
        <div class="binds">
          <article v-for="item in providers" :key="item.id">
            <div class="bind-info">
              <i class="bind-icon" :class="item.id">{{ item.label.slice(0, 1) }}</i>
              <div>
                <strong>{{ item.label }}</strong>
                <small>{{ profile.bindings?.[item.id] ? '已绑定' : '未绑定' }}</small>
              </div>
            </div>
            <button v-if="profile.bindings?.[item.id]" type="button" class="btn-ghost" @click="unbind(item.id)">
              解绑
            </button>
            <button v-else type="button" class="btn" @click="bind(item.id)">绑定</button>
          </article>
        </div>
      </section>

      <section class="paper block">
        <div class="block-head">
          <h2>修改密码</h2>
        </div>
        <form class="stack" @submit.prevent="onPassword">
          <label>
            旧密码
            <input v-model="oldPassword" type="password" autocomplete="current-password" />
          </label>
          <label>
            新密码（至少 8 位）
            <input v-model="newPassword" type="password" autocomplete="new-password" />
          </label>
          <button class="btn" type="submit">保存新密码</button>
        </form>
      </section>
      </div>
    </div>

    <p v-if="msg" class="ok">{{ msg }}</p>
    <p v-if="error" class="err">{{ error }}</p>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useAuth } from '../../stores/auth'
import PageHead from '../../components/PageHead.vue'
import CodeSendBtn from '../../components/CodeSendBtn.vue'

const auth = useAuth()
const profile = ref({ bindings: { wechat: false, qq: false } })
const oldPassword = ref('')
const newPassword = ref('')
const email = ref('')
const emailCode = ref('')
const emailMock = ref('')
const msg = ref('')
const error = ref('')
const emailWaitKey = computed(() => {
  const addr = email.value.trim().toLowerCase()
  return addr ? `email:${addr}` : ''
})

const kicker = computed(() => {
  if (auth.role === 'teacher') return '教师端 · 账号'
  if (auth.role === 'admin') return '管理员 · 账号'
  return '学生端 · 我的'
})

const roleLabel = computed(() => {
  if (auth.role === 'teacher') return '教师'
  if (auth.role === 'admin') return '管理员'
  return '学生'
})

const initial = computed(() => (profile.value.name || '用').slice(0, 1))

const fields = computed(() => {
  const p = profile.value
  const common = [
    { label: '编号', value: p.id },
    { label: auth.role === 'student' ? '学号' : '工号', value: auth.role === 'student' ? p.login_name : (p.staff_no || p.login_name) },
    { label: '姓名', value: p.name },
    { label: '年龄', value: p.age },
    { label: '性别', value: p.gender },
  ]
  if (auth.role === 'student') {
    common.push(
      { label: '年级', value: p.grade },
      { label: '班级', value: p.class_name },
      { label: '专业', value: p.major },
    )
  }
  common.push({ label: '联系方式', value: p.phone })
  common.push({ label: '邮箱', value: p.email })
  return common
})

const providers = [
  { id: 'wechat', label: '微信' },
  { id: 'qq', label: 'QQ' },
]

function displayValue(value) {
  return value === null || value === undefined || value === '' ? '—' : value
}

async function load() {
  profile.value = await auth.fetchProfile()
  if (profile.value.email) email.value = profile.value.email
}

async function onSendEmail() {
  error.value = ''
  msg.value = ''
  try {
    const data = await auth.sendEmailCode(email.value, 'bind')
    emailMock.value = data.mock_code || ''
    msg.value = emailMock.value ? `验证码已生成：${emailMock.value}` : '验证码已发送到邮箱'
  } catch (e) {
    error.value = e.message
    throw e
  }
}

async function onBindEmail() {
  error.value = ''
  msg.value = ''
  try {
    await auth.bindEmail(email.value, emailCode.value)
    emailCode.value = ''
    emailMock.value = ''
    msg.value = '邮箱已绑定，退出后可用刚刚那条验证码直接登录'
    await load()
  } catch (e) {
    error.value = e.message
  }
}

async function onUnbindEmail() {
  if (!window.confirm('确定解绑邮箱？解绑后不能用邮箱验证码登录。')) return
  error.value = ''
  msg.value = ''
  try {
    await auth.unbindEmail()
    email.value = ''
    emailCode.value = ''
    emailMock.value = ''
    msg.value = '已解绑邮箱'
    await load()
  } catch (e) {
    error.value = e.message
  }
}

function bind(provider) {
  auth.startOAuth(provider, { mode: 'bind', access_token: auth.token })
}

async function unbind(provider) {
  const label = provider === 'wechat' ? '微信' : 'QQ'
  if (!window.confirm(`确定解绑${label}？解绑后该方式不能直接登录。`)) return
  error.value = ''
  msg.value = ''
  try {
    await auth.unbindOAuth(provider)
    msg.value = `已解绑${label}`
    await load()
  } catch (e) {
    error.value = e.message
  }
}

async function onPassword() {
  error.value = ''
  msg.value = ''
  try {
    await auth.changePassword(oldPassword.value, newPassword.value)
    oldPassword.value = ''
    newPassword.value = ''
    msg.value = '密码已更新，请用新密码重新登录'
  } catch (e) {
    error.value = e.message
  }
}

onMounted(load)
</script>

<style scoped>
.layout { display: grid; gap: 16px; }
.actions {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
  align-items: stretch;
}
.actions .block { display: flex; flex-direction: column; }
.actions .stack { flex: 1; align-content: start; }
.block {
  padding: 22px 24px;
  position: relative;
  overflow: hidden;
  animation: rise 0.4s var(--ease-out) both;
}
.block:nth-child(2) { animation-delay: 0.06s; }
.block:nth-child(3) { animation-delay: 0.12s; }
@keyframes rise {
  from { opacity: 0; transform: translateY(10px); }
}
.block::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 3px;
  background: linear-gradient(180deg, var(--primary), transparent);
  opacity: 0.5;
}
.block-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
}
h2 { margin: 0; font-size: 16px; letter-spacing: 0.02em; }
.role-tag {
  font-size: 12px;
  color: var(--primary);
  background: var(--primary-soft);
  border-radius: 999px;
  padding: 3px 10px;
}
.id-card {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 14px 16px;
  margin-bottom: 18px;
  border-radius: 12px;
  background:
    radial-gradient(200px 80px at 100% 0%, rgba(255, 255, 255, 0.14), transparent 60%),
    linear-gradient(150deg, #1a5f7a, #14485c);
  color: #eaf4f8;
}
.avatar {
  width: 48px;
  height: 48px;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.16);
  display: grid;
  place-items: center;
  font-size: 20px;
  font-weight: 600;
}
.id-main { display: grid; gap: 2px; }
.id-main strong { font-size: 18px; }
.id-main span { font-size: 13px; opacity: 0.75; }
.note { margin: 0 0 14px; color: var(--mute); font-size: 13px; line-height: 1.6; }
dl {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin: 0;
}
dl > div {
  flex: 1 1 180px;
  display: grid;
  gap: 4px;
  align-content: start;
  min-height: 64px;
  padding: 12px 14px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--card-2);
}
dt { color: var(--mute); font-size: 12px; }
dd { margin: 0; font-weight: 600; }
.binds { display: grid; gap: 12px; }
.binds article {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  padding: 14px 16px;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: var(--card-2);
  transition: border-color 160ms var(--ease-out), box-shadow 160ms var(--ease-out);
}
@media (hover: hover) and (pointer: fine) {
  .binds article:hover { border-color: var(--primary); box-shadow: var(--shadow-md); }
}
.bind-info { display: flex; align-items: center; gap: 12px; }
.bind-icon {
  width: 36px;
  height: 36px;
  border-radius: 10px;
  display: grid;
  place-items: center;
  font-style: normal;
  font-weight: 700;
  font-size: 14px;
  color: #fff;
}
.bind-icon.wechat { background: #07c160; }
.bind-icon.qq { background: #12b7f5; }
.binds small { display: block; color: var(--mute); margin-top: 2px; }
.bound { margin: 0 0 12px; font-weight: 600; }
.split {
  display: flex;
  align-items: stretch;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--card);
  overflow: hidden;
  transition: border-color 160ms var(--ease-out), box-shadow 160ms var(--ease-out);
}
.split:focus-within {
  border-color: var(--primary);
  box-shadow: 0 0 0 3px rgba(26, 95, 122, 0.14);
}
.split input {
  border: 0;
  box-shadow: none;
  border-radius: 0;
  background: transparent;
  min-width: 0;
  flex: 1;
}
.split input:focus { outline: none; box-shadow: none; }
.row { display: flex; gap: 8px; flex-wrap: wrap; }
.stack { display: grid; gap: 14px; }
label { display: grid; gap: 6px; color: var(--mute); font-size: 13px; }
input {
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 10px 12px;
  font: inherit;
  color: var(--ink);
  transition: border-color 160ms var(--ease-out), box-shadow 160ms var(--ease-out);
}
input:focus { outline: none; border-color: var(--primary); box-shadow: 0 0 0 3px rgba(26, 95, 122, 0.14); }
.btn, .btn-ghost {
  border-radius: 8px;
  padding: 9px 16px;
  cursor: pointer;
  width: fit-content;
  transition: transform 140ms var(--ease-out), box-shadow 140ms var(--ease-out), border-color 140ms var(--ease-out), color 140ms var(--ease-out);
}
.btn { border: 0; background: var(--primary); color: #fff; }
@media (hover: hover) and (pointer: fine) {
  .btn:hover { box-shadow: 0 6px 16px rgba(26, 95, 122, 0.28); transform: translateY(-1px); }
  .btn-ghost:hover { border-color: var(--primary); color: var(--primary); }
}
.btn:active, .btn-ghost:active { transform: scale(0.97); }
.btn-ghost { border: 1px solid var(--line); background: var(--card); }
.ok { color: var(--ok); }
.err { color: var(--danger); }
@media (max-width: 1100px) {
  .actions { grid-template-columns: 1fr 1fr; }
  .actions .block:last-child { grid-column: 1 / -1; }
}
@media (max-width: 720px) {
  .actions { grid-template-columns: 1fr; }
  .actions .block:last-child { grid-column: auto; }
  dl > div { flex-basis: calc(50% - 12px); }
}
@media (max-width: 520px) {
  dl > div { flex-basis: 100%; }
}
</style>
