package service

import (
	"database/sql"
	"sort"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// ==================== 搜索引擎 ====================
//
// 搜索引擎按归属隔离：admin 维护的是共享引擎，「启用」的对所有用户可见（admin 用它控制哪些引擎对新用户可见）；
// 普通用户只能管理自己添加的引擎，不能修改 admin 共享的

const engineColumns = `e.id, e.name, e.baseUrl, e.queryParam, e.logo, e.sort, e.enabled, e.owner_id`

func queryEngines(where string, args ...any) []types.SearchEngine {
	rows, err := database.DB.Query(`SELECT `+engineColumns+`, IFNULL(u.name, '') FROM nav_search_engine e
		LEFT JOIN nav_user u ON u.id = e.owner_id
		WHERE `+where+` ORDER BY e.sort, e.id;`, args...)
	if err != nil {
		utils.CheckErr(err)
		return []types.SearchEngine{}
	}
	defer rows.Close()
	engines := make([]types.SearchEngine, 0)
	for rows.Next() {
		var engine types.SearchEngine
		var ownerName string
		var logo sql.NullString
		if err := rows.Scan(&engine.Id, &engine.Name, &engine.BaseUrl, &engine.QueryParam, &logo, &engine.Sort, &engine.Enabled,
			&engine.OwnerId, &ownerName); err != nil {
			utils.CheckErr(err)
			continue
		}
		engine.Logo = logo.String
		engine.OwnerName = ownerName
		engines = append(engines, engine)
	}
	return engines
}

// GetAllSearchEngines 全部搜索引擎（含所有用户的），带归属用户名
func GetAllSearchEngines() []types.SearchEngine {
	return queryEngines(`1 = 1`)
}

// GetAdminSearchEngines 后台「搜索引擎管理」与「默认搜索引擎」下拉里当前用户能看到的引擎：
// 管理员看到所有用户的；普通用户看到 admin 启用的共享引擎加上自己的。
// 顺序按当前用户的个人顺序（共享与自己的引擎可以混排），没排过的引擎按默认顺序追加在后面。
func GetAdminSearchEngines(actor types.Actor) []types.SearchEngine {
	if actor.IsAdmin {
		return applyUserSearchEngineOrder(actor, GetAllSearchEngines())
	}
	return applyUserSearchEngineOrder(actor, queryEngines(`(e.owner_id = ?) OR (e.owner_id = 0 AND e.enabled = 1)`, actor.UserID))
}

// GetEnabledSearchEngines 首页搜索可用的引擎：自己启用的加上共享的启用引擎。
// 管理员与普通用户一致：管理员自己新增的引擎默认归自己，需要「共享」后才对所有用户可见。
// 顺序同样是当前用户的个人顺序。
func GetEnabledSearchEngines(actor types.Actor) []types.SearchEngine {
	return applyUserSearchEngineOrder(actor, queryEngines(`((e.owner_id = ?) OR e.owner_id = 0) AND e.enabled = 1`, actor.UserID))
}

// GetUsableSearchEngines 解析「默认搜索引擎」时使用的范围：共享的（启用的）加上自己的全部引擎
// （自己被停用的也保留，便于「默认引擎被停用」时按原有规则回落）。管理员与普通用户一致。
// 顺序按当前用户的个人顺序，「第一个启用的」即个人顺序里的第一个。
func GetUsableSearchEngines(actor types.Actor) []types.SearchEngine {
	return applyUserSearchEngineOrder(actor, queryEngines(`(e.owner_id = ?) OR (e.owner_id = 0 AND e.enabled = 1)`, actor.UserID))
}

// userSearchEngineSorts 当前用户的搜索引擎个人顺序：引擎 id -> 排序值
func userSearchEngineSorts(userID int) map[int]int {
	rows, err := database.DB.Query(`SELECT search_engine_id, sort FROM nav_user_search_engine WHERE user_id = ?;`, userID)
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

// applyUserSearchEngineOrder 把列表排成当前用户的个人顺序：
// 设置过个人顺序的引擎按 1..n 排在前面，其余（新加的引擎、他人的引擎）保持默认顺序追加在后面。
// 用户还没拖动过时直接返回默认顺序，避免现有用户看到的顺序发生变化。
func applyUserSearchEngineOrder(actor types.Actor, list []types.SearchEngine) []types.SearchEngine {
	sorts := userSearchEngineSorts(actor.UserID)
	if len(sorts) == 0 {
		return list
	}
	personal := make([]types.SearchEngine, 0, len(list))
	rest := make([]types.SearchEngine, 0, len(list))
	for _, engine := range list {
		if value, ok := sorts[engine.Id]; ok {
			engine.UserSort = value
			personal = append(personal, engine)
			continue
		}
		rest = append(rest, engine)
	}
	sort.SliceStable(personal, func(i, j int) bool {
		if personal[i].UserSort != personal[j].UserSort {
			return personal[i].UserSort < personal[j].UserSort
		}
		return personal[i].Id < personal[j].Id
	})
	return append(personal, rest...)
}

// GetSearchEngineById 按 id 取搜索引擎
func GetSearchEngineById(id int) (types.SearchEngine, bool) {
	engines := queryEngines(`e.id = ?`, id)
	if len(engines) == 0 {
		return types.SearchEngine{}, false
	}
	return engines[0], true
}

// AddSearchEngine 新增搜索引擎：归属为当前用户（管理员新增的是所有用户可见的共享引擎）。
// 排序规则与工具一致：-1（默认）或负数排到最后；0 或留空排到最前；正数插入到该序号位置，
// 落位完成后把所有引擎的排序值重排成从 1 开始依次递增。
// 排序为 0 时还会把创建者的个人顺序整体后移一位，让新引擎在他的列表里真正排第一。
func AddSearchEngine(actor types.Actor, engine types.SearchEngine) (int64, error) {
	ownerID := actor.OwnerID()
	tx, err := database.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	// 先取出当前所有引擎 id（按排序升序），用于计算新引擎的落点
	rows, err := tx.Query(`SELECT id FROM nav_search_engine ORDER BY sort, id;`)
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

	res, err := tx.Exec(`INSERT INTO nav_search_engine (name, baseUrl, queryParam, logo, sort, enabled, owner_id) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		engine.Name, engine.BaseUrl, engine.QueryParam, engine.Logo, engine.Sort, engine.Enabled, ownerID)
	if err != nil {
		return 0, utils.CheckErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, utils.CheckErr(err)
	}

	// 把新引擎插到目标位置，再把所有排序值重写成 1 开始依次递增
	index := ResolveToolInsertIndex(engine.Sort, len(ids))
	ordered := make([]int64, 0, len(ids)+1)
	ordered = append(ordered, ids[:index]...)
	ordered = append(ordered, id)
	ordered = append(ordered, ids[index:]...)
	if err = renumberRows(tx, `UPDATE nav_search_engine SET sort = ? WHERE id = ?;`, ordered); err != nil {
		return 0, err
	}
	if engine.Sort == 0 {
		if err = pinUserSearchEngineFirst(tx, actor.UserID, int(id)); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	logger.LogInfo("新增搜索引擎 %s（归属 uid=%d）", engine.Name, ownerID)
	return id, nil
}

// pinUserSearchEngineFirst 把新引擎排到当前用户个人顺序的最前面：其余个人顺序整体后移一位
func pinUserSearchEngineFirst(tx *sql.Tx, userID, engineID int) error {
	if _, err := tx.Exec(`UPDATE nav_user_search_engine SET sort = sort + 1 WHERE user_id = ?;`, userID); err != nil {
		return err
	}
	_, err := tx.Exec(`
		INSERT INTO nav_user_search_engine (user_id, search_engine_id, sort)
		SELECT ?, ?, 1 WHERE EXISTS (
			SELECT 1 FROM nav_search_engine e WHERE e.id = ? AND (e.owner_id = 0 OR e.owner_id = ?)
		)
		ON CONFLICT(user_id, search_engine_id) DO UPDATE SET sort = 1;
		`, userID, engineID, engineID, userID)
	return err
}

// UpdateSearchEngine 更新搜索引擎：管理员可以修改任何引擎，普通用户只能修改自己添加的
func UpdateSearchEngine(actor types.Actor, engine types.SearchEngine) error {
	old, ok := GetSearchEngineById(engine.Id)
	if !ok {
		return sql.ErrNoRows
	}
	if !actor.CanManage(old.OwnerId) {
		return ErrForbidden
	}
	_, err := database.DB.Exec(`UPDATE nav_search_engine SET name = ?, baseUrl = ?, queryParam = ?, logo = ?, enabled = ? WHERE id = ?;`,
		engine.Name, engine.BaseUrl, engine.QueryParam, engine.Logo, engine.Enabled, engine.Id)
	if err != nil {
		return utils.CheckErr(err)
	}
	// logo 换掉（含改名后文件名变化）时删除旧的本地图片
	if old.Logo != "" && old.Logo != engine.Logo {
		RemoveLocalImageIfUnused(ownerDirUid(old.OwnerId), old.Logo)
	}
	return nil
}

// DeleteSearchEngine 删除搜索引擎：管理员可以删除任何引擎，普通用户只能删除自己添加的
func DeleteSearchEngine(actor types.Actor, id int) error {
	engine, ok := GetSearchEngineById(id)
	if !ok {
		return nil
	}
	if !actor.CanManage(engine.OwnerId) {
		return ErrForbidden
	}
	if _, err := database.DB.Exec(`DELETE FROM nav_search_engine WHERE id = ?;`, id); err != nil {
		return utils.CheckErr(err)
	}
	// 所有用户对这个引擎的个人顺序一并清理
	database.DB.Exec(`DELETE FROM nav_user_search_engine WHERE search_engine_id = ?;`, id)
	// 同时删除该搜索引擎保存在本地的 logo 图片
	RemoveLocalImageIfUnused(ownerDirUid(engine.OwnerId), engine.Logo)
	return nil
}

// SetSearchEngineShared 管理员把自己的引擎设为共享（归属改为「共享」，所有用户可见）或取消共享（归属回到自己）。
// 取消共享时清掉其他用户对它的个人顺序，避免以后重新共享时旧顺序复活。
func SetSearchEngineShared(actor types.Actor, id int, shared bool) error {
	if !actor.IsAdmin {
		return ErrForbidden
	}
	engine, ok := GetSearchEngineById(id)
	if !ok {
		return sql.ErrNoRows
	}
	if engine.OwnerId != types.OwnerShared && engine.OwnerId != actor.UserID {
		return ErrForbidden
	}
	ownerID := actor.UserID
	if shared {
		ownerID = types.OwnerShared
	}
	if engine.OwnerId == ownerID {
		return nil
	}
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`UPDATE nav_search_engine SET owner_id = ? WHERE id = ?;`, ownerID, id); err != nil {
		return utils.CheckErr(err)
	}
	if !shared {
		if _, err = tx.Exec(`DELETE FROM nav_user_search_engine WHERE search_engine_id = ? AND user_id <> ?;`, id, actor.UserID); err != nil {
			return utils.CheckErr(err)
		}
	}
	return utils.CheckErr(tx.Commit())
}

// UpdateUserSearchEnginesSort 保存当前用户拖动后的搜索引擎顺序：只写入 nav_user_search_engine，
// 不影响其他用户。可排序的范围是「共享引擎 + 自己的引擎」，其他人的引擎会被忽略。
func UpdateUserSearchEnginesSort(actor types.Actor, updates []types.UpdateUserSearchEnginesSortDto) error {
	if len(updates) == 0 {
		return nil
	}
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`
		INSERT INTO nav_user_search_engine (user_id, search_engine_id, sort)
		SELECT ?, e.id, ? FROM nav_search_engine e WHERE e.id = ? AND (e.owner_id = 0 OR e.owner_id = ?)
		ON CONFLICT(user_id, search_engine_id) DO UPDATE SET sort = excluded.sort;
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

// UpdateSearchEngineSort 搜索引擎拖拽排序：管理员可以给任何引擎排序，普通用户只能给自己的引擎排序
func UpdateSearchEngineSort(actor types.Actor, sortData []struct {
	Id   int `json:"id"`
	Sort int `json:"sort"`
}) error {
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var stmt *sql.Stmt
	if actor.IsAdmin {
		stmt, err = tx.Prepare(`UPDATE nav_search_engine SET sort = ? WHERE id = ?`)
	} else {
		stmt, err = tx.Prepare(`UPDATE nav_search_engine SET sort = ? WHERE id = ? AND owner_id = ?`)
	}
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, item := range sortData {
		args := []any{item.Sort, item.Id}
		if !actor.IsAdmin {
			args = append(args, actor.UserID)
		}
		if _, err = stmt.Exec(args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
