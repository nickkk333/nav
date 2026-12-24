// 与后端 types 包对应的数据结构定义

export interface Tool {
  id: number
  name: string
  url: string
  /** 内网网址：选填，留空表示没有内网地址；首页点击卡片时优先访问它，检测不通时回退到 url */
  internalUrl: string
  /** 图标网址：保存可以下载到图片的 url 地址 */
  logo: string
  /** 图标图片名：图片保存到用户数据目录（images）后的文件名，前台优先按它读本地图片 */
  logoName: string
  /** 图标占位字符：图标缺失或加载失败时显示的字符，只在前台虚拟卡片上使用（如搜索引擎卡片取引擎名），缺省时用 name 的首字符 */
  logoText?: string
  /** 分类名称（展示用）；分类归属以 catelogId 为准 */
  catelog: string
  /** 所属分类 id：0 表示未分类 */
  catelogId: number
  desc: string
  sort: number
  /** 当前用户的个人顺序（共享与自己的工具可混排）；未设置过时为空 */
  userSort?: number
  /** 隐藏：只有管理员能设置，普通用户拿到的永远是 false */
  hide: boolean
  /** 归属：0 表示管理员维护的共享数据，大于 0 表示该用户的私有数据 */
  ownerId: number
  /** 归属用户名（后台展示用） */
  ownerName?: string
  /** 是否在首页「默认」分类显示（普通用户拿到的是自己的个人配置生效后的值） */
  showInDefault: boolean
}

export interface Catelog {
  id: number
  name: string
  sort: number
  /** 当前用户的个人顺序（共享与自己的分类可混排）；未设置过时为空 */
  userSort?: number
  /** 隐藏：只有管理员能设置，用于控制共享分类是否对普通用户可见 */
  hide: boolean
  /** 归属：0 表示共享分类，大于 0 表示该用户的私有分类 */
  ownerId: number
  ownerName?: string
}

// 抓取网址得到的信息（后台添加工具时自动填充用）
export interface UrlInfo {
  name: string
  title: string
  description: string
  logo: string
}

export interface Setting {
  id: number
  favicon: string
  title: string
  govRecord: string
  logo192: string
  logo512: string
  hideAdmin: boolean
  hideGithub: boolean
  /** 前台首页是否隐藏便签入口（类似 Github 按钮开关，默认显示） */
  hideMemo: boolean
  /** 前台首页是否隐藏顶部分类导航（打开后首页不渲染分类标签栏） */
  hideCatelogNav: boolean
  jumpTargetBlank: boolean
  /** 首页背景图地址（后台上传返回的 url 或外链地址），留空且开启「使用必应壁纸」时前台使用必应每日壁纸作为背景 */
  backgroundImage: string
  /** 是否使用必应每日壁纸（每个用户独立配置，默认开启）：壁纸文件全局只保存一份，所有用户共用 */
  useBingWallpaper: boolean
  /** 是否保留必应每日壁纸历史（服务器级设置，只有管理员能修改） */
  saveBingWallpaper: boolean
  /** 默认图标地址（后台上传返回的 url 或外链地址，相当于替换内置的 default.png） */
  defaultLogo: string
  /** 默认搜索引擎 id：回车无匹配卡片或按 Ctrl+Enter 时使用；0 表示自动（第一个启用的引擎） */
  defaultSearchEngine: number
  /** 全站配色：auto（按系统偏好与时间）/ light / dark */
  colorTheme: string
  /** 鼠标活动后卡片与分类名的持续显示时间（秒） */
  cardShowDuration: number
  /** 用户数据目录（服务器级设置，只有管理员能修改；普通用户拿到空串）：
   *  每个用户的数据保存在该目录下的 users/<用户id> 里，必应每日壁纸保存在该目录下的「每日壁纸」 */
  memoFileDir: string
}

export interface SiteConfig {
  id: number
  noImageMode: boolean
  compactMode: boolean
  /** 首页每行展示的网站数量 */
  cardsPerRow: number
  /** 后台表格隐藏列配置（JSON 字符串），按用户存服务端实现多设备端同步 */
  adminHiddenColumns: string
}

export interface Token {
  id: number
  name: string
  value: string
  disabled: number
  /** Token 所属用户：用它调用接口即以该用户身份操作 */
  ownerId: number
  /** 所属用户名（后台展示用） */
  ownerName?: string
}

export interface SearchEngine {
  id: number
  name: string
  baseUrl: string
  queryParam: string
  logo: string
  sort: number
  /** 当前用户的个人顺序（共享引擎与自己的引擎可混排）；未设置过时为空 */
  userSort?: number
  enabled: boolean
  /** 归属：0 表示管理员维护的共享引擎，大于 0 表示该用户的私有引擎 */
  ownerId: number
  ownerName?: string
}

export type UserRole = 'admin' | 'user'

export interface User {
  id: number
  name: string
  role: UserRole
  /** 唯一识别码：管理员创建用户时生成（作为初始密码），只有管理员能看到 */
  uniqueCode?: string
  createdAt?: number
}

// 便签：每个用户一份单文档（多端通过后端同步）
export interface Memo {
  id: number
  content: string
  mode: 'simple' | 'rich'
  updatedAt: number
}

// 便签历史版本
export interface MemoVersion {
  id: number
  content: string
  mode: 'simple' | 'rich'
  createdAt: number
}

// 便签附件（上传的文件 / 粘贴的图片）
export interface MemoFile {
  /** 服务端保存的文件名（附件地址的最后一段） */
  name: string
  /** 可直接访问的附件地址 */
  url: string
  /** 上传时的原始文件名（附件卡片上显示） */
  original: string
  /** 文件大小（字节） */
  size: number
  /** 是否图片：图片在便签里内联显示，其它文件显示「图标 + 文件名」卡片 */
  isImage: boolean
}

// 导入导出的备份数据：工具、分类、搜索引擎与便签
// 图标只保存网址（不包含图片内容），导入后服务端会按网址自动获取图片
export interface BackupData {
  /** 备份文件格式版本 */
  version: number
  /** 导出该备份的用户名（用户名称标识）：导入时只能导入自己（普通用户）或管理员导出的数据 */
  exportedBy?: string
  /** 导出该备份的用户角色：admin / user */
  exportedByRole?: string
  /** 导出时间（RFC3339） */
  exportedAt?: string
  tools: Tool[]
  catelogs: Catelog[]
  searchEngines: SearchEngine[]
  memo?: Memo | null
  memoVersions?: MemoVersion[]
}

/** 导入结果：实际新增的条数（与现有数据相同的会跳过） */
export interface BackupImportResult {
  tools: number
  catelogs: number
  searchEngines: number
  memoVersions?: number
  /** 备份里与现有数据相同、被跳过的条数 */
  skipped?: number
}

export interface ApiResult<T = any> {
  success: boolean
  message?: string
  errorMessage?: string
  data: T
}

// 前台首页数据
export interface HomeData {
  tools: Tool[]
  /** 当前用户可见的分类（共享 + 自己的），首页按这个顺序分组 */
  catelogs: Catelog[]
  setting: Setting
  siteConfig: SiteConfig
  /** 当前登录用户 */
  user: User
}

// 管理后台数据
export interface AdminData {
  tools: Tool[]
  catelogs: Catelog[]
  setting: Setting
  siteConfig: SiteConfig
  user: User
  tokens: Token[]
  /** 全部用户：只有管理员能拿到 */
  users?: User[]
}
