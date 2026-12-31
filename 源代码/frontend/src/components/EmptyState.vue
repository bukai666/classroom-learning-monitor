<template>
  <section class="paper empty">
    <div class="glyph" aria-hidden="true">{{ glyph }}</div>
    <p v-if="kicker" class="kicker">{{ kicker }}</p>
    <h2>{{ title }}</h2>
    <p v-if="note">{{ note }}</p>
    <div v-if="$slots.default" class="act"><slot /></div>
  </section>
</template>

<script setup>
defineProps({
  kicker: { type: String, default: '' },
  title: { type: String, required: true },
  note: { type: String, default: '' },
  glyph: { type: String, default: '◎' },
})
</script>

<style scoped>
.empty {
  padding: 48px 32px;
  text-align: center;
}
.glyph {
  width: 56px;
  height: 56px;
  margin: 0 auto 12px;
  border-radius: 16px;
  background: var(--primary-soft);
  color: var(--primary);
  display: grid;
  place-items: center;
  font-size: 22px;
}
h2 { margin: 8px 0; font-size: 20px; }
p { margin: 0 auto; max-width: 28em; color: var(--mute); line-height: 1.6; }
.act { margin-top: 18px; }
</style>
