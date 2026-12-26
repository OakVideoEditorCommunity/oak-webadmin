<template>
  <Teleport to="body">
    <div v-if="open" class="modal-backdrop" @mousedown.self="$emit('close')">
      <section class="modal" role="dialog" aria-modal="true" :aria-label="title">
        <header><div><p v-if="eyebrow" class="eyebrow">{{ eyebrow }}</p><h2>{{ title }}</h2></div><button class="icon-button" :aria-label="t('关闭')" @click="$emit('close')">×</button></header>
        <slot />
      </section>
    </div>
  </Teleport>
</template>
<script setup>
import { t } from '../i18n.js'
defineProps({ open: Boolean, title: String, eyebrow: String })
defineEmits(['close'])
</script>
