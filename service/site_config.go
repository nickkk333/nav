package service

import (
	"database/sql"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/types"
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

// GetSiteConfig 获取 admin 的站点展示配置（兼容旧调用）
func GetSiteConfig() types.SiteConfig {
	return GetSiteConfigForUser(0)
}

// GetSiteConfigForUser 获取某个用户的站点展示配置
func GetSiteConfigForUser(userKey int) types.SiteConfig {
	if userKey < 0 {
		userKey = 0
	}
	EnsureUserDefaults(userKey)
	row := database.DB.QueryRow(`
		SELECT id, noImageMode, compactMode, cardsPerRow, adminHiddenColumns
		FROM nav_site_config
		WHERE user_id = ?
		ORDER BY id ASC
		LIMIT 1;
		`, userKey)
	var (
		siteConfig         types.SiteConfig
		noImageMode        sql.NullBool
		compactMode        sql.NullBool
		cardsPerRow        sql.NullInt64
		adminHiddenColumns sql.NullString
	)
	if err := row.Scan(&siteConfig.Id, &noImageMode, &compactMode, &cardsPerRow, &adminHiddenColumns); err != nil {
		logger.LogError("获取网站配置失败: %s", err)
		return types.SiteConfig{Id: 1, NoImageMode: false, CompactMode: false, CardsPerRow: DefaultCardsPerRow}
	}
	siteConfig.NoImageMode = noImageMode.Bool
	siteConfig.CompactMode = compactMode.Bool
	siteConfig.CardsPerRow = NormalizeCardsPerRow(int(cardsPerRow.Int64))
	siteConfig.AdminHiddenColumns = adminHiddenColumns.String
	return siteConfig
}

// UpdateSiteConfig 更新 admin 的站点展示配置（兼容旧调用）。
// 注意：后台表格隐藏列 adminHiddenColumns 由 UpdateAdminHiddenColumns 单独维护，
// 避免系统设置表单整包提交时把列配置覆盖掉
func UpdateSiteConfig(data types.SiteConfig) error {
	return UpdateSiteConfigForUser(0, data)
}

// UpdateSiteConfigForUser 更新某个用户的站点展示配置
func UpdateSiteConfigForUser(userKey int, data types.SiteConfig) error {
	if userKey < 0 {
		userKey = 0
	}
	EnsureUserDefaults(userKey)
	_, err := database.DB.Exec(`
		UPDATE nav_site_config
		SET noImageMode = ?, compactMode = ?, cardsPerRow = ?
		WHERE user_id = ?;
		`, data.NoImageMode, data.CompactMode, NormalizeCardsPerRow(data.CardsPerRow), userKey)
	return err
}

// UpdateAdminHiddenColumns 保存 admin 的后台表格隐藏列配置（兼容旧调用）
func UpdateAdminHiddenColumns(hidden string) error {
	return UpdateAdminHiddenColumnsForUser(0, hidden)
}

// UpdateAdminHiddenColumnsForUser 保存某个用户的后台表格隐藏列配置（JSON 字符串，已由 handler 校验合法性）
func UpdateAdminHiddenColumnsForUser(userKey int, hidden string) error {
	if userKey < 0 {
		userKey = 0
	}
	EnsureUserDefaults(userKey)
	_, err := database.DB.Exec(`
		UPDATE nav_site_config
		SET adminHiddenColumns = ?
		WHERE user_id = ?;
		`, hidden, userKey)
	return err
}
