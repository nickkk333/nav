package service

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// backupVersion 备份文件格式版本，格式变化时递增，便于后续做兼容处理
// 1：初版
// 2：工具图标拆成 logo（图标网址）与 logoName（保存到 data 目录的图片名）
// 3：新增便签、待办与日历事件
// 4：移除待办（只保留便签、便签历史版本与日历事件）
// 5：移除日历事件（只保留便签与便签历史版本）
// 6：多用户：工具 / 分类 / 搜索引擎带归属 ownerId，工具新增 catelogId 与 showInDefault（是否在默认页显示）
const backupVersion = 6

const (
	// BackupFileName 启动时自动导出的备份文件名（每个用户目录一份，每次启动覆盖）
	BackupFileName = "nav-backup.json"
)

// ExportBackupData 导出当前用户的数据：工具、分类、搜索引擎（管理员导出的是他能管理的全部，
// 普通用户是共享的加上自己的）与自己的便签。
// 图标只导出图标网址（不导出图片内容）：工具的 logoName（保存到数据目录的图片名）与搜索引擎的 logo 都置空，
// 导入后由服务端按网址重新获取图片并保存到用户的数据目录。
// api token 不参与导出：避免凭据随备份文件明文外泄（备份常被打包/同步分享）
func ExportBackupData(actor types.Actor) types.BackupData {
	engines := GetAdminSearchEngines(actor)
	tools := GetAdminTools(actor)
	for i := range tools {
		tools[i].LogoName = ""
		tools[i].OwnerName = ""
	}
	for i := range engines {
		engines[i].Logo = ""
		engines[i].OwnerName = ""
	}
	catelogs := GetAdminCatelogs(actor)
	for i := range catelogs {
		catelogs[i].OwnerName = ""
	}
	memo := GetMemo(actor.UserID)
	return types.BackupData{
		Version:       backupVersion,
		ExportedAt:    time.Now().Format(time.RFC3339),
		Tools:         tools,
		Catelogs:      catelogs,
		SearchEngines: engines,
		Memo:          &memo,
		MemoVersions:  GetMemoVersions(actor.UserID),
	}
}

// actorOf 构造某个用户的操作者身份（按用户的角色）
func actorOf(userID int, role string) types.Actor {
	return types.Actor{UserID: userID, Name: "", IsAdmin: role == types.RoleAdmin}
}

// ExportBackupToDataDir 为每个用户把他的数据导出到他的数据目录（文件名 BackupFileName，同名直接覆盖）。
// 启动时自动调用，失败只记录日志，不影响服务启动
func ExportBackupToDataDir() {
	for _, user := range ListUsers() {
		data := ExportBackupData(actorOf(user.Id, user.Role))
		content, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			logger.LogError("自动导出备份数据失败（uid=%d）: %s", user.Id, err)
			continue
		}
		dir := UserBackupDir(user.Id)
		utils.PathExistsOrCreate(dir)
		path := filepath.Join(dir, BackupFileName)
		if err := os.WriteFile(path, content, 0o644); err != nil {
			logger.LogError("自动导出备份数据失败（uid=%d）: %s", user.Id, err)
			continue
		}
		logger.LogInfo("已自动导出备份数据到 %s（工具 %d 条，分类 %d 条，搜索引擎 %d 条）",
			path, len(data.Tools), len(data.Catelogs), len(data.SearchEngines))
	}
}

// ImportBackupData 导入备份数据到当前用户的数据范围：
//   - 备份里属于当前用户有权管理的内容按原归属导入；无权管理的（例如普通用户导入的备份里带着别人的私有数据）
//     一律归到当前用户名下（管理员导入的归到管理员自己，保持私有）
//   - 工具、搜索引擎同 id 的记录会被覆盖（只覆盖当前用户有权管理的记录），没出现在备份里的记录保持不动
//   - 分类按「名称 + 归属」合并；便签合并导入到当前用户的便签（保留现有的，备份内容追加，重复的跳过）
//   - 导入完成后异步获取图片：备份里只存了图标网址，这里按网址重新缓存/下载
//
// api token 不参与导入：导入方各自在后台管理里维护自己的 token，避免跨实例泄露凭据
func ImportBackupData(actor types.Actor, data types.BackupData) error {
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err = importCatelogs(tx, actor, data.Catelogs); err != nil {
		return err
	}
	// 工具引用到但备份里没有的分类（手工编辑过的备份文件）补建记录，避免分类名对不上
	if err = importTools(tx, actor, data.Tools); err != nil {
		return err
	}
	// 历史导入可能补建过与已有分类同名的记录：合并成一条，避免分类管理里出现重名
	if err = mergeDuplicateCatelogs(tx, actor); err != nil {
		return err
	}
	if err = importSearchEngines(tx, actor, data.SearchEngines); err != nil {
		return err
	}
	if err = importProductivity(tx, actor.UserID, data); err != nil {
		return err
	}
	// 分类排序统一重排成从 1 开始依次递增，与后台分类管理的规则保持一致
	// （共享分类与当前用户自己的分类分开重排；管理员自己的私有分类同样要重排）
	if err = renumberCatelogs(tx, types.OwnerShared); err != nil {
		return err
	}
	if err = renumberCatelogs(tx, actor.UserID); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}

	logger.LogInfo("导入备份数据：工具 %d 条，分类 %d 条，搜索引擎 %d 条，便签版本 %d 条",
		len(data.Tools), len(data.Catelogs), len(data.SearchEngines), len(data.MemoVersions))
	// 图片获取比较耗时，放到后台执行，避免阻塞接口
	go fetchImportedImages(data.Tools, data.SearchEngines)
	return nil
}

// importOwner 备份里某条数据的归属在导入后的归属：当前用户无权管理原归属时改为他自己的归属范围
func importOwner(actor types.Actor, ownerID int) int {
	if actor.CanManage(ownerID) {
		return ownerID
	}
	return actor.OwnerID()
}

// findImportCatelogId 查找导入时可复用的分类 id（0 表示没有）：
// 先按「名称 + 归属」找同归属的分类；普通用户导入时再找可见的共享分类。
// 普通用户不能创建与共享分类同名的私有分类（见 catelogNameTaken），导入也必须遵守这条规则，
// 否则管理员备份里的共享分类会被复制成一份同名私有分类。
// 管理员导入别人的分类时保持原归属，不与共享分类合并，避免把别人的私有分类变成全站共享。
func findImportCatelogId(tx *sql.Tx, actor types.Actor, ownerID int, name string) (int, error) {
	var id int
	err := tx.QueryRow(`SELECT id FROM nav_catelog WHERE name = ? AND owner_id = ? LIMIT 1;`, name, ownerID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	if actor.IsAdmin || ownerID == types.OwnerShared {
		return 0, nil
	}
	err = tx.QueryRow(`SELECT id FROM nav_catelog WHERE name = ? AND owner_id = 0 AND IFNULL("hide", 0) = 0 LIMIT 1;`, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	return 0, nil
}

// importCatelogs 导入分类：工具是按分类归属的，所以同名分类直接合并到已有记录上，避免出现重复分类。
// 普通用户导入时与同名的可见共享分类合并（不修改共享分类的排序与隐藏，那些由管理员维护）。
func importCatelogs(tx *sql.Tx, actor types.Actor, catelogs []types.Catelog) error {
	for _, catelog := range catelogs {
		name := strings.TrimSpace(catelog.Name)
		if name == "" {
			continue
		}
		ownerID := importOwner(actor, catelog.OwnerId)
		existId, err := findImportCatelogId(tx, actor, ownerID, name)
		if err != nil {
			return err
		}
		if existId > 0 {
			var existOwner int
			if err = tx.QueryRow(`SELECT owner_id FROM nav_catelog WHERE id = ?;`, existId).Scan(&existOwner); err != nil {
				return err
			}
			// 合并到共享分类时不动它：共享分类的排序、隐藏由管理员维护
			if existOwner != ownerID {
				continue
			}
			hide := catelog.Hide && actor.IsAdmin
			if _, err = tx.Exec(`UPDATE nav_catelog SET sort = ?, "hide" = ? WHERE id = ?;`, catelog.Sort, hide, existId); err != nil {
				return err
			}
			continue
		}
		if _, err = tx.Exec(`INSERT INTO nav_catelog (name, sort, "hide", owner_id) VALUES (?, ?, ?, ?);`,
			name, catelog.Sort, catelog.Hide && actor.IsAdmin, ownerID); err != nil {
			return err
		}
	}
	return nil
}

// importCatelogId 为导入的工具确定分类 id：按分类名称在该归属可见的范围里找（先自己的，再共享的），
// 找不到时补建一个归属相同的分类（追加到分类列表末尾）
func importCatelogId(tx *sql.Tx, actor types.Actor, ownerID int, catelogName string) (int, error) {
	name := strings.TrimSpace(catelogName)
	if name == "" {
		return 0, nil
	}
	id, err := findImportCatelogId(tx, actor, ownerID, name)
	if err != nil || id > 0 {
		return id, err
	}
	// 备份里没有这个分类：补建记录，归属与工具一致
	res, err := tx.Exec(`INSERT INTO nav_catelog (name, sort, "hide", owner_id)
		SELECT ?, (SELECT IFNULL(MAX(sort), 0) + 1 FROM nav_catelog WHERE owner_id = ?), 0, ?;`, name, ownerID, ownerID)
	if err != nil {
		return 0, err
	}
	newId, err := res.LastInsertId()
	return int(newId), err
}

// mergeCatelogInto 把工具改指向保留的分类，然后删除多余的同名分类
func mergeCatelogInto(tx *sql.Tx, keepId, dropId int) error {
	if keepId == dropId {
		return nil
	}
	var keepName string
	if err := tx.QueryRow(`SELECT name FROM nav_catelog WHERE id = ?;`, keepId).Scan(&keepName); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE nav_table SET catelog_id = ?, catelog = ? WHERE catelog_id = ?;`, keepId, keepName, dropId); err != nil {
		return err
	}
	// 被合并掉的分类不再有工具，清理所有用户对它的个人顺序
	if _, err := tx.Exec(`DELETE FROM nav_user_catelog WHERE catelog_id = ?;`, dropId); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM nav_catelog WHERE id = ?;`, dropId)
	return err
}

// mergeDuplicateCatelogs 合并导入后同一范围内重名的分类：
//   - 同一归属下重名的分类保留 id 最小的一条，工具改指向保留的分类后删除多余记录
//   - 普通用户自己名下与可见共享分类重名的分类并入共享分类（修复前导入时补建出来的副本）
//
// 这样重复导入、或修复前已经导入过的数据都不会留下同名分类。
func mergeDuplicateCatelogs(tx *sql.Tx, actor types.Actor) error {
	// 普通用户只处理共享分类和自己的；管理员能管理全部数据
	ownerWhere := `owner_id = 0 OR owner_id = ?`
	ownerArgs := []any{actor.UserID}
	if actor.IsAdmin {
		ownerWhere, ownerArgs = `1 = 1`, nil
	}
	rows, err := tx.Query(`SELECT id, name, owner_id FROM nav_catelog WHERE `+ownerWhere+` ORDER BY owner_id, name, id;`, ownerArgs...)
	if err != nil {
		return err
	}
	type catelogKey struct {
		name    string
		ownerID int
	}
	type catelogRow struct {
		id  int
		key catelogKey
	}
	kept := make(map[catelogKey]int)
	var dups [][2]int // [保留的分类 id, 待合并的分类 id]
	for rows.Next() {
		var row catelogRow
		if err = rows.Scan(&row.id, &row.key.name, &row.key.ownerID); err != nil {
			rows.Close()
			return err
		}
		if keepId, ok := kept[row.key]; ok {
			dups = append(dups, [2]int{keepId, row.id})
			continue
		}
		kept[row.key] = row.id
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, pair := range dups {
		if err = mergeCatelogInto(tx, pair[0], pair[1]); err != nil {
			return err
		}
	}

	if actor.IsAdmin {
		return nil
	}
	// 普通用户自己名下与可见共享分类重名的分类并入共享分类（与 AddCatelog 的重名规则一致）
	rows, err = tx.Query(`SELECT own.id, shared.id FROM nav_catelog own
		JOIN nav_catelog shared ON shared.name = own.name AND shared.owner_id = 0 AND IFNULL(shared."hide", 0) = 0
		WHERE own.owner_id = ? ORDER BY own.id, shared.id;`, actor.UserID)
	if err != nil {
		return err
	}
	merged := make(map[int]int) // 自己的分类 id -> 共享分类 id
	var pairs [][2]int
	for rows.Next() {
		var ownId, sharedId int
		if err = rows.Scan(&ownId, &sharedId); err != nil {
			rows.Close()
			return err
		}
		if _, ok := merged[ownId]; ok {
			continue
		}
		merged[ownId] = sharedId
		pairs = append(pairs, [2]int{sharedId, ownId})
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, pair := range pairs {
		if err = mergeCatelogInto(tx, pair[0], pair[1]); err != nil {
			return err
		}
	}
	return nil
}

// importTools 导入工具：同 id 覆盖（只覆盖当前用户有权管理的记录），没出现在备份里的工具保持不动
func importTools(tx *sql.Tx, actor types.Actor, tools []types.Tool) error {
	for _, tool := range tools {
		name := strings.TrimSpace(tool.Name)
		if name == "" {
			continue
		}
		ownerID := importOwner(actor, tool.OwnerId)
		hide := tool.Hide && actor.IsAdmin
		internalUrl := strings.TrimSpace(tool.InternalUrl)
		catelogId, err := importCatelogId(tx, actor, ownerID, tool.Catelog)
		if err != nil {
			return err
		}
		var catelogName string
		if catelogId > 0 {
			if err := tx.QueryRow(`SELECT name FROM nav_catelog WHERE id = ?;`, catelogId).Scan(&catelogName); err != nil {
				return err
			}
		}
		if tool.Id > 0 {
			// 同 id 的记录如果属于别人（当前用户无权管理），跳过而不是覆盖
			var existOwner sql.NullInt64
			err := tx.QueryRow(`SELECT owner_id FROM nav_table WHERE id = ?;`, tool.Id).Scan(&existOwner)
			if err == nil && !actor.CanManage(int(existOwner.Int64)) {
				continue
			}
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if _, err = tx.Exec(`
				INSERT INTO nav_table (id, name, url, internal_url, logo, logo_name, catelog, "desc", sort, "hide", owner_id, catelog_id, show_in_default)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET
					name = excluded.name,
					url = excluded.url,
					internal_url = excluded.internal_url,
					logo = excluded.logo,
					logo_name = excluded.logo_name,
					catelog = excluded.catelog,
					catelog_id = excluded.catelog_id,
					"desc" = excluded."desc",
					sort = excluded.sort,
					"hide" = excluded."hide",
					owner_id = excluded.owner_id,
					show_in_default = excluded.show_in_default;
				`, tool.Id, name, tool.Url, internalUrl, tool.Logo, tool.LogoName, catelogName, tool.Desc,
				tool.Sort, hide, ownerID, catelogId, tool.ShowInDefault); err != nil {
				return err
			}
			continue
		}
		// 手工编辑过的备份可能没有 id，按新增处理，交给自增主键分配
		if _, err = tx.Exec(`
			INSERT INTO nav_table (name, url, internal_url, logo, logo_name, catelog, "desc", sort, "hide", owner_id, catelog_id, show_in_default)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
			`, name, tool.Url, internalUrl, tool.Logo, tool.LogoName, catelogName, tool.Desc, tool.Sort, hide,
			ownerID, catelogId, tool.ShowInDefault); err != nil {
			return err
		}
	}
	return nil
}

// importSearchEngines 导入搜索引擎：同 id 覆盖，没出现在备份里的保持不动
func importSearchEngines(tx *sql.Tx, actor types.Actor, engines []types.SearchEngine) error {
	for _, engine := range engines {
		name := strings.TrimSpace(engine.Name)
		if name == "" {
			continue
		}
		ownerID := importOwner(actor, engine.OwnerId)
		if engine.Id > 0 {
			var existOwner sql.NullInt64
			err := tx.QueryRow(`SELECT owner_id FROM nav_search_engine WHERE id = ?;`, engine.Id).Scan(&existOwner)
			if err == nil && !actor.CanManage(int(existOwner.Int64)) {
				continue
			}
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if _, err = tx.Exec(`
				INSERT INTO nav_search_engine (id, name, baseUrl, queryParam, logo, sort, enabled, owner_id)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET
					name = excluded.name,
					baseUrl = excluded.baseUrl,
					queryParam = excluded.queryParam,
					logo = excluded.logo,
					sort = excluded.sort,
					enabled = excluded.enabled,
					owner_id = excluded.owner_id;
				`, engine.Id, name, engine.BaseUrl, engine.QueryParam, engine.Logo, engine.Sort, engine.Enabled, ownerID); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(`
			INSERT INTO nav_search_engine (name, baseUrl, queryParam, logo, sort, enabled, owner_id)
			VALUES (?, ?, ?, ?, ?, ?, ?);
			`, name, engine.BaseUrl, engine.QueryParam, engine.Logo, engine.Sort, engine.Enabled, ownerID); err != nil {
			return err
		}
	}
	return nil
}

// importProductivity 合并导入便签、便签历史版本到指定用户的便签
// 与工具/分类的规则一致：现有数据全部保留，只把备份里的内容追加进来（重复的跳过），不整表替换：
//   - 便签：单文档，没法两份并存。当前便签为空时直接采用备份内容；已有内容时保留当前便签，
//     把备份内容归档为一条历史版本（便签「历史版本」里可找回/恢复）
//   - 便签历史版本：逐条追加，内容与创建时间都相同的跳过；追加后超出保留条数的旧版本删除
//     （与保存便签时的裁剪规则一致，见 MemoVersionLimit）
func importProductivity(tx *sql.Tx, userID int, data types.BackupData) error {
	if data.Memo != nil {
		if err := importMemo(tx, userID, *data.Memo); err != nil {
			return err
		}
	}
	if data.MemoVersions != nil {
		if err := importMemoVersions(tx, userID, data.MemoVersions); err != nil {
			return err
		}
	}
	return nil
}

// importMemo 合并导入便签：当前为空直接采用备份内容，已有内容则保留当前便签、把备份内容归档为历史版本
func importMemo(tx *sql.Tx, userID int, memo types.Memo) error {
	if strings.TrimSpace(memo.Content) == "" {
		return nil
	}
	var currentContent string
	err := tx.QueryRow(`SELECT content FROM nav_memo WHERE user_id = ? AND id = 1;`, userID).Scan(&currentContent)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if strings.TrimSpace(currentContent) == strings.TrimSpace(memo.Content) {
		// 内容一致，无需处理
		return nil
	}
	now := time.Now().UnixMilli()
	if strings.TrimSpace(currentContent) == "" {
		// 当前便签为空：直接采用备份内容
		updatedAt := memo.UpdatedAt
		if updatedAt <= 0 {
			updatedAt = now
		}
		_, err = tx.Exec(`INSERT INTO nav_memo (user_id, id, content, mode, updated_at) VALUES (?, 1, ?, ?, ?)
			ON CONFLICT(user_id, id) DO UPDATE SET content = excluded.content, mode = excluded.mode, updated_at = excluded.updated_at;`,
			userID, memo.Content, memoMode(memo.Mode), updatedAt)
		return err
	}
	// 保留当前便签：备份内容归档为一条历史版本，可在便签「历史版本」里找回/恢复
	createdAt := memo.UpdatedAt
	if createdAt <= 0 {
		createdAt = now
	}
	// 内容与创建时间都相同的版本已存在时跳过，重复导入同一份备份不会反复归档
	var existId int64
	err = tx.QueryRow(`SELECT id FROM nav_memo_version WHERE user_id = ? AND content = ? AND created_at = ?;`,
		userID, memo.Content, createdAt).Scan(&existId)
	if err == nil {
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}
	_, err = tx.Exec(`INSERT INTO nav_memo_version (user_id, content, mode, created_at) VALUES (?, ?, ?, ?);`,
		userID, memo.Content, memoMode(memo.Mode), createdAt)
	return err
}

// importMemoVersions 合并导入便签历史版本：保留现有版本，备份里的版本追加，重复的跳过
func importMemoVersions(tx *sql.Tx, userID int, versions []types.MemoVersion) error {
	inserted := false
	for _, v := range versions {
		if strings.TrimSpace(v.Content) == "" {
			continue
		}
		createdAt := v.CreatedAt
		if createdAt <= 0 {
			createdAt = time.Now().UnixMilli()
		}
		// 内容与创建时间都相同视为同一条版本，跳过以免重复导入翻倍
		var existId int64
		err := tx.QueryRow(`SELECT id FROM nav_memo_version WHERE user_id = ? AND content = ? AND created_at = ?;`,
			userID, v.Content, createdAt).Scan(&existId)
		if err == nil {
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		if _, err = tx.Exec(`INSERT INTO nav_memo_version (user_id, content, mode, created_at) VALUES (?, ?, ?, ?);`,
			userID, v.Content, memoMode(v.Mode), createdAt); err != nil {
			return err
		}
		inserted = true
	}
	if inserted {
		// 与保存便签时一致：只保留最近 MemoVersionLimit 条
		if _, err := tx.Exec(`DELETE FROM nav_memo_version WHERE user_id = ? AND id NOT IN (
			SELECT id FROM nav_memo_version WHERE user_id = ? ORDER BY created_at DESC, id DESC LIMIT ?);`,
			userID, userID, MemoVersionLimit); err != nil {
			return err
		}
	}
	return nil
}

// ==================== 导入后自动获取图片 ====================

// fetchImportedImages 导入后获取图片：备份里只保存了图标网址，这里按网址把图片拿回来
func fetchImportedImages(tools []types.Tool, engines []types.SearchEngine) {
	for _, tool := range tools {
		refreshImportedToolLogo(tool)
	}
	for _, engine := range engines {
		refreshImportedSearchEngineLogo(engine)
	}
}

// refreshImportedToolLogo 导入后按统一规则重新获取工具图标
// logo_name 指向的图片在该用户的数据目录里不存在（换机器导入，或备份里只有图标网址）时走 ResolveToolLogo：
// 先抓网站图标（goscraper），失败用 gstatic 兜底，拿到就下载保存到 images（logo 存图标网址、logo_name 存文件名），
// 都拿不到则两个字段都置空（前台显示默认图标）
func refreshImportedToolLogo(tool types.Tool) {
	if tool.Id <= 0 {
		return
	}
	uid := ownerDirUid(tool.OwnerId)
	logo := strings.TrimSpace(tool.Logo)
	logoName := strings.TrimSpace(tool.LogoName)
	if !needRefreshToolLogo(uid, logo, logoName) {
		return
	}
	resolved := ResolveToolLogo(uid, tool.Name, tool.Url, logo, logoName)
	if resolved.Logo == logo && resolved.LogoName == logoName {
		return
	}
	// 只更新图标相关字段，避免覆盖导入后又被改过的其他字段
	if _, err := database.DB.Exec(`UPDATE nav_table SET logo = ?, logo_name = ? WHERE id = ?;`,
		resolved.Logo, resolved.LogoName, tool.Id); err != nil {
		logger.LogError("导入后更新工具图标失败: %s", err)
		return
	}
	// 备份里带过来的本地图片在本机已经不再被这张记录引用（文件名不同等），清理掉，还有别的工具在用时不删
	RemoveToolLogoIfUnused(uid, logo, logoName)
}

// refreshImportedSearchEngineLogo 按搜索引擎 logo 网址把外链图片下载保存到本地
// 网址为空或本地图片在本机不存在（换机器导入）时，重新抓取网站图标再保存
func refreshImportedSearchEngineLogo(engine types.SearchEngine) {
	if engine.Id <= 0 {
		return
	}
	uid := ownerDirUid(engine.OwnerId)
	logo := strings.TrimSpace(engine.Logo)
	if logo == "" || needFetchLogo(uid, logo) {
		logo = fetchSearchEngineIcon(engine.BaseUrl)
	}
	if !strings.HasPrefix(logo, "http://") && !strings.HasPrefix(logo, "https://") {
		return
	}
	localUrl, err := SaveSearchEngineLogo(uid, engine.Name, logo)
	if err != nil {
		logger.LogError("导入后获取搜索引擎 logo 失败: %s", err)
		return
	}
	if localUrl == "" {
		return
	}
	// 只更新 logo 字段，避免覆盖导入后又被改过的其他字段
	if _, err := database.DB.Exec(`UPDATE nav_search_engine SET logo = ? WHERE id = ?;`, localUrl, engine.Id); err != nil {
		logger.LogError("导入后更新搜索引擎 logo 失败: %s", err)
	}
}

// fetchSearchEngineIcon 抓取站点图标地址，抓不到时返回空字符串
func fetchSearchEngineIcon(baseUrl string) string {
	baseUrl = strings.TrimSpace(baseUrl)
	if !strings.HasPrefix(baseUrl, "http://") && !strings.HasPrefix(baseUrl, "https://") {
		return ""
	}
	return strings.TrimSpace(GetUrlInfo(baseUrl).Logo)
}

// needFetchLogo 判断 logo 是否是「该用户数据目录里并不存在的本地图片地址」，这种地址需要重新获取图片
func needFetchLogo(uid int, logo string) bool {
	return LocalImageName(logo) != "" && !LocalImageExist(uid, logo)
}
