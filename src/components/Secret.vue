<template>
  <div class="secret-box">
    <div><span class="label">{{ label }}</span><code>{{ secret }}</code></div>
    <button class="button secondary" @click="copy">{{ copied ? '已复制' : '复制' }}</button>
  </div>
  <p class="help">此密码仅本次显示，请通过安全渠道保存或转交。</p>
</template>
<script setup>
import { ref } from 'vue'
const props = defineProps({ secret: String, label: { type: String, default: '临时管理密码' } })
const copied = ref(false)
async function copy() { await navigator.clipboard.writeText(props.secret); copied.value = true; setTimeout(() => copied.value = false, 1500) }
</script>
