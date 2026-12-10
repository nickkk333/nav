package service

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// toolColumns 工具查询的公共列（t 为 nav_table 的别名）
const toolColumns = `t.id, t.name, t.url, t.internal_url, t.logo, t.logo_name, t.catelog, t."desc", t.sort, t."hide",
	t.owner_id, t.catelog_id, t.show_in_default`

// sharedNotHiddenSql 共享数据里「对普通用户可见」的条件：自身没有隐藏，所在分类也没有被管理员隐藏。
// 分类记录不存在（历史数据）时按可见处理
const sharedNotHiddenSql = `t.owner_id = 0 AND IFNULL(t."hide", 0) = 0
		AND IFNULL((SELECT c."hide" FROM nav_catelog c WHERE c.id = t.catelog_id), 0) = 0`

// toolVisibleWhere 当前用户在首页能看到的卡片范围：自己的加上共享的（未隐藏、所在分类未隐藏）。
// 管理员与普通用户一致：管理员自己新增的卡片默认归自己，需要「共享」后才对所有用户可见。
func toolVisibleWhere(actor types.Actor) (string, []any) {
	return `(t.owner_id = ?) OR (` + sharedNotHiddenSql + `)`, []any{actor.UserID}
}

// OwnerDirUid 工具 / 搜索引擎的图标文件所在的数据目录对应的用户 id：共享数据（归属 0）的文件在管理员目录里
func OwnerDirUid(ownerID int) int {
	return ownerDirUid(ownerID)
}

// ownerDirUid 工具 / 搜索引擎的图标文件所在的数据目录：共享数据（归属 0）的文件在管理员目录里
func ownerDirUid(ownerID int) int {
	if ownerID == types.OwnerShared {
		return database.AdminID()
	}
	return ownerID
}

// queryTools 按条件查询工具并带上归属用户名
func queryTools(where string, args ...any) []types.Tool {
	rows, err := database.DB.Query(`SELECT `+toolColumns+`, IFNULL(u.name, '') FROM nav_table t
		LEFT JOIN nav_user u ON u.id = t.owner_id
		WHERE `+where+` ORDER BY t.sort, t.id;`, args...)
	if err != nil {
		utils.CheckErr(err)
		return []types.Tool{}
	}
	defer rows.Close()
	tools := make([]types.Tool, 0)
	for rows.Next() {
		var tool types.Tool
		var ownerName string
		if err := scanJoined(rows, &tool, &ownerName); err != nil {
			utils.CheckErr(err)
			continue
		}
		tool.OwnerName = ownerName
		tools = append(tools, tool)
	}
	return tools
}

// scanJoined 扫描一行工具（含归属用户名）
func scanJoined(rows *sql.Rows, tool *types.Tool, ownerName *string) error {
	var (
		internalUrl sql.NullString
		logoName    sql.NullString
		sortVal     sql.NullInt64
		hide        sql.NullBool
		show        sql.NullBool
	)
	if err := rows.Scan(&tool.Id, &tool.Name, &tool.Url, &internalUrl, &tool.Logo, &logoName, &tool.Catelog, &tool.Desc,
		&sortVal, &hide, &tool.OwnerId, &tool.CatelogId, &show, ownerName); err != nil {
		return err
	}
	tool.InternalUrl = internalUrl.String
	tool.LogoName = logoName.String
	tool.Sort = int(sortVal.Int64)
	tool.Hide = hide.Bool
	tool.ShowInDefault = !show.Valid || show.Bool
	return nil
}

// GetAllTools 全部工具（含所有用户的），带归属用户名
func GetAllTools() []types.Tool {
	return queryTools(`1 = 1`)
}

// userToolSorts 当前用户的工具个人顺序：工具 id -> 排序值
func userToolSorts(userID int) map[int]int {
	rows, err := database.DB.Query(`SELECT tool_id, sort FROM nav_user_tool WHERE user_id = ? AND sort IS NOT NULL;`, userID)
	if err != nil {
		utils.CheckErr(err)
		return map[int]int{}
	}
	defer rows.Close()
	sorts := make(map[int]int)
	for rows.Next() {
		var id, value int
		if err := rows.Scan(&id, &value); err != nil {
			continue
		}
		sorts[id] = value
	}
	return sorts
}

// applyUserToolOrder 把工具列表排成当前用户的个人顺序：设置过个人顺序的工具按 1..n 排在前面，
// 其余工具（后来新增的、以及管理员视角下其他用户的工具）保持默认顺序追加在后面。
// 用户还没拖动过时直接返回默认顺序，避免现有用户看到的顺序发生变化。
func applyUserToolOrder(actor types.Actor, list []types.Tool) []types.Tool {
	sorts := userToolSorts(actor.UserID)
	if len(sorts) == 0 {
		return list
	}
	personal := make([]types.Tool, 0, len(list))
	rest := make([]types.Tool, 0, len(list))
	for _, tool := range list {
		if value, ok := sorts[tool.Id]; ok {
			tool.UserSort = value
			personal = append(personal, tool)
			continue
		}
		rest = append(rest, tool)
	}
	sort.SliceStable(personal, func(i, j int) bool {
		if personal[i].UserSort != personal[j].UserSort {
			return personal[i].UserSort < personal[j].UserSort
		}
		return personal[i].Id < personal[j].Id
	})
	return append(personal, rest...)
}

// GetAdminTools 后台「工具管理」的数据：管理员拿到全部工具，普通用户拿到共享的加上自己的。
// 顺序按当前用户的个人顺序（共享与自己的工具可以混排），没排过的工具按默认顺序追加在后面。
func GetAdminTools(actor types.Actor) []types.Tool {
	if actor.IsAdmin {
		return applyUserToolOrder(actor, GetAllTools())
	}
	where, args := toolVisibleWhere(actor)
	return applyUserToolOrder(actor, queryTools(where, args...))
}

// GetAdminToolsView 后台「工具管理」表格展示用：在 GetAdminTools 的基础上把「是否在默认页显示」
// 换成当前用户实际生效的值（个人配置优先，其次工具自身的值），与首页默认栏一致。
// 导出备份仍用 GetAdminTools：备份里保留工具自身的默认值，避免把个人设置写进别人的数据里。
func GetAdminToolsView(actor types.Actor) []types.Tool {
	tools := GetAdminTools(actor)
	overrides := loadOverrides(actor.UserID)
	for i := range tools {
		if override, ok := overrides[tools[i].Id]; ok && override.showInDefault != nil {
			tools[i].ShowInDefault = *override.showInDefault
		}
	}
	return tools
}

// GetTool 按 id 取工具
func GetTool(id int) (types.Tool, bool) {
	tools := queryTools(`t.id = ?`, id)
	if len(tools) == 0 {
		return types.Tool{}, false
	}
	return tools[0], true
}

// canSeeTool 当前用户能否看到这张卡片（首页删除 / 设为默认页显示前的校验）
func canSeeTool(actor types.Actor, tool types.Tool) bool {
	if !actor.CanSee(tool.OwnerId) {
		return false
	}
	if actor.IsAdmin || tool.OwnerId != types.OwnerShared {
		return true
	}
	if tool.Hide {
		return false
	}
	cate, ok := getCatelogById(tool.CatelogId)
	return !ok || !cate.Hide
}

// resolveCatelog 确定工具归属的分类：优先用分类 id；没有 id 时按名称在当前用户可见的分类里找
// （先找自己的，再找共享的）。名称也为空表示不分类
func resolveCatelog(actor types.Actor, catelogId int, catelogName string) (types.Catelog, error) {
	if catelogId > 0 {
		cate, ok := getCatelogById(catelogId)
		if !ok || !actor.CanSee(cate.OwnerId) || (cate.OwnerId == types.OwnerShared && cate.Hide && !actor.IsAdmin) {
			return types.Catelog{}, fmt.Errorf("分类不存在或无权使用")
		}
		return cate, nil
	}
	name := strings.TrimSpace(catelogName)
	if name == "" {
		return types.Catelog{}, nil
	}
	// 先找自己的（管理员新增的分类默认归自己，同样要能找到），再找共享的
	if cate, ok := getCatelogWhere(`name = ? AND owner_id = ?`, name, actor.UserID); ok {
		return cate, nil
	}
	if cate, ok := getCatelogWhere(`name = ? AND owner_id = 0 AND IFNULL("hide", 0) = 0`, name); ok {
		return cate, nil
	}
	return types.Catelog{}, fmt.Errorf("分类「%s」不存在", name)
}

// ImportTools 批量导入工具（兼容旧的 /admin/importTools 接口，只处理工具，其余保留原样）。
// 与 /admin/importAll 一样要求备份里带导出用户标识：普通用户只能导入自己导出的数据
func ImportTools(actor types.Actor, data types.BackupData) error {
	_, err := ImportBackupData(actor, data)
	return err
}

// isRemoteImageUrl 判断 logo 是否是可下载的图片外链（http://、https://、// 开头）
func isRemoteImageUrl(logo string) bool {
	return strings.HasPrefix(logo, "//") || strings.HasPrefix(logo, "http://") || strings.HasPrefix(logo, "https://")
}

// needRefreshToolLogo 保存工具（新增/修改/导入）时判断图标是否需要重新获取，需要重新获取的情况：
//   - logo_name 指向的图片在该用户的数据目录（images）里并不存在（还没有本地图片，或换机器导入备份）
//   - logo_name 为空，且 logo 为空 / 是可下载的图片外链 / 是指向本机但文件不存在的本地地址
//
// 本机已经有图片（logo_name 指向的文件存在，例如后台上传的图片）时保持不动
func needRefreshToolLogo(uid int, logo string, logoName string) bool {
	logoName = strings.TrimSpace(logoName)
	if logoName != "" {
		return !LocalImageNameExist(uid, logoName)
	}
	return needRefreshToolLogoUrl(uid, logo)
}

// needRefreshToolLogoUrl 只按 logo 网址判断图标是否需要重新获取
func needRefreshToolLogoUrl(uid int, logo string) bool {
	logo = strings.TrimSpace(logo)
	if logo == "" {
		return true
	}
	if isRemoteImageUrl(logo) {
		return true
	}
	return needFetchLogo(uid, logo)
}

// ToolLogo 工具图标的处理结果：
// Logo 是图标网址（可以下载到图片的 url 地址），LogoName 是下载保存到用户数据目录（images）的图片文件名
type ToolLogo struct {
	Logo     string `json:"logo"`
	LogoName string `json:"logoName"`
}

// ResolveToolLogo 保存工具（新增/修改/导入）时统一处理图标：
//  1. 本机已经有图片（logo_name 指向的文件存在）时保持不动，原样返回
//  2. 需要重新获取时先按工具网址抓取网站图标（goscraper），抓不到再用 gstatic 的图标接口兜底
//  3. 拿到图标网址就下载保存到用户数据目录（文件名使用工具名称），logo 存图标网址、logoName 存文件名
//  4. 都拿不到、或图片下载失败时把两个字段都置空，前台会显示默认图标
//
// 工具没有填写网址时保留原有的 logo 网址（图片名留空，前台按网址显示或退化为默认图标）
func ResolveToolLogo(uid int, name string, siteUrl string, logo string, logoName string) ToolLogo {
	logo = strings.TrimSpace(logo)
	logoName = strings.TrimSpace(logoName)
	// 图片名必须是合法的文件名，非法值（手填了路径等）直接丢掉，避免读到别的文件
	if logoName != "" && !isSafeImageFileName(logoName) {
		logger.LogError("工具 %s 的图标图片名不合法，已忽略: %s", name, logoName)
		logoName = ""
	}
	if !needRefreshToolLogo(uid, logo, logoName) {
		return ToolLogo{Logo: logo, LogoName: logoName}
	}
	// 工具没有填写网址时没法按网址抓图标，保留原有的 logo 网址（图片名留空，前台按网址显示或退化为默认图标）
	if strings.TrimSpace(siteUrl) == "" {
		logger.LogError("工具 %s 没有填写网址，无法获取图标", name)
		return ToolLogo{Logo: logo}
	}
	return FetchToolLogoBySiteUrl(uid, name, siteUrl)
}

// StartToolLogoFetchAsync 后台抓取工具图标（新增工具时用，避免接口被下载阻塞）
//
// 抓图标要访问目标站点（页面抓取 + 图片下载，最长可达 10s+），放在请求里会让「添加工具」一直转圈。
// 这里改成：先按传入的 logo/logo_name 入库并立即返回，图标在后台抓，抓到后回写 nav_table。
// 前台此时用名称首字符占位（ToolCard 的 LogoFallback），下次刷新就有真实图标了。
//
// 返回 true 表示已启动后台任务（需要抓取），false 表示无需抓取（图标本就可用）
func StartToolLogoFetchAsync(uid int, id int, name string, siteUrl string, logo string, logoName string) bool {
	// 本机已经有这张图片（后台上传或之前抓过）时不用再抓
	if !needRefreshToolLogo(uid, logo, logoName) {
		return false
	}
	if strings.TrimSpace(siteUrl) == "" {
		logger.LogError("工具 %s 没有填写网址，无法获取图标", name)
		return false
	}
	go func() {
		resolved := FetchToolLogoBySiteUrl(uid, name, siteUrl)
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
// 用户数据目录（images，文件名使用工具名称），返回图标网址与保存后的文件名
// 工具没有填写网址、抓不到图标、图片下载或保存失败时都返回空值（两个字段都置空，前台显示默认图标）
func FetchToolLogoBySiteUrl(uid int, name string, siteUrl string) ToolLogo {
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
	savedName, err := SaveToolLogo(uid, name, iconUrl)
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
//  2. 改成图片外链（http://、https:// 开头）：先按填写的地址下载这张图片保存到 images，保存成功时 logo 网址保持填写的地址
//  3. 按填写的地址拿不到图片（下载失败、地址不是图片）、或改成了空与其他内容：
//     改按工具网址走 FetchToolLogoBySiteUrl 获取网站图标（goscraper，抓不到用 gstatic 兜底）
//
// 获取成功时 logo 存拿到的图标网址、logoName 存保存的图片文件名；都拿不到时两个字段都置空（前台显示默认图标）
func ResolveUpdatedToolLogo(uid int, name string, siteUrl string, logo string, logoName string, oldLogo string) ToolLogo {
	logo = strings.TrimSpace(logo)
	// logo 网址没有改动时按原有规则处理
	if logo == strings.TrimSpace(oldLogo) {
		return ResolveToolLogo(uid, name, siteUrl, logo, logoName)
	}
	// 改成图片外链时先按填写的地址下载这张图片
	if isRemoteImageUrl(logo) {
		savedName, err := SaveToolLogoFromImageUrl(uid, name, logo)
		if err != nil {
			logger.LogError("工具 %s 的图标下载失败，改按工具网址重新获取: %s", name, err)
		} else if savedName != "" {
			logger.LogInfo("工具 %s 的图标已保存到本地: %s（来源 %s）", name, savedName, logo)
			return ToolLogo{Logo: logo, LogoName: savedName}
		}
	}
	// 改成空或其他内容、或按填写的地址拿不到图片时：按工具网址重新获取网站图标
	return FetchToolLogoBySiteUrl(uid, name, siteUrl)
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

// AddTool 新增工具：归属为当前用户（管理员新增的默认也是私有的，需要手动「共享」才全站可见），
// 「隐藏」只有管理员能设置；排序规则：-1（默认）或负数排到最后；0 或留空排到最前；正数插入到该序号位置，
// 落位完成后把所有工具的排序值重排成从 1 开始依次递增
func AddTool(actor types.Actor, data types.AddToolDto) (int64, error) {
	name := strings.TrimSpace(data.Name)
	if name == "" {
		return 0, fmt.Errorf("名称不能为空")
	}
	cate, err := resolveCatelog(actor, data.CatelogId, data.Catelog)
	if err != nil {
		return 0, err
	}
	showInDefault := true
	if data.ShowInDefault != nil {
		showInDefault = *data.ShowInDefault
	}
	ownerID := actor.OwnerID()
	tx, err := database.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	// 先取出当前所有工具 id（按排序升序），用于计算新工具的落点
	ids, err := orderedToolIds(tx)
	if err != nil {
		return 0, err
	}

	res, err := tx.Exec(`
		INSERT INTO nav_table (name, url, internal_url, logo, logo_name, catelog, "desc", sort, "hide", owner_id, catelog_id, show_in_default)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
		`, name, data.Url, strings.TrimSpace(data.InternalUrl), data.Logo, data.LogoName, cate.Name, data.Desc, data.Sort,
		data.Hide && actor.IsAdmin, ownerID, cate.Id, showInDefault)
	if err != nil {
		return 0, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}

	// 把新工具插到目标位置，再把所有排序值重写成 1 开始依次递增
	index := ResolveToolInsertIndex(data.Sort, len(ids))
	ordered := make([]int64, 0, len(ids)+1)
	ordered = append(ordered, ids[:index]...)
	ordered = append(ordered, id)
	ordered = append(ordered, ids[index:]...)

	if err = renumberRows(tx, `UPDATE nav_table SET sort = ? WHERE id = ?;`, ordered); err != nil {
		return 0, err
	}
	// 新增时排序为 0（排到最前）：同时把创建者的个人顺序整体后移，让新工具在他的列表里真正排第一
	if data.Sort == 0 {
		if err = pinUserToolFirst(tx, actor.UserID, int(id)); err != nil {
			return 0, err
		}
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}
	logger.LogInfo("新增工具: %s（归属 uid=%d）", name, ownerID)

	// 图片已经下载到 images 时不需要再缓存，前台直接读本地图片
	if strings.TrimSpace(data.LogoName) == "" && data.Logo != "" {
		UpdateImg(ownerDirUid(ownerID), data.Logo)
	}
	return id, nil
}

// orderedToolIds 按排序取出全部工具 id
func orderedToolIds(tx *sql.Tx) ([]int64, error) {
	rows, err := tx.Query(`SELECT id FROM nav_table ORDER BY sort, id;`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]int64, 0)
	for rows.Next() {
		var eachId int64
		if err = rows.Scan(&eachId); err != nil {
			return nil, err
		}
		ids = append(ids, eachId)
	}
	return ids, rows.Err()
}

// renumberRows 按给定顺序把排序值重写成从 1 开始依次递增
func renumberRows(tx *sql.Tx, sql string, ids []int64) error {
	stmt, err := tx.Prepare(sql)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i, eachId := range ids {
		if _, err = stmt.Exec(i+1, eachId); err != nil {
			return err
		}
	}
	return nil
}

// pinUserToolFirst 把新工具排到当前用户个人顺序的最前面：其余个人顺序整体后移一位
func pinUserToolFirst(tx *sql.Tx, userID, toolID int) error {
	if _, err := tx.Exec(`UPDATE nav_user_tool SET sort = sort + 1 WHERE user_id = ? AND sort IS NOT NULL;`, userID); err != nil {
		return err
	}
	_, err := tx.Exec(`
		INSERT INTO nav_user_tool (user_id, tool_id, sort, show_in_default)
		SELECT ?, ?, 1, NULL WHERE EXISTS (
			SELECT 1 FROM nav_table t WHERE t.id = ? AND (t.owner_id = ? OR t.owner_id = 0)
		)
		ON CONFLICT(user_id, tool_id) DO UPDATE SET sort = 1;
		`, userID, toolID, toolID, userID)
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

// UpdateTool 更新工具：管理员可以修改任何工具，普通用户只能修改自己的
// （共享工具的「是否在默认页显示」走 SetToolShowInDefault，保存为个人配置）。
// 「隐藏」只有管理员能设置，普通用户提交的值会被忽略
func UpdateTool(actor types.Actor, data types.UpdateToolDto) error {
	old, ok := GetTool(data.Id)
	if !ok {
		return fmt.Errorf("工具不存在")
	}
	if !actor.CanManage(old.OwnerId) {
		return ErrForbidden
	}
	name := strings.TrimSpace(data.Name)
	if name == "" {
		return fmt.Errorf("名称不能为空")
	}
	cate, err := resolveCatelog(actor, data.CatelogId, data.Catelog)
	if err != nil {
		return err
	}
	uid := ownerDirUid(old.OwnerId)
	// 先取出旧的图标网址与本地图片名：用于判断 logo 网址有没有被改动（没改动时图标按原有规则处理）
	oldLogo, oldLogoName := old.Logo, old.LogoName
	// 处理图标：logo 网址被改成图片外链时先按填写的地址下载这张图片（下载不到则回退），
	// 改成空与其他内容时按工具网址抓取网站图标（抓不到用 gstatic 兜底），拿到图标就下载到 images：
	// logo 存图标网址、logoName 存图片名；都拿不到则都置空，前台显示默认图标
	resolved := ResolveUpdatedToolLogo(uid, name, data.Url, data.Logo, data.LogoName, oldLogo)
	hide := old.Hide
	if actor.IsAdmin {
		hide = data.Hide
	}
	showInDefault := old.ShowInDefault
	if data.ShowInDefault != nil {
		showInDefault = *data.ShowInDefault
	}
	_, err = database.DB.Exec(`
		UPDATE nav_table
		SET name = ?, url = ?, internal_url = ?, logo = ?, logo_name = ?, catelog = ?, catelog_id = ?, "desc" = ?, sort = ?, "hide" = ?, show_in_default = ?
		WHERE id = ?;
		`, name, data.Url, strings.TrimSpace(data.InternalUrl), resolved.Logo, resolved.LogoName, cate.Name, cate.Id,
		data.Desc, data.Sort, hide, showInDefault, data.Id)
	if err != nil {
		return utils.CheckErr(err)
	}
	// 图片已经下载到 images 时不需要再缓存到数据库，前台直接读本地图片
	if strings.TrimSpace(resolved.LogoName) == "" {
		UpdateImg(uid, resolved.Logo)
	}
	// 图标换掉（含改名后文件名变化、或置空）时删除旧的本地图片
	if (oldLogoName != "" || oldLogo != "") && (oldLogoName != resolved.LogoName || oldLogo != resolved.Logo) {
		RemoveToolLogoIfUnused(uid, oldLogo, oldLogoName)
	}
	return nil
}

// RemoveToolLogoIfUnused 清理工具换掉或删除后的本地旧图片，同一数据目录里还有别的工具在用同一张图片时不删。
// uid 是图片所在的数据目录（见 ownerDirUid）；需要在更新/删除数据库记录之后调用；图标网址等非本地图片不做处理。
// logoName 为工具原来的图片名（logo_name），为空时兼容老数据从 logo 里取本地图片地址
func RemoveToolLogoIfUnused(uid int, logo string, logoName string) {
	name := strings.TrimSpace(logoName)
	if !isSafeImageFileName(name) {
		name = LocalImageName(logo)
	}
	if name == "" {
		return
	}
	// 同一目录里还有别的工具在引用这张图片（logo_name 指向它，或老数据把本地地址存在 logo 里）时不删
	var count int
	ownerCond, ownerArgs := ownerInDirSql(uid)
	args := append(ownerArgs, name, UploadUrlPrefix+name)
	if err := database.DB.QueryRow(
		`SELECT COUNT(*) FROM nav_table WHERE `+ownerCond+` AND (logo_name = ? OR logo = ?);`,
		args...).Scan(&count); err != nil {
		utils.CheckErr(err)
		return
	}
	if count > 0 {
		return
	}
	RemoveLocalImageByName(uid, name)
}

// ownerIDsOfDir 数据目录里可能存放的归属值（ownerDirUid 的逆运算）：
// 管理员目录同时存放共享数据（归属 0）与管理员自己的私有数据，其余目录只有该用户自己的
func ownerIDsOfDir(uid int) []int {
	if uid == database.AdminID() {
		return []int{types.OwnerShared, uid}
	}
	return []int{uid}
}

// ownerInDirSql 生成「记录归属落在该数据目录里」的条件与参数，用于图标引用计数
func ownerInDirSql(uid int) (string, []any) {
	ids := ownerIDsOfDir(uid)
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	return `owner_id IN (` + placeholders(len(ids)) + `)`, args
}

// DeleteTool 删除工具：管理员可以删除任何工具，普通用户只能删除自己添加的（永久删除）
func DeleteTool(actor types.Actor, id int) error {
	tool, ok := GetTool(id)
	if !ok {
		return nil
	}
	if !actor.CanManage(tool.OwnerId) {
		return ErrForbidden
	}
	uid := ownerDirUid(tool.OwnerId)
	if _, err := database.DB.Exec(`DELETE FROM nav_table WHERE id = ?;`, id); err != nil {
		return utils.CheckErr(err)
	}
	// 所有用户对这张卡片的个人配置（排序 / 默认页显示）一并清理
	database.DB.Exec(`DELETE FROM nav_user_tool WHERE tool_id = ?;`, id)
	// 删除该工具的外链图标文件缓存（还有别的工具在用同一网址时不删）
	RemoveCachedImgIfUnused(uid, tool.Logo)
	// 同时删除该工具保存在本地的图标图片（还有别的工具在用时不删）
	RemoveToolLogoIfUnused(uid, tool.Logo, tool.LogoName)
	return nil
}

// UpdateToolsSort 后台「工具管理」的拖拽排序：更新工具自身的排序值（决定所有看到它的用户的默认顺序）。
// 管理员可以给任何工具排序；普通用户只能给自己的工具排序，提交里其他人的工具会被忽略
func UpdateToolsSort(actor types.Actor, updates []types.UpdateToolsSortDto) error {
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
		args := []any{update.Sort, update.Id}
		if !actor.IsAdmin {
			args = append(args, actor.UserID)
		}
		if _, err = stmt.Exec(args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpdateUserToolsSort 保存当前用户的工具个人顺序：只写入 nav_user_tool，不影响其他用户。
// 可排序的范围是「共享工具 + 自己的工具」（管理员包含隐藏的共享工具），其他人的工具会被忽略。
func UpdateUserToolsSort(actor types.Actor, updates []types.UpdateUserToolsSortDto) error {
	if len(updates) == 0 {
		return nil
	}
	// 个人顺序的范围比首页可见范围大一点：管理员的表格里也能给自己维护的隐藏共享工具排序
	shared := `t.owner_id = 0 AND IFNULL(t."hide", 0) = 0`
	if actor.IsAdmin {
		shared = `t.owner_id = 0`
	}
	where := `(t.owner_id = ?) OR (` + shared + `)`
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 范围在 SQL 里判断：事务持有唯一的数据库连接，不能再通过 database.DB 另发查询
	// （范围条件要用括号整体括起来，否则 OR 会把「指定了卡片 id」的条件打散）
	stmt, err := tx.Prepare(`
		INSERT INTO nav_user_tool (user_id, tool_id, sort, show_in_default)
		SELECT ?, t.id, ?, NULL FROM nav_table t WHERE t.id = ? AND (` + where + `)
		ON CONFLICT(user_id, tool_id) DO UPDATE SET sort = excluded.sort;
		`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, update := range updates {
		if _, err = stmt.Exec(actor.UserID, update.Sort, update.Id, actor.UserID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetToolShowInDefault 设置卡片「是否在默认页显示」：
//   - 管理员设置的是工具自身的默认值，对所有看到这张（共享）卡片的用户生效
//   - 普通用户设置的是只对自己生效的个人配置（共享卡片不会被改动，其他用户不受影响）；
//     自己添加的卡片直接改工具本身
func SetToolShowInDefault(actor types.Actor, id int, show bool) error {
	tool, ok := GetTool(id)
	if !ok || !canSeeTool(actor, tool) {
		return fmt.Errorf("工具不存在")
	}
	if actor.IsAdmin || tool.OwnerId == actor.UserID {
		tx, err := database.DB.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err = tx.Exec(`UPDATE nav_table SET show_in_default = ? WHERE id = ?;`, show, id); err != nil {
			return utils.CheckErr(err)
		}
		// 管理员自己也可能留着旧的个人配置（例如以前从首页移除过）：一并清掉，
		// 他这次的设置才能立刻在自己的首页生效，不会出现管理页开关和首页不一致
		if _, err = tx.Exec(`UPDATE nav_user_tool SET show_in_default = NULL WHERE user_id = ? AND tool_id = ?;`,
			actor.UserID, id); err != nil {
			return utils.CheckErr(err)
		}
		return tx.Commit()
	}
	_, err := database.DB.Exec(`
		INSERT INTO nav_user_tool (user_id, tool_id, sort, show_in_default) VALUES (?, ?, NULL, ?)
		ON CONFLICT(user_id, tool_id) DO UPDATE SET show_in_default = excluded.show_in_default;
		`, actor.UserID, id, show)
	return utils.CheckErr(err)
}

// SetToolShared 管理员把自己的工具设为共享（归属改为「共享」，所有用户可见）或取消共享（归属回到自己）。
// 共享时工具所在的分类（管理员自己的私有分类）一并转为共享分类，分类管理页里它的归属自动变成「共享」；
// 该分类下其他工具的归属保持不变（仍归管理员自己），需要单独点「共享」才会变成共享。
// 取消共享时清掉其他用户对它的个人配置（排序 / 默认页显示），避免以后重新共享时旧设置复活；
// 如果它所在的共享分类里已经没有其他归属共享的工具，这个分类也自动取消共享、归属收回管理员。
func SetToolShared(actor types.Actor, id int, shared bool) error {
	if !actor.IsAdmin {
		return ErrForbidden
	}
	tool, ok := GetTool(id)
	if !ok {
		return fmt.Errorf("工具不存在")
	}
	if tool.OwnerId != types.OwnerShared && tool.OwnerId != actor.UserID {
		return ErrForbidden
	}
	ownerID := actor.UserID
	if shared {
		ownerID = types.OwnerShared
	}
	if tool.OwnerId == ownerID {
		return nil
	}
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`UPDATE nav_table SET owner_id = ? WHERE id = ?;`, ownerID, id); err != nil {
		return utils.CheckErr(err)
	}
	if shared {
		if err = shareToolCatelog(tx, actor, tool.CatelogId, tool.Catelog); err != nil {
			return err
		}
	}
	if !shared {
		// 分类下已经没有归属共享的工具时，分类也取消共享、收回给管理员
		if err = unshareToolCatelogIfEmpty(tx, actor, tool.CatelogId, tool.Catelog); err != nil {
			return err
		}
		if _, err = tx.Exec(`DELETE FROM nav_user_tool WHERE tool_id = ? AND user_id <> ?;`, id, actor.UserID); err != nil {
			return utils.CheckErr(err)
		}
	}
	return utils.CheckErr(tx.Commit())
}

// shareToolCatelog 共享工具时把它的分类一并转为共享分类（只处理管理员自己的私有分类，
// 共享分类与别人的分类不动）。分类下其他工具的归属不变，仍然归各自的所有者。
// 其他用户有同名分类时，把它们的工具合并到共享分类上（见 shareCatelog）
func shareToolCatelog(tx *sql.Tx, actor types.Actor, catelogID int, catelogName string) error {
	if catelogID <= 0 {
		// 老数据可能只存了分类名称：按名称找到管理员自己的分类
		name := strings.TrimSpace(catelogName)
		if name == "" {
			return nil
		}
		if err := tx.QueryRow(`SELECT id FROM nav_catelog WHERE name = ? AND owner_id = ? LIMIT 1;`,
			name, actor.UserID).Scan(&catelogID); err != nil {
			if err == sql.ErrNoRows {
				return nil
			}
			return err
		}
	}
	var ownerID int
	if err := tx.QueryRow(`SELECT owner_id FROM nav_catelog WHERE id = ?;`, catelogID).Scan(&ownerID); err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}
	if ownerID != actor.UserID {
		return nil
	}
	if _, err := shareCatelog(tx, catelogID); err != nil {
		return err
	}
	// 归属变了，两个归属下的分类排序值各自重排，保持从 1 连续
	if err := renumberCatelogs(tx, actor.UserID); err != nil {
		return err
	}
	return renumberCatelogs(tx, types.OwnerShared)
}

// unshareToolCatelogIfEmpty 取消共享工具后，检查它所在的共享分类里是否还有归属共享的工具：
// 没有时把这个分类也取消共享（归属收回管理员），避免留下一个空的共享分类。
// 其他用户放在这个分类里的私有工具不受影响（和手动取消共享分类的处理一致）。
func unshareToolCatelogIfEmpty(tx *sql.Tx, actor types.Actor, catelogID int, catelogName string) error {
	var (
		name    string
		ownerID int
	)
	err := tx.QueryRow(`SELECT name, owner_id FROM nav_catelog WHERE id = ?;`, catelogID).Scan(&name, &ownerID)
	if err == sql.ErrNoRows || catelogID <= 0 {
		// 老数据可能只存了分类名称：按名称找共享分类
		name = strings.TrimSpace(catelogName)
		if name == "" {
			return nil
		}
		if err = tx.QueryRow(`SELECT id, name, owner_id FROM nav_catelog WHERE name = ? AND owner_id = ? LIMIT 1;`,
			name, types.OwnerShared).Scan(&catelogID, &name, &ownerID); err != nil {
			if err == sql.ErrNoRows {
				return nil
			}
			return err
		}
	} else if err != nil {
		return err
	}
	if ownerID != types.OwnerShared {
		return nil
	}
	var count int
	// 统计这个共享分类里还剩多少归属共享的工具（兼容只有分类名称、没有分类 id 的老工具）
	if err = tx.QueryRow(`SELECT COUNT(*) FROM nav_table WHERE owner_id = ? AND (catelog_id = ? OR (catelog_id = 0 AND catelog = ?));`,
		types.OwnerShared, catelogID, name).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	if _, err = tx.Exec(`UPDATE nav_catelog SET owner_id = ? WHERE id = ?;`, actor.UserID, catelogID); err != nil {
		return err
	}
	// 与手动取消共享分类一致：清掉其他用户对这个分类的个人顺序
	if _, err = tx.Exec(`DELETE FROM nav_user_catelog WHERE catelog_id = ? AND user_id <> ?;`, catelogID, actor.UserID); err != nil {
		return err
	}
	if err = renumberCatelogs(tx, types.OwnerShared); err != nil {
		return err
	}
	return renumberCatelogs(tx, actor.UserID)
}
