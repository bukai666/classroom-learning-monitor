<template>
  <div class="box">
    <BrandMark />
    <p class="kicker">没有权限</p>
    <h1>无权访问</h1>
    <p>当前身份不能打开这个页面。请返回登录并改选对应身份。</p>
    <button class="btn" type="button" @click="$router.push('/login')">返回登录</button>
  </div>
</template>

<script setup>
import BrandMark from '../components/BrandMark.vue'
</script>

<style scoped>
.box {
  min-height: 100vh;
  display: grid;
  place-content: center;
  justify-items: center;
  text-align: center;
  gap: 12px;
  background:
    radial-gradient(800px 320px at 50% -8%, rgba(26, 95, 122, 0.12), transparent 60%),
    var(--page);
}
h1 { margin: 0; font-size: 24px; }
p { color: var(--mute); max-width: 24em; }
</style>
