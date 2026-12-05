/**
 * 登录态存储：
 * - 勾选「保持登录」时 token 存 localStorage，7 天内重新打开浏览器仍免登录；
 * - 未勾选时 token 同样存 localStorage（多标签页共享），同时写一个浏览器会话 cookie，
 *   关闭浏览器后 session cookie 失效，下次启动会清掉 token，需要重新登录。
 *
 * 另外统一在这里校验 JWT 的 exp，避免路由守卫把过期 token 当成已登录。
 */

const TOKEN_KEY = '_token'
const REMEMBER_KEY = '_token_remember'
const SESSION_COOKIE = 'nav_session'

/** 写入浏览器会话 cookie（不设置过期时间，关闭浏览器后失效） */
const markBrowserSession = () => {
  document.cookie = `${SESSION_COOKIE}=1; path=/; SameSite=Lax`
}

/** 是否仍处于同一个浏览器会话（会话 cookie 还在） */
const hasBrowserSession = () => {
  return document.cookie.split(';').some((item) => item.trim() === `${SESSION_COOKIE}=1`)
}

const decodeJwtPayload = (token: string): Record<string, unknown> | null => {
  const part = token.split('.')[1]
  if (!part) {
    return null
  }
  try {
    // JWT 使用 base64url，需要转回标准 base64 并补齐 padding
    const base64 = part.replace(/-/g, '+').replace(/_/g, '/')
    const padded = base64.padEnd(base64.length + ((4 - (base64.length % 4)) % 4), '=')
    const binary = atob(padded)
    const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0))
    return JSON.parse(new TextDecoder().decode(bytes)) as Record<string, unknown>
  } catch {
    return null
  }
}

/** token 是否已过期（解析失败按过期处理，避免放行异常 token） */
export const isTokenExpired = (token: string): boolean => {
  const payload = decodeJwtPayload(token)
  if (!payload) {
    return true
  }
  const exp = payload.exp
  if (typeof exp === 'number') {
    return exp * 1000 <= Date.now()
  }
  // 没有 exp 的 token 无法判断有效期，交给服务端校验
  return false
}

/** 当前登录 token（localStorage 中共享给所有标签页） */
export const getAuthToken = (): string | null => localStorage.getItem(TOKEN_KEY)

/** 保存登录 token；remember 为 true 时 7 天内免登录，否则仅当前浏览器会话有效 */
export const setAuthToken = (token: string, remember: boolean) => {
  localStorage.setItem(TOKEN_KEY, token)
  if (remember) {
    localStorage.setItem(REMEMBER_KEY, '1')
    return
  }
  localStorage.removeItem(REMEMBER_KEY)
  markBrowserSession()
}

/** 清除登录态 */
export const clearAuthToken = () => {
  localStorage.removeItem(TOKEN_KEY)
  localStorage.removeItem(REMEMBER_KEY)
  document.cookie = `${SESSION_COOKIE}=; path=/; Max-Age=0`
}

/** 启动时清理失效登录态：过期 token 或已关闭浏览器后的「非保持登录」token */
export const initAuth = () => {
  const token = getAuthToken()
  if (!token) {
    return
  }
  const remember = localStorage.getItem(REMEMBER_KEY) === '1'
  if ((!remember && !hasBrowserSession()) || isTokenExpired(token)) {
    clearAuthToken()
  }
}

/** 是否已登录（token 存在且未过期） */
export const isLogin = () => {
  const token = getAuthToken()
  if (!token) {
    return false
  }
  if (isTokenExpired(token)) {
    clearAuthToken()
    return false
  }
  return true
}

/** 当前登录用户是否管理员（取 JWT 里的 role，仅用于前端入口显隐；真正的权限由后端校验） */
export const isAdminLogin = () => {
  const token = getAuthToken()
  if (!token) {
    return false
  }
  const payload = decodeJwtPayload(token)
  return payload?.role === 'admin'
}
