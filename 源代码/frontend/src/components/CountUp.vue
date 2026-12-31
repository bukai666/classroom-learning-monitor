<template>
  <span>{{ display }}</span>
</template>

<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'

const props = defineProps({
  value: { type: [Number, String], default: 0 },
  duration: { type: Number, default: 560 },
})

const shown = ref(0)
let raf = 0
let from = 0
let startAt = 0

const target = computed(() => {
  const n = Number(props.value)
  return Number.isFinite(n) ? n : null
})

const precision = computed(() => {
  const s = String(props.value)
  const i = s.indexOf('.')
  return i === -1 ? 0 : Math.min(2, s.length - i - 1)
})

const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false

function animate(to) {
  cancelAnimationFrame(raf)
  if (reduced || props.duration <= 0) {
    shown.value = to
    return
  }
  from = shown.value
  startAt = performance.now()
  const step = (t) => {
    const p = Math.min(1, (t - startAt) / props.duration)
    const e = 1 - Math.pow(1 - p, 3) // easeOutCubic，与 --ease-out 同气质
    shown.value = from + (to - from) * e
    if (p < 1) raf = requestAnimationFrame(step)
  }
  raf = requestAnimationFrame(step)
}

watch(target, (t) => { if (t !== null) animate(t) }, { immediate: true })

const display = computed(() =>
  target.value === null ? props.value : shown.value.toFixed(precision.value),
)

onUnmounted(() => cancelAnimationFrame(raf))
</script>
