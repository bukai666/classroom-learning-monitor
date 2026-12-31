<template>
  <div class="gate" :class="provider">
    <div class="orb" aria-hidden="true" />
    <section class="sheet">
      <header>
        <i class="mark" aria-hidden="true">{{ provider === 'qq' ? 'Q' : 'W' }}</i>
        <div>
          <p class="kicker">{{ provider === 'qq' ? 'QQ 授权' : '微信授权' }}</p>
          <h1>{{ mode === 'bind' ? '绑定到课堂学情监控' : '登录课堂学情监控' }}</h1>
        </div>
      </header>
      <div class="scan">
        <div class="qr" aria-hidden="true">
          <span v-for="n in 64" :key="n" :class="{ on: cells[n - 1] }" />
          <b class="line" />
        </div>
        <p>请用手机{{ provider === 'qq' ? 'QQ' : '微信' }}扫码。配置了开放平台时会跳转官方扫码页；演示环境在下方填写你自己的{{ provider === 'qq' ? 'QQ 号' : '微信号' }}确认，等同该账号授权。</p>
      </div>
      <form @submit.prevent="confirm">
        <label>
          {{ provider === 'qq' ? 'QQ 号' : '微信号' }}
          <input v-model="account" :placeholder="provider === 'qq' ? '例如 123456789' : '例如 my_wechat'" autocomplete="username" />
        </label>
        <button type="submit" :disabled="loading">我已扫码，确认授权</button>
      </form>
      <p v-if="error" class="err">{{ error }}</p>
      <p class="foot">演示预置号可填 demo。同一{{ provider === 'qq' ? 'QQ' : '微信' }}号始终对应同一绑定。</p>
    </section>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import http from '../../api/http'

const route = useRoute()
const provider = computed(() => (route.params.provider === 'qq' ? 'qq' : 'wechat'))
const mode = computed(() => (route.query.mode === 'bind' ? 'bind' : 'login'))
const account = ref('')
const loading = ref(false)
const error = ref('')
const cells = Array.from({ length: 64 }, (_, i) => (i * 7 + (provider.value === 'qq' ? 3 : 1)) % 5 !== 0)

async function confirm() {
  error.value = ''
  loading.value = true
  try {
    const data = await http.post(`/auth/oauth/${provider.value}/confirm`, {
      state: route.query.state,
      account: account.value,
    })
    window.location.href = data.redirect
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.gate {
  min-height: 100vh;
  display: grid;
  place-items: center;
  padding: 24px;
  position: relative;
  overflow: hidden;
  background: #08141c;
  color: #e8f4ef;
  font-family: "Songti SC", "STSong", "SimSun", serif;
}
.gate.qq { background: #071226; color: #e7f3ff; }
.orb {
  position: absolute;
  width: 520px;
  height: 520px;
  border-radius: 50%;
  right: -120px;
  top: -160px;
  background: radial-gradient(circle, rgba(7, 193, 96, 0.28), transparent 68%);
}
.qq .orb { background: radial-gradient(circle, rgba(18, 183, 245, 0.3), transparent 68%); }
.sheet {
  width: min(420px, 100%);
  padding: 28px 24px;
  border: 1px solid rgba(255,255,255,0.12);
  background: rgba(8, 18, 24, 0.88);
  box-shadow: 0 24px 60px rgba(0,0,0,0.35);
  position: relative;
}
header { display: flex; gap: 12px; align-items: center; margin-bottom: 20px; }
.mark {
  width: 40px;
  height: 40px;
  display: grid;
  place-items: center;
  background: #07c160;
  color: #062;
  font-weight: 700;
  font-style: normal;
}
.qq .mark { background: #12b7f5; color: #04243a; }
h1 { margin: 4px 0 0; font-size: 22px; font-weight: 600; }
.kicker { margin: 0; letter-spacing: 0.18em; font-size: 11px; opacity: 0.7; }
.scan { display: grid; justify-items: center; gap: 12px; text-align: center; }
.scan p { margin: 0; font-size: 13px; line-height: 1.7; opacity: 0.78; }
.qr {
  width: 196px;
  height: 196px;
  display: grid;
  grid-template-columns: repeat(8, 1fr);
  gap: 4px;
  padding: 12px;
  background: #f4fff8;
  position: relative;
  overflow: hidden;
}
.qq .qr { background: #f3fbff; }
.qr span { background: transparent; }
.qr span.on { background: #10241a; }
.qq .qr span.on { background: #0b2a44; }
.line {
  position: absolute;
  left: 8px;
  right: 8px;
  height: 2px;
  background: #07c160;
  animation: sweep 2.4s linear infinite;
}
.qq .line { background: #12b7f5; }
@keyframes sweep { from { top: 10px; } to { top: 180px; } }
form { display: grid; gap: 10px; margin-top: 20px; }
label { display: grid; gap: 6px; font-size: 13px; }
input, button { font: inherit; }
input {
  border: 1px solid rgba(255,255,255,0.2);
  background: rgba(255,255,255,0.04);
  color: inherit;
  padding: 10px 12px;
}
button {
  border: 0;
  background: #07c160;
  color: #062813;
  padding: 10px 12px;
  cursor: pointer;
  font-weight: 700;
  transition: transform 140ms var(--ease-out, cubic-bezier(0.23, 1, 0.32, 1)), filter 140ms var(--ease-out, cubic-bezier(0.23, 1, 0.32, 1));
}
button:not(:disabled):active { transform: scale(0.97); }
@media (hover: hover) and (pointer: fine) {
  button:not(:disabled):hover { filter: brightness(1.06); }
}
.qq button { background: #12b7f5; color: #04243a; }
.err { color: #ff8d7b; }
.foot { margin: 12px 0 0; font-size: 12px; opacity: 0.55; }
</style>
