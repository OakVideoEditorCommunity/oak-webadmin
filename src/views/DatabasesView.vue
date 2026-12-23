<template>
  <div>
    <header class="page-head"><div><p class="eyebrow">POSTGRESQL LIBRARIES</p><h1>数据库</h1><p>创建项目库、统一执行版本迁移，并配置用户和用户组授权。</p></div><div><button class="button secondary" style="margin-right:8px" @click="sync">同步权限</button><button class="button" @click="createOpen=true">＋ 创建数据库</button></div></header>
    <Notice :message="notice.message" :type="notice.type" dismissible @close="notice.message=''" />
    <section class="card table-wrap"><table><thead><tr><th>数据库</th><th>结构版本</th><th>状态</th><th>创建时间</th><th style="text-align:right">操作</th></tr></thead><tbody><tr v-for="db in databases" :key="db.name"><td><div class="cell-user"><div class="db-icon" style="margin:0">▤</div><strong>{{ db.name }}</strong></div></td><td>v{{ db.schema_version }} <span class="help">/ v{{ latest }}</span></td><td><span class="badge" :class="db.schema_version===latest?'green':'gold'">{{ db.schema_version===latest?'已就绪':'需要迁移' }}</span></td><td>{{ formatDate(db.created_at) }}</td><td><div class="row-actions"><button class="button ghost small" @click="openGrants(db)">访问授权</button><button v-if="db.schema_version!==latest" class="button secondary small" @click="migrate(db)">执行迁移</button></div></td></tr></tbody></table><div v-if="!databases.length" class="empty"><strong>还没有项目数据库</strong>创建后，控制面会执行 Quercus 五张表的版本 1 迁移。</div></section>
    <section class="card"><h3>迁移边界</h3><p class="help">Oak 和 Quercus 客户端只校验结构，不执行迁移。控制面按版本顺序升级五张项目表；普通用户只能读写业务表和项目 ID 序列，不能读取版本表或修改结构。</p></section>
    <Modal :open="createOpen" title="创建项目数据库" @close="createOpen=false"><form @submit.prevent="create"><div class="field"><label>数据库名称</label><input v-model.trim="name" required pattern="[a-z][a-z0-9_]*" maxlength="63" placeholder="例如 oak_feature" /><p class="help">以小写字母开头，仅包含小写字母、数字和下划线。创建后立即执行最新迁移。</p></div><div class="actions"><button type="button" class="button secondary" @click="createOpen=false">取消</button><button class="button" :disabled="busy">{{ busy?'创建并迁移中…':'创建数据库' }}</button></div></form></Modal>
    <Modal :open="!!grantsTarget" :title="`访问授权 · ${grantsTarget?.name || ''}`" @close="grantsTarget=null"><p class="help" style="margin-bottom:20px">管理员始终拥有全部项目库权限。普通用户的有效权限为直接授权与用户组授权的并集。</p><div class="form-section" style="margin-top:0"><h3>直接授权用户</h3><div class="check-grid"><label v-for="user in users" :key="user.username" class="check-row"><input v-model="grants.users" type="checkbox" :value="user.username" />{{ user.username }}<span v-if="user.is_admin" class="badge green">管理员</span></label></div></div><div class="form-section"><h3>授权用户组</h3><div class="check-grid"><label v-for="group in groups" :key="group.name" class="check-row"><input v-model="grants.groups" type="checkbox" :value="group.name" />{{ group.name }}</label></div></div><div class="actions"><button class="button secondary" @click="grantsTarget=null">取消</button><button class="button" :disabled="busy" @click="saveGrants">保存并同步权限</button></div></Modal>
  </div>
</template>
<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../api'
import Notice from '../components/Notice.vue'
import Modal from '../components/Modal.vue'
const databases=ref([]),latest=ref(1),users=ref([]),groups=ref([]),createOpen=ref(false),name=ref(''),busy=ref(false),grantsTarget=ref(null),grants=reactive({users:[],groups:[]}),notice=reactive({message:'',type:'success'})
function flash(message,type='success'){notice.message=message;notice.type=type}
async function load(){try{const result=await api('/api/v1/admin/databases');databases.value=result.databases;latest.value=result.latest_schema_version}catch(e){flash(e.message,'error')}}
async function create(){busy.value=true;try{await api('/api/v1/admin/databases',{method:'POST',body:JSON.stringify({name:name.value})});createOpen.value=false;flash(`数据库 ${name.value} 已创建并完成迁移`);name.value='';await load()}catch(e){flash(e.message,'error')}finally{busy.value=false}}
async function migrate(db){busy.value=true;try{await api(`/api/v1/admin/databases/${db.name}/migrate`,{method:'POST'});flash(`${db.name} 已迁移到最新结构`);await load()}catch(e){flash(e.message,'error')}finally{busy.value=false}}
async function sync(){busy.value=true;try{await api('/api/v1/admin/sync',{method:'POST'});flash('PostgreSQL 角色成员关系已同步')}catch(e){flash(e.message,'error')}finally{busy.value=false}}
async function openGrants(db){try{const [g,u,gs]=await Promise.all([api(`/api/v1/admin/databases/${db.name}/grants`),api('/api/v1/admin/users'),api('/api/v1/admin/groups')]);grants.users=g.users;grants.groups=g.groups;users.value=u.users;groups.value=gs.groups;grantsTarget.value=db}catch(e){flash(e.message,'error')}}
async function saveGrants(){busy.value=true;try{await api(`/api/v1/admin/databases/${grantsTarget.value.name}/grants`,{method:'PUT',body:JSON.stringify(grants)});grantsTarget.value=null;flash('授权已保存并同步到 PostgreSQL')}catch(e){flash(e.message,'error')}finally{busy.value=false}}
function formatDate(value){return new Date(value).toLocaleDateString('zh-CN')}
onMounted(load)
</script>
