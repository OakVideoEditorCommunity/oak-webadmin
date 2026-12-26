<template>
  <div v-if="message" class="notice" :class="type" role="alert"><span>{{ typeof message === 'string' ? t(message) : t(message.key, message) }}</span><button v-if="dismissible" :aria-label="t('关闭')" @click="$emit('close')">×</button></div>
</template>
<script setup>
import { t } from '../i18n.js'
defineProps({ message: [String, Object], type: { type: String, default: 'error' }, dismissible: Boolean })
defineEmits(['close'])
</script>
