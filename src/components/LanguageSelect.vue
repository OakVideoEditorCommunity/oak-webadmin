<template>
  <label class="language-select">
    Language
    <select v-model="locale" class="input">
      <option v-for="(name, code) in languages" :key="code" :value="code" :lang="code">
        {{ name }}
      </option>
    </select>
  </label>
</template>

<script setup>
import { languages, locale } from '../i18n.js'
</script>

<style scoped>
.language-select { display: flex; align-items: center; justify-content: flex-end; gap: 8px; font-size: 13px; color: var(--muted); margin-bottom: 20px; }
.language-select select { width: auto; padding: 7px; color: var(--green); cursor: pointer; }
.sidebar .language-select { margin-top: auto; justify-content: center; padding-top: 16px; }
@media (max-width: 900px) {
  .sidebar .language-select { flex-direction: column; font-size: 11px; }
  .sidebar select { width: 100%; padding: 6px 0; }
}
</style>
