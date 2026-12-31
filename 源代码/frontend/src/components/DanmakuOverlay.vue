<template>
  <div class="dm-layer" :class="{ dense }" aria-hidden="true">
    <span
      v-for="item in flying"
      :key="item.key"
      class="dm"
      :style="{
        top: `${item.top}%`,
        color: item.color,
        animationDuration: `${item.dur}s`,
        animationPlayState: paused ? 'paused' : 'running',
      }"
      @animationend="drop(item.key)"
    >
      <i v-if="item.question" class="q">问</i>{{ item.text }}
    </span>
  </div>
</template>

<script setup>
// 弹幕层：外部通过 push() 投喂消息（讨论页收到 WS 消息后调用）。
// 超过上限丢弃最旧的，避免长课场景内存与动画堆积。
import { ref } from 'vue'

const props = defineProps({
  max: { type: Number, default: 24 },
  paused: { type: Boolean, default: false },
  dense: { type: Boolean, default: false }, // 学生端全屏模式
})

const flying = ref([])
let seq = 0
const COLORS = ['#eaf4f8', '#ffd591', '#9fd8ef', '#c5f2c9', '#f3c4c4', '#e2d1f0']

function push(text, opts = {}) {
  if (!text) return
  if (flying.value.length >= props.max) {
    flying.value.splice(0, flying.value.length - props.max + 1)
  }
  const len = Math.max(4, String(text).length)
  seq += 1
  flying.value.push({
    key: seq,
    text,
    question: !!opts.question,
    top: 6 + (seq % 7) * 11 + Math.random() * 4,
    color: opts.teacher ? '#ffd591' : COLORS[seq % COLORS.length],
    dur: Math.min(14, Math.max(6, len * 0.55 + 4)),
  })
}

function drop(key) {
  const i = flying.value.findIndex((x) => x.key === key)
  if (i >= 0) flying.value.splice(i, 1)
}

defineExpose({ push })
</script>

<style scoped>
.dm-layer {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
  z-index: 5;
  mask-image: linear-gradient(180deg, #000 0%, #000 82%, transparent 100%);
}
.dm {
  position: absolute;
  left: 100%;
  white-space: nowrap;
  font-size: 14px;
  line-height: 1.5;
  text-shadow: 0 1px 3px rgba(0, 0, 0, 0.55);
  animation: dm-fly linear forwards;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.dm-layer.dense .dm { font-size: 16px; }
.dm .q {
  font-style: normal;
  font-size: 11px;
  padding: 0 4px;
  border-radius: 4px;
  background: rgba(226, 85, 99, 0.9);
  color: #fff;
}
@keyframes dm-fly {
  from { transform: translateX(0); }
  to { transform: translateX(calc(-100vw - 100%)); }
}
</style>
