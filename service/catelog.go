package service

import (
	"database/sql"
	"strings"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// UpdateCatelog 更新分类，事务内任一步失败即回滚并返回 error
// （老实现用 CheckTxErr 只回滚不中断，后续语句都在已回滚的事务上执行，提交也必然失败）
// 普通用户只能改自己的分类，并且不能设置 hide（hide 只用于 admin 控制共享分类是否对新用户可见）。
func UpdateCatelog(data types.UpdateCatelogDto, actor types.Actor) error {

	// 查询分类原名称、归属与原有的隐藏状态
	sql_select_old_catelog_name := `select name, hide, owner_id from nav_catelog where id = ?;`
	var (
		oldName string
		oldHide sql.NullBool
		ownerID int
	)
	if err := database.DB.QueryRow(sql_select_old_catelog_name, data.Id).Scan(&oldName, &oldHide, &ownerID); err != nil {
		return utils.CheckErr(err)
	}
	if !actor.CanManage(ownerID) {
		return ErrForbidden
	}
	if !actor.IsAdmin {
		data.Hide = false
	}

	// 开启事务
	tx, err := database.DB.Begin()
	if err != nil {
		return utils.CheckErr(err)
	}
	// 已提交时 Rollback 是 no-op，失败路径保证事务被回滚
	defer tx.Rollback()

	// 更新分类新名称
	if _, err = tx.Exec(`
		UPDATE nav_catelog
		SET name = ?, sort = ?, hide = ?
		WHERE id = ?;
		`, data.Name, data.Sort, data.Hide, data.Id); err != nil {
		return utils.CheckErr(err)
	}

	if oldName != data.Name {
		// 更新同一归属下工具的分类新名称（不能影响其他用户的同名分类）
		if _, err = tx.Exec(`
		UPDATE nav_table
		SET catelog = ?
		WHERE catelog = ? AND owner_id = ?;
		`, data.Name, oldName, ownerID); err != nil {
			return utils.CheckErr(err)
		}
	}

	// 隐藏状态发生变化时，同步该分类下所有工具的隐藏状态
	// （改名已在上面完成，这里统一按新名称匹配）
	if oldHide.Bool != data.Hide {
		if _, err = tx.Exec(`
			UPDATE nav_table
			SET "hide" = ?
			WHERE catelog = ? AND owner_id = ?;
			`, data.Hide, data.Name, ownerID); err != nil {
			return utils.CheckErr(err)
		}
	}

	// 修改后自动重排该归属下所有分类的排序值
	if err = renumberCatelogs(tx, ownerID); err != nil {
		return utils.CheckErr(err)
	}

	// 提交事务
	return utils.CheckErr(tx.Commit())
}

// AddCatelog 新增分类（归属 ownerID：0 = admin 共享，> 0 = 该用户私有）
// 排序规则：-1（默认）或负数排到最后；0 或留空排到最前；正数插入到该序号位置
// 落位完成后把该归属下所有分类的排序值重排成从 1 开始依次递增
func AddCatelog(data types.AddCatelogDto, ownerID int) {
	// 检查分类名称是否为空，如果为空则不创建
	if data.Name == "" || strings.TrimSpace(data.Name) == "" {
		return
	}

	// 同一归属下不允许重名（不同用户可以有同名分类）
	var existCount int
	_ = database.DB.QueryRow(`SELECT COUNT(*) FROM nav_catelog WHERE name = ? AND owner_id = ?;`, data.Name, ownerID).Scan(&existCount)
	if existCount > 0 {
		return
	}

	tx, err := database.DB.Begin()
	if err != nil {
		utils.CheckErr(err)
		return
	}
	defer tx.Rollback()

	// 先取出该归属下当前所有分类 id（按排序升序），用于计算新分类的落点
	rows, err := tx.Query(`SELECT id FROM nav_catelog WHERE owner_id = ? ORDER BY sort, id;`, ownerID)
	if err != nil {
		utils.CheckErr(err)
		return
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var eachId int64
		if err = rows.Scan(&eachId); err != nil {
			utils.CheckErr(err)
			rows.Close()
			return
		}
		ids = append(ids, eachId)
	}
	rows.Close()

	res, err := tx.Exec(`
		INSERT INTO nav_catelog (name, sort, hide, owner_id)
		VALUES (?, ?, ?, ?);
		`, data.Name, data.Sort, data.Hide, ownerID)
	if err != nil {
		utils.CheckErr(err)
		return
	}

	id, err := res.LastInsertId()
	if err != nil {
		utils.CheckErr(err)
		return
	}

	// 把新分类插到目标位置，再把所有排序值重写成 1 开始依次递增
	index := ResolveToolInsertIndex(data.Sort, len(ids))
	ordered := make([]int64, 0, len(ids)+1)
	ordered = append(ordered, ids[:index]...)
	ordered = append(ordered, id)
	ordered = append(ordered, ids[index:]...)

	stmt, err := tx.Prepare(`UPDATE nav_catelog SET sort = ? WHERE id = ?;`)
	if err != nil {
		utils.CheckErr(err)
		return
	}
	defer stmt.Close()
	for i, eachId := range ordered {
		if _, err = stmt.Exec(i+1, eachId); err != nil {
			utils.CheckErr(err)
			return
		}
	}

	err = tx.Commit()
	utils.CheckErr(err)
}

// DeleteCatelog 删除分类，同时删除该分类下同一归属的工具。
// 普通用户只能删除自己的分类（永久删除，不影响 admin 共享分类/卡片）。
func DeleteCatelog(id string, actor types.Actor) error {
	// 查询分类名称与归属，用于同步删除该分类下的工具
	var (
		name    string
		ownerID int
	)
	err := database.DB.QueryRow(`SELECT name, owner_id FROM nav_catelog WHERE id = ?;`, id).Scan(&name, &ownerID)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if !actor.CanManage(ownerID) {
		return ErrForbidden
	}

	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 名称为空的分类不涉及工具，避免误删「未分类」的工具
	if strings.TrimSpace(name) != "" {
		if _, err = tx.Exec(`DELETE FROM nav_user_tool WHERE tool_id IN (SELECT id FROM nav_table WHERE catelog = ? AND owner_id = ?);`, name, ownerID); err != nil {
			return err
		}
		if _, err = tx.Exec(`DELETE FROM nav_table WHERE catelog = ? AND owner_id = ?;`, name, ownerID); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`DELETE FROM nav_catelog WHERE id = ?;`, id); err != nil {
		return err
	}
	// 删除后自动重排该归属剩余分类的排序值
	if err = renumberCatelogs(tx, ownerID); err != nil {
		return err
	}
	return tx.Commit()
}

// renumberCatelogs 按当前顺序把某个归属下所有分类的排序值重排成从 1 开始依次递增
func renumberCatelogs(tx *sql.Tx, ownerID int) error {
	rows, err := tx.Query(`SELECT id FROM nav_catelog WHERE owner_id = ? ORDER BY sort, id;`, ownerID)
	if err != nil {
		return err
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var eachId int64
		if err = rows.Scan(&eachId); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, eachId)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}

	stmt, err := tx.Prepare(`UPDATE nav_catelog SET sort = ? WHERE id = ?;`)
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

// UpdateCatelogsSort 批量更新分类排序：admin 可改全部，普通用户只能改自己的分类
func UpdateCatelogsSort(updates []types.UpdateCatelogsSortDto, actor types.Actor) error {
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var stmt *sql.Stmt
	if actor.IsAdmin {
		stmt, err = tx.Prepare(`UPDATE nav_catelog SET sort = ? WHERE id = ?`)
	} else {
		stmt, err = tx.Prepare(`UPDATE nav_catelog SET sort = ? WHERE id = ? AND owner_id = ?`)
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
	// 排序后自动把相关归属的分类排序值重排成从 1 开始依次递增
	if actor.IsAdmin {
		if err = renumberCatelogs(tx, 0); err != nil {
			return err
		}
	} else if err = renumberCatelogs(tx, actor.UserID); err != nil {
		return err
	}
	return tx.Commit()
}

const catelogSelectFields = `
	SELECT c.id, c.name, c.sort, c.hide, c.owner_id, IFNULL(u.name, '')
	FROM nav_catelog c
	LEFT JOIN nav_user u ON u.id = c.owner_id`

func scanCatelogs(rows *sql.Rows) []types.Catelog {
	defer rows.Close()
	results := make([]types.Catelog, 0)
	for rows.Next() {
		var catelog types.Catelog
		var (
			sortVal sql.NullInt64
			hide    sql.NullBool
		)
		if err := rows.Scan(&catelog.Id, &catelog.Name, &sortVal, &hide, &catelog.OwnerId, &catelog.OwnerName); err != nil {
			utils.CheckErr(err)
			continue
		}
		catelog.Sort = int(sortVal.Int64)
		catelog.Hide = hide.Bool
		if catelog.OwnerId == 0 {
			catelog.OwnerName = "admin"
		}
		results = append(results, catelog)
	}
	return results
}

// GetAllCatelog 获取全部分类（admin 视角，兼容旧调用）
func GetAllCatelog() []types.Catelog {
	rows, err := database.DB.Query(catelogSelectFields + ` ORDER BY c.sort, c.id;`)
	if err != nil {
		// Query 失败时 rows 为 nil，老代码直接 rows.Next() 会 panic
		utils.CheckErr(err)
		return []types.Catelog{}
	}
	return scanCatelogs(rows)
}

// GetCatelogsForActor 获取当前用户能看到的分类：
// admin 看全部；普通用户看 admin 未隐藏的共享分类 + 自己的分类
func GetCatelogsForActor(actor types.Actor) []types.Catelog {
	if actor.IsAdmin {
		return GetAllCatelog()
	}
	rows, err := database.DB.Query(catelogSelectFields+`
		WHERE (c.owner_id = 0 AND IFNULL(c.hide, 0) = 0) OR c.owner_id = ?
		ORDER BY c.sort, c.id;
		`, actor.UserID)
	if err != nil {
		utils.CheckErr(err)
		return []types.Catelog{}
	}
	return scanCatelogs(rows)
}

// ToCatelogNames 把分类转成名称数组（前台标签使用）
func ToCatelogNames(catelogs []types.Catelog) []string {
	names := make([]string, 0, len(catelogs))
	for _, catelog := range catelogs {
		if strings.TrimSpace(catelog.Name) == "" {
			continue
		}
		names = append(names, catelog.Name)
	}
	return names
}
