<template>
  <div class="gate">
    <div class="stage">
      <aside class="hero">
        <div class="hero-brand">
          <BrandMark />
          <span>课堂学情监控</span>
        </div>
        <h2>看见每一堂课的<br /><em>理解曲线</em></h2>
        <p class="hero-lead">学生一键提交，教师实时掌握；异常学情自动预警，课堂报告一键导出。</p>
        <ul class="hero-points">
          <li><i>01</i><div><b>实时学情</b><span>分段统计 · 30 秒自动刷新</span></div></li>
          <li><i>02</i><div><b>课堂互动</b><span>文字图片讨论 · 成员内可见</span></div></li>
          <li><i>03</i><div><b>学情预警</b><span>规则触发 · 只给该看的人看</span></div></li>
        </ul>
        <p class="hero-foot">校园中后台 · 数据不出校</p>
      </aside>

      <section class="deck">
        <div class="sheet base">
          <div class="brand">
            <BrandMark />
            <div>
              <h1>课堂学情监控</h1>
              <p class="lead">先选身份。身份必须与账号角色一致。</p>
            </div>
          </div>
          <button v-if="auth.token" class="btn-ghost tiny" type="button" @click="auth.logout()">退出当前账号</button>
          <p class="label">身份</p>
          <div class="roles" role="radiogroup" aria-label="登录身份">
            <button
              v-for="item in roleList"
              :key="item.id"
              type="button"
              role="radio"
              :aria-checked="role === item.id"
              @click="pickRole(item.id)"
            >
              <b>{{ item.label }}</b>
              <small>{{ item.hint }}</small>
            </button>
          </div>
        </div>

        <transition name="cover">
          <div v-if="step !== 'role'" class="sheet cover methods" key="methods">
            <button type="button" class="back" @click="back">返回身份</button>
            <p class="kicker">{{ current.label }}</p>
            <h2>选择登录方式</h2>
            <div class="ways">
              <button v-for="item in tabs" :key="item.id" type="button" @click="pickMethod(item.id)">
                <b>{{ item.label }}</b>
                <span>{{ methodHint(item.id) }}</span>
              </button>
            </div>
          </div>
        </transition>

        <transition name="cover">
          <div v-if="step === 'form'" class="sheet cover form" key="form">
            <button type="button" class="back" @click="back">返回方式</button>
            <p class="kicker">{{ current.label }} · {{ methodLabel }}</p>
            <h2>填写账号</h2>
        <form v-if="tab === 'ustc'" class="stack" @submit.prevent="onUSTCLogin">
          <div class="field">
            <label>学号</label>
            <input v-model="ustcName" autocomplete="username" placeholder="请输入学号" />
          </div>
          <div class="field">
            <label>密码</label>
            <input v-model="ustcPass" type="password" autocomplete="current-password" placeholder="请输入密码" />
          </div>
          <p class="hint">
            使用中国科大统一身份认证（与「课表导入」同一套账密）登录。首次登录自动开通账号并导入课表；
            本地密码、微信/QQ、邮箱等绑定方式不受影响，可在个人中心继续绑定。
          </p>
          <button class="btn" type="submit" :disabled="loading || !role">登录</button>
        </form>

        <form v-else-if="tab === 'password'" class="stack" @submit.prevent="onPassword">
          <div class="field">
            <label>{{ current.idLabel }}</label>
            <input v-model="loginName" autocomplete="username" :placeholder="role === 'student' ? '请输入学号' : '请输入工号'" />
          </div>
          <div class="field">
            <label>密码</label>
            <input v-model="password" type="password" autocomplete="current-password" placeholder="请输入密码" />
          </div>
          <button class="btn" type="submit" :disabled="loading || !role">登录</button>
        </form>

        <form v-else-if="tab === 'sms'" :key="'sms-form'" class="stack" @submit.prevent="onSMSLogin">
          <div class="field">
            <label>手机号</label>
            <input v-model="phone" inputmode="numeric" placeholder="请输入手机号" />
          </div>
          <div class="field">
            <label>验证码</label>
            <div class="split">
              <input v-model="code" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="请输入验证码" />
              <CodeSendBtn :disabled="!role || !phone.trim()" :cooldown-key="smsWaitKey" :send="onSMS" />
            </div>
          </div>
          <p v-if="mockCode" class="hint">演示验证码 {{ mockCode }}</p>
          <button class="btn" type="submit" :disabled="loading || !role">验证并登录</button>
        </form>

        <form v-else-if="tab === 'email'" :key="'email-form'" class="stack" @submit.prevent="onEmailLogin">
          <div class="field">
            <label>邮箱</label>
            <input v-model="email" type="email" autocomplete="email" placeholder="请输入邮箱" />
          </div>
          <div class="field">
            <label>验证码</label>
            <div class="split">
              <input v-model="emailCode" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="请输入验证码" />
              <CodeSendBtn :disabled="!role || !email.trim()" :cooldown-key="emailWaitKey" :send="onEmailSend" />
            </div>
          </div>
          <p v-if="emailMock" class="hint">演示验证码 {{ emailMock }}</p>
          <p class="hint">绑定或换绑时收到的验证码，在倒计时内可直接用来登录，不必再点获取。</p>
          <button class="btn" type="submit" :disabled="loading || !role">验证并登录</button>
        </form>

        <div v-else class="stack">
          <div class="field">
            <label>{{ current.idLabel }}</label>
            <input v-model="loginName" autocomplete="username" :placeholder="role === 'student' ? '请输入学号' : '请输入工号'" />
          </div>
          <button v-if="current.oauth.includes('wechat')" class="btn-ghost" type="button" :disabled="!role || loading" @click="onOAuth('wechat')">
            微信扫码登录
          </button>
          <button v-if="current.oauth.includes('qq')" class="btn-ghost" type="button" :disabled="!role || loading" @click="onOAuth('qq')">
            QQ 扫码登录
          </button>
          <p v-if="!current.oauth.length" class="hint">管理员请使用密码或短信。也可登录后在个人中心绑定微信/QQ。</p>
          <p v-else class="hint">将跳转到微信/QQ 授权页扫码。未绑定的号可在授权后输入密码绑定，或先密码登录再到个人中心完成绑定。</p>
        </div>

        <p v-if="error" class="err">{{ error }}</p>
          </div>
        </transition>
      </section>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuth } from '../stores/auth'
import BrandMark from '../components/BrandMark.vue'
import CodeSendBtn from '../components/CodeSendBtn.vue'

const ROLES = {
  student: {
    id: 'student',
    label: '学生',
    hint: '提交学情、课堂讨论与个人预警',
    idLabel: '学号',
    login: '2023001',
    pass: 'Pass123456',
    phone: '13800000001',
    email: 'stu@demo.edu',
    oauth: ['wechat', 'qq'],
  },
  teacher: {
    id: 'teacher',
    label: '教师',
    hint: '开课、实时统计、讨论与预警处理',
    idLabel: '工号',
    login: 'T1001',
    pass: 'Pass123456',
    phone: '13800000002',
    email: 'teacher@demo.edu',
    oauth: ['qq', 'wechat'],
  },
  admin: {
    id: 'admin',
    label: '管理员',
    hint: '用户、统计周期、课程与班级',
    idLabel: '工号',
    login: 'A1001',
    pass: 'Pass123456',
    phone: '13800000000',
    email: 'admin@demo.edu',
    oauth: [],
  },
}

const roleList = Object.values(ROLES)
const auth = useAuth()
const router = useRouter()
const role = ref('')
const tab = ref('')
const step = ref('role')
const loginName = ref('')
const password = ref('')
const ustcName = ref('')
const ustcPass = ref('')
const phone = ref('')
const email = ref('')
const code = ref('')
const emailCode = ref('')
const mockCode = ref('')
const emailMock = ref('')
const loading = ref(false)
const error = ref('')

const current = computed(() => ROLES[role.value] || {
  idLabel: '学号 / 工号',
  login: '',
  phone: '',
  email: '',
  hint: '',
  oauth: [],
})
const methodLabel = computed(() => tabs.value.find((item) => item.id === tab.value)?.label || '')
function methodHint(id) {
  return {
    ustc: '中国科大统一身份认证',
    password: '本地学号或工号',
    sms: '手机验证码',
    email: '邮箱验证码',
    oauth: '微信或 QQ',
  }[id] || ''
}
const tabs = computed(() => {
  const list = []
  if (role.value === 'student') list.push({ id: 'ustc', label: '学号' })
  list.push({ id: 'password', label: '密码' }, { id: 'sms', label: '短信' }, { id: 'email', label: '邮箱' })
  if (!role.value || current.value.oauth.length) list.push({ id: 'oauth', label: '第三方' })
  return list
})
const smsWaitKey = computed(() => (phone.value.trim() ? `sms:${phone.value.trim()}` : ''))
const emailWaitKey = computed(() => {
  const addr = email.value.trim().toLowerCase()
  return addr ? `email:${addr}` : ''
})

function pickRole(id) {
  role.value = id
  loginName.value = ''
  password.value = ''
  ustcName.value = ''
  ustcPass.value = ''
  phone.value = ''
  email.value = ''
  code.value = ''
  emailCode.value = ''
  mockCode.value = ''
  emailMock.value = ''
  error.value = ''
  tab.value = ''
  step.value = 'method'
}
function pickMethod(id) {
  tab.value = id
  error.value = ''
  step.value = 'form'
}
function back() {
  error.value = ''
  if (step.value === 'form') {
    step.value = 'method'
    tab.value = ''
    return
  }
  step.value = 'role'
  role.value = ''
  tab.value = ''
}

function ensureRole() {
  if (auth.role === role.value) return
  const got = ROLES[auth.role]?.label || auth.role || '未知角色'
  auth.logout()
  throw new Error(`这个账号是${got}，请改选身份，或换对应账号登录`)
}

async function go() {
  ensureRole()
  await router.push(auth.home())
}

async function onPassword() {
  error.value = ''
  if (!role.value) {
    error.value = '请先选择身份'
    return
  }
  loading.value = true
  try {
    await auth.loginPassword(loginName.value, password.value)
    await go()
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function onUSTCLogin() {
  error.value = ''
  if (role.value !== 'student') {
    error.value = '学号登录仅对学生开放'
    return
  }
  if (!ustcName.value.trim() || !ustcPass.value) {
    error.value = '请填写学号与密码'
    return
  }
  loading.value = true
  try {
    const extra = await auth.loginUSTC(ustcName.value.trim(), ustcPass.value)
    if (extra.timetable_synced) {
      mockCode.value = ''
    }
    await go()
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function onSMS() {
  error.value = ''
  if (!role.value) throw new Error('请先选择身份')
  try {
    const data = await auth.sendSMS(phone.value)
    mockCode.value = data.mock_code || '123456'
  } catch (e) {
    error.value = e.message
    throw e
  }
}

async function onSMSLogin() {
  error.value = ''
  if (!role.value) {
    error.value = '请先选择身份'
    return
  }
  loading.value = true
  try {
    await auth.loginSMS(phone.value, code.value)
    await go()
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function onEmailSend() {
  error.value = ''
  if (!role.value) throw new Error('请先选择身份')
  try {
    const data = await auth.sendEmailCode(email.value, 'login')
    emailMock.value = data.mock_code || ''
  } catch (e) {
    error.value = e.message
    throw e
  }
}

async function onEmailLogin() {
  error.value = ''
  if (!role.value) {
    error.value = '请先选择身份'
    return
  }
  loading.value = true
  try {
    await auth.loginEmail(email.value, emailCode.value)
    await go()
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

function onOAuth(provider) {
  error.value = ''
  if (!role.value) {
    error.value = '请先选择身份'
    return
  }
  auth.loginOAuth(provider, loginName.value, role.value)
}
</script>

<style scoped>
.gate {
  min-height: 100vh;
  display: grid;
  place-items: center;
  padding: 32px 24px;
  background:
    radial-gradient(900px 380px at 85% -10%, rgba(26, 95, 122, 0.14), transparent 60%),
    radial-gradient(700px 300px at 0% 110%, rgba(26, 95, 122, 0.1), transparent 55%),
    linear-gradient(180deg, #e9eff3, var(--page));
}
.stage {
  position: relative;
  width: min(980px, 100%);
  display: grid;
  grid-template-columns: 1.05fr 1fr;
  border-radius: 16px;
  overflow: hidden;
  box-shadow: 0 24px 64px rgba(20, 72, 92, 0.18);
  animation: rise 0.45s var(--ease-out) both;
}
@keyframes rise {
  from { opacity: 0; transform: translateY(12px) scale(0.98); }
}

.hero {
  position: relative;
  padding: 44px 40px 36px;
  color: #eaf4f8;
  background:
    radial-gradient(420px 200px at 110% 0%, rgba(255, 255, 255, 0.14), transparent 60%),
    linear-gradient(160deg, #1a5f7a 0%, #14485c 55%, #0e3546 100%);
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.hero::after {
  content: '';
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(rgba(255, 255, 255, 0.05) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 255, 255, 0.05) 1px, transparent 1px);
  background-size: 36px 36px;
  mask-image: radial-gradient(500px 320px at 80% 20%, #000 30%, transparent 75%);
  pointer-events: none;
}
.hero-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  font-weight: 600;
  letter-spacing: 0.06em;
  font-size: 14px;
  opacity: 0.92;
}
.hero h2 {
  margin: 6px 0 0;
  font-size: 34px;
  line-height: 1.25;
  letter-spacing: 0.02em;
}
.hero h2 em {
  font-style: normal;
  color: #b3d2dc;
  position: relative;
}
.hero h2 em::after {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  bottom: 2px;
  height: 8px;
  background: rgba(179, 210, 220, 0.25);
  border-radius: 4px;
  z-index: -1;
}
.hero-lead { margin: 0; line-height: 1.7; font-size: 14px; opacity: 0.85; max-width: 26em; }
.hero-points {
  list-style: none;
  margin: 8px 0 0;
  padding: 0;
  display: grid;
  gap: 12px;
}
.hero-points li {
  display: flex;
  gap: 12px;
  align-items: center;
  padding: 12px 14px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  border-radius: 10px;
  background: rgba(255, 255, 255, 0.06);
  backdrop-filter: blur(4px);
  animation: rise 0.45s var(--ease-out) both;
}
.hero-points li:nth-child(1) { animation-delay: 0.05s; }
.hero-points li:nth-child(2) { animation-delay: 0.11s; }
.hero-points li:nth-child(3) { animation-delay: 0.17s; }
.hero-points i {
  font-style: normal;
  font-size: 12px;
  color: #b3d2dc;
  border: 1px solid rgba(179, 210, 220, 0.5);
  border-radius: 6px;
  padding: 2px 6px;
}
.hero-points b { display: block; font-size: 14px; }
.hero-points span { font-size: 12px; opacity: 0.75; }
.hero-foot {
  margin: auto 0 0;
  font-size: 12px;
  letter-spacing: 0.12em;
  opacity: 0.55;
}

.deck {
  position: relative;
  background: var(--card);
  overflow: hidden;
  min-height: 560px;
}
.sheet {
  background: var(--card);
  padding: 32px 32px 28px;
  display: flex;
  flex-direction: column;
}
.sheet.base { min-height: 560px; }
.sheet.cover {
  position: absolute;
  inset: 0;
  z-index: 2;
  overflow: auto;
  box-shadow: -18px 0 40px rgba(14, 53, 70, 0.16);
}
.sheet.form { z-index: 3; }
.cover-enter-active,
.cover-leave-active {
  transition: transform 460ms cubic-bezier(0.22, 1, 0.36, 1);
}
.cover-enter-from,
.cover-leave-to { transform: translateX(104%); }
.cover-enter-to,
.cover-leave-from { transform: translateX(0); }
@media (prefers-reduced-motion: reduce) {
  .cover-enter-active,
  .cover-leave-active { transition: none; }
}
.back {
  align-self: flex-start;
  border: 0;
  background: transparent;
  color: var(--primary);
  padding: 0;
  margin-bottom: 18px;
  cursor: pointer;
  font-size: 13px;
}
.back::before { content: '← '; }
.kicker {
  margin: 0;
  color: var(--mute);
  font-size: 12px;
  letter-spacing: 0.08em;
}
.sheet h2 { margin: 4px 0 16px; font-size: 26px; }
.ways { display: grid; gap: 10px; }
.ways button {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  text-align: left;
  padding: 12px 14px;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: var(--card);
  cursor: pointer;
  transition: transform 160ms var(--ease-out), border-color 160ms var(--ease-out);
}
.ways button span { color: var(--mute); font-size: 12px; }
@media (hover: hover) and (pointer: fine) {
  .ways button:hover { transform: translateX(4px); border-color: var(--primary); }
}
.brand { display: flex; gap: 12px; align-items: flex-start; }
h1 { margin: 0 0 6px; font-size: 22px; }
.lead, .hint { margin: 0; color: var(--mute); line-height: 1.6; font-size: 13px; }
.label { margin: 18px 0 8px; font-size: 13px; color: var(--mute); }
.roles { display: grid; gap: 8px; }
.roles button {
  display: grid;
  justify-items: start;
  gap: 2px;
  padding: 14px 16px;
  text-align: left;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: var(--card);
  cursor: pointer;
  transition: transform 160ms var(--ease-out), border-color 160ms var(--ease-out);
}
@media (hover: hover) and (pointer: fine) {
  .roles button:hover { border-color: var(--primary); transform: translateX(4px); }
}
.roles button:active { transform: scale(0.98); }
.roles small { color: var(--mute); font-size: 11px; }
.stack { display: grid; gap: 12px; margin-top: 16px; }
.split {
  display: flex;
  align-items: stretch;
  border: 1px solid var(--line);
  border-radius: var(--radius);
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
.tiny { margin-top: 12px; padding: 6px 10px; font-size: 12px; width: fit-content; }
.err { margin: 12px 0 0; color: var(--danger); }
.btn { width: 100%; }
.btn, .btn-ghost { transition: transform 140ms var(--ease-out), box-shadow 140ms var(--ease-out); }
@media (hover: hover) and (pointer: fine) {
  .btn:not(:disabled):hover { box-shadow: 0 6px 16px rgba(26, 95, 122, 0.28); transform: translateY(-1px); }
}
.btn:not(:disabled):active { transform: scale(0.98); }
.bind-box {
  padding: 12px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--card-2);
}

@media (max-width: 860px) {
  .stage { grid-template-columns: 1fr; }
  .hero { display: none; }
}
</style>
