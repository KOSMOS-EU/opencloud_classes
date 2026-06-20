import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import Login from './views/Login.vue'
import Dashboard from './views/Dashboard.vue'
import AdminLogin from './views/AdminLogin.vue'
import AdminDashboard from './views/AdminDashboard.vue'
import ScreencastViewer from './views/ScreencastViewer.vue'
import ScreencastCaster from './views/ScreencastCaster.vue'
import ThemaView from './views/ThemaView.vue'
import { useAuthStore } from './stores/auth'
import { useAdminStore } from './stores/admin'

const routes = [
  { path: '/portal/', redirect: '/portal/login' },
  { path: '/portal/login', component: Login },
  { path: '/portal/dashboard', component: Dashboard, meta: { requiresAuth: true } },
  { path: '/portal/thema/:distributionId', component: ThemaView, meta: { requiresAuth: true } },
  // Screencast viewer (no auth required, uses room code)
  { path: '/portal/screencast/:roomCode', component: ScreencastViewer },
  // Screencast caster (for teachers)
  { path: '/portal/screencast/:roomCode/cast', component: ScreencastCaster },
  // Admin routes
  { path: '/portal/admin', redirect: '/portal/admin/login' },
  { path: '/portal/admin/login', component: AdminLogin },
  { path: '/portal/admin/dashboard', component: AdminDashboard, meta: { requiresAdmin: true } },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.beforeEach((to, from, next) => {
  const auth = useAuthStore()
  const admin = useAdminStore()

  // Admin routes
  if (to.meta.requiresAdmin && !admin.isAuthenticated) {
    next('/portal/admin/login')
  } else if (to.path === '/portal/admin/login' && admin.isAuthenticated) {
    next('/portal/admin/dashboard')
  }
  // Student routes
  else if (to.meta.requiresAuth && !auth.isAuthenticated) {
    next('/portal/login')
  } else if (to.path === '/portal/login' && auth.isAuthenticated) {
    next('/portal/dashboard')
  } else {
    next()
  }
})

const app = createApp(App)
app.use(createPinia())
app.use(router)
app.mount('#app')
