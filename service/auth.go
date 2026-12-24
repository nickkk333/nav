package service

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// ==================== 用户 ====================

// ErrForbidden 没有权限操作别人的数据
var ErrForbidden = errors.New("没有权限操作其他用户的数据")

// GetUser 按用户名取用户（登录用）；用户不存在时返回零值
func GetUser(name string) types.User {
	return getUserWhere(`name = ?`, name)
}

// GetUserByID 按 id 取用户
func GetUserByID(id int) (types.User, bool) {
	user := getUserWhere(`id = ?`, id)
	return user, user.Id > 0
}

func getUserWhere(where string, arg any) types.User {
	var user types.User
	var (
		role      sql.NullString
		unique    sql.NullString
		createdAt sql.NullInt64
	)
	row := database.DB.QueryRow(`SELECT id, name, password, role, unique_code, created_at FROM nav_user WHERE `+where+` LIMIT 1;`, arg)
	err := row.Scan(&user.Id, &user.Name, &user.Password, &role, &unique, &createdAt)
	// 用户不存在是正常的登录失败路径，不打错误堆栈，只在真正查询异常时记录
	if err != nil && err != sql.ErrNoRows {
		utils.CheckErr(err)
	}
	if user.Id > 0 {
		user.Role = types.RoleUser
		if role.String == types.RoleAdmin {
			user.Role = types.RoleAdmin
		}
		user.UniqueCode = unique.String
		user.CreatedAt = createdAt.Int64
	}
	return user
}

// ListUsers 全部用户（不含密码），管理员在前
func ListUsers() []types.User {
	rows, err := database.DB.Query(`SELECT id, name, role, unique_code, created_at FROM nav_user ORDER BY CASE WHEN role = 'admin' THEN 0 ELSE 1 END, id ASC;`)
	if err != nil {
		utils.CheckErr(err)
		return []types.User{}
	}
	defer rows.Close()
	users := make([]types.User, 0)
	for rows.Next() {
		var user types.User
		var (
			role      sql.NullString
			unique    sql.NullString
			createdAt sql.NullInt64
		)
		if err := rows.Scan(&user.Id, &user.Name, &role, &unique, &createdAt); err != nil {
			utils.CheckErr(err)
			continue
		}
		user.Role = types.RoleUser
		if role.String == types.RoleAdmin {
			user.Role = types.RoleAdmin
		}
		user.UniqueCode = unique.String
		user.CreatedAt = createdAt.Int64
		users = append(users, user)
	}
	return users
}

// checkUserName 用户名规则：不能为空，长度 1-32 个字符
func checkUserName(name string) error {
	if name == "" {
		return fmt.Errorf("用户名不能为空")
	}
	if strings.ContainsAny(name, " \t\r\n") {
		return fmt.Errorf("用户名不能包含空格")
	}
	if len([]rune(name)) > 32 {
		return fmt.Errorf("用户名长度不能超过 32 个字符")
	}
	return nil
}

// userNameTaken 用户名是否已被占用（excludeID 为修改用户名时的本人 id）
func userNameTaken(name string, excludeID int) bool {
	var count int
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_user WHERE name = ? AND id <> ?;`, name, excludeID).Scan(&count); err != nil {
		utils.CheckErr(err)
		return true
	}
	return count > 0
}

// CreateUser 创建新用户（仅管理员）：唯一识别码由服务端生成并作为初始密码，
// 站点设置以管理员当前的设置为模板，网站配置用默认值，同时创建该用户的数据目录
func CreateUser(name string) (types.User, error) {
	name = strings.TrimSpace(name)
	if err := checkUserName(name); err != nil {
		return types.User{}, err
	}
	if userNameTaken(name, 0) {
		return types.User{}, fmt.Errorf("用户名「%s」已存在", name)
	}
	code, err := utils.GenerateUniqueCode()
	if err != nil {
		logger.LogError("生成唯一识别码失败: %s", err)
		return types.User{}, fmt.Errorf("生成唯一识别码失败")
	}
	hash, err := utils.HashPassword(code)
	if err != nil {
		logger.LogError("密码哈希失败: %s", err)
		return types.User{}, fmt.Errorf("密码处理失败")
	}
	adminID := database.AdminID()
	tx, err := database.DB.Begin()
	if err != nil {
		return types.User{}, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO nav_user (name, password, role, unique_code, created_at) VALUES (?, ?, ?, ?, ?);`,
		name, hash, types.RoleUser, code, utils.NowMillis())
	if err != nil {
		return types.User{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return types.User{}, err
	}
	uid := int(id)
	// 站点设置：复制管理员当前的一份（标题、logo、背景、主题等），普通用户之后可以按自己的喜好修改
	if adminID > 0 {
		if _, err := tx.Exec(`
			INSERT INTO nav_setting (user_id, favicon, title, govRecord, logo192, logo512, hideAdmin, hideGithub, hideMemo, hideCatelogNav,
				jumpTargetBlank, backgroundImage, useBingWallpaper, defaultLogo, defaultSearchEngine, colorTheme, cardShowDuration, memoFileDir, saveBingWallpaper)
			SELECT ?, favicon, title, govRecord, logo192, logo512, hideAdmin, hideGithub, hideMemo, hideCatelogNav,
				jumpTargetBlank, backgroundImage, useBingWallpaper, defaultLogo, defaultSearchEngine, colorTheme, cardShowDuration, '', 0
			FROM nav_setting WHERE user_id = ? ORDER BY id ASC LIMIT 1;`, uid, adminID); err != nil {
			return types.User{}, err
		}
	}
	// 网站配置：默认值（5 为每行展示网站数量的默认值，与 DefaultCardsPerRow 一致）
	if _, err := tx.Exec(`INSERT INTO nav_site_config (user_id, noImageMode, compactMode, cardsPerRow) VALUES (?, ?, ?, ?);`,
		uid, false, false, DefaultCardsPerRow); err != nil {
		return types.User{}, err
	}
	if err := tx.Commit(); err != nil {
		return types.User{}, err
	}
	database.EnsureUserRows(uid)
	EnsureUserDirs(uid)
	logger.LogInfo("已创建用户 %s（uid=%d）", name, uid)
	return types.User{Id: uid, Name: name, Role: types.RoleUser, UniqueCode: code, CreatedAt: utils.NowMillis()}, nil
}

// AdminUpdateUser 管理员修改用户：用户名、密码都是选填（密码留空表示不修改），唯一识别码保持不变
func AdminUpdateUser(id int, name string, password string) error {
	user, ok := GetUserByID(id)
	if !ok {
		return fmt.Errorf("用户不存在")
	}
	name = strings.TrimSpace(name)
	if name != "" && name != user.Name {
		if err := checkUserName(name); err != nil {
			return err
		}
		if userNameTaken(name, id) {
			return fmt.Errorf("用户名「%s」已存在", name)
		}
		if _, err := database.DB.Exec(`UPDATE nav_user SET name = ? WHERE id = ?;`, name, id); err != nil {
			return utils.CheckErr(err)
		}
	}
	if password != "" {
		if err := checkPassword(password); err != nil {
			return err
		}
		hash, err := utils.HashPassword(password)
		if err != nil {
			logger.LogError("密码哈希失败: %s", err)
			return fmt.Errorf("密码处理失败")
		}
		if _, err := database.DB.Exec(`UPDATE nav_user SET password = ? WHERE id = ?;`, hash, id); err != nil {
			return utils.CheckErr(err)
		}
	}
	return nil
}

// DeleteUser 删除用户及其全部数据：私有工具 / 分类 / 搜索引擎、API Token、便签、设置与数据目录。
// 管理员账号不能删除
func DeleteUser(id int) error {
	if id == database.AdminID() {
		return fmt.Errorf("不能删除管理员账号")
	}
	user, ok := GetUserByID(id)
	if !ok {
		return fmt.Errorf("用户不存在")
	}
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 该用户私有工具的个人配置（其他用户对它们也可能有排序 / 默认页覆盖）
	if _, err := tx.Exec(`DELETE FROM nav_user_tool WHERE tool_id IN (SELECT id FROM nav_table WHERE owner_id = ?);`, id); err != nil {
		return err
	}
	for _, table := range []string{"nav_table", "nav_catelog", "nav_search_engine", "nav_api_token"} {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE owner_id = ?;`, id); err != nil {
			return err
		}
	}
	for _, table := range []string{"nav_setting", "nav_site_config", "nav_memo", "nav_memo_version", "nav_user_tool", "nav_user_catelog", "nav_user_search_engine"} {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE user_id = ?;`, id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM nav_user WHERE id = ?;`, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	RemoveUserDir(id)
	logger.LogInfo("已删除用户 %s（uid=%d）及其全部数据", user.Name, id)
	return nil
}

func checkPassword(password string) error {
	if password == "" {
		return fmt.Errorf("密码不能为空")
	}
	if len([]rune(password)) < 4 {
		return fmt.Errorf("密码长度至少 4 位")
	}
	return nil
}

// UpdateUser 用户修改自己的账号信息：
//   - 管理员：可以修改用户名与密码（两者都必填，避免误操作把自己锁在外面）
//   - 普通用户：只能修改密码，用户名由管理员维护；修改密码不影响唯一识别码与已生成的 API Token
func UpdateUser(actor types.Actor, data types.UpdateUserDto) error {
	if !actor.IsAdmin {
		if err := checkPassword(data.Password); err != nil {
			return err
		}
		return savePassword(actor.UserID, data.Password)
	}
	if strings.TrimSpace(data.Name) == "" {
		return fmt.Errorf("用户名不能为空")
	}
	if err := checkPassword(data.Password); err != nil {
		return err
	}
	name := strings.TrimSpace(data.Name)
	if name != actor.Name {
		if err := checkUserName(name); err != nil {
			return err
		}
		if userNameTaken(name, actor.UserID) {
			return fmt.Errorf("用户名「%s」已存在", name)
		}
	}
	hash, err := utils.HashPassword(data.Password)
	if err != nil {
		logger.LogError("密码哈希失败: %s", err)
		return fmt.Errorf("密码处理失败")
	}
	if _, err := database.DB.Exec(`UPDATE nav_user SET name = ?, password = ? WHERE id = ?;`, name, hash, actor.UserID); err != nil {
		return utils.CheckErr(err)
	}
	return nil
}

func savePassword(userID int, password string) error {
	hash, err := utils.HashPassword(password)
	if err != nil {
		logger.LogError("密码哈希失败: %s", err)
		return fmt.Errorf("密码处理失败")
	}
	if _, err := database.DB.Exec(`UPDATE nav_user SET password = ? WHERE id = ?;`, hash, userID); err != nil {
		return utils.CheckErr(err)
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

// ==================== API Token ====================

// ListTokens 当前用户能看到的 API Token：管理员看到全部（含属于谁的），普通用户只看到自己的
func ListTokens(actor types.Actor) []types.Token {
	query := `SELECT t.id, t.name, t.value, t.disabled, IFNULL(t.owner_id, 0), IFNULL(u.name, '')
		FROM nav_api_token t LEFT JOIN nav_user u ON u.id = t.owner_id
		WHERE t.disabled = 0`
	args := make([]any, 0)
	if !actor.IsAdmin {
		query += ` AND t.owner_id = ?`
		args = append(args, actor.UserID)
	}
	query += ` ORDER BY t.id ASC;`
	rows, err := database.DB.Query(query, args...)
	if err != nil {
		utils.CheckErr(err)
		return []types.Token{}
	}
	defer rows.Close()
	tokens := make([]types.Token, 0)
	for rows.Next() {
		var token types.Token
		if err := rows.Scan(&token.Id, &token.Name, &token.Value, &token.Disabled, &token.OwnerId, &token.OwnerName); err != nil {
			utils.CheckErr(err)
			continue
		}
		tokens = append(tokens, token)
	}
	return tokens
}

// CreateApiToken 生成 API Token：
//   - 管理员可以用 ownerId 指定属于哪个用户（0 表示管理员自己），生成后交给该用户在浏览器扩展里使用
//   - 普通用户只能给自己生成
//
// Token 用「服务端密钥 + 所属用户的唯一识别码」派生的密钥签名：用户修改密码不影响它，
// 但它只对这一个用户有效（见 middleware 的校验）
func CreateApiToken(actor types.Actor, name string, ownerId int) (types.Token, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return types.Token{}, fmt.Errorf("Token 名称不能为空")
	}
	ownerID := actor.UserID
	if ownerId > 0 && ownerId != actor.UserID {
		if !actor.IsAdmin {
			return types.Token{}, fmt.Errorf("没有权限为其他用户生成 Token")
		}
		ownerID = ownerId
	}
	owner, ok := GetUserByID(ownerID)
	if !ok {
		return types.Token{}, fmt.Errorf("用户不存在")
	}
	res, err := database.DB.Exec(`INSERT INTO nav_api_token (name, value, disabled, owner_id) VALUES (?, '', 0, ?);`, name, ownerID)
	if err != nil {
		return types.Token{}, utils.CheckErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return types.Token{}, utils.CheckErr(err)
	}
	value, err := utils.SignAPIToken(name, int(id), owner.UniqueCode)
	if err != nil {
		// 签不出来就把刚插入的空记录删掉，避免留下一条无效 Token
		database.DB.Exec(`DELETE FROM nav_api_token WHERE id = ?;`, id)
		return types.Token{}, err
	}
	if _, err := database.DB.Exec(`UPDATE nav_api_token SET value = ? WHERE id = ?;`, value, id); err != nil {
		return types.Token{}, utils.CheckErr(err)
	}
	logger.LogInfo("已生成 API Token「%s」（属于 %s）", name, owner.Name)
	return types.Token{Id: int(id), Name: name, Value: value, OwnerId: ownerID, OwnerName: owner.Name}, nil
}

// DisableApiToken 停用（删除）API Token：管理员可以停用任何 Token，普通用户只能停用自己的
func DisableApiToken(actor types.Actor, id int) error {
	var owner sql.NullInt64
	if err := database.DB.QueryRow(`SELECT owner_id FROM nav_api_token WHERE id = ?;`, id).Scan(&owner); err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return utils.CheckErr(err)
	}
	if !actor.CanManage(int(owner.Int64)) {
		return ErrForbidden
	}
	_, err := database.DB.Exec(`UPDATE nav_api_token SET disabled = 1 WHERE id = ?;`, id)
	return utils.CheckErr(err)
}
