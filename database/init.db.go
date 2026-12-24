package database

import (
	"database/sql"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/utils"
)

var DB *sql.DB

func columnExists(tableName string, columnName string) bool {
	query := `SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?`
	var count int
	err := DB.QueryRow(query, tableName, columnName).Scan(&count)
	if err != nil {
		return false
	}
	return count > 0
}

// TableExists 判断表是否存在（老库升级迁移时区分「表不存在」与查询错误）
func TableExists(tableName string) bool {
	var name string
	err := DB.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name = ?;`, tableName).Scan(&name)
	return err == nil && name != ""
}

// AdminID 管理员用户的 id（库里唯一一个 role = admin 的用户）；还没有用户时返回 0
func AdminID() int {
	if DB == nil {
		return 0
	}
	var id int
	if err := DB.QueryRow(`SELECT id FROM nav_user WHERE role = 'admin' ORDER BY id ASC LIMIT 1;`).Scan(&id); err != nil {
		return 0
	}
	return id
}

func InitDB() {
	var err error
	// 数据目录默认是可执行文件旁的 data，可用 NAV_DATA_DIR 覆盖（飞牛OS 原生安装指向共享目录）
	dir := utils.DataDir()
	utils.PathExistsOrCreate(dir)
	// 创建数据库
	dbPath := filepath.Join(dir, "nav.db")
	// 添加连接参数（modernc.org/sqlite 的 DSN 短键，均映射为对应 PRAGMA）：
	//   _journal=WAL               开启 WAL，读写互不阻塞
	//   _busy_timeout=5000         遇到锁时最多等待 5s 再报 SQLITE_BUSY（兜底）
	//   _synchronous=NORMAL        WAL 下官方推荐值，减少 fsync、缩短写锁持有时间
	//   _txlock=immediate          事务一开始就取写锁，避免升级锁时死锁
	dbPath = dbPath + "?_journal=WAL&_busy_timeout=5000&_synchronous=NORMAL&_txlock=immediate"
	DB, err = sql.Open("sqlite", dbPath)
	utils.CheckErr(err)
	// SQLite 同一时刻只允许一个写事务：把连接池限制为单连接，让所有读写串行，
	// 从根本上避免多 goroutine 并发写时的 SQLITE_BUSY（database is locked）。
	// 低并发场景下单连接完全够用，写操作排队执行，busy_timeout 仅作极端情况的兜底。
	DB.SetMaxOpenConns(1)
	DB.SetMaxIdleConns(1)
	DB.SetConnMaxLifetime(0)

	createTables()
	migrateColumns()
	migrateMultiUser()

	initDefaultSearchEngines()
	initAdminUser()
	// 管理员的站点设置 / 网站配置：升级前只有一份，补上 user_id 后归到管理员名下
	ensureUserRows(AdminID())

	createIndexes()

	logger.LogInfo("数据库初始化成功💗")

	// 清理空分类记录 - 删除名称为空或只包含空白字符的分类
	cleanupEmptyCategories()
	// 清理已移除的「跳转方式卡片」：老版本内置的一条特殊工具记录（url='toggleJumpTarget'），
	// 该卡片功能已移除，删除记录避免首页残留一条无法跳转的卡片
	cleanupRemovedToggleCard()
}

// createTables 建表：全新安装时直接按最新结构创建，老库由 migrateColumns / migrateMultiUser 补齐
func createTables() {
	statements := []string{
		// user 表：role 角色，unique_code 唯一识别码（创建用户时生成，之后不再变化）
		`CREATE TABLE IF NOT EXISTS nav_user (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT,
			password TEXT,
			role TEXT NOT NULL DEFAULT 'user',
			unique_code TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL DEFAULT 0
		);`,
		// setting 表：每个用户一份站点设置（user_id）
		`CREATE TABLE IF NOT EXISTS nav_setting (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL DEFAULT 0,
			favicon TEXT,
			title TEXT,
			govRecord TEXT,
			logo192 TEXT,
			logo512 TEXT,
			hideAdmin BOOLEAN,
			hideGithub BOOLEAN,
			hideMemo BOOLEAN,
			hideCatelogNav BOOLEAN,
			jumpTargetBlank BOOLEAN,
			backgroundImage TEXT,
			useBingWallpaper BOOLEAN DEFAULT 1,
			defaultLogo TEXT,
			defaultSearchEngine INTEGER,
			colorTheme TEXT DEFAULT 'auto',
			cardShowDuration INTEGER DEFAULT 5,
			memoFileDir TEXT,
			saveBingWallpaper BOOLEAN DEFAULT 0
		);`,
		// 注：'default' 列已废弃（主页「默认」分类由 show_in_default 决定展示哪些卡片），保留列结构以兼容旧库与历史迁移
		`CREATE TABLE IF NOT EXISTS nav_table (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			'name' TEXT,
			url TEXT,
			internal_url TEXT,
			logo TEXT,
			logo_name TEXT,
			catelog TEXT,
			'desc' TEXT,
			'default' BOOLEAN NOT NULL DEFAULT 0,
			sort INTEGER,
			"hide" BOOLEAN,
			owner_id INTEGER NOT NULL DEFAULT 0,
			catelog_id INTEGER NOT NULL DEFAULT 0,
			show_in_default BOOLEAN NOT NULL DEFAULT 1
		);`,
		// 分类表：owner_id 为 0 是 admin 维护的共享分类，大于 0 是用户自己的分类
		`CREATE TABLE IF NOT EXISTS nav_catelog (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT,
			sort INTEGER NOT NULL DEFAULT 0,
			"hide" BOOLEAN,
			"default" BOOLEAN,
			owner_id INTEGER NOT NULL DEFAULT 0
		);`,
		// api token 表：owner_id 为 Token 所属用户
		`CREATE TABLE IF NOT EXISTS nav_api_token (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT,
			value TEXT,
			disabled INTEGER,
			owner_id INTEGER
		);`,
		// 搜索引擎表
		`CREATE TABLE IF NOT EXISTS nav_search_engine (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			baseUrl TEXT NOT NULL,
			queryParam TEXT NOT NULL,
			logo TEXT,
			sort INTEGER NOT NULL DEFAULT 0,
			enabled BOOLEAN NOT NULL DEFAULT 1,
			owner_id INTEGER NOT NULL DEFAULT 0
		);`,
		// 网站配置表：每个用户一份（user_id）
		`CREATE TABLE IF NOT EXISTS nav_site_config (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL DEFAULT 0,
			noImageMode BOOLEAN NOT NULL DEFAULT 0,
			compactMode BOOLEAN NOT NULL DEFAULT 0,
			cardsPerRow INTEGER NOT NULL DEFAULT 5,
			adminHiddenColumns TEXT NOT NULL DEFAULT ''
		);`,
		// 便签表：每个用户一份单文档（user_id + id 为主键），多端通过后端同步
		`CREATE TABLE IF NOT EXISTS nav_memo (
			user_id INTEGER NOT NULL,
			id INTEGER NOT NULL,
			content TEXT NOT NULL DEFAULT '',
			mode TEXT NOT NULL DEFAULT 'simple',
			updated_at INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (user_id, id)
		);`,
		// 便签历史版本表：误覆盖时可找回，只保留最近 N 条（见 service.MemoVersionLimit）
		`CREATE TABLE IF NOT EXISTS nav_memo_version (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL DEFAULT 0,
			content TEXT NOT NULL DEFAULT '',
			mode TEXT NOT NULL DEFAULT 'simple',
			created_at INTEGER NOT NULL DEFAULT 0
		);`,
		// 首页个人配置表：每个用户对卡片的排序与「是否在默认页显示」的个人覆盖，只对自己生效
		`CREATE TABLE IF NOT EXISTS nav_user_tool (
			user_id INTEGER NOT NULL,
			tool_id INTEGER NOT NULL,
			sort INTEGER,
			show_in_default BOOLEAN,
			PRIMARY KEY (user_id, tool_id)
		);`,
		// 分类的个人顺序：每个用户可以把共享分类和自己的分类混在一起排，只对自己生效
		`CREATE TABLE IF NOT EXISTS nav_user_catelog (
			user_id INTEGER NOT NULL,
			catelog_id INTEGER NOT NULL,
			sort INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (user_id, catelog_id)
		);`,
		// 搜索引擎的个人顺序：每个用户可以把共享引擎和自己的引擎混在一起排，只对自己生效
		`CREATE TABLE IF NOT EXISTS nav_user_search_engine (
			user_id INTEGER NOT NULL,
			search_engine_id INTEGER NOT NULL,
			sort INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (user_id, search_engine_id)
		);`,
	}
	for _, stmt := range statements {
		if _, err := DB.Exec(stmt); err != nil {
			utils.CheckErr(err)
		}
	}
}

// migrateColumns 老库补列（升级到多用户之前的各次表结构升级，保持原有行为）
func migrateColumns() {
	addColumn := func(table, column, ddl string) {
		if !columnExists(table, column) {
			if _, err := DB.Exec(ddl); err != nil {
				utils.CheckErr(err)
			}
		}
	}
	// ==================== nav_setting ====================
	addColumn("nav_setting", "logo192", `ALTER TABLE nav_setting ADD COLUMN logo192 TEXT;`)
	addColumn("nav_setting", "logo512", `ALTER TABLE nav_setting ADD COLUMN logo512 TEXT;`)
	addColumn("nav_setting", "govRecord", `ALTER TABLE nav_setting ADD COLUMN govRecord TEXT;`)
	addColumn("nav_setting", "jumpTargetBlank", `ALTER TABLE nav_setting ADD COLUMN jumpTargetBlank BOOLEAN;`)
	// 设置表表结构升级-20230628
	addColumn("nav_setting", "hideAdmin", `ALTER TABLE nav_setting ADD COLUMN hideAdmin BOOLEAN;`)
	// 设置表表结构升级-20230627
	addColumn("nav_setting", "hideGithub", `ALTER TABLE nav_setting ADD COLUMN hideGithub BOOLEAN;`)
	// 设置表表结构升级-首页便签入口显隐（类似 Github 按钮开关，默认显示）
	addColumn("nav_setting", "hideMemo", `ALTER TABLE nav_setting ADD COLUMN hideMemo BOOLEAN;`)
	// 设置表表结构升级-首页顶部分类导航显隐（默认显示，开关打开时前台不渲染分类标签栏）
	addColumn("nav_setting", "hideCatelogNav", `ALTER TABLE nav_setting ADD COLUMN hideCatelogNav BOOLEAN;`)
	// 设置表表结构升级-20250923【首页背景图，存放后台上传返回的 url 或外链地址】
	addColumn("nav_setting", "backgroundImage", `ALTER TABLE nav_setting ADD COLUMN backgroundImage TEXT;`)
	// 设置表表结构升级-20261002【默认图标，存放后台上传返回的 url 或外链地址，相当于替换内置的 default.png】
	// 工具/搜索引擎没有自己的图标时前台显示它，留空时前台用名称首字符占位
	addColumn("nav_setting", "defaultLogo", `ALTER TABLE nav_setting ADD COLUMN defaultLogo TEXT;`)
	// 设置表表结构升级-20261006【默认搜索引擎 id，0 表示自动】
	addColumn("nav_setting", "defaultSearchEngine", `ALTER TABLE nav_setting ADD COLUMN defaultSearchEngine INTEGER;`)
	// 设置表表结构升级-20261111【配色主题与卡片持续显示时间】
	addColumn("nav_setting", "colorTheme", `ALTER TABLE nav_setting ADD COLUMN colorTheme TEXT DEFAULT 'auto';`)
	addColumn("nav_setting", "cardShowDuration", `ALTER TABLE nav_setting ADD COLUMN cardShowDuration INTEGER DEFAULT 5;`)
	// 设置表表结构升级-20261127【便签附件的存储目录】
	// 留空表示使用默认目录（NAV_FILES_DIR 下的 memo-files，默认 ./data/memo-files），支持相对/绝对路径；
	// 必应每日壁纸固定保存在该目录下的「每日壁纸」子目录，不再单独配置
	addColumn("nav_setting", "memoFileDir", `ALTER TABLE nav_setting ADD COLUMN memoFileDir TEXT;`)
	// 设置表表结构升级-20261130【是否保留必应每日壁纸历史】
	// 默认关闭：只保留固定文件名的「每日壁纸.后缀」；开启后每天的壁纸按日期另存一份
	addColumn("nav_setting", "saveBingWallpaper", `ALTER TABLE nav_setting ADD COLUMN saveBingWallpaper BOOLEAN DEFAULT 0;`)
	// 设置表表结构升级-20261224【是否使用必应每日壁纸（每个用户独立配置，默认开启）】
	// 壁纸文件本身全局只保存一份（BingWallpaperDir），该开关只决定前台是否使用必应壁纸作为背景
	addColumn("nav_setting", "useBingWallpaper", `ALTER TABLE nav_setting ADD COLUMN useBingWallpaper BOOLEAN DEFAULT 1;`)
	// 旧版曾单独配置壁纸目录（bingWallpaperDir 列），现已固定为便签附件目录下的「每日壁纸」：
	// 该列不再读写，保留在旧数据库中不影响使用

	// ==================== nav_table ====================
	// tools数据表结构升级-20230327
	addColumn("nav_table", "sort", `ALTER TABLE nav_table ADD COLUMN sort INTEGER;`)
	// tools数据表结构升级-20230627
	addColumn("nav_table", "hide", `ALTER TABLE nav_table ADD COLUMN hide BOOLEAN;`)
	// tools数据表结构升级-20261001：图标拆成「图标网址（logo）+ 保存到 data 目录的图片名（logo_name）」
	if !columnExists("nav_table", "logo_name") {
		if _, err := DB.Exec(`ALTER TABLE nav_table ADD COLUMN logo_name TEXT;`); err != nil {
			utils.CheckErr(err)
		}
		// 老数据里 logo 直接存的是本地图片地址（/api/uploadedImage/xxx.png），把文件名补进 logo_name，
		// 前台会优先按 logo_name 读本地图片，logo 保持原值不动
		DB.Exec(`UPDATE nav_table
			SET logo_name = REPLACE(logo, '/api/uploadedImage/', '')
			WHERE logo LIKE '/api/uploadedImage/%' AND (logo_name IS NULL OR logo_name = '');`)
		// 其余老记录没有图片名，统一置成空字符串，避免出现 NULL
		DB.Exec(`UPDATE nav_table SET logo_name = '' WHERE logo_name IS NULL;`)
	}
	// tools数据表结构升级-20261020：内网网址（选填，留空表示没有内网地址）
	// 首页点击卡片时优先访问内网网址，检测不通时回退到外网网址（url）
	if !columnExists("nav_table", "internal_url") {
		if _, err := DB.Exec(`ALTER TABLE nav_table ADD COLUMN internal_url TEXT;`); err != nil {
			utils.CheckErr(err)
		}
		DB.Exec(`UPDATE nav_table SET internal_url = '' WHERE internal_url IS NULL;`)
	}

	// ==================== nav_catelog ====================
	// 分类表表结构升级-20230327
	addColumn("nav_catelog", "sort", `ALTER TABLE nav_catelog ADD COLUMN sort INTEGER NOT NULL DEFAULT 0;`)
	// 分类表表结构升级-20241219-【隐藏分类】
	addColumn("nav_catelog", "hide", `ALTER TABLE nav_catelog ADD COLUMN hide BOOLEAN;`)
	// 分类表表结构升级-20250929-【分类默认栏开关】
	// 注：该项已废弃（主页「默认」分类展示全部卡片），列仅保留以兼容旧库与历史迁移，不再读写
	if !columnExists("nav_catelog", "default") {
		if _, err := DB.Exec(`ALTER TABLE nav_catelog ADD COLUMN "default" BOOLEAN;`); err != nil {
			utils.CheckErr(err)
		}
		// 用该分类下工具的默认状态初始化：没有工具或工具全部开启视为开启
		DB.Exec(`
			UPDATE nav_catelog SET "default" = (
				SELECT CASE
					WHEN COUNT(*) = 0 THEN 1
					WHEN SUM(CASE WHEN IFNULL(t."default", 0) = 1 THEN 1 ELSE 0 END) = COUNT(*) THEN 1
					ELSE 0
				END
				FROM nav_table t WHERE t.catelog = nav_catelog.name
			);
			`)
	}
	// 早期的一次性迁移（重建分类表）：只处理还没有 owner_id 列的老库，之后的启动不再重建，
	// 否则每次启动都会把 owner_id 等新列丢掉
	if !columnExists("nav_catelog", "owner_id") {
		migration_2024_12_13()
	}

	// ==================== nav_site_config ====================
	// 网站配置表结构升级 - 添加compactMode列
	addColumn("nav_site_config", "compactMode", `ALTER TABLE nav_site_config ADD COLUMN compactMode BOOLEAN NOT NULL DEFAULT 0;`)
	// 网站配置表结构升级 - 添加cardsPerRow列（首页每行展示的网站数量）
	addColumn("nav_site_config", "cardsPerRow", `ALTER TABLE nav_site_config ADD COLUMN cardsPerRow INTEGER NOT NULL DEFAULT 5;`)
	// 网站配置表结构升级 - 添加 adminHiddenColumns 列（后台表格隐藏列配置，多设备端同步）
	addColumn("nav_site_config", "adminHiddenColumns", `ALTER TABLE nav_site_config ADD COLUMN adminHiddenColumns TEXT NOT NULL DEFAULT '';`)
}

// migrateMultiUser 多用户升级：给工具 / 分类 / 搜索引擎 / 便签 / 设置等补上归属，
// 并把升级前的数据归到管理员名下（工具、分类、搜索引擎成为所有用户可见的共享内容）。
// 全新安装的库建表时已经是最新结构，这里的每一步都会因为列已存在而跳过
func migrateMultiUser() {
	exec := func(sql string, args ...any) {
		if _, err := DB.Exec(sql, args...); err != nil {
			utils.CheckErr(err)
		}
	}
	addColumn := func(table, column, ddl string) {
		if !columnExists(table, column) {
			exec(ddl)
		}
	}

	// ==================== 用户：角色与唯一识别码 ====================
	addColumn("nav_user", "role", `ALTER TABLE nav_user ADD COLUMN role TEXT NOT NULL DEFAULT 'user';`)
	addColumn("nav_user", "unique_code", `ALTER TABLE nav_user ADD COLUMN unique_code TEXT NOT NULL DEFAULT '';`)
	addColumn("nav_user", "created_at", `ALTER TABLE nav_user ADD COLUMN created_at INTEGER NOT NULL DEFAULT 0;`)
	// 还没有管理员时，把最早的那个账号（升级前的唯一账号）设为管理员
	exec(`UPDATE nav_user SET role = 'admin' WHERE id = (SELECT id FROM nav_user ORDER BY id ASC LIMIT 1)
		AND NOT EXISTS (SELECT 1 FROM nav_user WHERE role = 'admin');`)
	// 老账号的唯一识别码由 initAdminUser 统一补生成（登录密码不受影响，它只用于生成 API Token）
	adminID := AdminID()

	// ==================== 工具：归属、分类关联、默认页显示 ====================
	addColumn("nav_table", "owner_id", `ALTER TABLE nav_table ADD COLUMN owner_id INTEGER NOT NULL DEFAULT 0;`)
	addColumn("nav_table", "catelog_id", `ALTER TABLE nav_table ADD COLUMN catelog_id INTEGER NOT NULL DEFAULT 0;`)
	// 升级前所有卡片都显示在默认页，所以老数据一律设为显示
	addColumn("nav_table", "show_in_default", `ALTER TABLE nav_table ADD COLUMN show_in_default BOOLEAN NOT NULL DEFAULT 1;`)
	exec(`UPDATE nav_table SET owner_id = 0 WHERE owner_id IS NULL;`)
	exec(`UPDATE nav_table SET show_in_default = 1 WHERE show_in_default IS NULL;`)

	// ==================== 分类 ====================
	addColumn("nav_catelog", "owner_id", `ALTER TABLE nav_catelog ADD COLUMN owner_id INTEGER NOT NULL DEFAULT 0;`)
	exec(`UPDATE nav_catelog SET owner_id = 0 WHERE owner_id IS NULL;`)
	// 工具原来只按分类名称归属：按名称回填分类 id（之后改名、同名分类都靠 id 关联）。
	// 升级前所有分类都是管理员的共享分类，这里只在共享分类里找
	exec(`UPDATE nav_table SET catelog_id = (
			SELECT c.id FROM nav_catelog c WHERE c.name = nav_table.catelog AND c.owner_id = 0 LIMIT 1
		)
		WHERE (catelog_id IS NULL OR catelog_id = 0) AND catelog IS NOT NULL AND catelog <> '';`)

	// ==================== 搜索引擎 ====================
	addColumn("nav_search_engine", "owner_id", `ALTER TABLE nav_search_engine ADD COLUMN owner_id INTEGER NOT NULL DEFAULT 0;`)
	exec(`UPDATE nav_search_engine SET owner_id = 0 WHERE owner_id IS NULL;`)

	// ==================== API Token ====================
	addColumn("nav_api_token", "owner_id", `ALTER TABLE nav_api_token ADD COLUMN owner_id INTEGER;`)
	// 升级前只有管理员一个账号，旧 Token 都归管理员
	exec(`UPDATE nav_api_token SET owner_id = ? WHERE owner_id IS NULL;`, adminID)

	// ==================== 站点设置 / 网站配置 ====================
	addColumn("nav_setting", "user_id", `ALTER TABLE nav_setting ADD COLUMN user_id INTEGER NOT NULL DEFAULT 0;`)
	addColumn("nav_site_config", "user_id", `ALTER TABLE nav_site_config ADD COLUMN user_id INTEGER NOT NULL DEFAULT 0;`)
	exec(`UPDATE nav_setting SET user_id = ? WHERE user_id = 0;`, adminID)
	exec(`UPDATE nav_site_config SET user_id = ? WHERE user_id = 0;`, adminID)

	// ==================== 便签 ====================
	// 便签表原来以 id 为主键（全局只有一份）：换成「user_id + id」主键，旧便签归管理员
	if !columnExists("nav_memo", "user_id") {
		if err := migrateMemoTable(adminID); err != nil {
			utils.CheckErr(err)
		}
	}
	addColumn("nav_memo_version", "user_id", `ALTER TABLE nav_memo_version ADD COLUMN user_id INTEGER NOT NULL DEFAULT 0;`)
	exec(`UPDATE nav_memo_version SET user_id = ? WHERE user_id = 0;`, adminID)
}

// migrateMemoTable 把单文档便签表（id 为主键）重建成按用户隔离的结构，旧内容归到管理员名下
func migrateMemoTable(adminID int) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	steps := []struct {
		sql  string
		args []any
	}{
		{sql: `ALTER TABLE nav_memo RENAME TO nav_memo_legacy;`},
		{sql: `CREATE TABLE nav_memo (
			user_id INTEGER NOT NULL,
			id INTEGER NOT NULL,
			content TEXT NOT NULL DEFAULT '',
			mode TEXT NOT NULL DEFAULT 'simple',
			updated_at INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (user_id, id)
		);`},
		{sql: `INSERT INTO nav_memo (user_id, id, content, mode, updated_at)
			SELECT ?, id, content, mode, updated_at FROM nav_memo_legacy;`, args: []any{adminID}},
		{sql: `DROP TABLE nav_memo_legacy;`},
	}
	for _, step := range steps {
		if _, err := tx.Exec(step.sql, step.args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ensureUserRows 保证用户有属于自己的站点设置与网站配置记录（没有时按默认值创建）
func ensureUserRows(userID int) {
	if userID <= 0 {
		return
	}
	var count int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM nav_setting WHERE user_id = ?;`, userID).Scan(&count); err != nil {
		utils.CheckErr(err)
		return
	}
	if count == 0 {
		if _, err := DB.Exec(`INSERT INTO nav_setting (user_id, favicon, title, govRecord, logo192, logo512, hideAdmin, hideGithub, hideMemo, hideCatelogNav, jumpTargetBlank, useBingWallpaper, saveBingWallpaper)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`,
			userID, "favicon.ico", "Nav", "", "logo192.png", "logo512.png", false, false, false, false, true, true, false); err != nil {
			utils.CheckErr(err)
		}
	}
	if err := DB.QueryRow(`SELECT COUNT(*) FROM nav_site_config WHERE user_id = ?;`, userID).Scan(&count); err != nil {
		utils.CheckErr(err)
		return
	}
	if count == 0 {
		// 5 为每行展示网站数量的默认值，与 service.DefaultCardsPerRow 保持一致
		if _, err := DB.Exec(`INSERT INTO nav_site_config (user_id, noImageMode, compactMode, cardsPerRow)
			VALUES (?, ?, ?, ?);`, userID, false, false, 5); err != nil {
			utils.CheckErr(err)
		}
	}
}

// EnsureUserRows 供创建用户时调用：为新用户初始化站点设置与网站配置
func EnsureUserRows(userID int) {
	ensureUserRows(userID)
}

// initDefaultSearchEngines 全新安装时没有数据，只有默认的三个搜索引擎（所有用户可见的共享引擎）
func initDefaultSearchEngines() {
	var searchEngineCount int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM nav_search_engine;`).Scan(&searchEngineCount); err != nil {
		utils.CheckErr(err)
		return
	}
	if searchEngineCount > 0 {
		return
	}
	defaultEngines := []struct {
		name       string
		baseUrl    string
		queryParam string
		logo       string
		sort       int
	}{
		{"百度", "https://www.baidu.com/s", "wd", "/baidu.ico", 1},
		{"Bing", "https://cn.bing.com/search", "q", "/bing.ico", 2},
		{"Google", "https://www.google.com/search", "q", "/google.ico", 3},
	}
	for _, engine := range defaultEngines {
		if _, err := DB.Exec(`INSERT INTO nav_search_engine (name, baseUrl, queryParam, logo, sort, enabled, owner_id)
			VALUES (?, ?, ?, ?, ?, ?, 0);`, engine.name, engine.baseUrl, engine.queryParam, engine.logo, engine.sort, true); err != nil {
			utils.CheckErr(err)
		}
	}
	logger.LogInfo("默认搜索引擎初始化成功")
}

// initAdminUser 全新安装时创建管理员账号 admin / admin；已有账号的库只补齐缺失的唯一识别码
func initAdminUser() {
	var count int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM nav_user;`).Scan(&count); err != nil {
		utils.CheckErr(err)
		return
	}
	if count == 0 {
		code, err := utils.GenerateUniqueCode()
		if err != nil {
			utils.CheckErr(err)
			code = "ADMIN" + utils.RandomJWTKey()[:8]
		}
		// 默认账号密码 admin / admin，第一次运行后请进入后台修改；密码在首次登录成功后升级为哈希
		if _, err := DB.Exec(`INSERT INTO nav_user (id, name, password, role, unique_code, created_at)
			VALUES (?, ?, ?, 'admin', ?, ?);`, 1, "admin", "admin", code, utils.NowMillis()); err != nil {
			utils.CheckErr(err)
		}
		return
	}
	rows, err := DB.Query(`SELECT id FROM nav_user WHERE unique_code IS NULL OR unique_code = '';`)
	if err != nil {
		utils.CheckErr(err)
		return
	}
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		code, err := utils.GenerateUniqueCode()
		if err != nil {
			utils.CheckErr(err)
			continue
		}
		if _, err := DB.Exec(`UPDATE nav_user SET unique_code = ? WHERE id = ?;`, code, id); err != nil {
			utils.CheckErr(err)
		}
	}
}

func createIndexes() {
	// 常用查询补索引（IF NOT EXISTS，老库升级与每次启动执行都安全）：
	// - sort/id：首页与后台的 ORDER BY sort, id（分类重排也是按这个顺序遍历）
	// - catelog：分类改名 / 隐藏时按分类批量更新工具
	// - owner_id：按归属筛选共享 / 私有数据
	// - nav_api_token.value：JWT 中间件每次请求都按 value 查（鉴权热点）
	// - nav_user.name：登录按用户名查
	// - user_id：按用户隔离的设置、便签、个人配置
	indexes := []string{
		`CREATE INDEX IF NOT EXISTS idx_nav_table_sort ON nav_table(sort, id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_table_catelog ON nav_table(catelog);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_table_owner ON nav_table(owner_id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_table_catelog_id ON nav_table(catelog_id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_catelog_sort ON nav_catelog(sort, id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_catelog_owner ON nav_catelog(owner_id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_search_engine_owner ON nav_search_engine(owner_id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_api_token_value ON nav_api_token(value);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_api_token_owner ON nav_api_token(owner_id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_user_name ON nav_user(name);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_setting_user ON nav_setting(user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_site_config_user ON nav_site_config(user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_memo_version_user ON nav_memo_version(user_id, created_at DESC, id DESC);`,
	}
	for _, idx := range indexes {
		if _, err := DB.Exec(idx); err != nil {
			utils.CheckErr(err)
		}
	}
	// nav_img 是老版本存 base64 图片缓存的表，图片出库后会整表删掉（见 service.MigrateImgCacheToFiles），
	// 只在它还在时补索引，读取侧搬迁过程中要按 url 查
	if TableExists("nav_img") {
		if _, err := DB.Exec(`CREATE INDEX IF NOT EXISTS idx_nav_img_url ON nav_img(url);`); err != nil {
			utils.CheckErr(err)
		}
	}
}

// cleanupRemovedToggleCard 删除已移除的「跳转方式卡片」残留记录
func cleanupRemovedToggleCard() {
	result, err := DB.Exec(`DELETE FROM nav_table WHERE url = 'toggleJumpTarget';`)
	if err != nil {
		logger.LogInfo("清理跳转方式卡片记录时出错: %v", err)
		return
	}
	if rowsAffected, err := result.RowsAffected(); err == nil && rowsAffected > 0 {
		logger.LogInfo("已清理 %d 条跳转方式卡片记录", rowsAffected)
	}
}

// cleanupEmptyCategories 清理空分类记录
func cleanupEmptyCategories() {
	// 删除名称为空或只包含空白字符的分类记录
	sql_cleanup := `
		DELETE FROM nav_catelog
		WHERE name IS NULL OR name = '' OR TRIM(name) = '';
	`
	result, err := DB.Exec(sql_cleanup)
	if err != nil {
		logger.LogInfo("清理空分类记录时出错: %v", err)
		return
	}

	rowsAffected, err := result.RowsAffected()
	if err == nil && rowsAffected > 0 {
		logger.LogInfo("已清理 %d 条空分类记录", rowsAffected)
	}
}

// UserIDs 返回全部用户 id（按 id 升序）
func UserIDs() []int {
	rows, err := DB.Query(`SELECT id FROM nav_user ORDER BY id ASC;`)
	if err != nil {
		utils.CheckErr(err)
		return nil
	}
	defer rows.Close()
	ids := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}
