<template>
  <main class="sq-shell" :class="{ hero }">
    <header v-if="title || $slots.header" class="sq-shell-head">
      <slot name="header">
        <div><h1>{{ title }}</h1><p v-if="subtitle">{{ subtitle }}</p></div>
        <slot name="actions" />
      </slot>
    </header>
    <slot />
  </main>
</template>
<script setup>
defineProps({ title: { type: String, default: '' }, subtitle: { type: String, default: '' }, hero: Boolean })
</script>
<style scoped>
.sq-shell { padding: 0 var(--sq-page-padding) 80px; background: var(--sq-page-bg); min-height: 100dvh; box-sizing: border-box; color: var(--sq-text); font-family: var(--sq-font-family); }
.sq-shell-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; padding: 16px 4px 12px; }
.sq-shell.hero .sq-shell-head { margin: 0 calc(-1 * var(--sq-page-padding)) 12px; padding: 16px 16px 20px; background: var(--sq-card-bg); color: var(--sq-navy); border-bottom: 1px solid var(--sq-border-soft); border-radius: 0 0 var(--sq-radius-card) var(--sq-radius-card); }
.sq-shell-head h1 { margin: 0; font-size: var(--sq-font-display); line-height: var(--sq-leading-display); font-weight: var(--sq-weight-medium); }
.sq-shell-head p { margin: var(--sq-space-1) 0 0; font-size: var(--sq-font-caption); line-height: var(--sq-leading-caption); color: var(--sq-text-secondary); }
.sq-shell.hero .sq-shell-head p { color: rgba(255,255,255,.82); }
</style>
