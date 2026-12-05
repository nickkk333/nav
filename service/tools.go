package service

import (
	"database/sql"
	"strings"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// ImportTools 批量导入工具（兼容旧的 /admin/importTools 接口，只处理工具，其余保留原样）
func ImportTools(data []types.Tool, ownerID int) error {
	return ImportBackupDataForUser(types.BackupData{Tools: data}, ownerID)
}

// isRemoteImageUrl 判断 logo 是否是可下载的图片外链（http://、https://、// 开头）
func isRemoteImageUrl(logo string) bool {
	return strings.HasPrefix(logo, "//") || strings.HasPrefix(logo, "http://") || strings.HasPrefix(logo, "https://")
}

// needRefreshToolLogo 保存工具（新增/修改/导入）时判断图标是否需要重新获取，需要重新获取的情况：
//   - logo_name 指向的图片在 data/images 里并不存在（还没有本地图片，或换机器导入备份）
//   - logo_name 为空，且 logo 为空 / 是可下载的图片外链 / 是指向本机但文件不存在的本地地址
//
// 本机已经有图片（logo_name 指向的文件存在，例如后台上传的图片）时保持不动
func needRefreshToolLogo(logo string, logoName string) bool {
	logoName = strings.TrimSpace(logoName)
	if logoName != "" {
		return !LocalImageNameExist(logoName)
	}
	return needRefreshToolLogoUrl(logo)
}

// needRefreshToolLogoUrl 只按 logo 网址判断图标是否需要重新获取
func needRefreshToolLogoUrl(logo string) bool {
	logo = strings.TrimSpace(logo)
	if logo == "" {
		return true
	}
	if isRemoteImageUrl(logo) {
		return true
	}
	return needFetchLogo(logo)
}

// ToolLogo 工具图标的处理结果：
// Logo 是图标网址（可以下载到图片的 url 地址），LogoName 是下载保存到 data 目录（data/images）的图片文件名
type ToolLogo struct {
	Logo     string `json:"logo"`
	LogoName string `json:"logoName"`
}

// ResolveToolLogo 保存工具（新增/修改/导入）时统一处理图标：
//  1. 本机已经有图片（logo_name 指向的文件存在）时保持不动，原样返回
//  2. 需要重新获取时先按工具网址抓取网站图标（goscraper），抓不到再用 gstatic 的图标接口兜底
//  3. 拿到图标网址就下载保存到 data/images（文件名使用工具名称），logo 存图标网址、logoName 存文件名
//  4. 都拿不到、或图片下载失败时把两个字段都置空，前台会显示默认图标 default.png
//
// 工具没有填写网址时保留原有的 logo 网址（图片名留空，前台按网址显示或退化为默认图标）
func ResolveToolLogo(name string, siteUrl string, logo string, logoName string, ownerKey int) ToolLogo {
	logo = strings.TrimSpace(logo)
	logoName = strings.TrimSpace(logoName)
	// 图片名必须是合法的文件名，非法值（手填了路径等）直接丢掉，避免读到别的文件
	if logoName != "" && !isSafeImageFileName(logoName) {
		logger.LogError("工具 %s 的图标图片名不合法，已忽略: %s", name, logoName)
		logoName = ""
	}
	if !needRefreshToolLogo(logo, logoName) {
		return ToolLogo{Logo: logo, LogoName: logoName}
	}
	// 工具没有填写网址时没法按网址抓图标，保留原有的 logo 网址（图片名留空，前台按网址显示或退化为默认图标）
	if strings.TrimSpace(siteUrl) == "" {
		logger.LogError("工具 %s 没有填写网址，无法获取图标", name)
		return ToolLogo{Logo: logo}
	}
	return FetchToolLogoBySiteUrl(name, siteUrl, ownerKey)
}

// StartToolLogoFetchAsync 后台抓取工具图标（新增工具时用，避免接口被下载阻塞）
//
// 抓图标要访问目标站点（页面抓取 + 图片下载，最长可达 10s+），放在请求里会让「添加工具」一直转圈。
// 这里改成：先按传入的 logo/logo_name 入库并立即返回，图标在后台抓，抓到后回写 nav_table。
// 前台此时用名称首字符占位（ToolCard 的 LogoFallback），下次刷新就有真实图标了。
//
// 返回 true 表示已启动后台任务（需要抓取），false 表示无需抓取（图标本就可用）
func StartToolLogoFetchAsync(id int, name string, siteUrl string, logo string, logoName string, ownerKey int) bool {
	// 本机已经有这张图片（后台上传或之前抓过）时不用再抓
	if !needRefreshToolLogo(logo, logoName) {
		return false
	}
	if strings.TrimSpace(siteUrl) == "" {
		logger.LogError("工具 %s 没有填写网址，无法获取图标", name)
		return false
	}
	go func() {
		resolved := FetchToolLogoBySiteUrl(name, siteUrl, ownerKey)
		if resolved.Logo == "" {
			// 没抓到：保持空图标，前台用名称首字符占位，不影响工具本身已入库
			return
		}
		if err := UpdateToolLogo(id, resolved.Logo, resolved.LogoName); err != nil {
			logger.LogError("工具 %s 的图标回写失败: %s", name, err)
		}
	}()
	return true
}

// FetchToolLogoBySiteUrl 按工具网址获取图标并下载保存到本地：
// 先用 goscraper 抓网站图标，抓不到再用 gstatic 的图标接口兜底；拿到图标网址就下载保存到
// data 目录（data/images，文件名使用工具名称），返回图标网址与保存后的文件名
// 工具没有填写网址、抓不到图标、图片下载或保存失败时都返回空值（两个字段都置空，前台显示默认图标 default.png）
func FetchToolLogoBySiteUrl(name string, siteUrl string, ownerKey int) ToolLogo {
	siteUrl = strings.TrimSpace(siteUrl)
	if siteUrl == "" {
		logger.LogError("工具 %s 没有填写网址，无法获取图标", name)
		return ToolLogo{}
	}
	iconUrl := getIcon(siteUrl)
	if iconUrl == "" {
		logger.LogError("工具 %s 未能获取到图标，图标置空，前台显示默认图标", name)
		return ToolLogo{}
	}
	savedName, err := SaveToolLogo(name, iconUrl, ownerKey)
	if err != nil {
		logger.LogError("工具 %s 的图标下载失败，图标置空，前台显示默认图标: %s", name, err)
		return ToolLogo{}
	}
	if savedName == "" {
		logger.LogError("工具 %s 的图标保存失败，图标置空，前台显示默认图标: %s", name, iconUrl)
		return ToolLogo{}
	}
	logger.LogInfo("工具 %s 的图标已保存到本地: %s（来源 %s）", name, savedName, iconUrl)
	return ToolLogo{Logo: iconUrl, LogoName: savedName}
}

// ResolveUpdatedToolLogo 更新工具时处理图标（表格里改 logo 网址后的规则）：
//  1. logo 网址没有改动：按 ResolveToolLogo 的规则处理（本机已经有这张图片就原样不动）
//  2. 改成图片外链（http://、https:// 开头）：先按填写的地址下载这张图片保存到 data/images，
//     保存成功时 logo 网址保持填写的地址
//  3. 按填写的地址拿不到图片（下载失败、地址不是图片）、或改成了空与其他内容：
//     改按工具网址走 FetchToolLogoBySiteUrl 获取网站图标（goscraper，抓不到用 gstatic 兜底）
//
// 获取成功时 logo 存拿到的图标网址、logoName 存保存的图片文件名；都拿不到时两个字段都置空（前台显示默认图标 default.png）
func ResolveUpdatedToolLogo(name string, siteUrl string, logo string, logoName string, oldLogo string, ownerKey int) ToolLogo {
	logo = strings.TrimSpace(logo)
	// logo 网址没改动时按原有规则处理
	if logo == strings.TrimSpace(oldLogo) {
		return ResolveToolLogo(name, siteUrl, logo, logoName, ownerKey)
	}
	// 改成图片外链时先按填写的地址下载这张图片
	if isRemoteImageUrl(logo) {
		savedName, err := SaveToolLogoFromImageUrl(name, logo, ownerKey)
		if err != nil {
			logger.LogError("工具 %s 的图标下载失败，改按工具网址重新获取: %s", name, err)
		} else if savedName != "" {
			logger.LogInfo("工具 %s 的图标已保存到本地: %s（来源 %s）", name, savedName, logo)
			return ToolLogo{Logo: logo, LogoName: savedName}
		}
	}
	// 改成空或其他内容、或按填写的地址拿不到图片时：按工具网址重新获取网站图标
	return FetchToolLogoBySiteUrl(name, siteUrl, ownerKey)
}

// GetToolOwner 查询工具的归属用户（0 = admin 共享数据）
func GetToolOwner(id int) (int, bool) {
	var ownerID int
	if err := database.DB.QueryRow(`SELECT owner_id FROM nav_table WHERE id = ?;`, id).Scan(&ownerID); err != nil {
		return 0, false
	}
	return ownerID, true
}

// UpdateTool 更新工具，同时更新图片表。普通用户只能改自己的工具，且不能设置 hide。
func UpdateTool(data types.UpdateToolDto, actor types.Actor) error {
	ownerID, ok := GetToolOwner(data.Id)
	if !ok {
		return sql.ErrNoRows
	}
	if !actor.CanManage(ownerID) {
		return ErrForbidden
	}
	// hide 只有 admin 能设置；普通用户自己的工具不需要隐藏
	if !actor.IsAdmin {
		data.Hide = false
	}
	showInDefault := true
	if data.ShowInDefault != nil {
		showInDefault = *data.ShowInDefault
	} else if err := database.DB.QueryRow(`SELECT show_in_default FROM nav_table WHERE id = ?;`, data.Id).Scan(&showInDefault); err != nil {
		return err
	}
	_, err := database.DB.Exec(`
		UPDATE nav_table
		SET name = ?, url = ?, internal_url = ?, logo = ?, logo_name = ?, catelog = ?, "desc" = ?, sort = ?, "hide" = ?, show_in_default = ?
		WHERE id = ?;
		`, data.Name, data.Url, data.InternalUrl, data.Logo, data.LogoName, data.Catelog, data.Desc, data.Sort, data.Hide, showInDefault, data.Id)
	utils.CheckErr(err)
	// 图片已经下载到用户 images 目录时不需要再缓存到数据库，前台直接读本地图片
	if strings.TrimSpace(data.LogoName) == "" {
		UpdateImg(data.Logo)
	}
	return err
}

// ResolveToolInsertIndex 计算新工具在排序中的插入位置（count 为插入前的工具总数）
// - sort < 0：排到最后
// - sort == 0（含留空）：排到最前
// - sort > 0：插入到该序号位置（从 1 开始，超出范围则排到最后）
func ResolveToolInsertIndex(sort int, count int) int {
	if sort < 0 {
		return count
	}
	if sort == 0 {
		return 0
	}
	index := sort - 1
	if index > count {
		index = count
	}
	return index
}

// AddTool 新增工具（归属 ownerID：0 = admin 共享，> 0 = 该用户私有）
// 排序规则：-1（默认）或负数排到最后；0 或留空排到最前；正数插入到该序号位置
// 落位完成后把该归属下所有工具的排序值重排成从 1 开始依次递增
func AddTool(data types.AddToolDto, ownerID int) (int64, error) {
	tx, err := database.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	// 先取出该归属下当前所有工具 id（按排序升序），用于计算新工具的落点
	rows, err := tx.Query(`
		SELECT id FROM nav_table WHERE owner_id = ? ORDER BY sort, id;
		`, ownerID)
	if err != nil {
		return 0, err
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var eachId int64
		if err = rows.Scan(&eachId); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, eachId)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return 0, err
	}

	showInDefault := true
	if data.ShowInDefault != nil {
		showInDefault = *data.ShowInDefault
	}
	res, err := tx.Exec(`
		INSERT INTO nav_table (name, url, internal_url, logo, logo_name, catelog, "desc", sort, "hide", owner_id, show_in_default)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
		`, data.Name, data.Url, data.InternalUrl, data.Logo, data.LogoName, data.Catelog, data.Desc, data.Sort, data.Hide, ownerID, showInDefault)
	if err != nil {
		return 0, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}

	// 把新工具插到目标位置，再把该归属下所有排序值重写成 1 开始依次递增
	index := ResolveToolInsertIndex(data.Sort, len(ids))
	ordered := make([]int64, 0, len(ids)+1)
	ordered = append(ordered, ids[:index]...)
	ordered = append(ordered, id)
	ordered = append(ordered, ids[index:]...)

	stmt, err := tx.Prepare(`UPDATE nav_table SET sort = ? WHERE id = ?;`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	for i, eachId := range ordered {
		if _, err = stmt.Exec(i+1, eachId); err != nil {
			return 0, err
		}
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}
	logger.LogInfo("新增工具: %s", data.Name)

	// 图片已经下载到 data/images 时不需要再缓存到数据库，前台直接读本地图片
	if strings.TrimSpace(data.LogoName) == "" && data.Logo != "" {
		UpdateImg(data.Logo)
	}
	return id, nil
}

const toolSelectFields = `
	SELECT t.id, t.name, t.url, t.internal_url, t.logo, t.logo_name, t.catelog, t."desc", t.sort, t.hide,
		t.owner_id, IFNULL(u.name, ''), t.show_in_default
	FROM nav_table t
	LEFT JOIN nav_user u ON u.id = t.owner_id`

func scanTools(rows *sql.Rows) []types.Tool {
	defer rows.Close()
	results := make([]types.Tool, 0)
	for rows.Next() {
		var tool types.Tool
		var (
			internalUrl sql.NullString
			logoName    sql.NullString
			sortVal     sql.NullInt64
			hide        sql.NullBool
			showDefault sql.NullBool
		)
		if err := rows.Scan(&tool.Id, &tool.Name, &tool.Url, &internalUrl, &tool.Logo, &logoName, &tool.Catelog, &tool.Desc,
			&sortVal, &hide, &tool.OwnerId, &tool.OwnerName, &showDefault); err != nil {
			utils.CheckErr(err)
			continue
		}
		tool.InternalUrl = internalUrl.String
		tool.LogoName = logoName.String
		tool.Sort = int(sortVal.Int64)
		tool.Hide = hide.Bool
		tool.ShowInDefault = showDefault.Bool
		if tool.OwnerId == 0 {
			tool.OwnerName = "admin"
		}
		results = append(results, tool)
	}
	return results
}

// GetAllTool 获取全部工具（admin 视角，按排序升序；兼容旧调用）
func GetAllTool() []types.Tool {
	rows, err := database.DB.Query(toolSelectFields + ` ORDER BY t.sort, t.id;`)
	if err != nil {
		utils.CheckErr(err)
		return []types.Tool{}
	}
	return scanTools(rows)
}

// GetToolsForActor 获取当前用户能看到的工具：
//   - admin：全部工具（后台管理也用它，hidden 的共享工具仍可见）
//   - 普通用户：admin 未隐藏的共享工具 + 自己的工具
//
// 普通用户读取时叠加 nav_user_tool 里的个人排序与「默认页显示」覆盖，
// 因此首页拖拽排序、个人隐藏某张共享卡片不会影响其他用户。
func GetToolsForActor(actor types.Actor) []types.Tool {
	if actor.IsAdmin {
		return GetAllTool()
	}
	rows, err := database.DB.Query(`
		SELECT t.id, t.name, t.url, t.internal_url, t.logo, t.logo_name, t.catelog, t."desc",
			IFNULL(ut.sort, t.sort) AS sort, t.hide, t.owner_id, IFNULL(u.name, ''),
			IFNULL(ut.show_in_default, t.show_in_default) AS show_in_default
		FROM nav_table t
		LEFT JOIN nav_user u ON u.id = t.owner_id
		LEFT JOIN nav_user_tool ut ON ut.tool_id = t.id AND ut.user_id = ?
		WHERE (t.owner_id = 0 AND IFNULL(t.hide, 0) = 0) OR t.owner_id = ?
		ORDER BY sort, t.id;
		`, actor.UserID, actor.UserID)
	if err != nil {
		utils.CheckErr(err)
		return []types.Tool{}
	}
	return scanTools(rows)
}

// UpdateUserToolsSort 保存普通用户首页拖动后的个人排序（只在 nav_user_tool 里记录，不影响共享数据）
func UpdateUserToolsSort(userID int, updates []types.UpdateToolsSortDto) error {
	if userID <= 0 {
		return ErrForbidden
	}
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`
		INSERT INTO nav_user_tool (user_id, tool_id, sort, show_in_default)
		VALUES (?, ?, ?, COALESCE((SELECT show_in_default FROM nav_table WHERE id = ?), 1))
		ON CONFLICT(user_id, tool_id) DO UPDATE SET sort = excluded.sort;
		`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, update := range updates {
		if _, err = stmt.Exec(userID, update.Id, update.Sort, update.Id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetToolShowInDefault 设置某张卡片是否在首页「默认」分类显示：
// 自己能管理的卡片（admin 共享 / 自己的工具）直接改工具本身；别人的共享卡片只写个人覆盖。
func SetToolShowInDefault(actor types.Actor, toolID int, showInDefault bool) error {
	ownerID, ok := GetToolOwner(toolID)
	if !ok {
		return sql.ErrNoRows
	}
	if actor.CanManage(ownerID) {
		_, err := database.DB.Exec(`UPDATE nav_table SET show_in_default = ? WHERE id = ?;`, showInDefault, toolID)
		return err
	}
	_, err := database.DB.Exec(`
		INSERT INTO nav_user_tool (user_id, tool_id, sort, show_in_default)
		VALUES (?, ?, COALESCE((SELECT sort FROM nav_table WHERE id = ?), 0), ?)
		ON CONFLICT(user_id, tool_id) DO UPDATE SET show_in_default = excluded.show_in_default;
		`, actor.UserID, toolID, toolID, showInDefault)
	return err
}

// GetToolLogoById 根据 id 取出工具的图标网址与保存到本地的图片名（更新/删除前用于清理旧的本地图片）
func GetToolLogoById(id int) (string, string) {
	var (
		logo     sql.NullString
		logoName sql.NullString
	)
	err := database.DB.QueryRow(`SELECT logo, logo_name FROM nav_table WHERE id = ?;`, id).Scan(&logo, &logoName)
	if err != nil && err != sql.ErrNoRows {
		utils.CheckErr(err)
	}
	return logo.String, logoName.String
}

// GetToolNameAndLogoById 根据 id 取出工具名称与图标信息（图标网址、保存到本地的图片名）
// 给工具上传本地图标时用：名称用于生成图片文件名，原图标用于上传后清理被替换掉的旧图片
// 工具不存在时最后一个返回值为 false
func GetToolNameAndLogoById(id int) (string, string, string, bool) {
	var (
		name     sql.NullString
		logo     sql.NullString
		logoName sql.NullString
	)
	err := database.DB.QueryRow(`SELECT name, logo, logo_name FROM nav_table WHERE id = ?;`, id).
		Scan(&name, &logo, &logoName)
	if err == sql.ErrNoRows {
		return "", "", "", false
	}
	if err != nil {
		utils.CheckErr(err)
		return "", "", "", false
	}
	return name.String, logo.String, logoName.String, true
}

// UpdateToolLogo 只更新工具的图标（图标网址与保存到本地的图片名），其余字段不动
// 用于给工具上传本地图标：logo 存本地图片地址，logoName 存文件名
func UpdateToolLogo(id int, logo string, logoName string) error {
	_, err := database.DB.Exec(`UPDATE nav_table SET logo = ?, logo_name = ? WHERE id = ?;`, logo, logoName, id)
	utils.CheckErr(err)
	return err
}

// RemoveToolLogoIfUnused 清理工具换掉或删除后的本地旧图片，还有别的工具在用同一张图片时不删
// 需要在更新/删除数据库记录之后调用；图标网址等非本地图片不做处理
// logoName 为工具原来的图片名（logo_name），为空时兼容老数据从 logo 里取本地图片地址
func RemoveToolLogoIfUnused(logo string, logoName string) {
	name := strings.TrimSpace(logoName)
	if !isSafeImageFileName(name) {
		name = LocalImageName(logo)
	}
	if name == "" {
		return
	}
	// 还有别的工具在引用这张图片（logo_name 指向它，或老数据把本地地址存在 logo 里）时不删
	var count int
	if err := database.DB.QueryRow(
		`SELECT COUNT(*) FROM nav_table WHERE logo_name = ? OR logo = ?;`,
		name, UploadUrlPrefix+name).Scan(&count); err != nil {
		utils.CheckErr(err)
		return
	}
	if count > 0 {
		return
	}
	RemoveLocalImageByName(name)
}

// UpdateToolsSort 批量更新工具排序：admin 可改全部，普通用户只能改自己的工具
func UpdateToolsSort(updates []types.UpdateToolsSortDto, actor types.Actor) error {
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var stmt *sql.Stmt
	if actor.IsAdmin {
		stmt, err = tx.Prepare(`UPDATE nav_table SET sort = ? WHERE id = ?`)
	} else {
		stmt, err = tx.Prepare(`UPDATE nav_table SET sort = ? WHERE id = ? AND owner_id = ?`)
	}
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, update := range updates {
		if actor.IsAdmin {
			if _, err = stmt.Exec(update.Sort, update.Id); err != nil {
				return err
			}
		} else if _, err = stmt.Exec(update.Sort, update.Id, actor.UserID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
