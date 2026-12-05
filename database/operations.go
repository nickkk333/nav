package database

import (
	"database/sql"

	"github.com/nickkk333/nav/types"
)

// HasApiToken 判断 API Token 是否存在且未禁用
func HasApiToken(token string) bool {
	sqlStr := `SELECT value FROM nav_api_token WHERE value = ? and disabled = 0`
	rows, err := DB.Query(sqlStr, token)
	if err != nil {
		return false
	}
	defer rows.Close()

	for rows.Next() {
		return true
	}
	return false
}

// GetApiTokenOwner 返回 API Token 的 id、代表用户（ownerId=0 表示 admin）与名称。
// ok 为 false 表示 Token 不存在或已禁用。
func GetApiTokenOwner(token string) (int, int, string, bool) {
	var (
		tokenID int
		ownerID int
		name    sql.NullString
	)
	err := DB.QueryRow(`SELECT id, owner_id, name FROM nav_api_token WHERE value = ? AND disabled = 0;`, token).
		Scan(&tokenID, &ownerID, &name)
	if err != nil {
		return 0, 0, "", false
	}
	return tokenID, ownerID, name.String, true
}

// ==================== 用户 ====================

// GetUserByName 按用户名查询用户（登录用）
func GetUserByName(name string) types.User {
	sqlStr := `SELECT id, name, password, role, IFNULL(unique_code, ''), created_at FROM nav_user WHERE name = ?;`
	var user types.User
	row := DB.QueryRow(sqlStr, name)
	err := row.Scan(&user.Id, &user.Name, &user.Password, &user.Role, &user.UniqueCode, &user.CreatedAt)
	// 用户不存在是正常的登录失败路径，不记录错误
	if err != nil && err != sql.ErrNoRows {
		return types.User{}
	}
	return user
}

// GetUserByID 按 id 查询用户（鉴权用）
func GetUserByID(id int) (types.User, bool) {
	sqlStr := `SELECT id, name, password, role, IFNULL(unique_code, ''), created_at FROM nav_user WHERE id = ?;`
	var user types.User
	err := DB.QueryRow(sqlStr, id).Scan(&user.Id, &user.Name, &user.Password, &user.Role, &user.UniqueCode, &user.CreatedAt)
	if err != nil {
		return types.User{}, false
	}
	return user, true
}

// GetFirstAdmin 返回第一个管理员账号（API Token 的 owner_id=0 时用它解析出真实管理员）
func GetFirstAdmin() (types.User, bool) {
	var user types.User
	err := DB.QueryRow(`SELECT id, name, password, role, IFNULL(unique_code, ''), created_at FROM nav_user WHERE role = 'admin' ORDER BY id ASC LIMIT 1;`).
		Scan(&user.Id, &user.Name, &user.Password, &user.Role, &user.UniqueCode, &user.CreatedAt)
	if err != nil {
		return types.User{}, false
	}
	return user, true
}

// GetUsers 返回所有用户（不含密码哈希，后台用户管理用）
func GetUsers() []types.User {
	rows, err := DB.Query(`SELECT id, name, IFNULL(role, 'user'), IFNULL(unique_code, ''), created_at FROM nav_user ORDER BY id ASC;`)
	if err != nil {
		return []types.User{}
	}
	defer rows.Close()
	users := make([]types.User, 0)
	for rows.Next() {
		var user types.User
		if err := rows.Scan(&user.Id, &user.Name, &user.Role, &user.UniqueCode, &user.CreatedAt); err != nil {
			continue
		}
		users = append(users, user)
	}
	return users
}

// UserNameExists 用户名是否已被占用（excludeId > 0 时忽略该用户自己）
func UserNameExists(name string, excludeId int) bool {
	var count int
	_ = DB.QueryRow(`SELECT COUNT(*) FROM nav_user WHERE name = ? AND id <> ?;`, name, excludeId).Scan(&count)
	return count > 0
}

// CreateUser 创建用户，返回新用户 id
func CreateUser(name string, passwordHash string, role string, uniqueCode string) (int, error) {
	res, err := DB.Exec(`
		INSERT INTO nav_user (name, password, role, unique_code, created_at)
		VALUES (?, ?, ?, ?, CAST(strftime('%s', 'now') AS INTEGER));
		`, name, passwordHash, role, uniqueCode)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	return int(id), err
}

// UpdateUserPasswordAndName 更新用户名与密码哈希
func UpdateUserPasswordAndName(id int, name string, passwordHash string) error {
	_, err := DB.Exec(`UPDATE nav_user SET name = ?, password = ? WHERE id = ?;`, name, passwordHash, id)
	return err
}

// UpdateUserRole 更新用户角色
func UpdateUserRole(id int, role string) error {
	_, err := DB.Exec(`UPDATE nav_user SET role = ? WHERE id = ?;`, role, id)
	return err
}

// ==================== 搜索引擎相关操作 ====================

const searchEngineSelect = `
	SELECT e.id, e.name, e.baseUrl, e.queryParam, e.logo, e.sort, e.enabled, e.owner_id, IFNULL(u.name, ''), e.shared
	FROM nav_search_engine e
	LEFT JOIN nav_user u ON u.id = e.owner_id`

func scanSearchEngines(rows *sql.Rows) ([]types.SearchEngine, error) {
	defer rows.Close()
	var engines []types.SearchEngine
	for rows.Next() {
		var engine types.SearchEngine
		if err := rows.Scan(&engine.Id, &engine.Name, &engine.BaseUrl, &engine.QueryParam, &engine.Logo,
			&engine.Sort, &engine.Enabled, &engine.OwnerId, &engine.OwnerName, &engine.Shared); err != nil {
			return nil, err
		}
		engines = append(engines, engine)
	}
	return engines, nil
}

// GetAllSearchEngines 获取所有搜索引擎（admin 后台/导出用）
func GetAllSearchEngines() ([]types.SearchEngine, error) {
	rows, err := DB.Query(searchEngineSelect + ` ORDER BY e.sort ASC, e.id ASC;`)
	if err != nil {
		return nil, err
	}
	return scanSearchEngines(rows)
}

// GetSearchEnginesForUser 获取用户可见的搜索引擎：admin 看全部；普通用户看共享（owner 0 且 shared）
// 加上自己的引擎。用户自己的引擎永远可见。
func GetSearchEnginesForUser(userID int, isAdmin bool) ([]types.SearchEngine, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if isAdmin {
		rows, err = DB.Query(searchEngineSelect + ` ORDER BY e.sort ASC, e.id ASC;`)
	} else {
		rows, err = DB.Query(searchEngineSelect+`
			WHERE (e.owner_id = 0 AND e.shared = 1) OR e.owner_id = ?
			ORDER BY e.sort ASC, e.id ASC;`, userID)
	}
	if err != nil {
		return nil, err
	}
	return scanSearchEngines(rows)
}

// GetEnabledSearchEngines 获取所有启用的搜索引擎（兼容旧接口）
func GetEnabledSearchEngines() ([]types.SearchEngine, error) {
	rows, err := DB.Query(searchEngineSelect + ` WHERE e.enabled = 1 ORDER BY e.sort ASC, e.id ASC;`)
	if err != nil {
		return nil, err
	}
	return scanSearchEngines(rows)
}

// GetEnabledSearchEnginesForUser 获取用户可见且启用的搜索引擎
func GetEnabledSearchEnginesForUser(userID int, isAdmin bool) ([]types.SearchEngine, error) {
	if isAdmin {
		rows, err := DB.Query(searchEngineSelect + ` WHERE e.enabled = 1 ORDER BY e.sort ASC, e.id ASC;`)
		if err != nil {
			return nil, err
		}
		return scanSearchEngines(rows)
	}
	rows, err := DB.Query(searchEngineSelect+`
		WHERE e.enabled = 1 AND ((e.owner_id = 0 AND e.shared = 1) OR e.owner_id = ?)
		ORDER BY e.sort ASC, e.id ASC;`, userID)
	if err != nil {
		return nil, err
	}
	return scanSearchEngines(rows)
}

// GetSearchEngineOwner 取搜索引擎的归属用户（0 = admin 共享）
func GetSearchEngineOwner(id int) (int, bool) {
	var ownerID int
	if err := DB.QueryRow(`SELECT owner_id FROM nav_search_engine WHERE id = ?;`, id).Scan(&ownerID); err != nil {
		return 0, false
	}
	return ownerID, true
}

// AddSearchEngine 添加搜索引擎，排序值接在该用户现有引擎之后
func AddSearchEngine(engine types.SearchEngine) (int64, error) {
	var maxSort int
	if err := DB.QueryRow(`SELECT COALESCE(MAX(sort), 0) FROM nav_search_engine WHERE owner_id = ?;`, engine.OwnerId).
		Scan(&maxSort); err != nil {
		return 0, err
	}
	stmt, err := DB.Prepare(`INSERT INTO nav_search_engine (name, baseUrl, queryParam, logo, sort, enabled, owner_id, shared) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	result, err := stmt.Exec(engine.Name, engine.BaseUrl, engine.QueryParam, engine.Logo, maxSort+1, engine.Enabled, engine.OwnerId, engine.Shared)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// UpdateSearchEngine 更新搜索引擎
func UpdateSearchEngine(engine types.SearchEngine) error {
	stmt, err := DB.Prepare(`UPDATE nav_search_engine SET name = ?, baseUrl = ?, queryParam = ?, logo = ?, enabled = ?, shared = ? WHERE id = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	_, err = stmt.Exec(engine.Name, engine.BaseUrl, engine.QueryParam, engine.Logo, engine.Enabled, engine.Shared, engine.Id)
	return err
}

// DeleteSearchEngine 删除搜索引擎
func DeleteSearchEngine(id int) error {
	_, err := DB.Exec(`DELETE FROM nav_search_engine WHERE id = ?`, id)
	return err
}

// UpdateSearchEngineSort 批量更新搜索引擎排序（普通用户只能改自己的）
func UpdateSearchEngineSort(userID int, isAdmin bool, sortData []struct {
	Id   int `json:"id"`
	Sort int `json:"sort"`
}) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var stmt *sql.Stmt
	if isAdmin {
		stmt, err = tx.Prepare(`UPDATE nav_search_engine SET sort = ? WHERE id = ?`)
	} else {
		stmt, err = tx.Prepare(`UPDATE nav_search_engine SET sort = ? WHERE id = ? AND owner_id = ?`)
	}
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, item := range sortData {
		if isAdmin {
			_, err = stmt.Exec(item.Sort, item.Id)
		} else {
			_, err = stmt.Exec(item.Sort, item.Id, userID)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
