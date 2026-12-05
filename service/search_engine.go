package service

import (
	"database/sql"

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
// 管理员看到所有用户的；普通用户看到 admin 启用的共享引擎加上自己的
func GetAdminSearchEngines(actor types.Actor) []types.SearchEngine {
	if actor.IsAdmin {
		return GetAllSearchEngines()
	}
	return queryEngines(`(e.owner_id = ?) OR (e.owner_id = 0 AND e.enabled = 1)`, actor.UserID)
}

// GetEnabledSearchEngines 首页搜索可用的引擎：admin 启用的共享引擎 + 自己启用的；管理员只有共享的
func GetEnabledSearchEngines(actor types.Actor) []types.SearchEngine {
	if actor.IsAdmin {
		return queryEngines(`e.owner_id = 0 AND e.enabled = 1`)
	}
	return queryEngines(`((e.owner_id = ?) OR e.owner_id = 0) AND e.enabled = 1`, actor.UserID)
}

// GetUsableSearchEngines 解析「默认搜索引擎」时使用的范围：
// 管理员只有共享引擎（不会把某个用户的私有引擎当成自己的默认）；普通用户是共享的（启用的）
// 加上自己的全部引擎（自己被停用的也保留，便于「默认引擎被停用」时按原有规则回落）
func GetUsableSearchEngines(actor types.Actor) []types.SearchEngine {
	if actor.IsAdmin {
		return queryEngines(`e.owner_id = 0`)
	}
	return queryEngines(`(e.owner_id = ?) OR (e.owner_id = 0 AND e.enabled = 1)`, actor.UserID)
}

// GetSearchEngineById 按 id 取搜索引擎
func GetSearchEngineById(id int) (types.SearchEngine, bool) {
	engines := queryEngines(`e.id = ?`, id)
	if len(engines) == 0 {
		return types.SearchEngine{}, false
	}
	return engines[0], true
}

// AddSearchEngine 新增搜索引擎：归属为当前用户（管理员新增的是所有用户可见的共享引擎）
func AddSearchEngine(actor types.Actor, engine types.SearchEngine) (int64, error) {
	ownerID := actor.OwnerID()
	// 获取同一归属下最大的排序值
	var maxSort sql.NullInt64
	if err := database.DB.QueryRow(`SELECT MAX(sort) FROM nav_search_engine WHERE owner_id = ?;`, ownerID).Scan(&maxSort); err != nil {
		return 0, utils.CheckErr(err)
	}
	res, err := database.DB.Exec(`INSERT INTO nav_search_engine (name, baseUrl, queryParam, logo, sort, enabled, owner_id) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		engine.Name, engine.BaseUrl, engine.QueryParam, engine.Logo, int(maxSort.Int64)+1, engine.Enabled, ownerID)
	if err != nil {
		return 0, utils.CheckErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, utils.CheckErr(err)
	}
	logger.LogInfo("新增搜索引擎 %s（归属 uid=%d）", engine.Name, ownerID)
	return id, nil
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
	// 同时删除该搜索引擎保存在本地的 logo 图片
	RemoveLocalImageIfUnused(ownerDirUid(engine.OwnerId), engine.Logo)
	return nil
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
