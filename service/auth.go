package service

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// ErrForbidden 无权操作不属于自己的数据
var ErrForbidden = errors.New("无权操作该数据")

// GetApiTokens admin 查看所有 Token（兼容旧接口）
func GetApiTokens() []types.Token {
	return GetApiTokensForUser(0, true)
}

// GetApiTokensForUser 获取 Token：admin 看全部，普通用户只看自己的
func GetApiTokensForUser(userID int, isAdmin bool) []types.Token {
	sqlStr := `
		SELECT t.id, t.name, t.value, t.disabled, t.owner_id, IFNULL(u.name, '')
		FROM nav_api_token t
		LEFT JOIN nav_user u ON u.id = t.owner_id
		WHERE t.disabled = 0`
	args := make([]any, 0, 1)
	if !isAdmin {
		sqlStr += ` AND t.owner_id = ?`
		args = append(args, userID)
	}
	sqlStr += ` ORDER BY t.id ASC;`
	rows, err := database.DB.Query(sqlStr, args...)
	if err != nil {
		utils.CheckErr(err)
		return []types.Token{}
	}
	defer rows.Close()
	results := make([]types.Token, 0)
	for rows.Next() {
		var token types.Token
		if err := rows.Scan(&token.Id, &token.Name, &token.Value, &token.Disabled, &token.OwnerId, &token.OwnerName); err != nil {
			continue
		}
		if token.OwnerId == 0 {
			token.OwnerName = "admin"
		}
		results = append(results, token)
	}
	return results
}

// GetUser 按用户名查询用户
func GetUser(name string) types.User {
	return database.GetUserByName(name)
}

// GetUserByID 按 id 查询用户
func GetUserByID(id int) (types.User, bool) {
	return database.GetUserByID(id)
}

// GetUsers 返回所有用户（后台用户管理）
func GetUsers() []types.User {
	return database.GetUsers()
}

// AddApiTokenInDB 写入 API Token
func AddApiTokenInDB(data types.Token) error {
	sqlStr := `INSERT INTO nav_api_token (id, name, value, disabled, owner_id) VALUES (?, ?, ?, ?, ?);`
	_, err := database.DB.Exec(sqlStr, data.Id, data.Name, data.Value, data.Disabled, data.OwnerId)
	return utils.CheckErr(err)
}

// DisableApiToken 禁用 Token：admin 可禁用全部，普通用户只能禁用自己名下的
func DisableApiToken(id int, actor types.Actor) error {
	var ownerID int
	if err := database.DB.QueryRow(`SELECT owner_id FROM nav_api_token WHERE id = ?;`, id).Scan(&ownerID); err != nil {
		return err
	}
	if !actor.CanManage(ownerID) {
		return fmt.Errorf("无权删除该 Token")
	}
	_, err := database.DB.Exec(`UPDATE nav_api_token SET disabled = 1 WHERE id = ?;`, id)
	return err
}

// CreateUser 管理员创建用户：生成唯一识别码作为初始密码，并复制 admin 的默认设置
func CreateUser(name string, role string) (types.User, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return types.User{}, fmt.Errorf("用户名不能为空")
	}
	if database.UserNameExists(name, 0) {
		return types.User{}, fmt.Errorf("用户名已存在")
	}
	role = normalizeRole(role)
	code, err := utils.GenerateUniqueCode()
	if err != nil {
		return types.User{}, fmt.Errorf("生成唯一识别码失败")
	}
	hash, err := utils.HashPassword(code)
	if err != nil {
		return types.User{}, fmt.Errorf("密码处理失败")
	}
	id, err := database.CreateUser(name, hash, role, code)
	if err != nil {
		return types.User{}, err
	}
	CopyUserDefaults(id)
	// 为新用户准备独立的数据目录：图片、便签附件、自动备份都放在 users/<uid> 下
	utils.PathExistsOrCreate(UserImageDir(id))
	utils.PathExistsOrCreate(UserMemoFileDir(id))
	user, _ := database.GetUserByID(id)
	user.Password = ""
	return user, nil
}

// normalizeRole 只接受 admin / user
func normalizeRole(role string) string {
	if strings.EqualFold(strings.TrimSpace(role), "admin") {
		return "admin"
	}
	return "user"
}

// CopyUserDefaults 给用户补一份独立的设置与站点配置（复制 admin 当前值）。
// 可以重复调用：已经有的行不会重复插入。
func CopyUserDefaults(userID int) {
	if userID <= 0 || database.DB == nil {
		return
	}
	// 设置：把 admin（user_id = 0）那一行整行复制给新用户
	_, _ = database.DB.Exec(`
		INSERT INTO nav_setting (user_id, favicon, title, govRecord, logo192, logo512, hideAdmin, hideGithub, hideMemo,
			hideCatelogNav, jumpTargetBlank, backgroundImage, defaultLogo, defaultSearchEngine, colorTheme,
			cardShowDuration, memoFileDir, saveBingWallpaper)
		SELECT ?, favicon, title, govRecord, logo192, logo512, hideAdmin, hideGithub, hideMemo,
			hideCatelogNav, jumpTargetBlank, backgroundImage, defaultLogo, defaultSearchEngine, colorTheme,
			cardShowDuration, '', saveBingWallpaper
		FROM nav_setting WHERE user_id = 0
		AND NOT EXISTS (SELECT 1 FROM nav_setting WHERE user_id = ?)
		ORDER BY id ASC LIMIT 1;`, userID, userID)
	// 站点配置：同理复制一份
	_, _ = database.DB.Exec(`
		INSERT INTO nav_site_config (user_id, noImageMode, compactMode, cardsPerRow, adminHiddenColumns)
		SELECT ?, noImageMode, compactMode, cardsPerRow, adminHiddenColumns
		FROM nav_site_config WHERE user_id = 0
		AND NOT EXISTS (SELECT 1 FROM nav_site_config WHERE user_id = ?)
		ORDER BY id ASC LIMIT 1;`, userID, userID)
}

// EnsureUserDefaults 历史用户第一次访问时补一份独立设置；admin（0）直接返回
func EnsureUserDefaults(userKey int) {
	if userKey <= 0 || database.DB == nil {
		return
	}
	CopyUserDefaults(userKey)
}

// UpdateSelf 用户修改自己的用户名与密码（唯一识别码永远不变）
func UpdateSelf(actor types.Actor, name string, password string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("用户名不能为空")
	}
	if database.UserNameExists(name, actor.UserID) {
		return fmt.Errorf("用户名已存在")
	}
	if password == "" {
		return fmt.Errorf("密码不能为空")
	}
	if len([]rune(password)) < 4 {
		return fmt.Errorf("密码长度至少 4 位")
	}
	hash, err := utils.HashPassword(password)
	if err != nil {
		logger.LogError("密码哈希失败: %s", err)
		return fmt.Errorf("密码处理失败")
	}
	return database.UpdateUserPasswordAndName(actor.UserID, name, hash)
}

// AdminUpdateUser 管理员修改用户：密码留空表示不改密码，唯一识别码不变
func AdminUpdateUser(id int, name string, password string, role string) error {
	user, ok := database.GetUserByID(id)
	if !ok {
		return fmt.Errorf("用户不存在")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = user.Name
	}
	if database.UserNameExists(name, id) {
		return fmt.Errorf("用户名已存在")
	}
	hash := user.Password
	if password != "" {
		if len([]rune(password)) < 4 {
			return fmt.Errorf("密码长度至少 4 位")
		}
		newHash, err := utils.HashPassword(password)
		if err != nil {
			return fmt.Errorf("密码处理失败")
		}
		hash = newHash
	}
	if err := database.UpdateUserPasswordAndName(id, name, hash); err != nil {
		return err
	}
	if strings.TrimSpace(role) != "" {
		newRole := normalizeRole(role)
		// 不能把最后一个管理员降级，否则之后再也无法进入用户管理
		if user.Role == "admin" && newRole != "admin" {
			var adminCount int
			if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_user WHERE role = 'admin';`).Scan(&adminCount); err == nil && adminCount <= 1 {
				return fmt.Errorf("至少需要保留一个管理员")
			}
		}
		return database.UpdateUserRole(id, newRole)
	}
	return nil
}

// UpgradePasswordHash 登录成功后调用：库里还是明文的老密码时，原地升级为 bcrypt 哈希
// 失败只记录日志（不影响本次登录），下次登录会再试
func UpgradePasswordHash(userId int, plainPassword string) {
	hash, err := utils.HashPassword(plainPassword)
	if err != nil {
		logger.LogError("登录后升级密码哈希失败: %s", err)
		return
	}
	if _, err := database.DB.Exec(`UPDATE nav_user SET password = ? WHERE id = ?;`, hash, userId); err != nil {
		logger.LogError("登录后升级密码哈希失败: %s", err)
	}
}
