package database

import (
	"database/sql"

	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// GetApiTokenOwner 按 Token 值查找未停用的 API Token，返回 Token id、所属用户 id 与是否找到。
// 每个请求都会调用，nav_api_token.value 上有索引
func GetApiTokenOwner(value string) (int, int, bool) {
	var id, owner sql.NullInt64
	err := DB.QueryRow(`SELECT id, owner_id FROM nav_api_token WHERE value = ? AND disabled = 0 LIMIT 1;`, value).Scan(&id, &owner)
	if err != nil {
		return 0, 0, false
	}
	return int(id.Int64), int(owner.Int64), true
}

// GetUserByID 按 id 取用户（存在时第二个返回值为 true）
func GetUserByID(id int) (types.User, bool) {
	var user types.User
	var (
		role      sql.NullString
		unique    sql.NullString
		createdAt sql.NullInt64
	)
	err := DB.QueryRow(`SELECT id, name, password, role, unique_code, created_at FROM nav_user WHERE id = ?;`, id).
		Scan(&user.Id, &user.Name, &user.Password, &role, &unique, &createdAt)
	if err != nil {
		if err != sql.ErrNoRows {
			utils.CheckErr(err)
		}
		return types.User{}, false
	}
	user.Role = types.RoleUser
	if role.String == types.RoleAdmin {
		user.Role = types.RoleAdmin
	}
	user.UniqueCode = unique.String
	user.CreatedAt = createdAt.Int64
	return user, true
}
