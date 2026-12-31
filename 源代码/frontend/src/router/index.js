import { createRouter, createWebHistory } from 'vue-router'
import { useAuth } from '../stores/auth'
import LoginView from '../views/LoginView.vue'

const routes = [
  { path: '/', redirect: '/login' },
  { path: '/login', component: LoginView },
  { path: '/oauth-gate/:provider', component: () => import('../views/oauth/OAuthGateView.vue') },
  { path: '/oauth-done', component: () => import('../views/oauth/OAuthDoneView.vue') },
  { path: '/403', component: () => import('../views/ForbiddenView.vue') },
  {
    path: '/student',
    component: () => import('../layouts/StudentLayout.vue'),
    meta: { role: 'student' },
    redirect: '/student/feedback',
    children: [
      { path: 'feedback', component: () => import('../views/student/FeedbackView.vue') },
      { path: 'timetable', component: () => import('../views/student/TimetableView.vue') },
      { path: 'discuss', component: () => import('../views/student/DiscussView.vue') },
      { path: 'notes', component: () => import('../views/student/NotesView.vue') },
      { path: 'analytics', component: () => import('../views/student/AnalyticsView.vue') },
      { path: 'quiz', component: () => import('../views/student/QuizView.vue') },
      { path: 'profile', component: () => import('../views/profile/ProfileView.vue') },
    ],
  },
  {
    path: '/teacher',
    component: () => import('../layouts/DeskLayout.vue'),
    meta: { role: 'teacher' },
    redirect: '/teacher/dashboard',
    children: [
      { path: 'dashboard', component: () => import('../views/teacher/DashboardView.vue') },
      { path: 'history', component: () => import('../views/teacher/HistoryView.vue') },
      { path: 'discuss', component: () => import('../views/teacher/DiscussView.vue') },
      { path: 'quiz', component: () => import('../views/teacher/QuizView.vue') },
      { path: 'courses', redirect: '/teacher/dashboard' },
      { path: 'notes', component: () => import('../views/teacher/NotesView.vue') },
      { path: 'alerts', component: () => import('../views/teacher/AlertsView.vue') },
      { path: 'sessions', component: () => import('../views/teacher/SessionsView.vue') },
      { path: 'profile', component: () => import('../views/profile/ProfileView.vue') },
    ],
  },
  {
    path: '/admin',
    component: () => import('../layouts/DeskLayout.vue'),
    meta: { role: 'admin' },
    redirect: '/admin/users',
    children: [
      { path: 'users', component: () => import('../views/admin/UsersView.vue') },
      { path: 'settings', component: () => import('../views/admin/SettingsView.vue') },
      { path: 'org', component: () => import('../views/admin/OrgView.vue') },
      { path: 'profile', component: () => import('../views/profile/ProfileView.vue') },
    ],
  },
]

const router = createRouter({ history: createWebHistory(), routes })

router.beforeEach((to) => {
  let auth
  try {
    auth = useAuth()
  } catch {
    return to.path === '/login' ? true : '/login'
  }
  if (to.path === '/login' || to.path === '/oauth-done' || to.path.startsWith('/oauth-gate/')) return true
  if (!auth.token) return '/login'
  const need = to.matched.find((r) => r.meta.role)?.meta.role
  if (need && auth.role !== need) return '/403'
  return true
})

export default router
