package service

import (
	"database/sql"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// toolOverride 用户对某张卡片的个人配置（只对自己生效）：nil 表示没有设置，按工具自身的值
type toolOverride struct {
	sort          *int
	showInDefault *bool
}

// loadOverrides 取出用户对卡片的全部个人配置
func loadOverrides(userID int) map[int]toolOverride {
	rows, err := database.DB.Query(`SELECT tool_id, sort, show_in_default FROM nav_user_tool WHERE user_id = ?;`, userID)
	if err != nil {
		utils.CheckErr(err)
		return map[int]toolOverride{}
	}
	defer rows.Close()
	overrides := make(map[int]toolOverride)
	for rows.Next() {
		var toolId int
		var (
			sort sql.NullInt64
			show sql.NullBool
		)
		if err := rows.Scan(&toolId, &sort, &show); err != nil {
			continue
		}
		override := toolOverride{}
		if sort.Valid {
			value := int(sort.Int64)
			override.sort = &value
		}
		if show.Valid {
			value := show.Bool
			override.showInDefault = &value
		}
		overrides[toolId] = override
	}
	return overrides
}

// HomeView 当前用户首页展示的数据：可见的卡片（已按他的个人顺序排好）与分类标签。
//
// 顺序：卡片按当前用户的个人顺序（共享与自己的卡片可以混排）返回；首页按分类分组展示，
// 所以分组内的顺序就是个人顺序里的相对顺序，分类块之间的顺序由 GetHomeCatelogs 给出的
// 个人分类顺序决定。不在可见分类里的卡片（未分类，或所在的共享分类被管理员隐藏）统一排在最后。
// 卡片上的 showInDefault 是生效后的值（个人配置优先，其次工具自身的值）
func HomeView(actor types.Actor) ([]types.Tool, []types.Catelog) {
	where, args := toolVisibleWhere(actor)
	tools := applyUserToolOrder(actor, queryTools(where, args...))
	overrides := loadOverrides(actor.UserID)
	catelogs := GetHomeCatelogs(actor)

	cateIndex := make(map[int]struct{}, len(catelogs))
	for _, cate := range catelogs {
		cateIndex[cate.Id] = struct{}{}
	}
	ordered := make([]types.Tool, 0, len(tools))
	for _, tool := range tools {
		// 所在分类对当前用户不可见：卡片上不再显示这个分类名
		if _, ok := cateIndex[tool.CatelogId]; !ok {
			tool.Catelog = ""
			tool.CatelogId = 0
		}
		// 个人配置里的「是否在默认页显示」优先于工具自身的值
		if override, ok := overrides[tool.Id]; ok && override.showInDefault != nil {
			tool.ShowInDefault = *override.showInDefault
		}
		// 普通用户看不到也无法设置「隐藏」：下发的永远是 false
		if !actor.IsAdmin {
			tool.Hide = false
		}
		ordered = append(ordered, tool)
	}
	return ordered, catelogs
}
