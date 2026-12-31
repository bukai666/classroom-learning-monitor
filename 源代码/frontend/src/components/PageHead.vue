<template>
  <header class="head">
    <div>
      <p class="kicker">{{ kicker }}</p>
      <h1>{{ title }}</h1>
      <p v-if="note" class="note">{{ note }}</p>
    </div>
    <div class="extra"><slot /></div>
  </header>
</template>

<script setup>
defineProps({
  kicker: { type: String, default: '' },
  title: { type: String, required: true },
  note: { type: String, default: '' },
})
</script>

<style scoped>
.head {
  display: flex;
  justify-content: space-between;
  align-items: end;
  gap: 16px;
  margin-bottom: 22px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--line);
  position: relative;
}
.head::after {
  content: '';
  position: absolute;
  left: 0;
  bottom: -1px;
  width: 56px;
  height: 2px;
  border-radius: 2px;
  background: var(--primary);
}
.kicker { letter-spacing: 0.12em; }
h1 { margin: 6px 0 0; font-size: 24px; letter-spacing: 0.01em; }
.note { margin: 8px 0 0; color: var(--mute); max-width: 42em; line-height: 1.6; }
.extra { display: flex; gap: 8px; flex-wrap: wrap; }
</style>
