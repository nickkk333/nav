package service

import (
	"database/sql"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

const (
	// DefaultCardsPerRow 首页每行展示的网站数量默认值
	DefaultCardsPerRow = 5
	// MaxCardsPerRow 首页每行展示的网站数量上限
	MaxCardsPerRow = 12
)

// NormalizeCardsPerRow 校正每行展示数量，避免出现 0、负数或过大的值
func NormalizeCardsPerRow(value int) int {
	if value < 1 {
		return DefaultCardsPerRow
	}
	if value > MaxCardsPerRow {
		return MaxCardsPerRow
	}
	return value
}

// GetSiteConfig 用户的网站配置（无图 / 精简模式、每行数量、后台表格列配置按用户保存）
func GetSiteConfig(userID int) types.SiteConfig {
	defaultConfig := types.SiteConfig{Id: 1, NoImageMode: false, CompactMode: false, CardsPerRow: DefaultCardsPerRow}
	if database.DB == nil {
		return defaultConfig
	}
	row := database.DB.QueryRow(`
		SELECT id, noImageMode, compactMode, cardsPerRow, adminHiddenColumns
		FROM nav_site_config
		WHERE user_id = ?
		ORDER BY id ASC
		LIMIT 1;
		`, userID)
	var (
		siteConfig         types.SiteConfig
		noImageMode        sql.NullBool
		compactMode        sql.NullBool
		cardsPerRow        sql.NullInt64
		adminHiddenColumns sql.NullString
	)
	if err := row.Scan(&siteConfig.Id, &noImageMode, &compactMode, &cardsPerRow, &adminHiddenColumns); err != nil {
		if err != sql.ErrNoRows {
			logger.LogError("获取网站配置失败: %s", err)
		}
		return defaultConfig
	}
	siteConfig.NoImageMode = noImageMode.Bool
	siteConfig.CompactMode = compactMode.Bool
	siteConfig.CardsPerRow = NormalizeCardsPerRow(int(cardsPerRow.Int64))
	siteConfig.AdminHiddenColumns = adminHiddenColumns.String
	return siteConfig
}

// UpdateSiteConfig 更新用户的网站配置。
// 注意：后台表格隐藏列 adminHiddenColumns 由 UpdateAdminHiddenColumns 单独维护，
// 避免系统设置表单整包提交时把列配置覆盖掉
func UpdateSiteConfig(userID int, data types.SiteConfig) error {
	database.EnsureUserRows(userID)
	_, err := database.DB.Exec(`
		UPDATE nav_site_config
		SET noImageMode = ?, compactMode = ?, cardsPerRow = ?
		WHERE id = (SELECT id FROM nav_site_config WHERE user_id = ? ORDER BY id ASC LIMIT 1);
		`, data.NoImageMode, data.CompactMode, NormalizeCardsPerRow(data.CardsPerRow), userID)
	return utils.CheckErr(err)
}

// UpdateAdminHiddenColumns 保存用户的后台表格隐藏列配置（JSON 字符串，已由 handler 校验合法性）。
// 每个用户一份，同一用户的多台设备读取同一份配置实现同步
func UpdateAdminHiddenColumns(userID int, hidden string) error {
	database.EnsureUserRows(userID)
	_, err := database.DB.Exec(`
		UPDATE nav_site_config
		SET adminHiddenColumns = ?
		WHERE id = (SELECT id FROM nav_site_config WHERE user_id = ? ORDER BY id ASC LIMIT 1);
		`, hidden, userID)
	return utils.CheckErr(err)
}
