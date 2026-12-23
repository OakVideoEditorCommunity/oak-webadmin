import { createRouter, createWebHistory } from 'vue-router'
import { state, bootstrap } from './api'
import SetupView from './views/SetupView.vue'
import LoginView from './views/LoginView.vue'
import AccountView from './views/AccountView.vue'
import UsersView from './views/UsersView.vue'
import GroupsView from './views/GroupsView.vue'
import DatabasesView from './views/DatabasesView.vue'

const routes = [
  { path: '/setup', component: SetupView, meta: { public: true } },
  { path: '/login', component: LoginView, meta: { public: true } },
  { path: '/', redirect: '/account' },
  { path: '/account', component: AccountView },
  { path: '/users', component: UsersView, meta: { admin: true } },
  { path: '/groups', component: GroupsView, meta: { admin: true } },
  { path: '/databases', component: DatabasesView, meta: { admin: true } },
  { path: '/:pathMatch(.*)*', redirect: '/account' },
]

const router = createRouter({ history: createWebHistory(), routes })
let loading
router.beforeEach(async (to) => {
  if (!state.ready) {
    loading ||= bootstrap().finally(() => { loading = null })
    await loading
  }
  if (!state.initialized && to.path !== '/setup') return '/setup'
  if (state.initialized && to.path === '/setup') return state.user ? '/account' : '/login'
  if (!to.meta.public && !state.user) return '/login'
  if (to.path === '/login' && state.user) return '/account'
  if (to.meta.admin && !state.user?.is_admin) return '/account'
})
export default router
