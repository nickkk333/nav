package service

import (
	"database/sql"
	"math"
	"sort"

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
// 顺序：按分类分组，分类顺序为「共享分类（admin 维护的顺序）在前，自己的分类在后」；
// 分组内先排用户在首页拖动过的卡片（按个人排序值），再排没有个人排序的卡片（按工具自身的排序值），
// 所以管理员后来新增的共享卡片会出现在各分组的末尾。不在可见分类里的卡片（未分类，或所在的共享分类
// 被管理员隐藏）统一排在最后。卡片上的 showInDefault 是生效后的值（个人配置优先，其次工具自身的值）
func HomeView(actor types.Actor) ([]types.Tool, []types.Catelog) {
	where, args := toolVisibleWhere(actor)
	tools := queryTools(where, args...)
	overrides := loadOverrides(actor.UserID)
	catelogs := GetHomeCatelogs(actor)

	cateIndex := make(map[int]int, len(catelogs))
	cateName := make(map[int]string, len(catelogs))
	for i, cate := range catelogs {
		cateIndex[cate.Id] = i
		cateName[cate.Id] = cate.Name
	}
	// 分组下标：可见分类按顺序排在前面，其它（未分类 / 分类不可见）排在最后
	uncategorized := len(catelogs)
	groups := make([][]types.Tool, len(catelogs)+1)
	for _, tool := range tools {
		index, ok := cateIndex[tool.CatelogId]
		if !ok {
			index = uncategorized
			// 所在分类对当前用户不可见：卡片上不再显示这个分类名
			tool.Catelog = ""
			tool.CatelogId = 0
		}
		groups[index] = append(groups[index], tool)
	}

	noSort := math.MaxInt32
	for _, group := range groups {
		for i := range group {
			override := overrides[group[i].Id]
			// 个人配置里的「是否在默认页显示」优先于工具自身的值
			if override.showInDefault != nil {
				group[i].ShowInDefault = *override.showInDefault
			}
			// 普通用户看不到也无法设置「隐藏」：下发的永远是 false
			if !actor.IsAdmin {
				group[i].Hide = false
			}
		}
		// 稳定排序：先比个人排序值，再比工具自身的排序值，最后比 id
		sort.SliceStable(group, func(x, y int) bool {
			keyX, keyY := noSort, noSort
			ox, oy := overrides[group[x].Id], overrides[group[y].Id]
			if ox.sort != nil {
				keyX = *ox.sort
			}
			if oy.sort != nil {
				keyY = *oy.sort
			}
			return lessTool(keyX, group[x], keyY, group[y])
		})
	}

	ordered := make([]types.Tool, 0, len(tools))
	for _, group := range groups {
		ordered = append(ordered, group...)
	}
	return ordered, catelogs
}

func lessTool(keyA int, a types.Tool, keyB int, b types.Tool) bool {
	if keyA != keyB {
		return keyA < keyB
	}
	if a.Sort != b.Sort {
		return a.Sort < b.Sort
	}
	return a.Id < b.Id
}
