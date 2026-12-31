<template>
  <p v-if="crash" class="crash">{{ crash }}</p>
  <router-view />
</template>

<script setup>
import { ref, onErrorCaptured } from 'vue'

const crash = ref('')
onErrorCaptured((err) => {
  crash.value = err?.message || String(err)
  return false
})
</script>

<style scoped>
.crash {
  margin: 0;
  padding: 10px 16px;
  background: #9c2b1a;
  color: #fff;
}
</style>
