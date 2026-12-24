package types

import "encoding/json"

// 默认是 0
type Setting struct {
	Id         int    `json:"id"`
	Favicon    string `json:"favicon"`
	Title      string `json:"title"`
	GovRecord  string `json:"govRecord"`
	Logo192    string `json:"logo192"`
	Logo512    string `json:"logo512"`
	HideAdmin  bool   `json:"hideAdmin"`
	HideGithub bool   `json:"hideGithub"`
	// HideMemo 首页便签入口显隐（类似 Github 按钮的开关，默认显示）
	HideMemo bool `json:"hideMemo"`
	// HideCatelogNav 首页顶部分类导航显隐（开关打开时前台不再渲染分类标签栏，默认显示）
	HideCatelogNav  bool `json:"hideCatelogNav"`
	JumpTargetBlank bool `json:"jumpTargetBlank"`
	// BackgroundImage 首页背景图地址：后台上传返回的 url 或外链地址，留空时前台使用必应每日壁纸作为背景
	BackgroundImage string `json:"backgroundImage"`
	// UseBingWallpaper 是否使用必应每日壁纸（每个用户独立配置，默认开启）：
	// 开启且未设置首页背景图时，首页背景使用服务端下载的必应每日壁纸；
	// 关闭后未设置背景图也不使用必应壁纸。壁纸文件全局只保存一份，所有用户共用，
	// 不按用户重复保存
	UseBingWallpaper bool `json:"useBingWallpaper"`
	// SaveBingWallpaper 是否保留必应每日壁纸历史（默认关闭）：
	// 开启时每天的壁纸按日期另存一份（历史只增不删）；关闭时只写固定文件名的「每日壁纸.后缀」，
	// 不新增日期壁纸，也不会删除已有的历史壁纸（需要时手动清理）。
	// 首页背景始终使用「每日壁纸.后缀」
	SaveBingWallpaper bool `json:"saveBingWallpaper"`
	// DefaultLogo 默认图标地址：后台上传返回的 url 或外链地址，相当于替换内置的 default.png
	// 工具/搜索引擎没有自己的图标时前台显示它，留空时前台用名称首字符占位
	DefaultLogo string `json:"defaultLogo"`
	// DefaultSearchEngine 默认搜索引擎 id：回车无匹配卡片或按 Ctrl+Enter 时使用；0 表示自动（第一个启用的引擎）
	DefaultSearchEngine int `json:"defaultSearchEngine"`
	// ColorTheme 全站配色：auto（按系统偏好与时间）/ light / dark，由管理页系统配置统一下发
	ColorTheme string `json:"colorTheme"`
	// CardShowDuration 鼠标活动后卡片与分类名的持续显示时间（秒），默认 5
	CardShowDuration int `json:"cardShowDuration"`
	// MemoFileDir 便签附件的存储目录：留空使用默认 <文件目录>/memo-files
	// （普通部署为 ./data/memo-files，飞牛原生安装为共享目录 Nav/memo-files）；
	// 可填相对路径或绝对路径，保存时自动创建目录。
	// 必应每日壁纸固定保存在该目录下的「每日壁纸」子目录，不再单独配置
	MemoFileDir string `json:"memoFileDir"`
}

type Token struct {
	Id       int    `json:"id"`
	Name     string `json:"name"`
	Value    string `json:"value"`
	Disabled int    `json:"disabled"`
	// OwnerId Token 所属用户 id：用它调用接口即以该用户身份操作，只能访问该用户有权访问的数据
	OwnerId int `json:"ownerId"`
	// OwnerName 所属用户名（后台展示用）
	OwnerName string `json:"ownerName"`
}

// OwnerShared 共享数据的归属值：所有用户可见的公共工具 / 分类 / 搜索引擎。
// 新建数据（包括管理员新增的）默认归创建者自己，由管理员在操作列「共享」后才变成 0
const OwnerShared = 0

// 用户角色：管理员（只有一个，可以管理全部数据与用户）/ 普通用户（只能管理自己的数据）
const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// Actor 当前请求的操作者：由登录态（JWT / Cookie）或 API Token 解析得到
type Actor struct {
	UserID  int
	Name    string
	IsAdmin bool
}

// OwnerID 新建数据的归属：默认归创建者自己（管理员新增的内容也是私有的，需要手动「共享」给所有用户）
func (a Actor) OwnerID() int {
	return a.UserID
}

// CanManage 是否可管理某条数据：admin 可以管理全部用户的数据；普通用户只能管理自己的
func (a Actor) CanManage(ownerID int) bool {
	return a.IsAdmin || ownerID == a.UserID
}

// CanSee 是否可见：共享数据（归属 0）所有人可见，私有数据只有归属者与 admin 可见
func (a Actor) CanSee(ownerID int) bool {
	return ownerID == OwnerShared || a.CanManage(ownerID)
}

type User struct {
	Id       int    `json:"id"`
	Name     string `json:"name"`
	Password string `json:"-"`
	// Role 角色：admin（管理员，只有一个）/ user（普通用户）
	Role string `json:"role"`
	// UniqueCode 唯一识别码：创建用户时生成，同时作为初始密码；用户修改密码后保持不变，
	// 生成 API Token 时用它参与派生签名密钥。只有 admin 能看到（不会下发给普通用户本人）
	UniqueCode string `json:"uniqueCode,omitempty"`
	// CreatedAt 创建时间（毫秒时间戳）
	CreatedAt int64 `json:"createdAt"`
}

type Img struct {
	Id    int    `json:"id"`
	Url   string `json:"url"`
	Value string `json:"value"`
}

type Tool struct {
	Id   int    `json:"id"`
	Name string `json:"name"`
	Url  string `json:"url"`
	// InternalUrl 内网网址：选填，留空表示没有内网地址。首页点击卡片时优先访问它，
	// 检测不通（超时/无法连接）时自动回退到 Url
	InternalUrl string `json:"internalUrl"`
	// Logo 图标网址：保存可以下载到图片的 url 地址（抓取到的网站图标地址等）
	Logo string `json:"logo"`
	// LogoName 图标图片名：图片下载保存到 data 目录（data/images）后的文件名，前台优先用它读本地图片
	LogoName string `json:"logoName"`
	Catelog  string `json:"catelog"`
	Desc     string `json:"desc"`
	Sort     int    `json:"sort"`
	// UserSort 当前用户的个人顺序（共享工具与自己的工具可以混排）；0 表示还没设置过个人顺序
	UserSort int `json:"userSort,omitempty"`
	// Hide 隐藏：只有 admin 可以设置，用来控制共享内容是否对普通用户可见；普通用户读到的永远是 false
	Hide bool `json:"hide"`
	// OwnerId 归属：0 表示 admin 维护的共享数据，大于 0 表示该用户的私有数据
	OwnerId int `json:"ownerId"`
	// OwnerName 归属用户名（后台展示用）；共享数据为空
	OwnerName string `json:"ownerName,omitempty"`
	// CatelogId 所属分类 id（分类与工具的真实关联）；没有分类时为 0
	CatelogId int `json:"catelogId"`
	// ShowInDefault 是否在首页「默认」分类中显示。工具自身保存的是默认值（共享工具由 admin 设置），
	// 普通用户还可以在 nav_user_tool 里保存只对自己生效的覆盖值，接口下发的是生效后的值
	ShowInDefault bool `json:"showInDefault"`
}

type Catelog struct {
	Id   int    `json:"id"`
	Name string `json:"name"`
	Sort int    `json:"sort"`
	// UserSort 当前用户的个人顺序（共享分类与自己的分类可以混排）；0 表示还没设置过个人顺序
	UserSort int `json:"userSort,omitempty"`
	// Hide 隐藏：只有 admin 可以设置；普通用户读到的永远是 false
	Hide bool `json:"hide"`
	// OwnerId 归属：0 表示 admin 维护的共享数据，大于 0 表示该用户的私有数据
	OwnerId   int    `json:"ownerId"`
	OwnerName string `json:"ownerName,omitempty"`
}

// 搜索引擎模型
type SearchEngine struct {
	Id         int    `json:"id"`
	Name       string `json:"name"`
	BaseUrl    string `json:"baseUrl"`
	QueryParam string `json:"queryParam"`
	Logo       string `json:"logo"`
	Sort       int    `json:"sort"`
	// UserSort 当前用户的个人顺序（共享引擎与自己的引擎可以混排）；0 表示还没设置过个人顺序
	UserSort int  `json:"userSort,omitempty"`
	Enabled  bool `json:"enabled"`
	// OwnerId 归属：0 表示 admin 维护的共享数据（启用的是所有人可见的引擎），大于 0 表示该用户的私有数据
	OwnerId   int    `json:"ownerId"`
	OwnerName string `json:"ownerName,omitempty"`
}

// 便签：每个用户一份单文档（id 固定为 1），多端通过后端同步，历史版本保留最近 N 条
type Memo struct {
	Id        int    `json:"id"`
	UserId    int    `json:"-"`
	Content   string `json:"content"`
	Mode      string `json:"mode"`
	UpdatedAt int64  `json:"updatedAt"`
}

// MemoVersion 便签历史版本（本地误覆盖时可找回）
type MemoVersion struct {
	Id        int    `json:"id"`
	UserId    int    `json:"-"`
	Content   string `json:"content"`
	Mode      string `json:"mode"`
	CreatedAt int64  `json:"createdAt"`
}

// BackupData 导入导出的备份数据：所有工具、分类、搜索引擎与便签
// 图标只保存图标网址（工具的图片名与搜索引擎的图标不导出），导入后由服务端按网址自动重新获取
type BackupData struct {
	// Version 备份文件格式版本
	Version int `json:"version"`
	// ExportedBy 导出该备份的用户名（导入导出的数据都带用户名称标识）：
	// 导入时据此校验归属，管理员只能导入管理员导出的备份，普通用户只能导入自己导出的备份
	ExportedBy string `json:"exportedBy"`
	// ExportedByRole 导出该备份的用户角色：admin / user
	ExportedByRole string `json:"exportedByRole"`
	// ExportedAt 导出时间（RFC3339）
	ExportedAt    string         `json:"exportedAt"`
	Tools         []Tool         `json:"tools"`
	Catelogs      []Catelog      `json:"catelogs"`
	SearchEngines []SearchEngine `json:"searchEngines"`
	Memo          *Memo          `json:"memo"`
	MemoVersions  []MemoVersion  `json:"memoVersions"`
	// Todos 老备份（格式版本 3 及更早）里的待办数据：待办功能已移除，不导出也不导入，
	// 保留这个字段只是为了把老备份识别成「有内容的备份」而不是空文件
	Todos json.RawMessage `json:"todos,omitempty"`
}

// BackupImportResult 导入结果：实际新增的条数（备份里与现有数据相同的会跳过，不计入）
type BackupImportResult struct {
	Tools int `json:"tools"`
	// Catelogs 新增的分类条数
	Catelogs      int `json:"catelogs"`
	SearchEngines int `json:"searchEngines"`
	MemoVersions  int `json:"memoVersions"`
	// Skipped 备份里与现有数据相同、被跳过的条数
	Skipped int `json:"skipped"`
}

// 网站配置模型
type SiteConfig struct {
	Id          int  `json:"id"`
	NoImageMode bool `json:"noImageMode"`
	CompactMode bool `json:"compactMode"`
	// CardsPerRow 首页每行展示的网站数量
	CardsPerRow int `json:"cardsPerRow"`
	// AdminHiddenColumns 后台表格隐藏列的 JSON：按表格分组，值为隐藏的列 key 数组
	// 例如 {"tools":["internalUrl","logoName"],"categories":[]}，空字符串表示全部显示
	// 存服务端保证多设备端同步
	AdminHiddenColumns string `json:"adminHiddenColumns"`
}
