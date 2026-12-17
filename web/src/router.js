import { createRouter, createWebHistory } from 'vue-router'
import { isDesktop } from './lib/platform.js'
const LoginPage = () => import('./pages/LoginPage.vue')
const OverviewPage = () => import('./pages/OverviewPage.vue')
const AccountsPage = () => import('./pages/AccountsPage.vue')
const AutomationPage = () => import('./pages/AutomationPage.vue')
const MailPage = () => import('./pages/MailPage.vue')
const MailHistoryPage = () => import('./pages/MailHistoryPage.vue')
const ActivityPage = () => import('./pages/ActivityPage.vue')
const AdminPage = () => import('./pages/AdminPage.vue')
const NotFoundPage = () => import('./pages/NotFoundPage.vue')

const router = createRouter({
  history: createWebHistory(),
  routes: [
    ...(isDesktop
      ? [{ path: '/', redirect: { name: 'overview' } }, { path: '/mytx', redirect: { name: 'overview' } }]
      : [{ path: '/mytx', name: 'login', component: LoginPage }]),
    { path: '/mytx/overview', name: 'overview', component: OverviewPage },
    { path: '/mytx/accounts', name: 'accounts', component: AccountsPage },
    { path: '/mytx/automation', name: 'automation', component: AutomationPage },
    { path: '/mytx/mail', name: 'mail', component: MailPage },
    { path: '/mytx/mail-history', name: 'mail-history', component: MailHistoryPage },
    { path: '/mytx/activity', name: 'activity', component: ActivityPage },
    ...(isDesktop
      ? [{ path: '/mytx/admin', redirect: { name: 'overview' } }]
      : [{ path: '/mytx/admin', name: 'admin', component: AdminPage }]),
    { path: '/:pathMatch(.*)*', name: 'not-found', component: NotFoundPage },
  ],
})

router.beforeEach((to) => {
  if (to.name === 'not-found') return true
  if (isDesktop) return true
  const signedIn = Boolean(localStorage.getItem('signweb_session'))
  if (to.name === 'login' && signedIn) return { name: 'overview' }
  if (to.name !== 'login' && !signedIn) return { name: 'login' }
  return true
})

export default router
