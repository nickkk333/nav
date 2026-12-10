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

// catelogOrderSql 分类列表的顺序：共享分类（admin 维护的）在前，之后按归属用户、排序值排列
const catelogOrderSql = ` ORDER BY CASE WHEN c.owner_id = 0 THEN 0 ELSE 1 END, c.owner_id, c.sort, c.id;`

func getCatelogById(id int) (types.Catelog, bool) {
	return getCatelogWhere(`c.id = ?`, id)
}

func getCatelogWhere(where string, args ...any) (types.Catelog, bool) {
	var cate types.Catelog
	var (
		sortVal sql.NullInt64
		hide    sql.NullBool
	)
	err := database.DB.QueryRow(`SELECT c.id, c.name, c.sort, c."hide", c.owner_id FROM nav_catelog c WHERE `+where+` LIMIT 1;`, args...).
		Scan(&cate.Id, &cate.Name, &sortVal, &hide, &cate.OwnerId)
	if err != nil {
		if err != sql.ErrNoRows {
			utils.CheckErr(err)
		}
		return types.Catelog{}, false
	}
	cate.Sort = int(sortVal.Int64)
	cate.Hide = hide.Bool
	return cate, true
}

func queryCatelogs(where string, args ...any) []types.Catelog {
	rows, err := database.DB.Query(`SELECT c.id, c.name, c.sort, c."hide", c.owner_id, IFNULL(u.name, '')
		FROM nav_catelog c LEFT JOIN nav_user u ON u.id = c.owner_id
		WHERE `+where+catelogOrderSql, args...)
	if err != nil {
		utils.CheckErr(err)
		return []types.Catelog{}
	}
	defer rows.Close()
	results := make([]types.Catelog, 0)
	for rows.Next() {
		var cate types.Catelog
		var (
			sortVal   sql.NullInt64
			hide      sql.NullBool
			ownerName string
		)
		if err = rows.Scan(&cate.Id, &cate.Name, &sortVal, &hide, &cate.OwnerId, &ownerName); err != nil {
			utils.CheckErr(err)
			continue
		}
		cate.Sort = int(sortVal.Int64)
		cate.Hide = hide.Bool
		cate.OwnerName = ownerName
		results = append(results, cate)
	}
	return results
}

// GetAllCatelogs 全部分类（含所有用户的），带归属用户名
func GetAllCatelogs() []types.Catelog {
	return queryCatelogs(`1 = 1`)
}

// GetAdminCatelogs 后台「分类管理」里当前用户能看到的分类：
// 管理员看到所有用户的分类；普通用户看到共享的（未隐藏的）加上自己的。
// 顺序按当前用户的个人顺序（共享与自己的分类可以混排），没排过的分类按默认顺序追加在后面。
func GetAdminCatelogs(actor types.Actor) []types.Catelog {
	return applyUserCatelogOrder(actor, getVisibleCatelogs(actor, actor.IsAdmin))
}

// GetHomeCatelogs 首页的分类标签：共享的（未隐藏的）加上自己的，管理员也一样。
// 顺序同样按当前用户的个人顺序。
func GetHomeCatelogs(actor types.Actor) []types.Catelog {
	return applyUserCatelogOrder(actor, getVisibleCatelogs(actor, false))
}

// userCatelogSorts 当前用户的分类个人顺序：分类 id -> 排序值
func userCatelogSorts(userID int) map[int]int {
	rows, err := database.DB.Query(`SELECT catelog_id, sort FROM nav_user_catelog WHERE user_id = ?;`, userID)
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

// applyUserCatelogOrder 把列表排成当前用户的个人顺序：
// 设置过个人顺序的分类按 1..n 排在前面，其余（新加的分类、他人的分类）保持默认顺序追加在后面。
// 用户还没拖动过时直接返回默认顺序，避免现有用户的首页顺序发生变化。
func applyUserCatelogOrder(actor types.Actor, list []types.Catelog) []types.Catelog {
	sorts := userCatelogSorts(actor.UserID)
	if len(sorts) == 0 {
		return list
	}
	personal := make([]types.Catelog, 0, len(list))
	rest := make([]types.Catelog, 0, len(list))
	for _, cate := range list {
		if value, ok := sorts[cate.Id]; ok {
			cate.UserSort = value
			personal = append(personal, cate)
			continue
		}
		rest = append(rest, cate)
	}
	sort.SliceStable(personal, func(i, j int) bool {
		if personal[i].UserSort != personal[j].UserSort {
			return personal[i].UserSort < personal[j].UserSort
		}
		return personal[i].Id < personal[j].Id
	})
	return append(personal, rest...)
}

// UpdateUserCatelogsSort 保存当前用户拖动后的分类顺序：只写入 nav_user_catelog，
// 不影响其他用户；共享分类与自己分类之外的记录会被忽略。
func UpdateUserCatelogsSort(actor types.Actor, updates []types.UpdateCatelogsSortDto) error {
	if len(updates) == 0 {
		return nil
	}
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 共享分类（管理员维护）和自己的分类都可以排进个人顺序，别人的分类忽略
	stmt, err := tx.Prepare(`
		INSERT INTO nav_user_catelog (user_id, catelog_id, sort)
		SELECT ?, c.id, ? FROM nav_catelog c WHERE c.id = ? AND (c.owner_id = 0 OR c.owner_id = ?)
		ON CONFLICT(user_id, catelog_id) DO UPDATE SET sort = excluded.sort;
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

func getVisibleCatelogs(actor types.Actor, includeAll bool) []types.Catelog {
	if includeAll {
		return GetAllCatelogs()
	}
	return queryCatelogs(`(c.owner_id = ?) OR (c.owner_id = 0 AND IFNULL(c."hide", 0) = 0)`, actor.UserID)
}

// catelogNameTaken 同一范围内是否已有同名分类：范围是「共享的 + 自己的」，
// 管理员自己也一样（管理员新增的分类默认归自己，只有「共享」后才是全站分类）
func catelogNameTaken(actor types.Actor, name string, excludeID int) bool {
	where := `(c.name = ? AND c.id <> ? AND c.owner_id = 0)
		OR (c.name = ? AND c.id <> ? AND c.owner_id = ?)`
	args := []any{name, excludeID, name, excludeID, actor.UserID}
	var count int
	err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_catelog c WHERE `+where+`;`, args...).Scan(&count)
	if err != nil {
		utils.CheckErr(err)
		return true
	}
	return count > 0
}

// UpdateCatelog 更新分类：管理员可以修改任何分类，普通用户只能修改自己的。
// 「隐藏」只有管理员能设置，用来控制共享分类是否对普通用户可见；
// 改名会同步该分类下所有工具的分类名称；隐藏状态变化只同步同一归属的工具，不会影响其他用户放在这个分类里的私有工具
func UpdateCatelog(actor types.Actor, data types.UpdateCatelogDto) error {
	old, ok := getCatelogById(data.Id)
	if !ok {
		return fmt.Errorf("分类不存在")
	}
	if !actor.CanManage(old.OwnerId) {
		return ErrForbidden
	}
	newName := strings.TrimSpace(data.Name)
	if newName == "" {
		return fmt.Errorf("分类名称不能为空")
	}
	if newName != old.Name && catelogNameTaken(actor, newName, old.Id) {
		return fmt.Errorf("分类「%s」已存在", newName)
	}
	hide := old.Hide
	if actor.IsAdmin {
		hide = data.Hide
	}

	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	// 已提交时 Rollback 是 no-op，失败路径保证事务被回滚
	defer tx.Rollback()

	if _, err = tx.Exec(`UPDATE nav_catelog SET name = ?, sort = ?, "hide" = ? WHERE id = ?;`,
		newName, data.Sort, hide, data.Id); err != nil {
		return utils.CheckErr(err)
	}
	if old.Name != newName {
		// 更新这个分类下所有工具的分类名称（包括其他用户放在这个共享分类里的私有工具）
		if _, err = tx.Exec(`UPDATE nav_table SET catelog = ? WHERE catelog_id = ?;`, newName, old.Id); err != nil {
			return utils.CheckErr(err)
		}
	}
	// 隐藏状态发生变化时，同步同一归属下工具的隐藏状态（普通用户的私有工具不受管理员隐藏共享分类的影响）
	if old.Hide != hide {
		if _, err = tx.Exec(`UPDATE nav_table SET "hide" = ? WHERE catelog_id = ? AND owner_id = ?;`,
			hide, old.Id, old.OwnerId); err != nil {
			return utils.CheckErr(err)
		}
	}

	// 修改后自动重排该归属下所有分类的排序值
	if err = renumberCatelogs(tx, old.OwnerId); err != nil {
		return utils.CheckErr(err)
	}
	return utils.CheckErr(tx.Commit())
}

// AddCatelog 新增分类：归属为当前用户（管理员新增的默认也是私有的，需要手动「共享」才全站可见），
// 同一范围内不能重名；
// 「隐藏」只有管理员能设置。
// 排序规则：-1（默认）或负数排到最后；0 或留空排到最前；正数插入到该序号位置，
// 落位完成后把该归属下所有分类的排序值重排成从 1 开始依次递增
func AddCatelog(actor types.Actor, data types.AddCatelogDto) error {
	name := strings.TrimSpace(data.Name)
	if name == "" {
		return fmt.Errorf("分类名称不能为空")
	}
	if catelogNameTaken(actor, name, 0) {
		return fmt.Errorf("分类「%s」已存在", name)
	}
	ownerID := actor.OwnerID()
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 先取出同一归属下所有分类 id（按排序升序），用于计算新分类的落点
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

	res, err := tx.Exec(`INSERT INTO nav_catelog (name, sort, "hide", owner_id) VALUES (?, ?, ?, ?);`,
		name, data.Sort, data.Hide && actor.IsAdmin, ownerID)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}

	// 把新分类插到目标位置，再把排序值重写成 1 开始依次递增
	index := ResolveToolInsertIndex(data.Sort, len(ids))
	ordered := make([]int64, 0, len(ids)+1)
	ordered = append(ordered, ids[:index]...)
	ordered = append(ordered, id)
	ordered = append(ordered, ids[index:]...)
	if err = renumberRows(tx, `UPDATE nav_catelog SET sort = ? WHERE id = ?;`, ordered); err != nil {
		return err
	}
	// 新增时排序为 0（排到最前）：同时把创建者的个人顺序整体后移，让新分类在他的列表里真正排第一
	if data.Sort == 0 {
		if err = pinUserCatelogFirst(tx, actor.UserID, int(id)); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	logger.LogInfo("新增分类 %s（归属 uid=%d）", name, ownerID)
	return nil
}

// DeleteCatelog 删除分类：管理员可以删除任何分类，普通用户只能删除自己添加的（不能删除 admin 共享的）。
// 同时删除同一归属下该分类里的全部工具；其他用户放在这个分类里的工具不会被删除，改为「未分类」
func DeleteCatelog(actor types.Actor, id int) error {
	cate, ok := getCatelogById(id)
	if !ok {
		return nil
	}
	if !actor.CanManage(cate.OwnerId) {
		return ErrForbidden
	}
	// 先取出要删除的工具（图标清理用），删除记录后就查不到了
	removed := queryTools(`t.catelog_id = ? AND t.owner_id = ?`, id, cate.OwnerId)
	removedIds := make([]any, 0, len(removed))
	for _, tool := range removed {
		removedIds = append(removedIds, tool.Id)
	}

	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`DELETE FROM nav_table WHERE catelog_id = ? AND owner_id = ?;`, id, cate.OwnerId); err != nil {
		return err
	}
	// 其他用户放在这个分类里的工具保留，改为未分类
	if _, err = tx.Exec(`UPDATE nav_table SET catelog = '', catelog_id = 0 WHERE catelog_id = ?;`, id); err != nil {
		return err
	}
	if len(removedIds) > 0 {
		if _, err = tx.Exec(`DELETE FROM nav_user_tool WHERE tool_id IN (`+placeholders(len(removedIds))+`);`, removedIds...); err != nil {
			return err
		}
	}
	// 所有用户对这个分类的个人顺序一并清理
	if _, err = tx.Exec(`DELETE FROM nav_user_catelog WHERE catelog_id = ?;`, id); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM nav_catelog WHERE id = ?;`, id); err != nil {
		return err
	}
	// 删除后自动重排剩余分类的排序值
	if err = renumberCatelogs(tx, cate.OwnerId); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}

	// 清理被删除工具的图标文件
	uid := ownerDirUid(cate.OwnerId)
	for _, tool := range removed {
		RemoveCachedImgIfUnused(uid, tool.Logo)
	}
	for _, tool := range removed {
		RemoveToolLogoIfUnused(uid, tool.Logo, tool.LogoName)
	}
	return nil
}

// SetCatelogShared 管理员把自己的分类设为共享（归属改为「共享」，所有用户可见）或取消共享（归属回到自己）。
// 共享时同时合并同名分类（见 shareCatelog）：已有同名共享分类时并入它，其他用户的同名私有分类也会被合并进来。
// 只改变分类本身：分类下的工具按各自归属处理（共享的工具在未共享的分类里，其他用户会看到「未分类」）。
// 取消共享时清掉其他用户对这个分类的个人顺序，避免以后重新共享时旧顺序复活。
func SetCatelogShared(actor types.Actor, id int, shared bool) error {
	if !actor.IsAdmin {
		return ErrForbidden
	}
	cate, ok := getCatelogById(id)
	if !ok {
		return fmt.Errorf("分类不存在")
	}
	if cate.OwnerId != types.OwnerShared && cate.OwnerId != actor.UserID {
		return ErrForbidden
	}
	ownerID := actor.UserID
	if shared {
		ownerID = types.OwnerShared
	}
	if cate.OwnerId == ownerID {
		return nil
	}
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if shared {
		if _, err = shareCatelog(tx, id); err != nil {
			return utils.CheckErr(err)
		}
	} else {
		if _, err = tx.Exec(`UPDATE nav_catelog SET owner_id = ? WHERE id = ?;`, ownerID, id); err != nil {
			return utils.CheckErr(err)
		}
		if _, err = tx.Exec(`DELETE FROM nav_user_catelog WHERE catelog_id = ? AND user_id <> ?;`, id, actor.UserID); err != nil {
			return utils.CheckErr(err)
		}
	}
	// 归属变了，两个归属下的分类排序值各自重排，保持从 1 连续
	if err = renumberCatelogs(tx, cate.OwnerId); err != nil {
		return utils.CheckErr(err)
	}
	if err = renumberCatelogs(tx, ownerID); err != nil {
		return utils.CheckErr(err)
	}
	return utils.CheckErr(tx.Commit())
}

// shareCatelog 把管理员自己的私有分类转为共享分类，并处理同名分类：
//   - 历史数据里已有同名共享分类时，把这条分类并入那条共享分类
//   - 其他用户有同名私有分类时，把这些分类下的工具合并到共享分类上，并删除这些同名分类
//
// 返回最终的共享分类 id（并入已有共享分类时返回那条分类的 id）
func shareCatelog(tx *sql.Tx, catelogID int) (int, error) {
	var name string
	if err := tx.QueryRow(`SELECT name FROM nav_catelog WHERE id = ?;`, catelogID).Scan(&name); err != nil {
		if err == sql.ErrNoRows {
			return 0, nil
		}
		return 0, err
	}
	targetID := catelogID
	var existID int
	err := tx.QueryRow(`SELECT id FROM nav_catelog WHERE name = ? AND owner_id = ? AND id <> ? LIMIT 1;`,
		name, types.OwnerShared, catelogID).Scan(&existID)
	if err == nil {
		if err = mergeCatelogInto(tx, existID, catelogID); err != nil {
			return 0, err
		}
		targetID = existID
	} else if err != sql.ErrNoRows {
		return 0, err
	} else if _, err = tx.Exec(`UPDATE nav_catelog SET owner_id = ? WHERE id = ?;`, types.OwnerShared, catelogID); err != nil {
		return 0, err
	}
	if err = mergeUserCatelogsInto(tx, targetID, name); err != nil {
		return 0, err
	}
	return targetID, nil
}

// mergeUserCatelogsInto 共享分类后，把其他用户与它同名的私有分类合并进来：
// 这些分类下的工具改挂到共享分类，个人顺序一并转移，然后删除这些同名分类
// （共享分类与私有分类不能同名，这样共享后其他用户不会留下同名的私有分类）。
func mergeUserCatelogsInto(tx *sql.Tx, sharedID int, name string) error {
	type dupCatelog struct {
		id      int
		ownerID int
	}
	// 先收集全部同名分类再逐条处理：事务持有唯一的数据库连接，不能边遍历结果边执行其他语句
	rows, err := tx.Query(`SELECT id, owner_id FROM nav_catelog WHERE name = ? AND owner_id <> ? AND id <> ?;`,
		name, types.OwnerShared, sharedID)
	if err != nil {
		return err
	}
	dups := make([]dupCatelog, 0)
	for rows.Next() {
		var row dupCatelog
		if err = rows.Scan(&row.id, &row.ownerID); err != nil {
			rows.Close()
			return err
		}
		dups = append(dups, row)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, dup := range dups {
		// 工具改挂到共享分类上（分类名称相同，只改关联的分类 id）
		if _, err = tx.Exec(`UPDATE nav_table SET catelog_id = ? WHERE catelog_id = ?;`, sharedID, dup.id); err != nil {
			return err
		}
		// 个人顺序转移到共享分类（用户已经给共享分类排过序时保留原有的）
		if _, err = tx.Exec(`INSERT INTO nav_user_catelog (user_id, catelog_id, sort)
			SELECT user_id, ?, sort FROM nav_user_catelog WHERE catelog_id = ?
			ON CONFLICT(user_id, catelog_id) DO NOTHING;`, sharedID, dup.id); err != nil {
			return err
		}
		if _, err = tx.Exec(`DELETE FROM nav_user_catelog WHERE catelog_id = ?;`, dup.id); err != nil {
			return err
		}
		if _, err = tx.Exec(`DELETE FROM nav_catelog WHERE id = ?;`, dup.id); err != nil {
			return err
		}
		// 删掉一个分类后重排该用户剩余分类的排序值
		if err = renumberCatelogs(tx, dup.ownerID); err != nil {
			return err
		}
	}
	return nil
}

// placeholders 生成 n 个逗号分隔的占位符
func placeholders(n int) string {
	if n <= 0 {
		return "NULL"
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// pinUserCatelogFirst 把新分类排到当前用户个人顺序的最前面：其余个人顺序整体后移一位
func pinUserCatelogFirst(tx *sql.Tx, userID, catelogID int) error {
	if _, err := tx.Exec(`UPDATE nav_user_catelog SET sort = sort + 1 WHERE user_id = ?;`, userID); err != nil {
		return err
	}
	_, err := tx.Exec(`
		INSERT INTO nav_user_catelog (user_id, catelog_id, sort)
		SELECT ?, ?, 1 WHERE EXISTS (
			SELECT 1 FROM nav_catelog c WHERE c.id = ? AND (c.owner_id = 0 OR c.owner_id = ?)
		)
		ON CONFLICT(user_id, catelog_id) DO UPDATE SET sort = 1;
		`, userID, catelogID, catelogID, userID)
	return err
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
	return renumberRows(tx, `UPDATE nav_catelog SET sort = ? WHERE id = ?;`, ids)
}

// UpdateCatelogsSort 后台「分类管理」的拖拽排序：管理员可以给任何分类排序，普通用户只能给自己的分类排序
// （提交里其他人的分类会被忽略）；排序后各归属下的分类排序值重排成从 1 开始依次递增
func UpdateCatelogsSort(actor types.Actor, updates []types.UpdateCatelogsSortDto) error {
	if len(updates) == 0 {
		return nil
	}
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
	ids := make([]any, 0, len(updates))
	for _, update := range updates {
		args := []any{update.Sort, update.Id}
		if !actor.IsAdmin {
			args = append(args, actor.UserID)
		}
		if _, err = stmt.Exec(args...); err != nil {
			return err
		}
		ids = append(ids, update.Id)
	}

	// 涉及到的每个归属各自重排（共享分类的归属是 0）
	rows, err := tx.Query(`SELECT DISTINCT owner_id FROM nav_catelog WHERE id IN (`+placeholders(len(ids))+`);`, ids...)
	if err != nil {
		return err
	}
	owners := make([]int, 0)
	for rows.Next() {
		var owner int
		if err = rows.Scan(&owner); err != nil {
			rows.Close()
			return err
		}
		owners = append(owners, owner)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, owner := range owners {
		if err = renumberCatelogs(tx, owner); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ToCatelogNames 把分类转成名称数组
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
