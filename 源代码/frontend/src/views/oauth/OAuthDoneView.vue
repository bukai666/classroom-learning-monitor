<template>
  <div class="done">
    <section class="card">
      <h1>{{ title }}</h1>
      <p v-if="error" class="err">{{ error }}</p>
      <form v-if="needBind" class="stack" @submit.prevent="onBind">
        <p class="hint">该第三方账号尚未绑定。输入本系统密码完成绑定，或先密码登录再到个人中心完成绑定。</p>
        <label>
          {{ idLabel }}
          <input v-model="loginName" autocomplete="username" />
        </label>
        <label>
          密码
          <input v-model="password" type="password" autocomplete="current-password" placeholder="Pass123456" />
        </label>
        <button class="btn" type="submit" :disabled="loading">绑定并登录</button>
      </form>
      <router-link v-if="!needBind" class="btn" to="/login">返回登录</router-link>
    </section>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../../stores/auth'

const route = useRoute()
const router = useRouter()
const auth = useAuth()
const error = ref(route.query.error || '')
const needBind = ref(route.query.need_bind === '1')
const loginName = ref(route.query.login_name || '')
const password = ref('')
const loading = ref(false)

const title = computed(() => {
  if (route.query.bound) return '绑定成功'
  if (needBind.value) return '完成第三方绑定'
  return error.value ? '授权未完成' : '正在进入…'
})
const idLabel = computed(() => (auth.role === 'teacher' || route.query.role === 'teacher' ? '工号' : '学号'))

onMounted(async () => {
  if (route.query.bound) {
    const path = auth.role === 'admin' ? '/admin/profile' : auth.role === 'teacher' ? '/teacher/profile' : '/student/profile'
    await router.replace(path)
    return
  }
  if (route.query.access_token) {
    auth.persist({
      access_token: route.query.access_token,
      refresh_token: route.query.refresh_token,
      role: route.query.role,
      user: { role: route.query.role },
    })
    try {
      await auth.fetchProfile()
    } catch {
      /* keep token */
    }
    await router.replace(auth.home())
  }
})

async function onBind() {
  error.value = ''
  loading.value = true
  try {
    await auth.bindOAuth(loginName.value, password.value, route.query.provider, route.query.openid)
    await router.replace(auth.home())
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.done {
  min-height: 100vh;
  display: grid;
  place-items: center;
  padding: 24px;
  background: var(--page);
}
.card {
  width: min(420px, 100%);
  background: var(--card);
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 28px 24px;
}
h1 { margin: 0 0 12px; font-size: 22px; }
.hint, .err { line-height: 1.6; }
.err { color: var(--danger); }
.stack { display: grid; gap: 12px; }
label { display: grid; gap: 6px; color: var(--mute); font-size: 13px; }
input {
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 8px 10px;
  font: inherit;
  background: var(--card);
  color: var(--ink);
}
.btn {
  display: inline-block;
  text-align: center;
  text-decoration: none;
  border: 0;
  background: var(--primary);
  color: #fff;
  border-radius: 8px;
  padding: 10px 14px;
  cursor: pointer;
  transition: transform 140ms var(--ease-out, cubic-bezier(0.23, 1, 0.32, 1)), box-shadow 140ms var(--ease-out, cubic-bezier(0.23, 1, 0.32, 1));
}
.btn:not(:disabled):active { transform: scale(0.97); }
@media (hover: hover) and (pointer: fine) {
  .btn:not(:disabled):hover { box-shadow: 0 6px 16px rgba(26, 95, 122, 0.28); }
}
</style>
