package types

type ResUserDto struct {
	Name string `json:"name"`
}

type UpdateUserDto struct {
	Id       int64  `json:"id"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

// CreateUserDto 管理员创建用户：用户名由管理员填写，唯一识别码由服务端生成
type CreateUserDto struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

// AdminUpdateUserDto 管理员修改用户：密码留空表示不修改，唯一识别码不会被改动
type AdminUpdateUserDto struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

// UpdateHomeToolDefaultDto 普通用户对共享卡片设置「是否在默认页显示」的个人覆盖
type UpdateHomeToolDefaultDto struct {
	ShowInDefault bool `json:"showInDefault"`
}

type LoginDto struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	// Remember 勾选「保持登录」时为 true，token 有效期 7 天；否则 1 天
	Remember bool `json:"remember"`
}
type AddTokenDto struct {
	Name string `json:"name"`
	// OwnerId 管理员可以指定 Token 代表的用户（0 = admin）；普通用户只能给自己创建
	OwnerId int `json:"ownerId"`
}

type UpdateCatelogDto struct {
	Id   int    `json:"id"`
	Name string `json:"name"`
	Sort int    `json:"sort"`
	Hide bool   `json:"hide"`
}

type AddCatelogDto struct {
	Name string `json:"name"`
	// Sort 新建分类的落点：-1（默认）或负数排到最后；0 或留空排到最前；正数插入到该序号位置
	// 落位后由后端把所有分类的排序值统一重排成从 1 开始依次递增
	Sort int  `json:"sort"`
	Hide bool `json:"hide"`
}
type UpdateToolDto struct {
	Id   int    `json:"id"`
	Name string `json:"name"`
	Url  string `json:"url"`
	// InternalUrl 内网网址：选填，留空表示没有内网地址（前台点击卡片时优先访问，不通则回退到 Url）
	InternalUrl string `json:"internalUrl"`
	// Logo 图标网址（可以下载到图片的 url），留空/外链/本机不存在的本地图片时保存会重新获取
	Logo string `json:"logo"`
	// LogoName 保存到 data 目录的图片名（data/images 下的文件名），留空表示还没有本地图片
	LogoName string `json:"logoName"`
	Catelog  string `json:"catelog"`
	Desc     string `json:"desc"`
	Sort     int    `json:"sort"`
	Hide     bool   `json:"hide"`
	// ShowInDefault 是否在首页「默认」分类显示；nil 表示未提交，保持原值
	ShowInDefault *bool `json:"showInDefault"`
}
type AddToolDto struct {
	Name string `json:"name"`
	Url  string `json:"url"`
	// InternalUrl 内网网址：选填，留空表示没有内网地址（前台点击卡片时优先访问，不通则回退到 Url）
	InternalUrl string `json:"internalUrl"`
	// Logo 图标网址（可以下载到图片的 url），留空/外链时保存会按网址自动获取
	Logo string `json:"logo"`
	// LogoName 保存到 data 目录的图片名（data/images 下的文件名），留空表示还没有本地图片
	LogoName string `json:"logoName"`
	Catelog  string `json:"catelog"`
	Desc     string `json:"desc"`
	// Sort 新建工具的落点：-1（默认）或负数排到最后；0 或留空排到最前；正数插入到该序号位置
	// 落位后由后端把所有工具的排序值统一重排成从 1 开始依次递增
	Sort int  `json:"sort"`
	Hide bool `json:"hide"`
	// ShowInDefault 是否在首页「默认」分类显示；nil 表示未提交，默认显示
	ShowInDefault *bool `json:"showInDefault"`
}

// SaveSearchEngineLogoDto 把搜索引擎 logo 下载保存到本地
type SaveSearchEngineLogoDto struct {
	Name string `json:"name"`
	Logo string `json:"logo"`
}

type UpdateToolsSortDto struct {
	Id   int `json:"id"`
	Sort int `json:"sort"`
}

// UpdateCatelogsSortDto 批量更新分类排序
type UpdateCatelogsSortDto struct {
	Id   int `json:"id"`
	Sort int `json:"sort"`
}

// UrlInfoDto 抓取网址得到的信息，用于后台添加工具时自动填充
type UrlInfoDto struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Logo        string `json:"logo"`
}

// SaveMemoDto 保存便签：单文档整体覆盖；UpdatedAt 为 0 时由服务端取当前时间
type SaveMemoDto struct {
	Content string `json:"content"`
	Mode    string `json:"mode"`
}
