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

// GetMemo 获取用户的便签（单文档，id 固定为 1；没有记录时返回空文档）
func GetMemo(userID int) types.Memo {
	memo := types.Memo{Id: 1, UserId: userID, Content: "", Mode: "simple", UpdatedAt: 0}
	var (
		content sql.NullString
		mode    sql.NullString
		updated sql.NullInt64
	)
	err := database.DB.QueryRow(`SELECT content, mode, updated_at FROM nav_memo WHERE user_id = ? AND id = 1;`, userID).Scan(&content, &mode, &updated)
	if err == sql.ErrNoRows {
		return memo
	}
	if err != nil {
		utils.CheckErr(err)
		return memo
	}
	memo.Content = content.String
	memo.Mode = memoMode(mode.String)
	memo.UpdatedAt = updated.Int64
	return memo
}

// SaveMemo 保存用户的便签（整体覆盖）：写入前把旧文档归档一条历史版本，保留最近 MemoVersionLimit 条
func SaveMemo(userID int, content string, mode string) types.Memo {
	mode = memoMode(strings.TrimSpace(mode))
	now := time.Now().UnixMilli()
	old := GetMemo(userID)
	if old.Content != "" || old.Mode != "" {
		if _, err := database.DB.Exec(`INSERT INTO nav_memo_version (user_id, content, mode, created_at) VALUES (?, ?, ?, ?);`,
			userID, old.Content, old.Mode, now); err != nil {
			utils.CheckErr(err)
		} else {
			_, _ = database.DB.Exec(`DELETE FROM nav_memo_version WHERE user_id = ? AND id NOT IN (
				SELECT id FROM nav_memo_version WHERE user_id = ? ORDER BY created_at DESC, id DESC LIMIT ?);`, userID, userID, MemoVersionLimit)
		}
	}
	if _, err := database.DB.Exec(`INSERT INTO nav_memo (user_id, id, content, mode, updated_at) VALUES (?, 1, ?, ?, ?)
		ON CONFLICT(user_id, id) DO UPDATE SET content = excluded.content, mode = excluded.mode, updated_at = excluded.updated_at;`,
		userID, content, mode, now); err != nil {
		utils.CheckErr(err)
	}
	return types.Memo{Id: 1, UserId: userID, Content: content, Mode: mode, UpdatedAt: now}
}

// GetMemoVersions 获取用户的便签历史版本（按创建时间倒序）
func GetMemoVersions(userID int) []types.MemoVersion {
	rows, err := database.DB.Query(`SELECT id, content, mode, created_at FROM nav_memo_version WHERE user_id = ? ORDER BY created_at DESC, id DESC LIMIT ?;`, userID, MemoVersionLimit)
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

// RestoreMemoVersion 按版本 id 恢复用户的便签（恢复本身也会归档当前文档，可撤销）
func RestoreMemoVersion(userID int, id int) (types.Memo, bool) {
	var (
		content sql.NullString
		mode    sql.NullString
	)
	err := database.DB.QueryRow(`SELECT content, mode FROM nav_memo_version WHERE id = ? AND user_id = ?;`, id, userID).Scan(&content, &mode)
	if err != nil {
		if err != sql.ErrNoRows {
			utils.CheckErr(err)
		}
		return types.Memo{}, false
	}
	return SaveMemo(userID, content.String, mode.String), true
}

// DeleteMemoVersion 删除用户的某条便签历史版本
func DeleteMemoVersion(userID int, id int) {
	_, err := database.DB.Exec(`DELETE FROM nav_memo_version WHERE id = ? AND user_id = ?;`, id, userID)
	utils.CheckErr(err)
}
