import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { fetchMe } from '../api'
import type { User } from '../types'

// 当前登录用户：主页与后台共用。
// 用户名、角色以服务端 /api/me 为准（不信任本地缓存的角色，权限始终由服务端再校验一遍）
export const useAuthStore = defineStore('auth', () => {
  const user = ref<User | null>(null)
  const loaded = ref(false)

  const isAdmin = computed(() => user.value?.role === 'admin')

  /** 加载当前用户；已加载过直接返回（登录失效时由接口拦截器统一回登录页） */
  const load = async (force = false) => {
    if (loaded.value && !force) {
      return user.value
    }
    try {
      user.value = await fetchMe()
      window.localStorage.setItem('_user', JSON.stringify(user.value))
    } catch {
      user.value = null
    } finally {
      loaded.value = true
    }
    return user.value
  }

  /** 登录成功后写入当前用户 */
  const setUser = (value: User) => {
    user.value = value
    loaded.value = true
    window.localStorage.setItem('_user', JSON.stringify(value))
  }

  /** 退出登录：清掉本地登录态 */
  const reset = () => {
    user.value = null
    loaded.value = false
    window.localStorage.removeItem('_user')
  }

  /** 是否可管理某条数据：管理员可以管理全部，普通用户只能管理自己的（归属 0 是管理员共享的） */
  const canManage = (ownerId: number) => isAdmin.value || ownerId === user.value?.id

  return { user, loaded, isAdmin, load, setUser, reset, canManage }
})
