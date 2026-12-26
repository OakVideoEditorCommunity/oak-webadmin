<template>
  <div class="auth-page">
    <section class="auth-intro"><div class="auth-brand"><span class="brand-mark">O</span>Oak</div><div class="auth-copy"><h1>{{ t('团队创作，从容抵达。') }}</h1><p>{{ t('登录以查看你可访问的项目库，或管理团队成员和数据库权限。') }}</p></div><div class="auth-feature"><span>✓</span>{{ t('管理密码与数据库密码独立保护') }}</div></section>
    <section class="auth-panel"><div class="auth-card">
        <LanguageSelect /><header><p class="eyebrow">{{ t('WELCOME BACK') }}</p><h2>{{ t('登录控制面') }}</h2><p class="subtitle">{{ t('使用管理账号，或组织的统一身份认证。') }}</p></header><Notice :message="error" /><form @submit.prevent="submit"><div class="field"><label>{{ t('用户名') }}</label><input v-model.trim="username" required autocomplete="username" autofocus /></div><div class="field"><label>{{ t('管理密码') }}</label><input v-model="password" type="password" required autocomplete="current-password" /></div><button class="button full" :disabled="busy">{{ busy ? t('正在登录…') : t('登录') }}</button></form><template v-if="methods.oidc || methods.header"><div class="auth-divider"><span>{{ t('或使用') }}</span></div><button v-if="methods.oidc" class="button secondary full" @click="oidc">{{ t('通过组织统一认证登录') }}</button><button v-if="methods.header" class="button secondary full" style="margin-top:10px" :disabled="busy" @click="header">{{ t('通过受信代理身份登录') }}</button></template></div></section>
  </div>
</template>
<script setup>
import { t } from '../i18n.js'
import LanguageSelect from '../components/LanguageSelect.vue'
import { onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, acceptSession } from '../api'
import Notice from '../components/Notice.vue'
const router = useRouter(), route = useRoute(), username = ref(''), password = ref(''), error = ref(''), busy = ref(false), methods = reactive({ local: true, oidc: false, header: false })
async function submit() { busy.value = true; error.value = ''; try { acceptSession(await api('/api/v1/session/login', { method: 'POST', body: JSON.stringify({ username: username.value, password: password.value }) })); router.push('/account') } catch (e) { error.value = e.message } finally { busy.value = false } }
function oidc() { window.location.href = '/api/v1/auth/oidc/start' }
async function header() { busy.value = true; error.value = ''; try { acceptSession(await api('/api/v1/session/header', { method: 'POST' })); router.push('/account') } catch (e) { error.value = e.message } finally { busy.value = false } }
onMounted(async () => { if (route.query.error === 'oidc') error.value = '统一身份认证失败，请确认账号已登记且用户名符合控制面规则'; try { Object.assign(methods, await api('/api/v1/auth/methods')) } catch { methods.oidc = methods.header = false } })
</script>
