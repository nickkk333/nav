import axios from 'axios'
import { ElMessage } from 'element-plus'
import type { AdminData, ApiResult, BackupData, BackupImportResult, Catelog, HomeData, Memo, MemoFile, MemoVersion, SearchEngine, Token, Tool, UrlInfo, User } from '../types'

export const http = axios.create({
  baseURL: '/api',
  timeout: 30000,
})

// 请求拦截器：带上登录凭证
http.interceptors.request.use((config) => {
  const token = window.localStorage.getItem('_token')
  if (token) {
    config.headers.Authorization = token
  }
  return config
})

// 响应拦截器：登录失效（401）时清理登录态并回到登录页
// 主页、后台都需要登录，所以任何页面收到 401 都统一回登录页，登录成功后跳回原页面
let redirectingToLogin = false
http.interceptors.response.use(
  (response) => response,
  (error) => {
    if (error?.response?.status === 401) {
      window.localStorage.removeItem('_token')
      window.localStorage.removeItem('_user')
      if (!redirectingToLogin && !window.location.pathname.startsWith('/login')) {
        redirectingToLogin = true
        const redirect = encodeURIComponent(window.location.pathname + window.location.search)
        window.location.href = `/login?redirect=${redirect}`
      }
    }
    return Promise.reject(error)
  }
)

/** 是否为登录失效（401）：已由响应拦截器统一处理，页面不必再弹提示 */
export const isUnauthorized = (err: unknown): boolean => axios.isAxiosError(err) && err.response?.status === 401

/** 把未知异常转成可读信息 */
export const resolveError = (err: unknown, fallback = '请求失败'): string => {
  if (axios.isAxiosError(err)) {
    const msg = (err.response?.data as { errorMessage?: string } | undefined)?.errorMessage
    if (msg) return msg
    return err.message || fallback
  }
  if (err instanceof Error && err.message) {
    return err.message
  }
  return fallback
}

/** 弹错误提示；401 静默跳过（登录失效已由拦截器处理，不再提示「未登录」） */
export const showApiError = (err: unknown, fallback = '请求失败') => {
  if (isUnauthorized(err)) return
  ElMessage.error(resolveError(err, fallback))
}

/** 弹警告提示；401 静默跳过（同上） */
export const showApiWarning = (err: unknown, fallback = '请求失败') => {
  if (isUnauthorized(err)) return
  ElMessage.warning(resolveError(err, fallback))
}

// ==================== 前台接口 ====================

/** 获取前台全部数据（当前用户可见的卡片、分类与设置） */
export const fetchList = async (): Promise<HomeData> => {
  const { data } = await http.get<ApiResult<HomeData>>('/')
  return data.data
}

/** 当前登录用户（前端据此决定显示哪些管理入口） */
export const fetchMe = async (): Promise<User> => {
  const { data } = await http.get<ApiResult<User>>('/me')
  return data.data
}

/** 获取服务端构建版本（关于页显示；未注入版本时返回 dev） */
export const fetchAppVersion = async (): Promise<{ version: string; commit: string }> => {
  const { data } = await http.get<ApiResult<{ version: string; commit: string }>>('/version')
  return data.data
}

/** 获取启用的搜索引擎（前台搜索用） */
export const fetchGetEnabledSearchEngines = async (): Promise<SearchEngine[]> => {
  const { data } = await http.get<ApiResult<SearchEngine[]>>('/searchEngines')
  return data.data || []
}

/** 获取解析后的默认搜索引擎（公开接口）：
 *  - ignoreEnabled=false（回车）：自动优先第一个启用的、无启用则用所有第一个；特定引擎不论启用与否直接用选中的
 *  - ignoreEnabled=true（Ctrl+Enter）：不考虑是否有启用的，自动用所有第一个、特定用选中的 */
export const fetchGetDefaultSearchEngine = async (ignoreEnabled = false): Promise<SearchEngine> => {
  const { data } = await http.get<ApiResult<SearchEngine>>('/searchEngines/default', {
    params: ignoreEnabled ? { ignoreEnabled: 1 } : {},
  })
  return data.data
}

/** 获取必应每日壁纸的图片描述（首页搜索框 placeholder 显示，取不到时返回空串） */
export const fetchBingWallpaperTitle = async (): Promise<string> => {
  try {
    const { data } = await http.get<ApiResult<{ title: string }>>('/bingWallpaperInfo')
    return data.data?.title || ''
  } catch {
    // 描述只是锦上添花，接口失败（离线、首次下载未完成等）时静默回落到默认 placeholder
    return ''
  }
}

/** 登录：remember 为 true 时后端签发 7 天有效的 token（自动登录），否则 1 天 */
export const login = async (
  name: string,
  password: string,
  remember = false
): Promise<ApiResult<{ user: User; token: string }>> => {
  const { data } = await http.post<ApiResult<{ user: User; token: string }>>('/login', { name, password, remember })
  return data
}

export const logout = async (): Promise<ApiResult> => {
  const { data } = await http.get<ApiResult>('/logout')
  return data
}

// ==================== 后台接口 ====================

export const fetchAdminData = async (): Promise<AdminData> => {
  const { data } = await http.get<ApiResult<AdminData>>('/admin/all')
  return data.data
}

// 工具管理
// logoFetching 为 true 时表示工具已入库、图标还在后台抓取（刷新列表后就会出现）
export const fetchAddTool = async (
  payload: Partial<Tool>
): Promise<ApiResult<{ id: number; logoFetching?: boolean }>> => {
  const { data } = await http.post<ApiResult<{ id: number; logoFetching?: boolean }>>('/admin/tool', payload)
  return data
}

export const fetchUpdateTool = async (payload: Partial<Tool>): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>(`/admin/tool/${payload.id}`, payload)
  return data
}

export const fetchDeleteTool = async (id: number): Promise<ApiResult> => {
  const { data } = await http.delete<ApiResult>(`/admin/tool/${id}`)
  return data
}

/** 管理员把自己维护的工具设为共享（所有用户可见）或取消共享（归属回到自己） */
export const fetchSetToolShared = async (id: number, shared: boolean): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>(`/admin/tool/${id}/shared`, { shared })
  return data
}

/**
 * 给工具上传本地图标：图片按工具名称命名保存到 data 目录（data/images，与按网址自动下载的图标命名一致），
 * 后端同时把该工具的图标网址与 logo 图片名改成这张图片，返回图标图片名与本地地址
 */
export const fetchUploadToolLogo = async (id: number, file: File): Promise<{ name: string; url: string }> => {
  const formData = new FormData()
  formData.append('file', file)
  const { data } = await http.post<ApiResult<{ name: string; url: string }>>(`/admin/tool/${id}/logo`, formData)
  return data.data ?? { name: '', url: '' }
}

/** 抓取网址信息（标题/描述/图标），用于添加工具时自动填充 */
export const fetchGetUrlInfo = async (url: string): Promise<UrlInfo> => {
  const { data } = await http.get<ApiResult<UrlInfo>>('/admin/urlInfo', { params: { url } })
  return data.data
}

export const fetchUpdateToolsSort = async (updates: { id: number; sort: number }[]): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>('/admin/tools/sort', updates)
  return data
}

/** 首页拖动排序：只保存到当前用户的个人配置，不影响其他人看到的顺序 */
export const fetchUpdateUserToolsSort = async (updates: { id: number; sort: number }[]): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>('/user/tools/sort', updates)
  return data
}

/** 分类管理页拖动排序：只保存当前用户的个人顺序（共享与自己的分类可混排），不影响其他人 */
export const fetchUpdateUserCatelogsSort = async (updates: { id: number; sort: number }[]): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>('/user/catelogs/sort', updates)
  return data
}

/** 搜索引擎管理页拖动排序：只保存当前用户的个人顺序（共享与自己的引擎可混排），不影响其他人 */
export const fetchUpdateUserSearchEnginesSort = async (updates: { id: number; sort: number }[]): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>('/user/searchEngines/sort', updates)
  return data
}

/** 设置卡片「是否在默认页显示」（管理员改全局默认值，普通用户只改自己的） */
export const fetchSetToolShowInDefault = async (id: number, showInDefault: boolean): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>(`/user/tool/${id}/showInDefault`, { showInDefault })
  return data
}

/** 导出数据：管理员导出所有用户与共享的工具/分类/搜索引擎，普通用户只导出自己的；备份带导出者标识（用户名称） */
export const fetchExportAll = async (): Promise<BackupData> => {
  const { data } = await http.get<ApiResult<BackupData>>('/admin/exportAll')
  return data.data
}

/** 导入数据：只能导入自己（普通用户）或管理员导出的备份，相同的数据跳过，只新增备份里没有的内容 */
export const fetchImportAll = async (payload: BackupData): Promise<ApiResult<BackupImportResult>> => {
  const { data } = await http.post<ApiResult<BackupImportResult>>('/admin/importAll', payload)
  return data
}

// 分类管理
export const fetchAddCateLog = async (payload: Partial<Catelog>): Promise<ApiResult> => {
  const { data } = await http.post<ApiResult>('/admin/catelog', payload)
  return data
}

export const fetchUpdateCateLog = async (payload: Partial<Catelog>): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>(`/admin/catelog/${payload.id}`, payload)
  return data
}

export const fetchDeleteCatelog = async (id: number): Promise<ApiResult> => {
  const { data } = await http.delete<ApiResult>(`/admin/catelog/${id}`)
  return data
}

/** 管理员把自己维护的分类设为共享（所有用户可见）或取消共享（归属回到自己） */
export const fetchSetCatelogShared = async (id: number, shared: boolean): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>(`/admin/catelog/${id}/shared`, { shared })
  return data
}

export const fetchUpdateCatelogsSort = async (updates: { id: number; sort: number }[]): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>('/admin/catelogs/sort', updates)
  return data
}

// 设置
export const fetchUpdateSetting = async (payload: Record<string, unknown>): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>('/admin/setting', payload)
  return data
}

export const fetchUpdateSiteConfig = async (payload: Record<string, unknown>): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>('/admin/siteConfig', payload)
  return data
}

/** 保存后台表格隐藏列配置（JSON 字符串，存服务端实现多设备端同步） */
export const fetchUpdateAdminTableColumns = async (hiddenColumns: string): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>('/admin/tableColumns', { hiddenColumns })
  return data
}

export const fetchUpdateUser = async (payload: Record<string, unknown>): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>('/admin/user', payload)
  return data
}

/**
 * 上传图片（背景图 / logo 等），返回图片的可访问地址
 * 后端限制单张图片不超过 5MB，支持的格式见 service/upload.go
 */
export const fetchUploadImage = async (file: File): Promise<string> => {
  const formData = new FormData()
  formData.append('file', file)
  const { data } = await http.post<ApiResult<{ url: string }>>('/admin/uploadImage', formData)
  return data.data?.url ?? ''
}

// API Token
export const fetchAddApiToken = async (payload: { name: string; ownerId?: number }): Promise<ApiResult> => {
  const { data } = await http.post<ApiResult>('/admin/apiToken', payload)
  return data
}

export const fetchDeleteApiToken = async (id: number): Promise<ApiResult> => {
  const { data } = await http.delete<ApiResult>(`/admin/apiToken/${id}`)
  return data
}

// ==================== 用户管理（仅管理员） ====================

/** 全部用户（含唯一识别码，只有管理员能看） */
export const fetchGetUsers = async (): Promise<User[]> => {
  const { data } = await http.get<ApiResult<User[]>>('/admin/users')
  return data.data || []
}

/** 创建用户：服务端生成唯一识别码作为初始密码 */
export const fetchCreateUser = async (name: string): Promise<User> => {
  const { data } = await http.post<ApiResult<User>>('/admin/users', { name })
  return data.data
}

/** 修改用户：用户名 / 密码都是选填，唯一识别码不会变 */
export const fetchAdminUpdateUser = async (id: number, payload: { name?: string; password?: string }): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>(`/admin/users/${id}`, payload)
  return data
}

/** 删除用户及其全部数据 */
export const fetchDeleteUser = async (id: number): Promise<ApiResult> => {
  const { data } = await http.delete<ApiResult>(`/admin/users/${id}`)
  return data
}

/** 管理员为指定用户生成 API Token（交给该用户在浏览器扩展里使用） */
export const fetchCreateUserToken = async (id: number, name: string): Promise<Token> => {
  const { data } = await http.post<ApiResult<Token>>(`/admin/users/${id}/token`, { name })
  return data.data
}

// 搜索引擎管理
export const fetchGetAllSearchEngines = async (): Promise<SearchEngine[]> => {
  const { data } = await http.get<ApiResult<SearchEngine[]>>('/admin/searchEngine')
  return data.data || []
}

export const fetchAddSearchEngine = async (payload: Partial<SearchEngine>): Promise<ApiResult> => {
  const { data } = await http.post<ApiResult>('/admin/searchEngine', payload)
  return data
}

/** 把搜索引擎的 logo 外链下载保存到本地（文件名为搜索引擎名称），返回本地可访问地址 */
export const fetchSaveSearchEngineLogo = async (payload: { name: string; logo: string }): Promise<string> => {
  const { data } = await http.post<ApiResult<{ url: string }>>('/admin/searchEngine/logo', payload)
  return data.data?.url ?? ''
}

export const fetchUpdateSearchEngine = async (payload: Partial<SearchEngine>): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>(`/admin/searchEngine/${payload.id}`, payload)
  return data
}

export const fetchDeleteSearchEngine = async (id: number): Promise<ApiResult> => {
  const { data } = await http.delete<ApiResult>(`/admin/searchEngine/${id}`)
  return data
}

/** 管理员把自己维护的搜索引擎设为共享（所有用户可用）或取消共享（归属回到自己） */
export const fetchSetSearchEngineShared = async (id: number, shared: boolean): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>(`/admin/searchEngine/${id}/shared`, { shared })
  return data
}

export const fetchUpdateSearchEnginesSort = async (updates: { id: number; sort: number }[]): Promise<ApiResult> => {
  const { data } = await http.put<ApiResult>('/admin/searchEngines/sort', updates)
  return data
}

// ==================== 便签（需要登录：单文档整体覆盖 + 历史版本 + 附件） ====================

/** 获取便签 */
export const fetchGetMemo = async (): Promise<Memo> => {
  const { data } = await http.get<ApiResult<Memo>>('/memo')
  return data.data
}

/** 保存便签（整体覆盖） */
export const fetchSaveMemo = async (payload: { content: string; mode: string }): Promise<Memo> => {
  const { data } = await http.put<ApiResult<Memo>>('/memo', payload)
  return data.data
}

/** 获取便签历史版本 */
export const fetchGetMemoVersions = async (): Promise<MemoVersion[]> => {
  const { data } = await http.get<ApiResult<MemoVersion[]>>('/memo/versions')
  return data.data || []
}

/** 按版本 id 恢复便签 */
export const fetchRestoreMemoVersion = async (id: number): Promise<Memo> => {
  const { data } = await http.post<ApiResult<Memo>>(`/memo/versions/${id}/restore`)
  return data.data
}

/** 删除某条便签历史版本 */
export const fetchDeleteMemoVersion = async (id: number): Promise<ApiResult> => {
  const { data } = await http.delete<ApiResult>(`/memo/versions/${id}`)
  return data
}

/**
 * 上传便签附件（任意文件类型），返回可访问地址与原始文件名
 * 后端限制单个文件不超过 100MB
 */
export const fetchUploadMemoFile = async (file: File): Promise<MemoFile> => {
  const formData = new FormData()
  formData.append('file', file)
  const { data } = await http.post<ApiResult<MemoFile>>('/memo/file', formData)
  return data.data
}

export type { AdminData, ApiResult, Catelog, HomeData, SearchEngine, Token, Tool, User }