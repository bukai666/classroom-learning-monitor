<template>
  <button
    type="button"
    class="code-btn"
    :class="{ wait: cooling, busy: sending }"
    :disabled="disabled || sending || cooling"
    @click="onClick"
  >
    {{ label }}
  </button>
</template>

<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'

const props = defineProps({
  disabled: { type: Boolean, default: false },
  seconds: { type: Number, default: 60 },
  send: { type: Function, required: true },
  cooldownKey: { type: String, default: '' },
})

const sending = ref(false)
const sentOnce = ref(false)
const left = ref(0)
let timer = 0

const cooling = computed(() => left.value > 0)
const label = computed(() => {
  if (sending.value) return '发送中…'
  if (left.value > 0) return `${left.value}秒后重发`
  return sentOnce.value ? '重新发送' : '获取验证码'
})

function storageKey(key) {
  return key ? `cm-code-wait:${key}` : ''
}

function remainingOf(key) {
  const id = storageKey(key)
  if (!id) return 0
  try {
    const until = Number(sessionStorage.getItem(id) || 0)
    if (!until) return 0
    return Math.max(0, Math.ceil((until - Date.now()) / 1000))
  } catch {
    return 0
  }
}

function persist(key, seconds) {
  const id = storageKey(key)
  if (!id) return
  try {
    sessionStorage.setItem(id, String(Date.now() + seconds * 1000))
  } catch {
    /* ignore quota */
  }
}

function stopTimer() {
  if (timer) {
    clearInterval(timer)
    timer = 0
  }
}

function startTick() {
  stopTimer()
  if (left.value <= 0) return
  timer = setInterval(() => {
    left.value = remainingOf(props.cooldownKey)
    if (left.value <= 0) stopTimer()
  }, 1000)
}

function hydrate(key) {
  const n = remainingOf(key)
  left.value = n
  if (n > 0) sentOnce.value = true
  startTick()
}

watch(() => props.cooldownKey, hydrate, { immediate: true })

async function onClick() {
  if (props.disabled || sending.value || left.value > 0) return
  sending.value = true
  try {
    await props.send()
    sentOnce.value = true
    persist(props.cooldownKey, props.seconds)
    left.value = props.seconds
    startTick()
  } catch {
    /* 失败不进入倒计时，错误由页面展示 */
  } finally {
    sending.value = false
  }
}

onUnmounted(stopTimer)
</script>

<style scoped>
.code-btn {
  flex: 0 0 auto;
  min-width: 6.8em;
  height: 100%;
  margin: 0;
  padding: 0 12px;
  border: 0;
  border-left: 1px solid var(--line);
  border-radius: 0;
  background: transparent;
  color: var(--primary);
  font: inherit;
  font-size: 13px;
  font-weight: 600;
  letter-spacing: 0;
  cursor: pointer;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
  transition:
    color 160ms var(--ease-out),
    background 160ms var(--ease-out);
}
@media (hover: hover) and (pointer: fine) {
  .code-btn:not(:disabled):hover { background: var(--primary-soft); }
}
.code-btn:not(:disabled):active { background: var(--primary-soft); }
.code-btn.busy,
.code-btn.wait {
  color: var(--mute);
  font-weight: 500;
  cursor: not-allowed;
  background: transparent;
}
.code-btn:disabled { opacity: 1; }
.code-btn:disabled:not(.wait):not(.busy) {
  color: var(--mute);
  cursor: not-allowed;
}
</style>
