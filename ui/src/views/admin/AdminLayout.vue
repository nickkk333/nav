<template>
  <el-container class="admin-layout">
    <el-header class="admin-header">
      <div class="admin-header-title">Nav 管理系统</div>
      <div class="admin-header-actions">
        <span v-if="auth.user" class="admin-current-user">
          {{ auth.user.name }}
          <el-tag v-if="auth.isAdmin" size="small" type="success" effect="plain">管理员</el-tag>
        </span>
        <el-button link :icon="HomeFilled" @click="router.push('/')">返回主页</el-button>
        <el-button link @click="handleLogout">
          <template #icon>
            <svg
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.8"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
              <path d="M16 17l5-5-5-5" />
              <path d="M21 12H9" />
            </svg>
          </template>
          退出登录
        </el-button>
        <el-button link :icon="InfoFilled" @click="router.push('/about')">关于应用</el-button>
      </div>
    </el-header>
    <div class="admin-body">
      <div
        ref="asideRef"
        class="admin-aside"
        :style="isMobile ? undefined : { width: collapsed ? '64px' : '200px' }"
      >
        <!-- 手机上侧边栏改为顶部横向分类栏（可左右滑动），内容区占满整宽 -->
        <el-menu
          class="admin-menu"
          :default-active="activeMenu"
          :mode="isMobile ? 'horizontal' : 'vertical'"
          :collapse="!isMobile && collapsed"
          :collapse-transition="false"
          :ellipsis="false"
          router
        >
          <el-menu-item v-for="item in menus" :key="item.path" :index="item.path">
            <el-icon><component :is="item.icon" /></el-icon>
            <template #title>{{ item.label }}</template>
          </el-menu-item>
        </el-menu>
        <el-button v-if="!isMobile" class="collapse-btn" circle size="small" @click="toggleCollapse">
          <el-icon>
            <component :is="collapsed ? DArrowRight : DArrowLeft" />
          </el-icon>
        </el-button>
      </div>
      <div class="admin-main">
        <router-view />
      </div>
    </div>
  </el-container>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Box,
  Collection,
  DArrowLeft,
  DArrowRight,
  HomeFilled,
  InfoFilled,
  Key,
  Search,
  Setting,
  UserFilled,
} from '@element-plus/icons-vue'
import { logout } from '../../api'
import { useAdminStore } from '../../stores/admin'
import { useAuthStore } from '../../stores/auth'
import { useTableColumnsStore } from '../../stores/tableColumns'
import { useIsMobile } from '../../composables/useIsMobile'

const COLLAPSE_KEY = 'admin-sidebar-collapsed'

/** 菜单按角色显示：用户管理只有管理员能看（路由里也有同样的限制） */
const menus = computed(() => {
  const list = [
    { key: 'tools', path: '/admin/tools', label: '工具管理', icon: Box },
    { key: 'categories', path: '/admin/categories', label: '分类管理', icon: Collection },
    { key: 'search-engines', path: '/admin/search-engines', label: '搜索引擎管理', icon: Search },
    { key: 'api-token', path: '/admin/api-token', label: 'API Token', icon: Key },
  ]
  if (auth.isAdmin) {
    list.push({ key: 'users', path: '/admin/users', label: '用户管理', icon: UserFilled })
  }
  list.push({ key: 'settings', path: '/admin/settings', label: '系统设置', icon: Setting })
  return list
})

const route = useRoute()
const router = useRouter()
const adminStore = useAdminStore()
const auth = useAuthStore()
/** 手机布局：侧边栏改为顶部横向导航，且不支持折叠 */
const isMobile = useIsMobile()

const collapsed = ref(localStorage.getItem(COLLAPSE_KEY) === 'true')
const activeMenu = computed(() => route.path)

/** 手机上的横向导航：把当前菜单项滚动到可见区域（靠后的菜单项默认会被挡在屏幕外） */
const asideRef = ref<HTMLElement>()
const scrollActiveMenuIntoView = () => {
  const menu = asideRef.value?.querySelector<HTMLElement>('.admin-menu')
  const active = menu?.querySelector<HTMLElement>('.el-menu-item.is-active')
  if (!menu || !active) {
    return
  }
  const menuRect = menu.getBoundingClientRect()
  const activeRect = active.getBoundingClientRect()
  // 让当前项居中显示：差值加上已滚动的距离，就是目标 scrollLeft
  const delta = activeRect.left - menuRect.left - (menuRect.width - activeRect.width) / 2
  menu.scrollTo({ left: Math.max(0, menu.scrollLeft + delta), behavior: 'smooth' })
}

watch(
  [() => route.path, isMobile],
  async () => {
    if (!isMobile.value) {
      return
    }
    await nextTick()
    // el-menu 的选中态是内部 watch 更新的，稍等一帧再滚动，避免还拿不到 is-active
    window.setTimeout(scrollActiveMenuIntoView, 80)
  },
  { immediate: true }
)

const toggleCollapse = () => {
  collapsed.value = !collapsed.value
  localStorage.setItem(COLLAPSE_KEY, String(collapsed.value))
}

const handleLogout = async () => {
  try {
    // 让服务端清掉图片 / 附件鉴权用的 Cookie
    await logout()
  } catch {
    // 网络异常也照常退出本地登录态
  }
  localStorage.removeItem('_token')
  localStorage.removeItem('_user')
  adminStore.reset()
  auth.reset()
  router.replace('/login')
}

// ==================== 表格列配置：按用户保存在服务端 ====================
// 列配置存服务端（每个用户一份），进入后台以及切回本设备（标签页重新可见 / 窗口重新获得焦点）时重新拉取，
// 这样同一用户在其他设备上的改动会自动生效；只刷新列配置，不动表格里尚未保存的行编辑
const tableColumns = useTableColumnsStore()
const syncTableColumns = () => {
  void tableColumns.refresh()
}
const onVisibilityChange = () => {
  if (document.visibilityState === 'visible') syncTableColumns()
}
onMounted(async () => {
  await auth.load()
  syncTableColumns()
  document.addEventListener('visibilitychange', onVisibilityChange)
  window.addEventListener('focus', syncTableColumns)
})
onUnmounted(() => {
  document.removeEventListener('visibilitychange', onVisibilityChange)
  window.removeEventListener('focus', syncTableColumns)
})
</script>
