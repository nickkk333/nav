import { defineStore } from 'pinia'
import { ref } from 'vue'
import { fetchList } from '../api'
import { useAuthStore } from './auth'
import { setCustomDefaultLogo } from '../utils/check'
import { DEFAULT_CARDS_PER_ROW } from '../utils/setting'
import { DEFAULT_CARD_SHOW_DURATION } from '../utils/theme'
import type { HomeData, Setting, SiteConfig, Tool } from '../types'

const defaultSetting: Setting = {
  id: 0,
  favicon: 'favicon.ico',
  title: 'Nav',
  govRecord: '',
  logo192: 'logo192.png',
  logo512: 'logo512.png',
  hideAdmin: false,
  hideGithub: false,
  hideMemo: false,
  hideCatelogNav: false,
  jumpTargetBlank: true,
  backgroundImage: '',
  useBingWallpaper: true,
  saveBingWallpaper: false,
  defaultLogo: '',
  defaultSearchEngine: 0,
  colorTheme: 'auto',
  cardShowDuration: DEFAULT_CARD_SHOW_DURATION,
  memoFileDir: '',
}

const defaultSiteConfig: SiteConfig = {
  id: 0,
  noImageMode: false,
  compactMode: false,
  cardsPerRow: DEFAULT_CARDS_PER_ROW,
  adminHiddenColumns: '',
}

export const useSiteStore = defineStore('site', () => {
  const data = ref<HomeData>({
    tools: [],
    catelogs: [],
    setting: { ...defaultSetting },
    siteConfig: { ...defaultSiteConfig },
    user: { id: 0, name: '', role: 'user' },
  })
  const loading = ref(false)

  /** 用新的工具列表覆盖本地数据（首页拖拽排序 / 右键删除后即时刷新界面） */
  const setTools = (tools: Tool[]) => {
    data.value = { ...data.value, tools }
  }

  const load = async () => {
    loading.value = true
    try {
      const res = await fetchList()
      const setting = { ...defaultSetting, ...(res?.setting ?? {}) }
      // 同步后台上传的默认图标：卡片没配图标时用它显示，没上传时用名称首字符占位（见 utils/check.ts）
      setCustomDefaultLogo(setting.defaultLogo)
      data.value = {
        tools: res?.tools ?? [],
        catelogs: res?.catelogs ?? [],
        setting,
        siteConfig: { ...defaultSiteConfig, ...(res?.siteConfig ?? {}) },
        user: res?.user ?? { id: 0, name: '', role: 'user' },
      }
      if (data.value.user.id) {
        useAuthStore().setUser(data.value.user)
      }
      return data.value
    } finally {
      loading.value = false
    }
  }

  return { data, loading, load, setTools }
})
