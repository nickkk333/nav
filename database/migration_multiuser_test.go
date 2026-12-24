package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// 升级到多用户之前的老库：启动后数据应完整保留并归到管理员名下，重复启动不会丢数据
func TestMigrateLegacyDatabaseToMultiUser(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NAV_DATA_DIR", dir)
	t.Setenv("NAV_FILES_DIR", "")
	dbPath := filepath.Join(dir, "nav.db") + "?_journal=WAL&_busy_timeout=5000&_synchronous=NORMAL&_txlock=immediate"

	// 按升级前的表结构建一个老库，并写入一些数据
	old, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	legacy := []string{
		`CREATE TABLE nav_user (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, password TEXT);`,
		`CREATE TABLE nav_setting (id INTEGER PRIMARY KEY AUTOINCREMENT, favicon TEXT, title TEXT, govRecord TEXT,
			logo192 TEXT, logo512 TEXT, hideAdmin BOOLEAN, hideGithub BOOLEAN, hideMemo BOOLEAN, hideCatelogNav BOOLEAN,
			jumpTargetBlank BOOLEAN, backgroundImage TEXT, defaultLogo TEXT, defaultSearchEngine INTEGER,
			colorTheme TEXT DEFAULT 'auto', cardShowDuration INTEGER DEFAULT 5, memoFileDir TEXT, saveBingWallpaper BOOLEAN DEFAULT 0);`,
		`CREATE TABLE nav_table (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, url TEXT, internal_url TEXT, logo TEXT,
			logo_name TEXT, catelog TEXT, "desc" TEXT, "default" BOOLEAN NOT NULL DEFAULT 0, sort INTEGER, "hide" BOOLEAN);`,
		`CREATE TABLE nav_catelog (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, sort INTEGER NOT NULL DEFAULT 0, "hide" BOOLEAN, "default" BOOLEAN);`,
		`CREATE TABLE nav_api_token (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, value TEXT, disabled INTEGER);`,
		`CREATE TABLE nav_search_engine (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, baseUrl TEXT NOT NULL,
			queryParam TEXT NOT NULL, logo TEXT, sort INTEGER NOT NULL DEFAULT 0, enabled BOOLEAN NOT NULL DEFAULT 1);`,
		`CREATE TABLE nav_site_config (id INTEGER PRIMARY KEY AUTOINCREMENT, noImageMode BOOLEAN NOT NULL DEFAULT 0,
			compactMode BOOLEAN NOT NULL DEFAULT 0, cardsPerRow INTEGER NOT NULL DEFAULT 5, adminHiddenColumns TEXT NOT NULL DEFAULT '');`,
		`CREATE TABLE nav_memo (id INTEGER PRIMARY KEY, content TEXT NOT NULL DEFAULT '', mode TEXT NOT NULL DEFAULT 'simple', updated_at INTEGER NOT NULL DEFAULT 0);`,
		`CREATE TABLE nav_memo_version (id INTEGER PRIMARY KEY AUTOINCREMENT, content TEXT NOT NULL DEFAULT '', mode TEXT NOT NULL DEFAULT 'simple', created_at INTEGER NOT NULL DEFAULT 0);`,
		`INSERT INTO nav_user (id, name, password) VALUES (1, 'admin', 'admin');`,
		`INSERT INTO nav_setting (title, logo192) VALUES ('我的导航', 'logo192.png');`,
		`INSERT INTO nav_catelog (id, name, sort) VALUES (3, '开发', 1);`,
		`INSERT INTO nav_table (name, url, catelog, sort) VALUES ('GitHub', 'https://github.com', '开发', 1);`,
		`INSERT INTO nav_table (name, url, catelog, sort) VALUES ('未分类工具', 'https://example.com', '', 2);`,
		`INSERT INTO nav_api_token (name, value, disabled) VALUES ('旧Token', 'legacy-token-value', 0);`,
		`INSERT INTO nav_memo (id, content, mode) VALUES (1, '旧便签', 'rich');`,
		`INSERT INTO nav_memo_version (content, mode, created_at) VALUES ('历史版本', 'rich', 1);`,
	}
	for _, stmt := range legacy {
		if _, err := old.Exec(stmt); err != nil {
			t.Fatalf("准备老库失败: %v", err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	InitDB()
	t.Cleanup(func() {
		if DB != nil {
			_ = DB.Close()
		}
	})
	adminID := AdminID()
	if adminID != 1 {
		t.Fatalf("升级前的账号应成为管理员，AdminID = %d", adminID)
	}

	var role, uniqueCode string
	if err := DB.QueryRow(`SELECT role, unique_code FROM nav_user WHERE id = 1;`).Scan(&role, &uniqueCode); err != nil {
		t.Fatal(err)
	}
	if role != "admin" || len(uniqueCode) == 0 {
		t.Fatalf("管理员角色 / 唯一识别码未正确补齐: role=%q code=%q", role, uniqueCode)
	}

	var owner, catelogId, show int
	if err := DB.QueryRow(`SELECT owner_id, catelog_id, show_in_default FROM nav_table WHERE name = 'GitHub';`).Scan(&owner, &catelogId, &show); err != nil {
		t.Fatal(err)
	}
	if owner != 0 || catelogId != 3 || show != 1 {
		t.Fatalf("老工具应归为共享数据并回填分类 id: owner=%d catelogId=%d show=%d", owner, catelogId, show)
	}
	if err := DB.QueryRow(`SELECT owner_id, catelog_id FROM nav_table WHERE name = '未分类工具';`).Scan(&owner, &catelogId); err != nil {
		t.Fatal(err)
	}
	if owner != 0 || catelogId != 0 {
		t.Fatalf("没有分类的老工具应保持未分类: owner=%d catelogId=%d", owner, catelogId)
	}

	var tokenOwner, settingUser, configUser int
	if err := DB.QueryRow(`SELECT owner_id FROM nav_api_token WHERE name = '旧Token';`).Scan(&tokenOwner); err != nil {
		t.Fatal(err)
	}
	if err := DB.QueryRow(`SELECT user_id, title FROM nav_setting;`).Scan(&settingUser, new(string)); err != nil {
		t.Fatal(err)
	}
	if err := DB.QueryRow(`SELECT user_id FROM nav_site_config;`).Scan(&configUser); err != nil {
		t.Fatal(err)
	}
	if tokenOwner != adminID || settingUser != adminID || configUser != adminID {
		t.Fatalf("旧 Token / 设置 / 网站配置应归到管理员名下: %d %d %d", tokenOwner, settingUser, configUser)
	}
	// 老库补列后默认使用必应壁纸
	var useBing int
	if err := DB.QueryRow(`SELECT useBingWallpaper FROM nav_setting WHERE user_id = ?;`, adminID).Scan(&useBing); err != nil {
		t.Fatal(err)
	}
	if useBing != 1 {
		t.Fatalf("老库升级后应默认使用必应壁纸: useBingWallpaper=%d", useBing)
	}

	var memoUser int
	var memoContent string
	if err := DB.QueryRow(`SELECT user_id, content FROM nav_memo WHERE id = 1;`).Scan(&memoUser, &memoContent); err != nil {
		t.Fatal(err)
	}
	if memoUser != adminID || memoContent != "旧便签" {
		t.Fatalf("旧便签应归到管理员名下且内容不变: user=%d content=%q", memoUser, memoContent)
	}
	if err := DB.QueryRow(`SELECT user_id FROM nav_memo_version;`).Scan(&memoUser); err != nil {
		t.Fatal(err)
	}
	if memoUser != adminID {
		t.Fatalf("旧便签历史版本应归到管理员名下: %d", memoUser)
	}

	// 模拟多用户运行一段时间后的数据：再次启动（重复迁移）不能丢失归属
	if _, err := DB.Exec(`INSERT INTO nav_user (name, password, role, unique_code) VALUES ('bob', 'x', 'user', 'BOBCODE');`); err != nil {
		t.Fatal(err)
	}
	if _, err := DB.Exec(`INSERT INTO nav_catelog (name, sort, owner_id) VALUES ('bob 的分类', 1, 2);`); err != nil {
		t.Fatal(err)
	}
	if err := DB.Close(); err != nil {
		t.Fatal(err)
	}
	InitDB()

	var bobOwner int
	if err := DB.QueryRow(`SELECT owner_id FROM nav_catelog WHERE name = 'bob 的分类';`).Scan(&bobOwner); err != nil {
		t.Fatal(err)
	}
	if bobOwner != 2 {
		t.Fatalf("重复启动后分类的归属丢失了: owner=%d", bobOwner)
	}
	if err := DB.QueryRow(`SELECT owner_id, catelog_id FROM nav_table WHERE name = 'GitHub';`).Scan(&owner, &catelogId); err != nil {
		t.Fatal(err)
	}
	if owner != 0 || catelogId != 3 {
		t.Fatalf("重复启动后工具的归属 / 分类关联丢失了: owner=%d catelogId=%d", owner, catelogId)
	}
	if err := DB.Close(); err != nil {
		t.Fatal(err)
	}
}
