package service

import (
	"database/sql"
	"strings"
	"time"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// ==================== 便签 ====================

// MemoVersionLimit 便签历史版本保留条数（只保留最近 N 条，超出的在保存时删除）
const MemoVersionLimit = 20

// memoMode 便签模式归一化：只认 simple / rich，其余回落 simple
func memoMode(mode string) string {
	if mode == "rich" {
		return "rich"
	}
	return "simple"
}

// GetMemo 获取 admin 的便签（兼容旧调用）
func GetMemo() types.Memo {
	return GetMemoForUser(0)
}

// GetMemoForUser 获取某个用户的便签（没有记录时返回空文档）
func GetMemoForUser(userKey int) types.Memo {
	if userKey < 0 {
		userKey = 0
	}
	memo := types.Memo{Id: 1, Content: "", Mode: "simple", UpdatedAt: 0}
	var (
		id      int
		content sql.NullString
		mode    sql.NullString
		updated sql.NullInt64
	)
	err := database.DB.QueryRow(`SELECT id, content, mode, updated_at FROM nav_memo WHERE user_id = ? ORDER BY id ASC LIMIT 1;`, userKey).
		Scan(&id, &content, &mode, &updated)
	if err == sql.ErrNoRows {
		return memo
	}
	if err != nil {
		utils.CheckErr(err)
		return memo
	}
	memo.Id = id
	memo.Content = content.String
	memo.Mode = memoMode(mode.String)
	memo.UpdatedAt = updated.Int64
	return memo
}

// SaveMemo 保存 admin 的便签（兼容旧调用）
func SaveMemo(content string, mode string) types.Memo {
	return SaveMemoForUser(0, content, mode)
}

// SaveMemoForUser 保存某个用户的便签（整体覆盖）：写入前把旧文档归档一条历史版本，保留最近 MemoVersionLimit 条
func SaveMemoForUser(userKey int, content string, mode string) types.Memo {
	if userKey < 0 {
		userKey = 0
	}
	mode = memoMode(strings.TrimSpace(mode))
	now := time.Now().UnixMilli()
	old := GetMemoForUser(userKey)
	if old.Content != "" || old.Mode != "" {
		if _, err := database.DB.Exec(`INSERT INTO nav_memo_version (user_id, content, mode, created_at) VALUES (?, ?, ?, ?);`,
			userKey, old.Content, old.Mode, now); err != nil {
			utils.CheckErr(err)
		} else {
			_, _ = database.DB.Exec(`DELETE FROM nav_memo_version WHERE user_id = ? AND id NOT IN (
				SELECT id FROM nav_memo_version WHERE user_id = ? ORDER BY created_at DESC, id DESC LIMIT ?);`,
				userKey, userKey, MemoVersionLimit)
		}
	}
	res, err := database.DB.Exec(`UPDATE nav_memo SET content = ?, mode = ?, updated_at = ? WHERE user_id = ?;`,
		content, mode, now, userKey)
	if err != nil {
		utils.CheckErr(err)
	} else if affected, _ := res.RowsAffected(); affected == 0 {
		if _, err := database.DB.Exec(`INSERT INTO nav_memo (user_id, content, mode, updated_at) VALUES (?, ?, ?, ?);`,
			userKey, content, mode, now); err != nil {
			utils.CheckErr(err)
		}
	}
	return types.Memo{Id: 1, Content: content, Mode: mode, UpdatedAt: now}
}

// GetMemoVersions 获取 admin 的便签历史版本（兼容旧调用）
func GetMemoVersions() []types.MemoVersion {
	return GetMemoVersionsForUser(0)
}

// GetMemoVersionsForUser 获取某个用户的便签历史版本（按创建时间倒序）
func GetMemoVersionsForUser(userKey int) []types.MemoVersion {
	if userKey < 0 {
		userKey = 0
	}
	rows, err := database.DB.Query(`SELECT id, content, mode, created_at FROM nav_memo_version WHERE user_id = ? ORDER BY created_at DESC, id DESC LIMIT ?;`,
		userKey, MemoVersionLimit)
	if err != nil {
		utils.CheckErr(err)
		return []types.MemoVersion{}
	}
	defer rows.Close()
	versions := make([]types.MemoVersion, 0)
	for rows.Next() {
		var v types.MemoVersion
		var (
			content sql.NullString
			mode    sql.NullString
			created sql.NullInt64
		)
		if err := rows.Scan(&v.Id, &content, &mode, &created); err != nil {
			utils.CheckErr(err)
			continue
		}
		v.Content = content.String
		v.Mode = memoMode(mode.String)
		v.CreatedAt = created.Int64
		versions = append(versions, v)
	}
	return versions
}

// RestoreMemoVersion 按版本 id 恢复 admin 的便签（兼容旧调用）
func RestoreMemoVersion(id int) (types.Memo, bool) {
	return RestoreMemoVersionForUser(id, 0)
}

// RestoreMemoVersionForUser 按版本 id 恢复某个用户的便签（恢复本身也会归档当前文档，可撤销）
func RestoreMemoVersionForUser(id int, userKey int) (types.Memo, bool) {
	if userKey < 0 {
		userKey = 0
	}
	var (
		content sql.NullString
		mode    sql.NullString
	)
	err := database.DB.QueryRow(`SELECT content, mode FROM nav_memo_version WHERE id = ? AND user_id = ?;`, id, userKey).Scan(&content, &mode)
	if err != nil {
		if err != sql.ErrNoRows {
			utils.CheckErr(err)
		}
		return types.Memo{}, false
	}
	return SaveMemoForUser(userKey, content.String, mode.String), true
}

// DeleteMemoVersion 删除 admin 的某条便签历史版本（兼容旧调用）
func DeleteMemoVersion(id int) {
	DeleteMemoVersionForUser(id, 0)
}

// DeleteMemoVersionForUser 删除某个用户的某条便签历史版本
func DeleteMemoVersionForUser(id int, userKey int) {
	if userKey < 0 {
		userKey = 0
	}
	_, err := database.DB.Exec(`DELETE FROM nav_memo_version WHERE id = ? AND user_id = ?;`, id, userKey)
	utils.CheckErr(err)
}
