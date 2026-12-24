<template>
  <div class="app">
    <div class="app-bg" :style="bgStyle" aria-hidden="true"></div>
    <div class="main" :class="{ 'hide-content': effectiveHide }">
      <div class="topbar">
        <SearchBar
          ref="searchBarRef"
          :model-value="searchText"
          :placeholder="searchBoxPlaceholder"
          :completion="domainCompletion"
          @update:model-value="onSearchInput"
          @search="onSearchSubmit"
        />
        <TagSelector
          v-if="showCatelogNav"
          :tags="tags"
          :curr-tag="currTag"
          @change="handleSetCurrTag"
        />
        <div v-if="editMode" class="edit-mode-bar">
          <span class="edit-mode-text">设置模式：拖动卡片排序；点右上角 × 删除自己的卡片，共享卡片只从你的默认页移除</span>
          <button type="button" class="edit-mode-done" @click="exitEditMode">完成</button>
        </div>
      </div>
      <div class="content-wraper">
        <div
          class="content cards"
          :class="{ 'compact-grid': siteConfig.compactMode, 'grouped-grid': groupByCatelog }"
          :style="gridStyle"
        >
          <Loading v-if="loading" />
          <div v-for="group in cardGroups" :key="group.key" class="cards-group-wraper">
            <div
              v-if="group.name || (showCatelogDividerPlaceholder && group.items.length)"
              class="cards-group-divider"
              aria-hidden="true"
            >
              <template v-if="group.name">
                <span class="cards-group-divider-line"></span>
                <span class="cards-group-divider-name">{{ displayCatelog(group.name) }}</span>
                <span class="cards-group-divider-line"></span>
              </template>
            </div>
            <div class="cards-group" :ref="(el) => setGroupEl(group.key, el)">
              <ToolCard
                v-for="item in group.items"
                :key="item.tool.id + '-' + item.index"
                :tool="item.tool"
                :index="item.index"
                :is-searching="isSearching"
                :no-image-mode="siteConfig.noImageMode"
                :compact-mode="siteConfig.compactMode"
                :editable="canEdit && item.tool.id > 0"
                :edit-mode="editMode"
                @click="handleCardClick"
                @contextmenu="handleCardContextMenu"
                @delete="handleDeleteCard"
                @longpress="enterEditMode"
              />
            </div>
          </div>
        </div>
        <div v-if="!loading && filteredData.length === 0" class="empty-tip">没有找到匹配的结果</div>
      </div>
      <div class="record-wraper">
        <a v-if="setting.govRecord" href="https://beian.miit.gov.cn" target="_blank" rel="noreferrer">{{ setting.govRecord }}</a>
      </div>
      <div class="float-actions" :class="{ 'rail-open': railOpen }">
        <ProductivityDock :show-memo="showMemo" />
        <GithubLink v-if="showGithub" />
        <AdminLink v-if="showAdmin" />
      </div>
    </div>
    <!-- 卡片右键菜单：设置 + 是否在默认页显示 -->
    <Teleport to="body">
      <div
        v-if="cardMenu.visible"
        class="card-context-menu"
        :style="{ left: `${cardMenu.x}px`, top: `${cardMenu.y}px` }"
        @pointerdown.stop
        @contextmenu.prevent
      >
        <button type="button" class="card-context-menu-item" @click="enterEditMode">
          <el-icon><Setting /></el-icon>
          <span>设置</span>
        </button>
        <button
          v-if="cardMenu.tool"
          type="button"
          class="card-context-menu-item"
          @click="handleMenuToggleDefault"
        >
          <el-icon><View v-if="!cardMenu.tool.showInDefault" /><Hide v-else /></el-icon>
          <span>{{ cardMenu.tool.showInDefault ? '从默认页移除' : '在默认页显示' }}</span>
        </button>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { CSSProperties } from 'vue'
import SearchBar from '../components/SearchBar.vue'
import TagSelector from '../components/TagSelector.vue'
import ToolCard from '../components/ToolCard.vue'
import GithubLink from '../components/GithubLink.vue'
import AdminLink from '../components/AdminLink.vue'
import Loading from '../components/Loading.vue'
import ProductivityDock from '../components/productivity/ProductivityDock.vue'
import { isTypingContext } from '../utils/keyboard'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Hide, Setting, View } from '@element-plus/icons-vue'
import {
  fetchBingWallpaperTitle,
  fetchDeleteTool,
  fetchSetToolShowInDefault,
  fetchUpdateUserToolsSort,
  showApiError,
} from '../api'
import { useCardSortable } from '../composables/useCardSortable'
import { useSiteStore } from '../stores/site'
import { useAuthStore } from '../stores/auth'
import { displayCatelog, isLogin } from '../utils/check'
import { multiSearch, pinyinReady } from '../utils/match'
import { generateSearchEngineCards, getDefaultSearchEngineUrl } from '../utils/searchEngine'
import { DEFAULT_BACKGROUND_IMAGE, DEFAULT_CARDS_PER_ROW, MAX_CARDS_PER_ROW, initServerJumpTargetConfig } from '../utils/setting'
import { normalizeInternalUrl, resolveToolTargetUrl } from '../utils/toolUrl'
import {
  DEFAULT_CARD_SHOW_DURATION,
  MAX_CARD_SHOW_DURATION,
  MIN_CARD_SHOW_DURATION,
  setColorTheme,
} from '../utils/theme'
import { memoExpanded } from '../utils/memoWindow'
import type { Tool } from '../types'

const site = useSiteStore()
const auth = useAuthStore()

/** 「默认」标签的 id（0 表示默认栏：按分类分组展示「在默认页显示」的卡片） */
const DEFAULT_TAG_ID = 0
/** 上次选中的分类保存在本地，按分类 id 存（老版本的按名称存的 tag 不再使用） */
const TAG_STORAGE_KEY = 'tagId'

const searchText = ref('')
const searchString = ref('')
// 当前选中的分类标签 id（顶部分类导航）；导航被后台隐藏时固定为默认栏
const currTag = ref<number>(DEFAULT_TAG_ID)
// 搜索框提示语（置灰 placeholder）：默认提示，背景使用必应壁纸时换成当天壁纸的图片描述
const searchPlaceholder = ref('按任意键直接开始搜索')
const engineCards = ref<Tool[]>([])
const loading = ref(true)

// 搜索框有内容时临时显示内容（卡片），不隐藏
const hasSearchText = computed(() => searchText.value.trim().length > 0)

// ==================== 首页卡片自动隐藏 ====================
/** 鼠标移动后是否正处于「临时显示卡片」的持续时间内 */
const cardsRevealed = ref(false)
let cardsHideTimer: number | null = null

const clearCardsTimer = () => {
  if (cardsHideTimer !== null) {
    window.clearTimeout(cardsHideTimer)
    cardsHideTimer = null
  }
}

/** 鼠标移动 / 滚动滚轮 / 触屏点按时显示卡片与分类名，持续显示时间由系统配置 cardShowDuration（秒）决定 */
const revealCards = () => {
  cardsRevealed.value = true
  clearCardsTimer()
  const seconds = Number(site.data.setting.cardShowDuration)
  const duration =
    Number.isFinite(seconds) && seconds > 0
      ? Math.min(MAX_CARD_SHOW_DURATION, Math.max(MIN_CARD_SHOW_DURATION, seconds))
      : DEFAULT_CARD_SHOW_DURATION
  cardsHideTimer = window.setTimeout(() => {
    cardsRevealed.value = false
    cardsHideTimer = null
  }, duration * 1000)
}

/** 鼠标移动或滚动滚轮都算活动，重新显示卡片并刷新持续显示计时 */
const onGlobalActivity = () => revealCards()

/** 触屏没有 mousemove：点按页面时也临时显示卡片，避免手机上卡片永远不出现 */
const onGlobalTouchReveal = (event: PointerEvent) => {
  if (event.pointerType === 'mouse') return
  revealCards()
}

/**
 * 卡片与分类名的显隐：默认隐藏；输入时显示搜索结果，
 * 鼠标活动后按系统配置的时长临时显示。便签展开时输入不改变显示状态。
 */
const effectiveHide = computed(() => {
  if (hasSearchText.value && !memoExpanded.value) return false
  return !cardsRevealed.value
})

// 便签展开时搜索框切为纯网页搜索提示，并提示 Tab 补全域名；不影响必应壁纸描述等原有提示
const searchBoxPlaceholder = computed(() =>
  memoExpanded.value ? '输入网址或关键词（Tab 补全域名），回车搜索' : searchPlaceholder.value
)
const searchBarRef = ref<InstanceType<typeof SearchBar>>()

// ==================== 右下角图标列：默认隐藏，鼠标贴到屏幕右边框才滑出 ====================
/** 热区宽度：鼠标进入屏幕右侧这么多像素内即显示图标列 */
const RAIL_HOT_ZONE = 70
/** 触摸设备没有 hover，保持常显，否则点不到 Github / 管理后台 */
const railHoverable = window.matchMedia('(hover: hover) and (pointer: fine)').matches
const railOpen = ref(!railHoverable)

const onRailMove = (e: MouseEvent) => {
  const open = e.clientX >= window.innerWidth - RAIL_HOT_ZONE
  if (open !== railOpen.value) railOpen.value = open
}

const hideRail = () => {
  railOpen.value = false
}

// ==================== 域名补全（搜索框 ghost 提示 + Tab 补全 + 回车直访） ====================
/** 从工具 url 提取域名（取 host 并去掉前导 www.），仅用域名部分参与匹配与补全 */
const domainOf = (url?: string | null): string => {
  if (!url) return ''
  let normalized = String(url).trim()
  if (!/^https?:\/\//i.test(normalized)) normalized = `http://${normalized}`
  try {
    const host = new URL(normalized).hostname
    return host.replace(/^www\./i, '').toLowerCase()
  } catch {
    return ''
  }
}

/** 所有卡片去重后的域名列表（按出现顺序），作为域名补全的匹配来源 */
const domainList = computed<string[]>(() => {
  const seen = new Set<string>()
  const list: string[] = []
  for (const tool of site.data.tools ?? []) {
    const d = domainOf(tool.url)
    if (d && !seen.has(d)) {
      seen.add(d)
      list.push(d)
    }
  }
  return list
})

/** 输入文本与某个卡片域名前缀匹配时，返回完整域名（Tab 补全的目标） */
const matchedDomain = computed<string>(() => {
  const text = searchText.value.trim().toLowerCase()
  if (!text || /\s/.test(text)) return ''
  for (const d of domainList.value) {
    if (d.startsWith(text)) return d
  }
  return ''
})

/** 搜索框里灰显的未补全域名后缀，如输入 git 时显示 hub.com（便签展开时同样生效，补全后回车直接访问该域名） */
const domainCompletion = computed<string>(() => {
  const text = searchText.value.trim().toLowerCase()
  return matchedDomain.value && text ? matchedDomain.value.slice(text.length) : ''
})

/** 判断文本是否像域名（含点、至少两段、无空格、无协议/路径符号） */
const isDomainLike = (text: string): boolean => {
  const t = text.trim()
  return t !== '' && !/\s/.test(t) && /^[\w-]+(\.[\w-]+)+$/.test(t)
}
/** 给裸域名补上 https:// 协议（已带协议的完整地址原样返回） */
const withProtocol = (text: string): string => {
  const t = text.trim()
  return /^https?:\/\//i.test(t) ? t : `https://${t}`
}
/** 是否以 http:// 或 https:// 开头的完整地址（直接访问，不再补协议） */
const isHttpUrl = (text: string): boolean => /^https?:\/\//i.test(text.trim())

/**
 * 回车 / 点搜索按钮：
 * - 输入以 http:// 或 https:// 开头则直接访问该完整地址；
 * - 输入像域名则补上 https:// 直接访问该域名；
 * - 便签展开时是纯网页搜索：跳过工具卡片，直接用默认搜索引擎搜索当前词；
 * - 否则优先打开第一个匹配的工具卡片（跳过搜索引擎卡片）；
 * - 没有任何工具卡片时，用默认搜索引擎搜索当前词。
 */
const submitSearch = async () => {
  const text = searchText.value.trim()
  if (text && (isHttpUrl(text) || isDomainLike(text))) {
    window.open(withProtocol(text), '_blank')
    resetSearch()
    return
  }
  // 便签展开时搜索框只作网页搜索，不打开匹配的工具卡片
  if (!memoExpanded.value && firstToolCard.value) {
    void openCardUrl(firstToolCard.value)
    resetSearch()
    return
  }
  const url = await getDefaultSearchEngineUrl(text, false)
  if (url) {
    window.open(url, '_blank')
    resetSearch()
  }
}

const setting = computed(() => site.data.setting)
/** 后台「隐藏分类导航」开关：关闭时渲染顶部标签栏，打开时用 v-if 直接从 DOM 移除 */
const showCatelogNav = computed(() => setting.value.hideCatelogNav !== true)
const siteConfig = computed(() => site.data.siteConfig)
const isSearching = computed(() => searchString.value.trim() !== '')
const showGithub = computed(() => setting.value.hideGithub !== true)
const showAdmin = computed(() => setting.value.hideAdmin !== true)

// ==================== 首页管理（登录后可用：分类内拖拽排序 / 右键删除） ====================

/** 登录后首页卡片支持右键设置、设置模式里拖拽排序与删除（主页本身就需要登录） */
const canEdit = ref(isLogin())
/**
 * 首页设置模式：卡片右键 → 设置 进入。
 * 只有该模式下才显示删除角标、长按卡片可拖动排序；未进入设置时拖动无反应。
 */
const editMode = ref(false)
/** 搜索结果是临时的（还包含搜索引擎虚拟卡片），搜索时不参与拖拽排序 */
const canSort = computed(() => canEdit.value && editMode.value && !isSearching.value)

/** 便签是私人数据（后端接口需要登录），未登录时不显示入口 */
const showMemo = computed(() => canEdit.value && setting.value.hideMemo !== true)

/** 首页全屏背景图：优先使用后台配置的地址；未配置且开启「使用必应壁纸」时使用服务端下载的必应每日壁纸 */
const bgStyle = computed<CSSProperties>(() => {
  const custom = setting.value.backgroundImage
  const url = custom || (setting.value.useBingWallpaper !== false ? DEFAULT_BACKGROUND_IMAGE : '')
  // 过滤掉可能破坏 url() 语法的字符，避免异常地址影响整个样式
  const safeUrl = url.replace(/["'()\\\s]/g, '')
  return safeUrl ? { backgroundImage: `url("${safeUrl}")` } : {}
})

/** 当前背景是否是必应每日壁纸（显式填了壁纸地址，或未配置自定义背景且用户开启了使用必应壁纸） */
const usingBingWallpaper = computed(
  () =>
    setting.value.backgroundImage === DEFAULT_BACKGROUND_IMAGE ||
    (!setting.value.backgroundImage && setting.value.useBingWallpaper !== false)
)

/** 每行展示的网站数量，小屏自动收敛，避免卡片过窄 */
const cardsPerRow = computed(() => {
  const value = Number(siteConfig.value.cardsPerRow)
  if (!Number.isFinite(value) || value < 1) {
    return DEFAULT_CARDS_PER_ROW
  }
  return Math.min(Math.floor(value), MAX_CARDS_PER_ROW)
})

/** 通过 CSS 变量把每行数量传给网格布局 */
const gridStyle = computed<CSSProperties>(() => ({
  '--cards-per-row': String(cardsPerRow.value),
  '--cards-per-row-md': String(Math.min(cardsPerRow.value, 3)),
  '--cards-per-row-sm': String(Math.min(cardsPerRow.value, 2)),
}))

/** 默认标签 + 所有分类（分类按接口下发的顺序，共享分类在前、自己的在后） */
const tags = computed(() => [
  { id: DEFAULT_TAG_ID, name: '默认' },
  ...(site.data.catelogs ?? []).map((cate) => ({ id: cate.id, name: cate.name })),
])

/** 过滤后的工具卡片（不含搜索引擎虚拟卡片）：用于卡片展示与「回车打开第一个工具卡片」 */
const localToolResults = computed<Tool[]>(() => {
  // 订阅拼音分包就绪状态：分包加载完自动重算，补上拼音匹配结果（见 utils/match.ts）
  void pinyinReady.value
  const tools = site.data.tools ?? []
  const searching = isSearching.value
  return tools.filter((item) => {
    // 搜索时在所有工具中查找；未搜索时按当前分类过滤：
    // 「默认」栏只展示设置了「在默认页显示」的卡片，其他分类展示该分类下的全部卡片
    if (!searching) {
      if (!showCatelogNav.value || currTag.value === DEFAULT_TAG_ID) {
        return item.showInDefault !== false
      }
      return item.catelogId === currTag.value
    }
    return (
      multiSearch(item.name, searchString.value) ||
      multiSearch(item.catelog, searchString.value) ||
      multiSearch(item.url, searchString.value)
    )
  })
})

const filteredData = computed<Tool[]>(() => {
  return isSearching.value ? [...localToolResults.value, ...engineCards.value] : localToolResults.value
})

/** 回车优先打开的第一个工具卡片（不含搜索引擎卡片）；没有则为空 */
const firstToolCard = computed<Tool | undefined>(() => localToolResults.value[0])

/**
 * 在新标签页打开卡片地址：配置了内网网址时先探测内网是否可达，可达打开内网网址，不通回退外网网址。
 * 探测是异步的，先同步开一个空标签页再写入地址，避免异步 window.open 被浏览器拦截。
 */
const openCardUrl = async (tool: Pick<Tool, 'url' | 'internalUrl'>) => {
  if (!normalizeInternalUrl(tool.internalUrl)) {
    window.open(tool.url, '_blank')
    return
  }
  const preOpened = window.open('', '_blank')
  const url = await resolveToolTargetUrl(tool.url, tool.internalUrl)
  if (!url) {
    preOpened?.close()
    return
  }
  if (preOpened && !preOpened.closed) {
    preOpened.opener = null
    preOpened.location.replace(url)
    return
  }
  window.open(url, '_blank')
}

/** 首页渲染用的卡片项：index 同时用于搜索序号与列表 key */
interface CardItem {
  tool: Tool
  index: number
}

/** 卡片分组：默认栏中每个分类为一组，其余情况只有一组 */
interface CardGroup {
  key: string
  /** 分组名称（分类名）；仅默认栏分组时存在，用于渲染 “---分类名---” 分隔栏 */
  name?: string
  items: CardItem[]
}

/** 默认栏（默认标签且未搜索）需要按分类分组展示 */
const groupByCatelog = computed(() => !isSearching.value && currTag.value === DEFAULT_TAG_ID)

/** 普通分类标签页只有一个分组、没有分类分隔栏：补一个同高的空占位，让卡片起始位置与默认栏一致（只影响间距，不显示内容） */
const showCatelogDividerPlaceholder = computed(
  () => !groupByCatelog.value && currTag.value !== DEFAULT_TAG_ID
)

/**
 * 默认栏按分类顺序分组：同一分类的工具排在一起，不同分类各占一块并用 “---分类名---” 分隔栏区分
 * （每组单独换行，块与块之间的距离由样式中的 --cards-group-gap 加大）。
 * 分类顺序以接口返回的 catelogs（共享分类在前、自己的在后，各自按排序值）为准；
 * 不在分类列表中的工具（例如未分类，或所在共享分类被管理员隐藏）统一追加到最后。
 */
const cardGroups = computed<CardGroup[]>(() => {
  const list = filteredData.value
  let index = 0
  const toItems = (tools: Tool[]): CardItem[] => tools.map((tool) => ({ tool, index: index++ }))

  if (!groupByCatelog.value) {
    return [{ key: 'all', items: toItems(list) }]
  }

  const catelogs = site.data.catelogs ?? []
  const groups = new Map<number, Tool[]>()
  catelogs.forEach((cate) => groups.set(cate.id, []))
  const rest: Tool[] = []
  list.forEach((tool) => {
    const group = groups.get(tool.catelogId)
    if (group) {
      group.push(tool)
    } else {
      rest.push(tool)
    }
  })

  const result: CardGroup[] = []
  const appendGroup = (key: string, name: string, tools: Tool[]) => {
    // 空分类不渲染，避免产生多余的分隔栏与组间距
    if (!tools.length) {
      return
    }
    result.push({ key: `${result.length}-${key}`, name, items: toItems(tools) })
  }
  groups.forEach((tools, id) => {
    const cate = catelogs.find((item) => item.id === id)
    appendGroup(`cate-${id}`, cate?.name ?? '', tools)
  })
  appendGroup('uncategorized', '未分类', rest)
  return result
})

// ==================== 首页设置（登录后可用：右键设置 / 设置模式内拖动排序与删除） ====================

/** 首页全部工具（服务端已按当前用户的顺序返回） */
const tools = computed<Tool[]>(() => site.data.tools ?? [])

/** 各分组容器：分组 key -> DOM 元素，拖拽只在分组内部进行 */
const groupEls = new Map<string, HTMLElement>()
const setGroupEl = (key: string, el: unknown) => {
  if (el instanceof HTMLElement) {
    groupEls.set(key, el)
  } else {
    groupEls.delete(key)
  }
}

/** 本地按新的排序值刷新工具列表（排序值相同时保持原有顺序） */
const applyToolsSort = (updates: { id: number; sort: number }[]) => {
  const sortMap = new Map(updates.map((item) => [item.id, item.sort]))
  const next = tools.value.map((tool) => {
    const sort = sortMap.get(tool.id)
    return sort === undefined ? tool : { ...tool, sort }
  })
  next.sort((a, b) => (a.sort ?? 0) - (b.sort ?? 0))
  site.setTools(next)
}

/**
 * 分组内拖拽结束：把首页全部可见卡片的个人顺序重排成 1..N（全局序号），
 * 只改变本次拖动所在分组里的相对顺序，其他分组与卡片的相对位置保持不变。
 * 保存的是当前用户的个人配置，只影响自己的首页，不改变其他用户看到的顺序。
 */
const persistSort = async (key: string, oldIndex: number, newIndex: number) => {
  const group = cardGroups.value.find((item) => item.key === key)
  if (!group) {
    return
  }
  const groupIds = group.items.map((item) => item.tool.id)
  const [movedId] = groupIds.splice(oldIndex, 1)
  if (movedId === undefined) {
    return
  }
  groupIds.splice(newIndex, 0, movedId)

  // 全局顺序里属于这个分组的位置依次换成组内的新顺序，其余卡片保持原位
  const groupSet = new Set(groupIds)
  const toolMap = new Map(tools.value.map((tool) => [tool.id, tool]))
  const next: Tool[] = []
  let cursor = 0
  tools.value.forEach((tool) => {
    if (!groupSet.has(tool.id)) {
      next.push(tool)
      return
    }
    const id = groupIds[cursor]
    cursor += 1
    next.push(toolMap.get(id) ?? tool)
  })

  const updates = next.map((tool, index) => ({ id: tool.id, sort: index + 1 }))
  applyToolsSort(updates)
  try {
    await fetchUpdateUserToolsSort(updates)
    ElMessage({ message: '排序已更新', type: 'success', grouping: true, duration: 1200 })
  } catch (error) {
    showApiError(error, '排序更新失败')
    // 失败时以服务端数据为准
    await site.load()
  }
}

// 只有进入设置模式后才允许拖动排序（短按/长按在普通模式下都不会触发拖拽）
useCardSortable({
  source: cardGroups,
  enabled: canSort,
  getContainers: () => groupEls,
  onEnd: persistSort,
})

/** 卡片右键菜单：位置 + 显示状态 + 当前操作的卡片 */
const cardMenu = ref<{ visible: boolean; x: number; y: number; tool: Tool | null }>({
  visible: false,
  x: 0,
  y: 0,
  tool: null,
})

const closeCardMenu = () => {
  cardMenu.value.visible = false
}

/** 右键菜单里的「设置」：进入设置模式（显示删除角标、启用拖动排序） */
const enterEditMode = () => {
  closeCardMenu()
  if (!canEdit.value) {
    return
  }
  editMode.value = true
}

const exitEditMode = () => {
  editMode.value = false
}

/** 右键卡片弹出「设置」；未登录或虚拟卡片保留浏览器默认菜单 */
const handleCardContextMenu = (tool: Tool, event: MouseEvent) => {
  if (!canEdit.value || tool.id <= 0) {
    return
  }
  // 双保险：确保弹出的是自定义「设置」菜单，而不是浏览器原生菜单
  event.preventDefault()
  // 菜单约 150x84，贴近窗口边缘时向内收，避免被裁掉
  cardMenu.value = {
    visible: true,
    x: Math.min(event.clientX, window.innerWidth - 168),
    y: Math.min(event.clientY, window.innerHeight - 92),
    tool,
  }
}

/** 自己的卡片（或管理员）可以永久删除；管理员共享的卡片只能从自己的默认页移除 */
const isOwnTool = (tool: Tool) => auth.isAdmin || (auth.user ? tool.ownerId === auth.user.id : false)

/** 点击删除角标：自己的卡片永久删除（确认后不可恢复），共享卡片只从自己的默认页移除 */
const handleDeleteCard = async (tool: Tool) => {
  if (!canEdit.value || tool.id <= 0) {
    return
  }
  const own = isOwnTool(tool)
  try {
    if (own) {
      await ElMessageBox.confirm(`确定删除「${tool.name}」吗？删除后不可恢复。`, '删除卡片', {
        type: 'warning',
        confirmButtonText: '删除',
        cancelButtonText: '取消',
      })
    } else {
      await ElMessageBox.confirm(
        `「${tool.name}」是管理员共享的卡片，不能删除。要把它从你的首页默认分类移除吗？（只对你生效，不会影响其他用户，可在「工具管理」里恢复）`,
        '从默认页移除',
        { type: 'warning', confirmButtonText: '移除', cancelButtonText: '取消' }
      )
    }
  } catch {
    // 取消
    return
  }
  try {
    if (own) {
      await fetchDeleteTool(tool.id)
      site.setTools(tools.value.filter((item) => item.id !== tool.id))
      ElMessage.success('删除成功')
    } else {
      await fetchSetToolShowInDefault(tool.id, false)
      site.setTools(tools.value.map((item) => (item.id === tool.id ? { ...item, showInDefault: false } : item)))
      ElMessage.success('已从你的默认页移除')
    }
  } catch (error) {
    showApiError(error, own ? '删除失败' : '操作失败')
  }
}

/** 右键菜单：切换当前卡片是否在默认页显示（普通用户只影响自己，管理员改的是共享卡片的默认值） */
const handleMenuToggleDefault = async () => {
  const tool = cardMenu.value.tool
  closeCardMenu()
  if (!tool) {
    return
  }
  const next = !tool.showInDefault
  try {
    await fetchSetToolShowInDefault(tool.id, next)
    site.setTools(tools.value.map((item) => (item.id === tool.id ? { ...item, showInDefault: next } : item)))
    ElMessage.success(next ? '已在默认页显示' : '已从默认页移除')
  } catch (error) {
    showApiError(error, '操作失败')
  }
}

/** 点空白处收起右键菜单；右键自身不处理，避免各浏览器 contextmenu 时序差异把刚弹出的菜单关掉 */
const onGlobalPointerDown = (event: PointerEvent) => {
  if (event.pointerType === 'mouse' && event.button !== 0) return
  closeCardMenu()
}
const onGlobalScroll = () => closeCardMenu()
const onGlobalKeydown = (event: KeyboardEvent) => {
  if (event.key !== 'Escape') {
    return
  }
  closeCardMenu()
  if (editMode.value) {
    editMode.value = false
  }
}

// 关键字变化时生成搜索引擎卡片
watch(searchString, async (value) => {
  try {
    engineCards.value = await generateSearchEngineCards(value)
  } catch (error) {
    console.error('加载搜索引擎卡片失败:', error)
    engineCards.value = []
  }
})

// 输入框内容变化（由 SearchBar 触发，避免与 resetSearch 相互递归）
const onSearchInput = (value: string) => {
  searchText.value = value
  // 便签展开时搜索框只作网页搜索：仅保留输入文字，不写 searchString，
  // 从而不过滤卡片、不生成搜索引擎卡片、不切换分类；
  // 顺带清掉打开便签前可能残留的卡片搜索词，避免关闭便签后卡片仍被旧词过滤
  if (memoExpanded.value) {
    if (searchString.value) searchString.value = ''
    return
  }
  if (value && value.trim() !== '') {
    currTag.value = DEFAULT_TAG_ID
    searchString.value = value.trim()
  } else {
    resetSearch()
  }
}

const resetSearch = (notSetTag = false) => {
  searchText.value = ''
  searchString.value = ''
  if (!showCatelogNav.value || notSetTag) return
  const savedTag = Number(window.localStorage.getItem(TAG_STORAGE_KEY))
  if ((site.data.catelogs ?? []).some((cate) => cate.id === savedTag)) {
    currTag.value = savedTag
  } else {
    currTag.value = DEFAULT_TAG_ID
  }
}

// 便签展开 / 关闭时整理搜索状态：
// - 展开：清掉旧的卡片搜索关键词（保留输入框文字作为网页搜索词），不再过滤卡片
// - 关闭：清掉「网页搜索」模式下残留的文字（未提交回车就关闭），避免显示与状态不一致
watch(memoExpanded, (expanded) => {
  if (expanded) {
    if (searchString.value) searchString.value = ''
    return
  }
  if (searchText.value && !searchString.value) resetSearch()
})

// 后台开启「隐藏分类导航」时回到默认栏，避免停留在不可见的分类过滤状态
watch(showCatelogNav, (visible) => {
  if (!visible) {
    currTag.value = DEFAULT_TAG_ID
  }
})

const handleSetCurrTag = (tag: number) => {
  currTag.value = tag
  if (tag !== DEFAULT_TAG_ID) {
    window.localStorage.setItem(TAG_STORAGE_KEY, String(tag))
  }
  resetSearch(true)
}

const handleCardClick = () => {
  resetSearch()
}

/** 点击搜索按钮：有关键词时打开搜索结果，否则聚焦搜索框 */
const onSearchSubmit = () => {
  if (isSearching.value || (memoExpanded.value && hasSearchText.value)) {
    void submitSearch()
    return
  }
  searchBarRef.value?.focus()
}

/** 回车打开第一条结果，Ctrl/Cmd + 数字打开对应结果，Ctrl/Cmd + Enter 用第一个搜索引擎卡片搜索 */
const onKeyEnter = (ev: KeyboardEvent) => {
  // 弹窗（便签）与输入框中的按键不触发搜索快捷键，回车等交给弹窗自己
  if (isTypingContext(ev)) return
  const evTarget = ev.target as HTMLElement | null
  // 便签展开时全局回车只服务于搜索框，便签窗口内的按键（含非编辑区）交给便签自己
  if (memoExpanded.value && !evTarget?.closest('.topbar')) return
  // 焦点在按钮/链接上时交给元素自身激活，避免与搜索快捷键重复触发
  if (evTarget && (evTarget.tagName === 'BUTTON' || evTarget.tagName === 'A' || evTarget.closest('button, a[href]'))) return
  // Ctrl/Cmd + Enter：在新标签打开搜索结果页，保留导航页
  if ((ev.ctrlKey || ev.metaKey) && (ev.key === 'Enter' || ev.keyCode === 13)) {
    ev.preventDefault()
    const text = searchText.value.trim()
    if (text && (isHttpUrl(text) || isDomainLike(text))) {
      window.open(withProtocol(text), '_blank')
      resetSearch()
      return
    }
    getDefaultSearchEngineUrl(text, true).then((url) => {
      if (url) {
        window.open(url, '_blank')
        resetSearch()
      }
    })
    return
  }
  if (ev.key === 'Enter' || ev.keyCode === 13) {
    submitSearch()
    return
  }
  // 便签展开时搜索框只作网页搜索，不响应打开卡片的数字快捷键
  if (memoExpanded.value) return
  const cards = filteredData.value
  if (ev.ctrlKey || ev.metaKey) {
    const num = Number(ev.key)
    if (Number.isNaN(num) || ev.key.trim() === '') {
      return
    }
    ev.preventDefault()
    const index = num - 1
    if (index >= 0 && index < cards.length) {
      void openCardUrl(cards[index])
      resetSearch()
    }
  }
}

const bindKeyboard = () => {
  document.removeEventListener('keydown', onKeyEnter)
  // 便签展开时搜索框是纯网页搜索，不写 searchString，也要绑定回车
  if (isSearching.value || memoExpanded.value) {
    document.addEventListener('keydown', onKeyEnter)
  }
}

watch([searchString, memoExpanded], bindKeyboard)

/** 动态设置标题和 favicon */
const applySiteMeta = () => {
  document.title = setting.value.title || 'Nav'
  // 设置里可能存的是相对文件名（favicon.ico），补上根路径，避免在子路由下解析成子路径
  const toSrc = (url: string) => (url && !/^(https?:|data:|\/)/i.test(url) ? `/${url}` : url)
  const favicon = toSrc(setting.value.favicon) || '/favicon.ico'

  // index.html 里预置了多条 rel=icon，浏览器会优先用声明了尺寸的那条，
  // 只改第一条会导致换 logo 后 tab 图标不变，所以整组重建
  document.querySelectorAll<HTMLLinkElement>("link[rel~='icon']").forEach((link) => link.remove())
  const link = document.createElement('link')
  link.rel = 'icon'
  if (/\.png(\?|$)/i.test(favicon)) {
    link.type = 'image/png'
  }
  link.href = favicon
  document.head.appendChild(link)
}

const init = async () => {
  loading.value = true
  // 主页同样需要登录，能打开首页时一定已登录
  canEdit.value = isLogin()
  try {
    const data = await site.load()
    initServerJumpTargetConfig(data.setting)
    // 配色主题由当前用户的设置下发，覆盖首屏的本地缓存值
    setColorTheme(data.setting.colorTheme)
    // 分类导航被后台隐藏时不恢复上次选中的分类，避免停留在不可见的过滤状态
    if (showCatelogNav.value) {
      const savedTag = Number(window.localStorage.getItem(TAG_STORAGE_KEY))
      if ((data.catelogs ?? []).some((cate) => cate.id === savedTag)) {
        currTag.value = savedTag
      }
    }
    applySiteMeta()
    // 搜索框 placeholder 换成必应壁纸的图片描述：不阻塞首屏，异步拿到再替换
    // （自定义背景图时不展示必应描述，保持默认提示）
    if (usingBingWallpaper.value) {
      fetchBingWallpaperTitle().then((title) => {
        if (title) searchPlaceholder.value = title
      })
    }
  } catch (error) {
    console.error(error)
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  init()
  // 图标列贴边显示：只监听鼠标（触摸设备保持常显）
  if (railHoverable) {
    document.addEventListener('mousemove', onRailMove)
    document.addEventListener('mouseleave', hideRail)
  }
  // 鼠标移动、滚动滚轮或触屏点按时临时显示卡片与分类名
  document.addEventListener('mousemove', onGlobalActivity)
  // wheel 只需读取事件、不阻止默认滚动，用 passive 避免影响滚动性能
  document.addEventListener('wheel', onGlobalActivity, { passive: true })
  document.addEventListener('pointerdown', onGlobalTouchReveal)
  // 右键菜单：点空白处 / 滚动 / Esc 时收起
  window.addEventListener('pointerdown', onGlobalPointerDown)
  window.addEventListener('scroll', onGlobalScroll, true)
  window.addEventListener('keydown', onGlobalKeydown)
})
onBeforeUnmount(() => {
  clearCardsTimer()
  document.removeEventListener('mousemove', onGlobalActivity)
  document.removeEventListener('wheel', onGlobalActivity)
  document.removeEventListener('pointerdown', onGlobalTouchReveal)
  document.removeEventListener('keydown', onKeyEnter)
  document.removeEventListener('mousemove', onRailMove)
  document.removeEventListener('mouseleave', hideRail)
  window.removeEventListener('pointerdown', onGlobalPointerDown)
  window.removeEventListener('scroll', onGlobalScroll, true)
  window.removeEventListener('keydown', onGlobalKeydown)
})
</script>
