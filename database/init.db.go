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
	// user 表
	sql_create_table := `
		CREATE TABLE IF NOT EXISTS nav_user (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT,
			password TEXT,
			role TEXT NOT NULL DEFAULT 'user',
			unique_code TEXT,
			created_at INTEGER NOT NULL DEFAULT 0
		);
		`
	_, err = DB.Exec(sql_create_table)
	utils.CheckErr(err)

	// 用户表结构升级-多用户：角色（admin / user）、唯一识别码、创建时间
	if !columnExists("nav_user", "role") {
		DB.Exec(`ALTER TABLE nav_user ADD COLUMN role TEXT NOT NULL DEFAULT 'user';`)
	}
	if !columnExists("nav_user", "unique_code") {
		DB.Exec(`ALTER TABLE nav_user ADD COLUMN unique_code TEXT;`)
	}
	if !columnExists("nav_user", "created_at") {
		DB.Exec(`ALTER TABLE nav_user ADD COLUMN created_at INTEGER NOT NULL DEFAULT 0;`)
	}
	// setting 表
	sql_create_table = `
	CREATE TABLE IF NOT EXISTS nav_setting (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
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
		defaultLogo TEXT,
		defaultSearchEngine INTEGER,
		colorTheme TEXT DEFAULT 'auto',
		cardShowDuration INTEGER DEFAULT 5,
		memoFileDir TEXT,
		saveBingWallpaper BOOLEAN DEFAULT 0
	);
	`
	_, err = DB.Exec(sql_create_table)
	utils.CheckErr(err)
	// 设置表结构升级-多用户：每条设置属于一个用户（0 = admin 的全局默认设置）
	if !columnExists("nav_setting", "user_id") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN user_id INTEGER NOT NULL DEFAULT 0;`)
	}
	// 检查并添加列
	if !columnExists("nav_setting", "logo192") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN logo192 TEXT;`)
	}
	if !columnExists("nav_setting", "logo512") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN logo512 TEXT;`)
	}
	if !columnExists("nav_setting", "govRecord") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN govRecord TEXT;`)
	}
	if !columnExists("nav_setting", "jumpTargetBlank") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN jumpTargetBlank BOOLEAN;`)
	}
	// 设置表表结构升级-20230628
	if !columnExists("nav_setting", "hideAdmin") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN hideAdmin BOOLEAN;`)
	}
	// 设置表表结构升级-20230627
	if !columnExists("nav_setting", "hideGithub") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN hideGithub BOOLEAN;`)
	}
	// 设置表表结构升级-首页便签入口显隐（类似 Github 按钮开关，默认显示）
	if !columnExists("nav_setting", "hideMemo") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN hideMemo BOOLEAN;`)
	}
	// 设置表表结构升级-首页顶部分类导航显隐（默认显示，开关打开时前台不渲染分类标签栏）
	if !columnExists("nav_setting", "hideCatelogNav") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN hideCatelogNav BOOLEAN;`)
	}
	// 设置表表结构升级-20250923【首页背景图，存放后台上传返回的 url 或外链地址】
	if !columnExists("nav_setting", "backgroundImage") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN backgroundImage TEXT;`)
	}
	// 设置表表结构升级-20261002【默认图标，存放后台上传返回的 url 或外链地址，相当于替换内置的 default.png】
	// 工具/搜索引擎没有自己的图标时前台显示它，留空时前台用名称首字符占位
	if !columnExists("nav_setting", "defaultLogo") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN defaultLogo TEXT;`)
	}
	// 设置表表结构升级-20261006【默认搜索引擎 id，0 表示自动】
	if !columnExists("nav_setting", "defaultSearchEngine") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN defaultSearchEngine INTEGER;`)
	}
	// 设置表表结构升级-20261111【配色主题与卡片持续显示时间】
	if !columnExists("nav_setting", "colorTheme") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN colorTheme TEXT DEFAULT 'auto';`)
	}
	if !columnExists("nav_setting", "cardShowDuration") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN cardShowDuration INTEGER DEFAULT 5;`)
	}
	// 设置表表结构升级-20261127【便签附件的存储目录】
	// 留空表示使用默认目录（NAV_FILES_DIR 下的 memo-files，默认 ./data/memo-files），支持相对/绝对路径；
	// 必应每日壁纸固定保存在该目录下的「每日壁纸」子目录，不再单独配置
	if !columnExists("nav_setting", "memoFileDir") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN memoFileDir TEXT;`)
	}
	// 设置表表结构升级-20261130【是否保留必应每日壁纸历史】
	// 默认关闭：只保留固定文件名的「每日壁纸.后缀」；开启后每天的壁纸按日期另存一份
	if !columnExists("nav_setting", "saveBingWallpaper") {
		DB.Exec(`ALTER TABLE nav_setting ADD COLUMN saveBingWallpaper BOOLEAN DEFAULT 0;`)
	}
	// 旧版曾单独配置壁纸目录（bingWallpaperDir 列），现已固定为便签附件目录下的「每日壁纸」：
	// 该列不再读写，保留在旧数据库中不影响使用

	// 默认 tools 用的 表
	// 注：'default' 列已废弃（主页「默认」分类展示全部卡片），保留列结构以兼容旧库与历史迁移
	sql_create_table = `
		CREATE TABLE IF NOT EXISTS nav_table (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			'name' TEXT,
			url TEXT,
			internal_url TEXT,
			logo TEXT,
			logo_name TEXT,
			catelog TEXT,
			'desc' TEXT,
			'default' BOOLEAN NOT NULL DEFAULT 0
		);
		`
	_, err = DB.Exec(sql_create_table)
	utils.CheckErr(err)

	// tools数据表结构升级-多用户：归属用户（0 = admin 共享数据）与「是否在默认分类显示」
	if !columnExists("nav_table", "owner_id") {
		DB.Exec(`ALTER TABLE nav_table ADD COLUMN owner_id INTEGER NOT NULL DEFAULT 0;`)
	}
	if !columnExists("nav_table", "show_in_default") {
		DB.Exec(`ALTER TABLE nav_table ADD COLUMN show_in_default BOOLEAN NOT NULL DEFAULT 1;`)
	}

	// tools数据表结构升级-20230327
	if !columnExists("nav_table", "sort") {
		DB.Exec(`ALTER TABLE nav_table ADD COLUMN sort INTEGER;`)
	}

	// tools数据表结构升级-20230627
	if !columnExists("nav_table", "hide") {
		DB.Exec(`ALTER TABLE nav_table ADD COLUMN hide BOOLEAN;`)
	}

	// tools数据表结构升级-20261001：图标拆成「图标网址（logo）+ 保存到 data 目录的图片名（logo_name）」
	if !columnExists("nav_table", "logo_name") {
		DB.Exec(`ALTER TABLE nav_table ADD COLUMN logo_name TEXT;`)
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
		DB.Exec(`ALTER TABLE nav_table ADD COLUMN internal_url TEXT;`)
		DB.Exec(`UPDATE nav_table SET internal_url = '' WHERE internal_url IS NULL;`)
	}

	// 分类表
	sql_create_table = `
		CREATE TABLE IF NOT EXISTS nav_catelog (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT
		);
			`
	_, err = DB.Exec(sql_create_table)
	utils.CheckErr(err)

	// 分类表结构升级-多用户：归属用户（0 = admin 共享数据）
	if !columnExists("nav_catelog", "owner_id") {
		DB.Exec(`ALTER TABLE nav_catelog ADD COLUMN owner_id INTEGER NOT NULL DEFAULT 0;`)
	}

	// 分类表表结构升级-20230327
	if !columnExists("nav_catelog", "sort") {
		DB.Exec(`ALTER TABLE nav_catelog ADD COLUMN sort INTEGER NOT NULL DEFAULT 0;`)
	}

	// 分类表表结构升级-20241219-【隐藏分类】
	if !columnExists("nav_catelog", "hide") {
		DB.Exec(`ALTER TABLE nav_catelog ADD COLUMN hide BOOLEAN;`)
	}

	// 分类表表结构升级-20250929-【分类默认栏开关】
	// 注：该项已废弃（主页「默认」分类展示全部卡片），列仅保留以兼容旧库与历史迁移，不再读写
	if !columnExists("nav_catelog", "default") {
		DB.Exec(`ALTER TABLE nav_catelog ADD COLUMN "default" BOOLEAN;`)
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
	migration_2024_12_13() // 只涉及 nav_catelog 表，所以可以放在这里

	// api token 表
	sql_create_table = `
		CREATE TABLE IF NOT EXISTS nav_api_token (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT,
			value TEXT,
			disabled INTEGER
		);
		`
	_, err = DB.Exec(sql_create_table)
	utils.CheckErr(err)
	// API Token 表结构升级-多用户：owner_id 表示该 Token 代表的用户（0 = admin）
	if !columnExists("nav_api_token", "owner_id") {
		DB.Exec(`ALTER TABLE nav_api_token ADD COLUMN owner_id INTEGER NOT NULL DEFAULT 0;`)
	}
	// 搜索引擎表
	sql_create_table = `
		CREATE TABLE IF NOT EXISTS nav_search_engine (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			baseUrl TEXT NOT NULL,
			queryParam TEXT NOT NULL,
			logo TEXT,
			sort INTEGER NOT NULL DEFAULT 0,
			enabled BOOLEAN NOT NULL DEFAULT 1,
			owner_id INTEGER NOT NULL DEFAULT 0,
			shared BOOLEAN NOT NULL DEFAULT 1
		);
		`
	_, err = DB.Exec(sql_create_table)
	utils.CheckErr(err)
	// 搜索引擎表结构升级-多用户：归属用户；admin 的引擎可用 shared 控制是否对普通用户可见
	if !columnExists("nav_search_engine", "owner_id") {
		DB.Exec(`ALTER TABLE nav_search_engine ADD COLUMN owner_id INTEGER NOT NULL DEFAULT 0;`)
	}
	if !columnExists("nav_search_engine", "shared") {
		DB.Exec(`ALTER TABLE nav_search_engine ADD COLUMN shared BOOLEAN NOT NULL DEFAULT 1;`)
	}

	// 网站配置表
	sql_create_table = `
		CREATE TABLE IF NOT EXISTS nav_site_config (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			noImageMode BOOLEAN NOT NULL DEFAULT 0,
			compactMode BOOLEAN NOT NULL DEFAULT 0,
			cardsPerRow INTEGER NOT NULL DEFAULT 5,
			adminHiddenColumns TEXT NOT NULL DEFAULT ''
		);
		`
	_, err = DB.Exec(sql_create_table)
	utils.CheckErr(err)

	// 网站配置表结构升级-多用户：每条配置属于一个用户（0 = admin）
	if !columnExists("nav_site_config", "user_id") {
		DB.Exec(`ALTER TABLE nav_site_config ADD COLUMN user_id INTEGER NOT NULL DEFAULT 0;`)
	}

	// 网站配置表结构升级 - 添加compactMode列
	if !columnExists("nav_site_config", "compactMode") {
		DB.Exec(`ALTER TABLE nav_site_config ADD COLUMN compactMode BOOLEAN NOT NULL DEFAULT 0;`)
	}

	// 网站配置表结构升级 - 添加cardsPerRow列（首页每行展示的网站数量）
	if !columnExists("nav_site_config", "cardsPerRow") {
		DB.Exec(`ALTER TABLE nav_site_config ADD COLUMN cardsPerRow INTEGER NOT NULL DEFAULT 5;`)
	}

	// 网站配置表结构升级 - 添加 adminHiddenColumns 列（后台表格隐藏列配置，多设备端同步）
	if !columnExists("nav_site_config", "adminHiddenColumns") {
		DB.Exec(`ALTER TABLE nav_site_config ADD COLUMN adminHiddenColumns TEXT NOT NULL DEFAULT '';`)
	}

	// 便签表：单文档模式（id 固定为 1），多端通过后端同步
	_, err = DB.Exec(`
		CREATE TABLE IF NOT EXISTS nav_memo (
			id INTEGER PRIMARY KEY,
			user_id INTEGER NOT NULL DEFAULT 0,
			content TEXT NOT NULL DEFAULT '',
			mode TEXT NOT NULL DEFAULT 'simple',
			updated_at INTEGER NOT NULL DEFAULT 0
		);
		`)
	utils.CheckErr(err)
	// 便签表结构升级-多用户：每个用户一份便签（0 = admin）
	if !columnExists("nav_memo", "user_id") {
		DB.Exec(`ALTER TABLE nav_memo ADD COLUMN user_id INTEGER NOT NULL DEFAULT 0;`)
	}
	// 便签历史版本表：误覆盖时可找回，只保留最近 N 条（见 service.MemoVersionLimit）
	_, err = DB.Exec(`
		CREATE TABLE IF NOT EXISTS nav_memo_version (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL DEFAULT 0,
			content TEXT NOT NULL DEFAULT '',
			mode TEXT NOT NULL DEFAULT 'simple',
			created_at INTEGER NOT NULL DEFAULT 0
		);
		`)
	utils.CheckErr(err)
	if !columnExists("nav_memo_version", "user_id") {
		DB.Exec(`ALTER TABLE nav_memo_version ADD COLUMN user_id INTEGER NOT NULL DEFAULT 0;`)
	}

	// 用户首页个性化：共享卡片的排序与「默认分类显示」覆盖，按用户独立保存
	_, err = DB.Exec(`
		CREATE TABLE IF NOT EXISTS nav_user_tool (
			user_id INTEGER NOT NULL,
			tool_id INTEGER NOT NULL,
			sort INTEGER NOT NULL DEFAULT 0,
			show_in_default BOOLEAN NOT NULL DEFAULT 1,
			PRIMARY KEY (user_id, tool_id)
		);
		`)
	utils.CheckErr(err)

	// 如果不存在，就初始化默认搜索引擎
	sql_get_search_engine := `
		SELECT COUNT(*) FROM nav_search_engine;
		`
	var searchEngineCount int
	err = DB.QueryRow(sql_get_search_engine).Scan(&searchEngineCount)
	utils.CheckErr(err)
	if searchEngineCount == 0 {
		// 初始化默认搜索引擎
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

		sql_add_search_engine := `
			INSERT INTO nav_search_engine (name, baseUrl, queryParam, logo, sort, enabled)
			VALUES (?, ?, ?, ?, ?, ?);
			`
		stmt, err := DB.Prepare(sql_add_search_engine)
		utils.CheckErr(err)
		defer stmt.Close()

		for _, engine := range defaultEngines {
			_, err = stmt.Exec(engine.name, engine.baseUrl, engine.queryParam, engine.logo, engine.sort, true)
			utils.CheckErr(err)
		}
		logger.LogInfo("默认搜索引擎初始化成功")
	}

	// 如果不存在，就初始化用户
	sql_get_user := `
		SELECT * FROM nav_user;
		`
	rows, err := DB.Query(sql_get_user)
	if err != nil {
		// Query 失败时 rows 为 nil，老代码直接 rows.Next() 会 panic
		utils.CheckErr(err)
		return
	}
	if !rows.Next() {
		// 一次性插入改用 DB.Exec：老代码 Prepare 失败后 stmt 为 nil，再 Exec 会 panic
		if _, err = DB.Exec(`INSERT INTO nav_user (id, name, password) VALUES (?, ?, ?);`,
			utils.GenerateId(), "admin", "admin"); err != nil {
			utils.CheckErr(err)
		}
	}
	rows.Close()
	// 多用户升级：老库里的用户默认都是普通用户，再保证至少有一个管理员
	DB.Exec(`UPDATE nav_user SET role = 'user' WHERE role IS NULL OR TRIM(role) = '';`)
	var adminCount int
	if err = DB.QueryRow(`SELECT COUNT(*) FROM nav_user WHERE role = 'admin';`).Scan(&adminCount); err == nil && adminCount == 0 {
		DB.Exec(`UPDATE nav_user SET role = 'admin' WHERE id = (SELECT MIN(id) FROM nav_user);`)
	}
	DB.Exec(`UPDATE nav_user SET created_at = CAST(strftime('%s', 'now') AS INTEGER) WHERE created_at IS NULL OR created_at = 0;`)

	// 如果不存在设置，就初始化
	sql_get_setting := `
		SELECT * FROM nav_setting;
		`
	rows, err = DB.Query(sql_get_setting)
	if err != nil {
		utils.CheckErr(err)
		return
	}
	if !rows.Next() {
		if _, err = DB.Exec(`
			INSERT INTO nav_setting (favicon, title, govRecord, logo192, logo512, hideAdmin, hideGithub, hideMemo, hideCatelogNav, jumpTargetBlank, saveBingWallpaper)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
			`, "favicon.ico", "Nav", "", "logo192.png", "logo512.png", false, false, false, false, true, false); err != nil {
			utils.CheckErr(err)
		}
	}
	rows.Close()

	// 如果不存在网站配置，就初始化
	sql_get_site_config := `
		SELECT * FROM nav_site_config;
		`
	rows, err = DB.Query(sql_get_site_config)
	if err != nil {
		utils.CheckErr(err)
		return
	}
	if !rows.Next() {
		// 5 为每行展示网站数量的默认值，与 service.DefaultCardsPerRow 保持一致
		if _, err = DB.Exec(`
			INSERT INTO nav_site_config (noImageMode, compactMode, cardsPerRow)
			VALUES (?, ?, ?);
			`, false, false, 5); err != nil {
			utils.CheckErr(err)
		}
	}
	rows.Close()

	// 常用查询补索引（IF NOT EXISTS，老库升级与每次启动执行都安全）：
	// - sort/id：首页与后台的 ORDER BY sort, id（分类重排也是按这个顺序遍历）
	// - catelog：分类改名/隐藏/默认开关时按分类名批量更新工具
	// - nav_api_token.value：JWT 中间件每次请求都按 value 查（鉴权热点）
	// - nav_user.name：登录按用户名查
	indexes := []string{
		`CREATE INDEX IF NOT EXISTS idx_nav_table_sort ON nav_table(sort, id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_table_catelog ON nav_table(catelog);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_catelog_sort ON nav_catelog(sort, id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_api_token_value ON nav_api_token(value);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_user_name ON nav_user(name);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_memo_version_created ON nav_memo_version(created_at DESC, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_table_owner ON nav_table(owner_id, sort, id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_catelog_owner ON nav_catelog(owner_id, sort, id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_search_engine_owner ON nav_search_engine(owner_id, sort, id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_setting_user ON nav_setting(user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_site_config_user ON nav_site_config(user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_memo_user ON nav_memo(user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_memo_version_user ON nav_memo_version(user_id, created_at DESC, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_user_tool_user ON nav_user_tool(user_id, sort);`,
		`CREATE INDEX IF NOT EXISTS idx_nav_api_token_owner ON nav_api_token(owner_id);`,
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

	logger.LogInfo("数据库初始化成功💗")

	// 清理空分类记录 - 删除名称为空或只包含空白字符的分类
	cleanupEmptyCategories()
	// 清理已移除的「跳转方式卡片」：老版本内置的一条特殊工具记录（url='toggleJumpTarget'），
	// 该卡片功能已移除，删除记录避免首页残留一条无法跳转的卡片
	cleanupRemovedToggleCard()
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
