import axios from 'axios'

const http = axios.create({
  baseURL: import.meta.env.VITE_API_BASE || '/api/v1',
  timeout: 15000,
})

http.interceptors.request.use((cfg) => {
  const token = localStorage.getItem('cm_token')
  if (token) cfg.headers.Authorization = `Bearer ${token}`
  return cfg
})

http.interceptors.response.use(
  (res) => {
    if (res.config.responseType === 'blob') return res
    const body = res.data
    if (body && typeof body.code === 'number' && body.code !== 0) {
      const err = new Error(body.message || '请求失败')
      err.code = body.code
      err.status = res.status
      throw err
    }
    return body?.data
  },
  (error) => {
    const body = error.response?.data
    const err = new Error(body?.message || error.message || '网络异常')
    err.code = body?.code
    err.status = error.response?.status
    throw err
  },
)

export default http
