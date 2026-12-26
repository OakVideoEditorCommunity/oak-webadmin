<template>
  <div class="secret-box">
    <div><span class="label">{{ label || t('临时管理密码') }}</span><code>{{ secret }}</code></div>
    <button class="button secondary" @click="copy">{{ copied ? t('已复制') : t('复制') }}</button>
  </div>
  <p class="help">{{ t('此密码仅本次显示，请通过安全渠道保存或转交。') }}</p>
  <p v-if="copyError" class="help error-text">{{ copyError }}</p>
</template>
<script setup>
import { t } from '../i18n.js'
import { ref } from 'vue'
import { copyText } from '../clipboard'
const props = defineProps({ secret: String, label: String })
const copied = ref(false), copyError = ref('')
async function copy() {
  copyError.value = ''
  try { await copyText(props.secret); copied.value = true; setTimeout(() => copied.value = false, 1500) }
  catch (error) { copyError.value = error.message }
}
</script>
