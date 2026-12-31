<template>
  <article class="paper kpi">
    <p class="kicker">{{ label }}</p>
    <strong>{{ value }}</strong>
    <small v-if="hint">{{ hint }}</small>
  </article>
</template>

<script setup>
defineProps({
  label: { type: String, required: true },
  value: { type: [String, Number], required: true },
  hint: { type: String, default: '' },
})
</script>

<style scoped>
.kpi {
  padding: 16px 18px 14px;
  border-left: 3px solid var(--primary);
}
strong { display: block; margin: 8px 0 4px; font-size: 28px; line-height: 1; }
small { color: var(--mute); }
</style>
