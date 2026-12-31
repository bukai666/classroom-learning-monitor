import { defineStore } from 'pinia'
import http from '../api/http'

function readUser() {
  try {
    return JSON.parse(localStorage.getItem('cm_user') || 'null')
  } catch {
    return null
  }
}

export const useAuth = defineStore('auth', {
  state: () => ({
    token: localStorage.getItem('cm_token') || '',
    role: localStorage.getItem('cm_role') || '',
    user: readUser(),
  }),
  actions: {
    persist(pair) {
      this.token = pair.access_token
      this.role = pair.role
      this.user = pair.user
      localStorage.setItem('cm_token', pair.access_token)
      localStorage.setItem('cm_role', pair.role)
      localStorage.setItem('cm_user', JSON.stringify(pair.user || {}))
    },
    async loginPassword(login_name, password) {
      this.persist(await http.post('/auth/login/password', { login_name, password }))
    },
    // 学号登录：科大统一身份认证直登（与课表导入同一套账密）。
    // 认证要访问学校服务，超时单独放宽到 40s。教务链路由后端默认（jw）。
    async loginUSTC(username, password) {
      const pair = await http.post('/auth/login/ustc', { username, password }, { timeout: 40000 })
      this.persist(pair)
      return pair
    },
    async sendSMS(phone) {
      return http.post('/auth/sms/send', { phone })
    },
    async loginSMS(phone, code) {
      this.persist(await http.post('/auth/login/sms', { phone, code }))
    },
    sendEmailCode(email, purpose = 'login') {
      return http.post('/auth/email/send', { email, purpose })
    },
    async loginEmail(email, code) {
      this.persist(await http.post('/auth/login/email', { email, code }))
    },
    bindEmail(email, code) {
      return http.post('/auth/email/bind', { email, code })
    },
    unbindEmail() {
      return http.delete('/auth/email')
    },
    startOAuth(provider, query = {}) {
      const q = new URLSearchParams()
      Object.entries(query).forEach(([k, v]) => {
        if (v) q.set(k, v)
      })
      window.location.href = `/api/v1/auth/oauth/${provider}/start?${q.toString()}`
    },
    async loginOAuth(provider, login_name = '', role = '') {
      this.startOAuth(provider, { mode: 'login', login_name, role })
    },
    async bindOAuth(login_name, password, provider, openid) {
      this.persist(await http.post('/auth/oauth/bind', { login_name, password, provider, openid }))
    },
    async fetchProfile() {
      const me = await http.get('/auth/me')
      this.user = { ...(this.user || {}), ...me }
      localStorage.setItem('cm_user', JSON.stringify(this.user || {}))
      return me
    },
    bindMe(provider) {
      return http.post('/auth/oauth/bind-me', { provider })
    },
    unbindOAuth(provider) {
      return http.delete(`/auth/oauth/${provider}`)
    },
    changePassword(old_password, new_password) {
      return http.post('/auth/password', { old_password, new_password })
    },
    home() {
      if (this.role === 'teacher') return '/teacher/dashboard'
      if (this.role === 'admin') return '/admin/users'
      return '/student/feedback'
    },
    logout() {
      this.token = ''
      this.role = ''
      this.user = null
      localStorage.removeItem('cm_token')
      localStorage.removeItem('cm_role')
      localStorage.removeItem('cm_user')
    },
  },
})
