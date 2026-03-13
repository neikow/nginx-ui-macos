import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import './style.css'

// Views
import DashboardView from './views/DashboardView.vue'
import HostsView from './views/HostsView.vue'
import CertsView from './views/CertsView.vue'
import AclView from './views/AclView.vue'
import UsersView from './views/UsersView.vue'
import SettingsView from './views/SettingsView.vue'
import LoginView from './views/LoginView.vue'
import { useAuthStore } from './stores/auth'

const pinia = createPinia()

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', redirect: '/dashboard' },
    { path: '/login', component: LoginView, meta: { public: true } },
    { path: '/dashboard', component: DashboardView },
    { path: '/hosts', component: HostsView },
    { path: '/certs', component: CertsView },
    { path: '/acl', component: AclView },
    { path: '/users', component: UsersView, meta: { admin: true } },
    { path: '/settings', component: SettingsView, meta: { admin: true } },
  ],
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (!auth.user && !to.meta.public) {
    await auth.fetchMe().catch(() => null)
    if (!auth.user) return '/login'
  }
  if (to.meta.admin && auth.user?.role !== 'admin') return '/dashboard'
})

const app = createApp(App)
app.use(pinia)
app.use(router)
app.mount('#app')
