<template>
  <div class="auth-page">
    <section class="auth-intro">
      <div class="auth-brand"><span class="brand-mark">O</span>Oak</div>
      <div class="auth-copy"><h1>{{ t('让团队的项目，在同一个地方生长。') }}</h1><p>{{ t('几步完成 PostgreSQL 控制面配置。之后便可集中管理项目库、成员和访问权限。') }}</p></div>
      <div class="auth-feature"><span>✓</span>{{ t('凭据加密保存 · 最小权限授权 · 版本化迁移') }}</div>
    </section>
    <section class="auth-panel">
      <div class="auth-card">
        <LanguageSelect />
        <header><p class="eyebrow">{{ t('INITIAL SETUP') }}</p><h2>{{ t('初始化 Oak 控制面') }}</h2><p class="subtitle">{{ t('初始化口令只在服务启动时的终端中显示。') }}</p></header>
        <div class="steps"><div v-for="n in 3" :key="n" class="step" :class="{active: step === n, done: step > n}">{{ [t('数据库连接'), t('项目库'), t('管理员')][n-1] }}</div></div>
        <Notice :message="error" />
        <form @submit.prevent="next">
          <template v-if="step === 1">
            <div class="field"><label>{{ t('一次性初始化口令') }}</label><input v-model="form.setup_token" required autocomplete="off" :placeholder="t('粘贴终端中的初始化口令')" /></div>
            <div class="field-row"><div class="field"><label>{{ t('PostgreSQL 地址') }}</label><input v-model="form.pg_host" required /></div><div class="field"><label>{{ t('端口') }}</label><input v-model.number="form.pg_port" type="number" min="1" max="65535" required /></div></div>
            <div class="field"><label>{{ t('管理账号') }}</label><input v-model="form.pg_admin_user" required /><p class="help">{{ t('该账号需要创建角色和数据库的权限。') }}</p></div>
            <div class="field"><label>{{ t('管理账号密码') }}</label><input v-model="form.pg_admin_password" type="password" autocomplete="new-password" /></div>
            <div class="field"><label>{{ t('TLS 模式') }}</label><select v-model="form.sslmode"><option value="prefer">{{ t('prefer（优先 TLS）') }}</option><option value="require">require</option><option value="verify-ca">verify-ca</option><option value="verify-full">{{ t('verify-full（验证证书和主机）') }}</option><option value="disable">{{ t('disable（仅限可信内网）') }}</option></select></div>
            <div class="field"><label>{{ t('CA 根证书路径（可选）') }}</label><input v-model="form.pg_sslrootcert" placeholder="/var/lib/oak/tls/ca.crt" /><p class="help">{{ t('控制面容器内路径，用于校验 PostgreSQL 证书。') }}</p></div>
            <div class="field-row"><div class="field"><label>{{ t('客户端证书路径（可选）') }}</label><input v-model="form.pg_sslcert" placeholder="/var/lib/oak/tls/client.crt" /></div><div class="field"><label>{{ t('客户端私钥路径（可选）') }}</label><input v-model="form.pg_sslkey" placeholder="/var/lib/oak/tls/client.key" /></div></div>
          </template>
          <template v-else-if="step === 2">
            <div class="field"><label>{{ t('初始项目库名称') }}</label><input v-model="form.initial_database" required pattern="[a-z][a-z0-9_]*" /><p class="help">{{ t('控制面会创建数据库并执行 Quercus 版本 1 迁移。') }}</p></div>
            <div class="form-section"><h3>{{ t('客户端连接地址') }}</h3><p class="help" style="margin-bottom:16px">{{ t('Oak 客户端实际访问 PostgreSQL 的地址。留空则使用上一步的服务地址。') }}</p><div class="field-row"><div class="field"><label>{{ t('公开地址（可选）') }}</label><input v-model="form.public_host" placeholder="db.example.com" /></div><div class="field"><label>{{ t('公开端口（可选）') }}</label><input v-model.number="form.public_port" type="number" min="0" max="65535" /></div></div></div>
            <div class="form-section"><h3>{{ t('Oak 客户端 TLS 文件（可选）') }}</h3><p class="help" style="margin-bottom:16px">{{ t('这些路径会写入连接串，必须是 Oak 客户端机器可读取的路径，而不是控制面容器路径。') }}</p><div class="field"><label>{{ t('客户端 CA 根证书') }}</label><input v-model="form.public_sslrootcert" placeholder="/etc/oak/tls/ca.crt" /></div><div class="field-row"><div class="field"><label>{{ t('客户端证书') }}</label><input v-model="form.public_sslcert" placeholder="/etc/oak/tls/client.crt" /></div><div class="field"><label>{{ t('客户端私钥') }}</label><input v-model="form.public_sslkey" placeholder="/etc/oak/tls/client.key" /></div></div></div>
          </template>
          <template v-else>
            <div class="field"><label>{{ t('管理员用户名') }}</label><input v-model="form.admin_username" required pattern="[a-z][a-z0-9_]{2,31}" autocomplete="username" /></div>
            <div class="field"><label>{{ t('管理密码') }}</label><input v-model="form.admin_password" type="password" minlength="8" maxlength="128" required autocomplete="new-password" /><p class="help">{{ t('用于登录管理面板，与随机生成的 PostgreSQL 密码相互独立。') }}</p></div>
            <div class="field"><label>{{ t('确认管理密码') }}</label><input v-model="confirmation" type="password" required autocomplete="new-password" /></div>
          </template>
          <div class="actions split"><button v-if="step > 1" type="button" class="button secondary" @click="step--">{{ t('上一步') }}</button><span v-else /><button class="button" :disabled="busy">{{ busy ? t('正在初始化…') : step === 3 ? t('完成初始化') : t('继续') }}</button></div>
        </form>
      </div>
    </section>
  </div>
</template>
<script setup>
import { t } from '../i18n.js'
import LanguageSelect from '../components/LanguageSelect.vue'
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, acceptSession } from '../api'
import Notice from '../components/Notice.vue'
const router = useRouter()
const step = ref(1), busy = ref(false), error = ref(''), confirmation = ref('')
const form = reactive({ setup_token: '', pg_host: '127.0.0.1', pg_port: 5432, pg_admin_user: 'postgres', pg_admin_password: '', auth_database: 'postgres', public_host: '', public_port: 0, sslmode: 'prefer', pg_sslrootcert: '', pg_sslcert: '', pg_sslkey: '', public_sslrootcert: '', public_sslcert: '', public_sslkey: '', initial_database: 'oak_projects', admin_username: 'admin', admin_password: '' })
async function next() {
  error.value = ''
  if (step.value < 3) { step.value++; return }
  if (form.admin_password !== confirmation.value) { error.value = '两次输入的管理密码不一致'; return }
  busy.value = true
  try { acceptSession(await api('/api/v1/setup', { method: 'POST', body: JSON.stringify(form) })); router.push('/account') }
  catch (e) { error.value = e.message }
  finally { busy.value = false }
}
</script>
