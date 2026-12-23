<template>
  <div>
    <header class="page-head"><div><p class="eyebrow">TEAM STRUCTURE</p><h1>用户组</h1><p>按团队组织成员，再为整个用户组授予项目库权限。</p></div><button class="button" @click="modal=true">＋ 创建用户组</button></header>
    <Notice :message="notice.message" :type="notice.type" dismissible @close="notice.message=''" />
    <section class="card table-wrap"><table><thead><tr><th>用户组</th><th>成员</th><th>成员数</th><th style="text-align:right">操作</th></tr></thead><tbody><tr v-for="group in groups" :key="group.name"><td><strong>{{ group.name }}</strong></td><td><div class="tag-list"><span v-for="member in group.members" :key="member" class="badge">{{ member }}</span><span v-if="!group.members.length" class="help">暂无成员</span></div></td><td>{{ group.members.length }}</td><td><div class="row-actions"><button class="button ghost small" style="color:var(--danger)" @click="target=group">删除</button></div></td></tr></tbody></table><div v-if="!groups.length" class="empty"><strong>还没有用户组</strong>创建用户组后，可在用户页面分配成员。</div></section>
    <Modal :open="modal" title="创建用户组" @close="modal=false"><form @submit.prevent="create"><div class="field"><label>用户组名称</label><input v-model.trim="name" required minlength="2" maxlength="48" placeholder="例如 后期制作" /><p class="help">以字母开头，可包含字母、数字、空格、点、横线和下划线。</p></div><div class="actions"><button type="button" class="button secondary" @click="modal=false">取消</button><button class="button" :disabled="busy">创建</button></div></form></Modal>
    <Modal :open="!!target" title="删除用户组" @close="target=null"><p>删除 <strong>{{ target?.name }}</strong> 后，成员将失去通过该组继承的项目库权限；用户账号本身保留。</p><div class="actions"><button class="button secondary" @click="target=null">取消</button><button class="button danger" :disabled="busy" @click="remove">删除用户组</button></div></Modal>
  </div>
</template>
<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../api'
import Notice from '../components/Notice.vue'
import Modal from '../components/Modal.vue'
const groups=ref([]),modal=ref(false),name=ref(''),busy=ref(false),target=ref(null),notice=reactive({message:'',type:'success'})
function flash(message,type='success'){notice.message=message;notice.type=type}
async function load(){try{groups.value=(await api('/api/v1/admin/groups')).groups}catch(e){flash(e.message,'error')}}
async function create(){busy.value=true;try{await api('/api/v1/admin/groups',{method:'POST',body:JSON.stringify({name:name.value})});name.value='';modal.value=false;flash('用户组已创建');await load()}catch(e){flash(e.message,'error')}finally{busy.value=false}}
async function remove(){busy.value=true;try{await api(`/api/v1/admin/groups/${encodeURIComponent(target.value.name)}`,{method:'DELETE'});target.value=null;flash('用户组已删除，相关授权已同步');await load()}catch(e){flash(e.message,'error')}finally{busy.value=false}}
onMounted(load)
</script>
