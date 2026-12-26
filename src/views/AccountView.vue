<template>
  <div>
    <header class="page-head"><div><p class="eyebrow">{{ t('MY WORKSPACE') }}</p><h1>{{ t('你好，{name}', { name: state.user?.username }) }}</h1><p>{{ t('查看你可访问的项目库，并管理个人凭据。') }}</p></div></header>
    <Notice :message="notice.message" :type="notice.type" dismissible @close="notice.message=''" />
    <div class="stats"><div class="stat"><strong>{{ databases.length }}</strong><span>{{ t('可访问项目库') }}</span></div><div class="stat"><strong>{{ readyCount }}</strong><span>{{ t('已就绪项目库') }}</span></div><div class="stat"><strong>{{ state.user?.groups.length || 0 }}</strong><span>{{ t('所属用户组') }}</span></div></div>
    <section class="card"><div class="card-head"><div><h2>{{ t('我的项目库') }}</h2><p>{{ t('在 Oak 的“远程项目库”中使用管理服务地址和管理账号登录。') }}</p></div><button class="icon-button" :title="t('刷新')" @click="loadDatabases">↻</button></div><div v-if="databases.length" class="database-grid"><article v-for="db in databases" :key="db.name" class="database-card"><div class="db-icon">▤</div><h3>{{ db.name }}</h3><p>{{ t('Quercus 项目库') }}<br>{{ t('结构版本 {name}', { name: db.schema_version }) }}</p><footer><span class="badge" :class="db.migrated ? 'green' : 'gold'">{{ db.migrated ? t('已就绪') : t('等待迁移') }}</span><span class="label" style="margin:0">PostgreSQL</span></footer></article></div><div v-else class="empty"><strong>{{ t('还没有可访问的项目库') }}</strong>{{ t('请联系管理员为你或你的用户组授权。') }}</div></section>
    <section class="card"><div class="card-head"><div><h2>{{ t('PostgreSQL 专用凭据') }}</h2><p>{{ t('此密码用于数据库直连，与登录控制面的管理密码不同。') }}</p></div></div><div class="field-row"><div class="field"><span class="label">{{ t('数据库用户名') }}</span><code>{{ state.user?.username }}</code></div><div class="field"><span class="label">{{ t('数据库密码') }}</span><div class="credential"><code>{{ credential || '••••••••••••••••••••••••' }}</code><button class="button secondary small" @click="credential ? copy() : reveal()">{{ credential ? copied ? t('已复制') : t('复制') : t('查看') }}</button></div></div></div><div class="actions split"><p class="help">{{ t('重新生成后，现有数据库会话会断开，旧数据库密码立即失效。') }}</p><button class="button danger small" @click="regenerateOpen=true">{{ t('重新生成数据库密码') }}</button></div></section>
    <section class="card"><div class="card-head"><div><h2>{{ t('修改管理密码') }}</h2><p>{{ t('仅改变控制面登录密码，不影响 PostgreSQL 专用凭据。') }}</p></div></div><form @submit.prevent="changePassword"><div class="field-row"><div class="field"><label>{{ t('当前管理密码') }}</label><input v-model="passwords.old_password" type="password" required autocomplete="current-password" /></div><div class="field"><label>{{ t('新管理密码') }}</label><input v-model="passwords.new_password" type="password" minlength="8" maxlength="128" required autocomplete="new-password" /></div></div><div class="actions"><button class="button secondary" :disabled="busy">{{ t('更新管理密码') }}</button></div></form></section>
    <Modal :open="regenerateOpen" :title="t('重新生成数据库密码')" @close="regenerateOpen=false"><p>{{ t('所有使用旧数据库密码的连接都将失效。控制面登录密码保持不变。') }}</p><div class="actions"><button class="button secondary" @click="regenerateOpen=false">{{ t('取消') }}</button><button class="button danger" :disabled="busy" @click="regenerate">{{ t('确认重新生成') }}</button></div></Modal>
  </div>
</template>
<script setup>
import { t } from '../i18n.js'
import { computed, onMounted, reactive, ref } from 'vue'
import { api, state } from '../api'
import { copyText } from '../clipboard'
import Notice from '../components/Notice.vue'
import Modal from '../components/Modal.vue'
const databases = ref([]), credential = ref(''), copied = ref(false), busy = ref(false), regenerateOpen = ref(false)
const notice = reactive({ message: '', type: 'success' }), passwords = reactive({ old_password: '', new_password: '' })
const readyCount = computed(() => databases.value.filter(db => db.migrated).length)
function flash(message, type='success') { notice.message = message; notice.type = type }
async function loadDatabases() { try { databases.value = (await api('/api/v1/me/databases')).databases } catch (e) { flash(e.message, 'error') } }
async function reveal() { try { credential.value = (await api('/api/v1/me/database-credentials')).password } catch (e) { flash(e.message, 'error') } }
async function copy() { try { await copyText(credential.value); copied.value = true; setTimeout(() => copied.value=false, 1500) } catch (e) { flash(e.message, 'error') } }
async function regenerate() { busy.value=true; try { credential.value=(await api('/api/v1/me/database-credentials/regenerate',{method:'POST'})).password; regenerateOpen.value=false; flash('数据库密码已重新生成') } catch(e) { flash(e.message,'error') } finally { busy.value=false } }
async function changePassword() { busy.value=true; try { await api('/api/v1/me/password',{method:'PUT',body:JSON.stringify(passwords)}); passwords.old_password=passwords.new_password=''; flash('管理密码已更新') } catch(e) { flash(e.message,'error') } finally { busy.value=false } }
onMounted(loadDatabases)
</script>
