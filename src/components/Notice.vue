<template>
  <div v-if="message" class="notice" :class="type" role="alert"><span>{{ message }}</span><button v-if="dismissible" @click="$emit('close')">×</button></div>
</template>
<script setup>
defineProps({ message: String, type: { type: String, default: 'error' }, dismissible: Boolean })
defineEmits(['close'])
</script>
