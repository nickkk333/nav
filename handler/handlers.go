package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/middleware"
	"github.com/nickkk333/nav/service"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// publicUser 下发给前端的用户信息（不含密码、唯一识别码）
func publicUser(id int, name string, role string) gin.H {
	return gin.H{"id": id, "name": name, "role": role}
}

// respondError 按错误类型返回：没有权限 403，其余 400
func respondError(c *gin.Context, err error) {
	if errors.Is(err, service.ErrForbidden) {
		c.JSON(http.StatusForbidden, gin.H{
			"success":      false,
			"errorMessage": "没有权限操作其他用户的数据",
		})
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{
		"success":      false,
		"errorMessage": err.Error(),
	})
}

func roleOf(actor types.Actor) string {
	if actor.IsAdmin {
		return types.RoleAdmin
	}
	return types.RoleUser
}

// setAuthCookie 登录成功后把登录态同时写入 HttpOnly Cookie：
// 首页的图片、便签附件是用 <img>/<a> 直接引用的，浏览器不会给它们带 Authorization 头，
// 服务端只对 GET 请求接受用这个 Cookie 鉴权（见 middleware.JWTMiddleware）
func setAuthCookie(c *gin.Context, token string, ttl time.Duration) {
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(utils.AuthCookieName, token, int(ttl.Seconds()), "/", "", secure, true)
}

func clearAuthCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(utils.AuthCookieName, "", -1, "/", "", false, true)
}

func ExportToolsHandler(c *gin.Context) {
	tools := service.GetAdminTools(middleware.Actor(c))
	c.JSON(200, gin.H{
		"success": true,
		"message": "导出工具成功",
		"data":    tools,
	})
}

// ExportAllHandler 导出当前用户的数据：工具、分类、搜索引擎与便签
// 图标只导出图标网址：工具的图片名（logoName）与搜索引擎的 logo 都不导出，导入后由服务端按网址重新获取图标
func ExportAllHandler(c *gin.Context) {
	c.JSON(200, gin.H{
		"success": true,
		"message": "导出数据成功",
		"data":    service.ExportBackupData(middleware.Actor(c)),
	})
}

// ImportAllHandler 导入备份数据到当前用户的数据范围（工具、分类、搜索引擎与便签）
// 工具、搜索引擎同 id 的记录会被覆盖，未出现在备份里的记录保持不动；
// 便签合并导入（保留现有的，备份内容追加，重复的跳过）；导入后服务端会自动获取图片
// 老备份里的 todos 字段会被忽略（待办功能已移除）
func ImportAllHandler(c *gin.Context) {
	var data types.BackupData
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if len(data.Tools) == 0 && len(data.Catelogs) == 0 && len(data.SearchEngines) == 0 &&
		data.Memo == nil && len(data.MemoVersions) == 0 && len(data.Todos) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "备份文件内容为空",
		})
		return
	}
	if err := service.ImportBackupData(middleware.Actor(c), data); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "导入数据成功",
		"data": gin.H{
			"tools":         len(data.Tools),
			"catelogs":      len(data.Catelogs),
			"searchEngines": len(data.SearchEngines),
			"memoVersions":  len(data.MemoVersions),
		},
	})
}

func ImportToolsHandler(c *gin.Context) {
	var tools []types.Tool
	err := c.ShouldBindJSON(&tools)
	if err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	// 导入所有工具（兼容旧接口，只处理工具）
	if err := service.ImportTools(middleware.Actor(c), tools); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "导入工具成功",
	})
}

// DeleteApiTokenHandler 停用 API Token：管理员可以停用任何 Token，普通用户只能停用自己的
func DeleteApiTokenHandler(c *gin.Context) {
	id := c.Param("id")
	numberId, err := strconv.Atoi(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "errorMessage": "无效的ID"})
		return
	}
	if err := service.DisableApiToken(middleware.Actor(c), numberId); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "删除 API Token 成功",
	})
}

// AddApiTokenHandler 生成 API Token：管理员可以指定属于哪个用户（ownerId），普通用户只能给自己生成
func AddApiTokenHandler(c *gin.Context) {
	var token types.AddTokenDto
	if err := c.ShouldBindJSON(&token); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	created, err := service.CreateApiToken(middleware.Actor(c), token.Name, token.OwnerId)
	if err != nil {
		if errors.Is(err, service.ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "errorMessage": err.Error()})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	// Token 的值只在生成时完整返回一次
	c.JSON(200, gin.H{
		"success": true,
		"data": gin.H{
			"id":        created.Id,
			"Value":     created.Value,
			"Name":      created.Name,
			"ownerId":   created.OwnerId,
			"ownerName": created.OwnerName,
		},
		"message": "添加 Token 成功",
	})
}

func UpdateSettingHandler(c *gin.Context) {
	var data types.Setting
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	actor := middleware.Actor(c)
	logger.LogInfo("更新配置（uid=%d）: %+v", actor.UserID, data)
	oldSetting := service.GetSetting(actor.UserID)
	if err := service.UpdateSetting(actor, data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	// 清理被替换掉的上传图片
	service.CleanupReplacedUploadedImages(actor.UserID, oldSetting, data)
	c.JSON(200, gin.H{
		"success": true,
		"message": "更新配置成功",
	})
}

// UpdateUserHandler 修改当前用户自己的账号信息（管理员：用户名 + 密码；普通用户：只能改密码）
func UpdateUserHandler(c *gin.Context) {
	var data types.UpdateUserDto
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.UpdateUser(middleware.Actor(c), data); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "更新用户成功",
	})
}

func UpdateSiteConfigHandler(c *gin.Context) {
	var data types.SiteConfig
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.UpdateSiteConfig(middleware.Actor(c).UserID, data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "更新网站配置成功",
	})
}

// UpdateAdminTableColumnsHandler 保存后台表格隐藏列配置。
// 配置按用户保存在服务端，同一用户的多台设备读取同一份数据实现同步；
// 只更新这一列，不与系统设置表单的整包提交互相覆盖
func UpdateAdminTableColumnsHandler(c *gin.Context) {
	var payload struct {
		HiddenColumns string `json:"hiddenColumns"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "errorMessage": "参数格式不正确"})
		return
	}
	hidden := strings.TrimSpace(payload.HiddenColumns)
	if len(hidden) > 8192 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "errorMessage": "列配置过长"})
		return
	}
	// 必须是「表格 -> 隐藏列 key 数组」的 JSON 对象，避免脏数据存进去
	if hidden != "" {
		var parsed map[string][]string
		if err := json.Unmarshal([]byte(hidden), &parsed); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "errorMessage": "列配置格式不正确"})
			return
		}
	}
	if err := service.UpdateAdminHiddenColumns(middleware.Actor(c).UserID, hidden); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "errorMessage": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "列配置已保存"})
}

// MeHandler 当前登录用户（前端据此决定显示哪些管理入口）
func MeHandler(c *gin.Context) {
	actor := middleware.Actor(c)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    publicUser(actor.UserID, actor.Name, roleOf(actor)),
	})
}

// GetAllHandler 首页数据：当前用户可见的卡片（已按个人顺序排好）、分类标签与他自己的站点设置
func GetAllHandler(c *gin.Context) {
	actor := middleware.Actor(c)
	tools, catelogs := service.HomeView(actor)
	c.JSON(200, gin.H{
		"success": true,
		"data": gin.H{
			"tools":      tools,
			"catelogs":   catelogs,
			"setting":    service.GetSetting(actor.UserID),
			"siteConfig": service.GetSiteConfig(actor.UserID),
			"user":       publicUser(actor.UserID, actor.Name, roleOf(actor)),
		},
	})
}

func GetLogoImgHandler(c *gin.Context) {
	url := c.Query("url")
	if url == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "URL参数不能为空",
		})
		return
	}
	// 只从图片缓存里取图标（外链图标在保存工具时下载到数据目录的 imgcache）：缓存里没有就返回 404，
	// 前台 <img> 会触发 error 事件并用名称首字符占位（ui/src/components/LogoFallback.vue）；
	// 这里不能返回内置的灰圈占位图，否则前台会以为图片加载成功，把占位图当成网站图标显示
	// 内置图标文件名（例如 baidu.ico）随前端一起内嵌在 public 里，前端按静态资源路径直接请求，不走这个接口
	imgBuffer := service.GetCachedImg(middleware.Actor(c).UserID, url)
	if len(imgBuffer) == 0 {
		c.JSON(http.StatusNotFound, gin.H{
			"success":      false,
			"errorMessage": "未找到图片",
		})
		return
	}
	// 按内容嗅探真实类型（缓存文件没有扩展名，老实现按 url 后缀猜，gstatic 这类无后缀地址会一律判成 x-icon）
	// 直接输出二进制数据，避免 string 转换导致的内存多分配
	c.Data(http.StatusOK, service.CachedImgContentType(url, imgBuffer), imgBuffer)
}

// UploadImageHandler 上传图片（背景图 / logo 等）到当前用户的数据目录，返回可直接使用的 url
func UploadImageHandler(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		logger.LogError("解析上传文件失败: %s", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "请选择要上传的图片",
		})
		return
	}
	url, err := service.SaveUploadedImage(middleware.Actor(c).UserID, fileHeader)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "上传成功",
		"data": gin.H{
			"url": url,
		},
	})
}

// GetBingWallpaperHandler 输出本地保存的必应每日壁纸（前台未配置背景图时的默认背景）
// 始终输出固定文件名的副本「每日壁纸.后缀」，是否保留按日期命名的历史壁纸由后台开关决定
func GetBingWallpaperHandler(c *gin.Context) {
	// 每天首次访问时补一次：本地还没有壁纸图片才下载，并把最新历史壁纸同步成固定副本
	service.EnsureBingWallpaper()
	path, ok := service.GetBingWallpaperPath()
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{
			"success":      false,
			"errorMessage": "必应每日壁纸不存在",
		})
		return
	}
	// 壁纸每天都会更新（路径固定但内容会变），因此不做长时间缓存
	c.Header("Cache-Control", "no-cache")
	c.File(path)
}

// GetBingWallpaperInfoHandler 返回必应每日壁纸的信息（图片描述），供前台搜索框 placeholder 显示
// 描述优先读下载时保存的元数据（service.bingWallpaperMeta），老版本没有元数据时从壁纸文件名解析；
// 本地还没有任何壁纸时先同步下载一次；拿不到描述时 title 为空字符串，前台回落到默认 placeholder
func GetBingWallpaperInfoHandler(c *gin.Context) {
	// 与 GetBingWallpaperHandler 相同的兜底：本地无壁纸时才同步拉一次
	service.EnsureBingWallpaper()
	// 壁纸每天都会更新，不做缓存
	c.Header("Cache-Control", "no-cache")
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"title": service.BingWallpaperTitle(),
		},
	})
}

// GetUploadedImageHandler 输出本地图片：先在当前用户的数据目录里找，共享内容的图标在管理员的目录里
func GetUploadedImageHandler(c *gin.Context) {
	path, ok := service.GetUploadedImagePath(middleware.Actor(c).UserID, c.Param("name"))
	if !ok {
		// 图片可能稍后才生成（保存工具时会重新下载），这里不做缓存，
		// 避免浏览器一直用这张“图片不存在”的响应
		c.Header("Cache-Control", "no-cache")
		c.JSON(http.StatusNotFound, gin.H{
			"success":      false,
			"errorMessage": "图片不存在",
		})
		return
	}
	// 上传的图片带唯一文件名，但工具 logo 是按名称保存的（重新下载会覆盖同名文件），
	// 因此不做长时间缓存：浏览器带 If-Modified-Since 回源校验，图片换了能立刻拿到新的，没换返回 304。
	// 不同用户的数据目录里可能有同名文件（按工具名保存的图标），缓存键要带上登录态
	c.Header("Cache-Control", "no-cache")
	c.Header("Vary", "Cookie")
	c.File(path)
}

// GetAdminAllDataHandler 管理页数据：当前用户能管理的工具 / 分类、他自己的站点设置与网站配置、
// 用户信息、API Token；管理员额外拿到全部用户列表
func GetAdminAllDataHandler(c *gin.Context) {
	actor := middleware.Actor(c)
	// 「默认页显示」用当前用户实际生效的值（个人配置优先），和首页默认栏保持一致
	tools := service.GetAdminToolsView(actor)
	catelogs := service.GetAdminCatelogs(actor)
	data := gin.H{
		"tools":      tools,
		"catelogs":   catelogs,
		"setting":    service.GetSetting(actor.UserID),
		"siteConfig": service.GetSiteConfig(actor.UserID),
		"user":       publicUser(actor.UserID, actor.Name, roleOf(actor)),
		"tokens":     service.ListTokens(actor),
	}
	if actor.IsAdmin {
		data["users"] = service.ListUsers()
	}
	c.JSON(200, gin.H{
		"success": true,
		"data":    data,
	})
}

func LoginHandler(c *gin.Context) {
	var data types.LoginDto
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	user := service.GetUser(data.Name)
	// 用户名与密码错误返回同一文案，避免攻击者枚举用户名；失败计入限流
	if user.Id == 0 || !utils.CheckPassword(data.Password, user.Password) {
		middleware.LoginFail(c)
		c.JSON(200, gin.H{
			"success":      false,
			"errorMessage": "用户名或密码错误",
		})
		return
	}
	middleware.LoginSuccess(c)
	// 存量明文密码在登录成功后原地升级为 bcrypt 哈希（见 service.UpgradePasswordHash）
	if !utils.IsPasswordHash(user.Password) {
		service.UpgradePasswordHash(user.Id, data.Password)
	}
	// 生成 token：勾选「保持登录」时 7 天内免登录，否则 1 天
	token, err := utils.SignJWT(user, data.Remember)
	if err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "登录失败：" + err.Error(),
		})
		return
	}
	setAuthCookie(c, token, utils.SessionTTL(data.Remember))

	c.JSON(200, gin.H{
		"success": true,
		"message": "登录成功",
		"data": gin.H{
			"user":  publicUser(user.Id, user.Name, user.Role),
			"token": token,
		},
	})
}

// LogoutHandler 退出登录：登录态是 JWT，服务端不保存会话，这里负责清掉图片 / 附件鉴权用的 Cookie
func LogoutHandler(c *gin.Context) {
	clearAuthCookie(c)
	c.JSON(200, gin.H{
		"success": true,
		"message": "登出成功",
	})
}

func AddToolHandler(c *gin.Context) {
	// 添加工具
	var data types.AddToolDto
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	actor := middleware.Actor(c)

	// 排序落点与全表排序值重排都由 service.AddTool 处理：
	// -1（默认）或负数排到最后；0 或留空排到最前；正数插入到该序号位置，最终排序值从 1 开始依次递增
	// 图标先按提交的值入库，不在这里同步抓取（抓图标要访问目标站点，最长 10s+，会把接口卡住）
	id, err := service.AddTool(actor, data)
	if err != nil {
		respondError(c, err)
		return
	}
	// 工具已入库，图标交给后台抓：抓到后回写 nav_table，前台先用名称首字符占位
	fetching := service.StartToolLogoFetchAsync(actor.UserID, int(id), data.Name, data.Url, data.Logo, data.LogoName)
	c.JSON(200, gin.H{
		"success": true,
		"message": "添加成功",
		"data": gin.H{
			"id": id,
			// 图标还在后台抓，前台据此提示「图标稍后自动补上」
			"logoFetching": fetching,
		},
	})
}

func DeleteToolHandler(c *gin.Context) {
	// 删除工具：只能删除自己添加的（管理员可以删除任何工具）
	id := c.Param("id")
	numberId, err := strconv.Atoi(id)
	if err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "无效的ID",
		})
		return
	}
	if err := service.DeleteTool(middleware.Actor(c), numberId); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "删除成功",
	})
}

// GetUrlInfoHandler 抓取网址信息，供后台添加工具时自动填充
func GetUrlInfoHandler(c *gin.Context) {
	target := strings.TrimSpace(c.Query("url"))
	if target == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "缺少 url 参数",
		})
		return
	}
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "网址必须以 http:// 或 https:// 开头",
		})
		return
	}
	logger.LogInfo("获取网址信息: %s", target)
	c.JSON(200, gin.H{
		"success": true,
		"message": "获取网址信息成功",
		"data":    service.GetUrlInfo(target),
	})
}

func UpdateToolHandler(c *gin.Context) {
	// 更新工具（管理员可以修改任何工具，普通用户只能修改自己的）
	var data types.UpdateToolDto
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.UpdateTool(middleware.Actor(c), data); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "更新成功",
	})
}

// UploadToolLogoHandler 给工具上传本地图标：图片按「工具名称 + 图片后缀」命名保存到工具所属用户的数据目录
// （images，与按网址自动下载的图标命名一致），并更新该工具的图标网址与 logo 图片名
func UploadToolLogoHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "无效的ID",
		})
		return
	}
	fileHeader, err := c.FormFile("file")
	if err != nil {
		logger.LogError("解析上传文件失败: %s", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "请选择要上传的图片",
		})
		return
	}
	actor := middleware.Actor(c)
	tool, ok := service.GetTool(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{
			"success":      false,
			"errorMessage": "工具不存在",
		})
		return
	}
	if !actor.CanManage(tool.OwnerId) {
		respondError(c, service.ErrForbidden)
		return
	}
	// 图片名用工具名称生成，所以先取出名称；原图标用于上传后清理被替换掉的旧图片
	name, oldLogo, oldLogoName, ok := service.GetToolNameAndLogoById(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{
			"success":      false,
			"errorMessage": "工具不存在",
		})
		return
	}
	uid := service.OwnerDirUid(tool.OwnerId)
	savedName, err := service.SaveToolLogoFromUpload(uid, name, fileHeader)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	logo := service.UploadUrlPrefix + savedName
	if err := service.UpdateToolLogo(id, logo, savedName); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success":      false,
			"errorMessage": "更新工具图标失败",
		})
		return
	}
	// 图标换掉（文件名变化）时删除旧的本地图片，还有别的工具在用时不删
	if oldLogoName != savedName || oldLogo != logo {
		service.RemoveToolLogoIfUnused(uid, oldLogo, oldLogoName)
	}
	logger.LogInfo("工具 %s 的图标已上传到本地: %s", name, savedName)
	c.JSON(200, gin.H{
		"success": true,
		"message": "图片已保存到数据目录",
		"data": gin.H{
			"name": savedName,
			"url":  logo,
		},
	})
}

func AddCatelogHandler(c *gin.Context) {
	// 添加分类
	var data types.AddCatelogDto
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.AddCatelog(middleware.Actor(c), data); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "增加分类成功",
	})
}

func DeleteCatelogHandler(c *gin.Context) {
	// 删除分类（同时删除同一归属下该分类里的所有工具；普通用户不能删除 admin 共享的分类）
	id := c.Param("id")
	if err := service.DeleteCatelog(middleware.Actor(c), parseIntDefault(id)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "删除分类成功",
	})
}

func UpdateCatelogHandler(c *gin.Context) {
	// 更新分类
	var data types.UpdateCatelogDto
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.UpdateCatelog(middleware.Actor(c), data); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "更新分类成功",
	})
}

// SetToolSharedHandler 管理员设置工具是否共享（归属「共享」或在管理员名下）
func SetToolSharedHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "errorMessage": "无效的ID"})
		return
	}
	var data types.SetSharedDto
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.SetToolShared(middleware.Actor(c), id, data.Shared); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{"success": true, "message": "已保存"})
}

// SetCatelogSharedHandler 管理员设置分类是否共享
func SetCatelogSharedHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "errorMessage": "无效的ID"})
		return
	}
	var data types.SetSharedDto
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.SetCatelogShared(middleware.Actor(c), id, data.Shared); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{"success": true, "message": "已保存"})
}

// SetSearchEngineSharedHandler 管理员设置搜索引擎是否共享
func SetSearchEngineSharedHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "errorMessage": "无效的ID"})
		return
	}
	var data types.SetSharedDto
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.SetSearchEngineShared(middleware.Actor(c), id, data.Shared); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{"success": true, "message": "已保存"})
}

func UpdateCatelogsSortHandler(c *gin.Context) {
	var updates []types.UpdateCatelogsSortDto
	if err := c.ShouldBindJSON(&updates); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.UpdateCatelogsSort(middleware.Actor(c), updates); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "更新排序成功",
	})
}

func parseIntDefault(raw string) int {
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return value
}

func ManifastHanlder(c *gin.Context) {
	// 已登录时按该用户的站点设置生成；未登录（浏览器安装 PWA 时）用默认值
	setting := types.Setting{Title: "Nav", Logo192: "logo192.png", Logo512: "logo512.png"}
	if middleware.IsAuthenticated(c) {
		setting = service.GetSetting(middleware.Actor(c).UserID)
	}
	title := setting.Title

	var icons = []gin.H{}

	logo192 := setting.Logo192
	if logo192 == "" {
		logo192 = "logo192.png"
	}

	logo512 := setting.Logo512
	if logo512 == "" {
		logo512 = "logo512.png"
	}

	icons = append(icons, gin.H{
		"src":   logo192,
		"type":  "image/png",
		"sizes": "192x192",
	})
	icons = append(icons, gin.H{
		"src":   logo512,
		"type":  "image/png",
		"sizes": "512x512",
	})

	if title == "" {
		title = "Nav"
	}
	c.JSON(200, gin.H{
		"short_name":       title,
		"name":             title,
		"icons":            icons,
		"start_url":        "/",
		"display":          "standalone",
		"scope":            "/",
		"theme_color":      "#000000",
		"background_color": "#ffffff",
	})
}

// UpdateToolsSortHandler 后台「工具管理」的拖拽排序：更新工具自身的排序值
func UpdateToolsSortHandler(c *gin.Context) {
	var updates []types.UpdateToolsSortDto
	if err := c.ShouldBindJSON(&updates); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.UpdateToolsSort(middleware.Actor(c), updates); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "更新排序成功",
	})
}

// UpdateUserCatelogsSortHandler 分类管理页拖动排序：只保存到当前用户的个人顺序，不影响其他人
func UpdateUserCatelogsSortHandler(c *gin.Context) {
	var updates []types.UpdateCatelogsSortDto
	if err := c.ShouldBindJSON(&updates); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.UpdateUserCatelogsSort(middleware.Actor(c), updates); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "更新排序成功",
	})
}

// UpdateUserToolsSortHandler 首页拖动排序：只保存到当前用户的个人配置，不影响其他人
func UpdateUserToolsSortHandler(c *gin.Context) {
	var updates []types.UpdateUserToolsSortDto
	if err := c.ShouldBindJSON(&updates); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.UpdateUserToolsSort(middleware.Actor(c), updates); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "更新排序成功",
	})
}

// UpdateUserSearchEnginesSortHandler 搜索引擎管理页拖动排序：只保存到当前用户的个人顺序，不影响其他人
func UpdateUserSearchEnginesSortHandler(c *gin.Context) {
	var updates []types.UpdateUserSearchEnginesSortDto
	if err := c.ShouldBindJSON(&updates); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.UpdateUserSearchEnginesSort(middleware.Actor(c), updates); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "更新排序成功",
	})
}

// SetToolShowInDefaultHandler 设置卡片「是否在默认页显示」：管理员改的是工具自身的默认值（对所有人生效），
// 普通用户改的是只对自己生效的个人配置
func SetToolShowInDefaultHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "errorMessage": "无效的ID"})
		return
	}
	var data types.SetToolShowInDefaultDto
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.SetToolShowInDefault(middleware.Actor(c), id, data.ShowInDefault); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "已保存",
	})
}

// ==================== 搜索引擎相关处理函数 ====================

// GetAllSearchEnginesHandler 当前用户能看到的全部搜索引擎（后台管理与「默认搜索引擎」下拉用）
func GetAllSearchEnginesHandler(c *gin.Context) {
	engines := service.GetAdminSearchEngines(middleware.Actor(c))
	c.JSON(200, gin.H{
		"success": true,
		"data":    engines,
	})
}

// GetEnabledSearchEnginesHandler 获取当前用户启用的搜索引擎（用于首页搜索功能）
func GetEnabledSearchEnginesHandler(c *gin.Context) {
	engines := service.GetEnabledSearchEngines(middleware.Actor(c))
	c.JSON(200, gin.H{
		"success": true,
		"data":    engines,
	})
}

// GetDefaultSearchEngineHandler 获取解析后的默认搜索引擎：用于回车无匹配卡片、或按 Ctrl+Enter 时的「默认搜索引擎」解析。
// ignoreEnabled=true（Ctrl+Enter）不考虑是否有启用的引擎，直接用设置：自动→所有引擎的第一个，特定→选中的那个；
// ignoreEnabled=false（回车）按规则解析：
//   - 自动：有启用的用第一个启用的，没有启用的用所有引擎的第一个；
//   - 特定引擎：有启用的用第一个启用的，没有启用的（全禁用）才用选中的那个（若被删除则回落所有第一个）。
func GetDefaultSearchEngineHandler(c *gin.Context) {
	actor := middleware.Actor(c)
	ignoreEnabled := c.Query("ignoreEnabled") == "1"
	engines := service.GetUsableSearchEngines(actor)
	setting := service.GetSetting(actor.UserID)
	// service 已按当前用户的个人顺序返回，「第一个」即个人顺序里的第一个
	all := engines
	enabled := make([]types.SearchEngine, 0, len(all))
	for _, e := range all {
		if e.Enabled {
			enabled = append(enabled, e)
		}
	}
	var chosen *types.SearchEngine
	if setting.DefaultSearchEngine == 0 {
		// 自动
		if ignoreEnabled {
			if len(all) > 0 {
				chosen = &all[0]
			}
		} else {
			if len(enabled) > 0 {
				chosen = &enabled[0]
			} else if len(all) > 0 {
				chosen = &all[0]
			}
		}
	} else {
		// 特定引擎
		if ignoreEnabled {
			// Ctrl+Enter：不考虑启用，直接用选中的那个
			for i := range all {
				if all[i].Id == setting.DefaultSearchEngine {
					chosen = &all[i]
					break
				}
			}
			if chosen == nil {
				if len(enabled) > 0 {
					chosen = &enabled[0]
				} else if len(all) > 0 {
					chosen = &all[0]
				}
			}
		} else {
			// 回车：有启用的引擎则用第一个启用的；没有启用的（全禁用）才用选中的默认
			if len(enabled) > 0 {
				chosen = &enabled[0]
			} else {
				for i := range all {
					if all[i].Id == setting.DefaultSearchEngine {
						chosen = &all[i]
						break
					}
				}
				if chosen == nil && len(all) > 0 {
					chosen = &all[0]
				}
			}
		}
	}
	if chosen == nil {
		// 兜底：数据库为空时的内置百度
		chosen = &types.SearchEngine{Id: 0, Name: "百度", BaseUrl: "https://www.baidu.com/s", QueryParam: "wd"}
	}
	c.JSON(200, gin.H{
		"success": true,
		"data":    *chosen,
	})
}

// AddSearchEngineHandler 添加搜索引擎（管理员添加的是所有用户可见的共享引擎）
func AddSearchEngineHandler(c *gin.Context) {
	var engine types.SearchEngine
	if err := c.ShouldBindJSON(&engine); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	id, err := service.AddSearchEngine(middleware.Actor(c), engine)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "添加搜索引擎成功",
		"data": gin.H{
			"id": id,
		},
	})
}

// SaveSearchEngineLogoHandler 下载搜索引擎 logo 并保存到当前用户的数据目录（文件名使用搜索引擎名称）
func SaveSearchEngineLogoHandler(c *gin.Context) {
	var data types.SaveSearchEngineLogoDto
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	actor := middleware.Actor(c)
	localUrl, err := service.SaveSearchEngineLogo(actor.UserID, data.Name, data.Logo)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "logo 已保存到本地",
		"data": gin.H{
			"url": localUrl,
		},
	})
}

// UpdateSearchEngineHandler 更新搜索引擎（普通用户只能修改自己添加的）
func UpdateSearchEngineHandler(c *gin.Context) {
	var engine types.SearchEngine
	err := c.ShouldBindJSON(&engine)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}

	// 从URL参数获取ID
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "无效的ID",
		})
		return
	}
	engine.Id = id
	engine.OwnerId = 0

	if err := service.UpdateSearchEngine(middleware.Actor(c), engine); err != nil {
		if errors.Is(err, service.ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "errorMessage": "没有权限修改 admin 共享的搜索引擎"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "更新搜索引擎成功",
	})
}

// DeleteSearchEngineHandler 删除搜索引擎（普通用户只能删除自己添加的）
func DeleteSearchEngineHandler(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "无效的ID",
		})
		return
	}
	if err := service.DeleteSearchEngine(middleware.Actor(c), id); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "删除搜索引擎成功",
	})
}

// UpdateSearchEngineSortHandler 更新搜索引擎排序
func UpdateSearchEngineSortHandler(c *gin.Context) {
	var sortData []struct {
		Id   int `json:"id"`
		Sort int `json:"sort"`
	}
	err := c.ShouldBindJSON(&sortData)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err = service.UpdateSearchEngineSort(middleware.Actor(c), sortData); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "更新排序成功",
	})
}

// ==================== 用户管理（仅管理员） ====================

// GetUsersHandler 全部用户（含唯一识别码，只有管理员能看）
func GetUsersHandler(c *gin.Context) {
	c.JSON(200, gin.H{
		"success": true,
		"data":    service.ListUsers(),
	})
}

// CreateUserHandler 创建新用户：只需要用户名，服务端生成唯一识别码作为初始密码
func CreateUserHandler(c *gin.Context) {
	var data types.CreateUserDto
	if err := c.ShouldBindJSON(&data); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	user, err := service.CreateUser(data.Name)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "用户创建成功",
		"data":    user,
	})
}

// AdminUpdateUserHandler 管理员修改用户：可以改用户名、重置密码（留空表示不修改），唯一识别码不会被改动
func AdminUpdateUserHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "errorMessage": "无效的ID"})
		return
	}
	var data types.AdminUpdateUserDto
	if err := c.ShouldBindJSON(&data); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	if err := service.AdminUpdateUser(id, data.Name, data.Password); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "用户已更新",
	})
}

// DeleteUserHandler 删除用户及其全部数据（不能删除管理员）
func DeleteUserHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "errorMessage": "无效的ID"})
		return
	}
	if err := service.DeleteUser(id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "用户已删除",
	})
}

// CreateUserTokenHandler 管理员为指定用户生成 API Token：生成后交给该用户，在浏览器扩展里使用
func CreateUserTokenHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "errorMessage": "无效的ID"})
		return
	}
	var data types.AddTokenDto
	if err := c.ShouldBindJSON(&data); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	token, err := service.CreateApiToken(middleware.Actor(c), data.Name, id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "Token 已生成",
		"data":    token,
	})
}
