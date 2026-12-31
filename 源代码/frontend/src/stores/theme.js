import { ref } from 'vue'

const KEY = 'cm-theme'

/** 全局暗色状态；index.html 的内联脚本已做首屏防闪烁，这里接管后续切换。 */
export const isDark = ref(false)

function systemDark() {
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? false
}

export function applyTheme(dark) {
  isDark.value = dark
  const el = document.documentElement
  el.dataset.theme = dark ? 'dark' : 'light'
  el.classList.toggle('dark', dark) // element-plus 暗色变量挂在 html.dark 上
}

export function initTheme() {
  const saved = localStorage.getItem(KEY)
  applyTheme(saved ? saved === 'dark' : systemDark())
}

export function toggleTheme() {
  const next = !isDark.value
  localStorage.setItem(KEY, next ? 'dark' : 'light')
  applyTheme(next)
}
