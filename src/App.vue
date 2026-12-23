<template>
  <div v-if="!state.ready" class="boot"><div class="brand-mark">O</div><p>正在连接控制面…</p></div>
  <RouterView v-else-if="isPublic" />
  <div v-else class="app-shell">
    <aside class="sidebar">
      <RouterLink class="brand" to="/account"><span class="brand-mark">O</span><span>Oak<small>项目库控制面</small></span></RouterLink>
      <nav>
        <RouterLink to="/account"><span class="nav-icon">◎</span>我的项目库</RouterLink>
        <template v-if="state.user?.is_admin">
          <div class="nav-section">管理</div>
          <RouterLink to="/users"><span class="nav-icon">♙</span>用户</RouterLink>
          <RouterLink to="/groups"><span class="nav-icon">◫</span>用户组</RouterLink>
          <RouterLink to="/databases"><span class="nav-icon">▤</span>数据库</RouterLink>
        </template>
      </nav>
      <div class="sidebar-foot">
        <div class="avatar">{{ state.user?.username.slice(0, 1).toUpperCase() }}</div>
        <div class="identity"><strong>{{ state.user?.username }}</strong><span>{{ state.user?.is_admin ? '管理员' : '项目成员' }}</span></div>
        <button class="icon-button" title="退出登录" @click="signOut">↪</button>
      </div>
    </aside>
    <main class="main"><RouterView /></main>
  </div>
</template>
<script setup>
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { state, logout } from './api'
const route = useRoute()
const router = useRouter()
const isPublic = computed(() => route.meta.public)
async function signOut() { await logout(); router.push('/login') }
</script>
