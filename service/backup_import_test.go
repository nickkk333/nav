package service

// 导入备份时便签的合并行为测试：
// 保留现有数据，备份内容追加进来，重复的跳过（不整表替换），且重复导入幂等。

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/types"
)

func TestImportBackupMergesProductivity(t *testing.T) {
	// InitDB 固定使用 ./data：切到独立临时目录里跑，避免污染仓库
	// （不用 t.TempDir()：Windows 上当前工作目录被进程占用，要先退出目录再删除）
	tmpDir := filepath.Join(os.TempDir(), fmt.Sprintf("nav-import-test-%d", os.Getpid()))
	if err := os.RemoveAll(tmpDir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	database.InitDB()
	InitUserDirs()
	adminUser, ok := GetUserByID(database.AdminID())
	if !ok {
		t.Fatal("管理员账号不存在")
	}
	admin := actorOf(adminUser)
	adminID := admin.UserID

	// 当前数据：便签有内容
	SaveMemo(adminID, "当前便签", "simple")

	backup := types.BackupData{
		Version:        backupVersion,
		ExportedBy:     admin.Name,
		ExportedByRole: types.RoleAdmin,
		Memo:           &types.Memo{Id: 1, Content: "导入的便签", Mode: "simple", UpdatedAt: 1000},
		MemoVersions: []types.MemoVersion{
			{Content: "历史版本A", Mode: "simple", CreatedAt: 1000},
			{Content: "历史版本A", Mode: "simple", CreatedAt: 1000}, // 重复条目，应跳过
			{Content: "历史版本B", Mode: "simple", CreatedAt: 2000},
		},
	}

	for round := 1; round <= 2; round++ { // 导入两轮，验证幂等（重复导入不翻倍）
		if _, err := ImportBackupData(admin, backup); err != nil {
			t.Fatalf("第 %d 轮导入失败: %v", round, err)
		}

		// 便签：保留当前内容，不被导入内容覆盖
		if got := GetMemo(adminID).Content; got != "当前便签" {
			t.Fatalf("第 %d 轮后当前便签应保留为「当前便签」，实际 %q", round, got)
		}

		// 历史版本：现有版本 + 导入的便签内容 + 版本A/B 各一条（重复的 A 跳过）
		countByContent := map[string]int{}
		for _, v := range GetMemoVersions(adminID) {
			countByContent[v.Content]++
		}
		if countByContent["导入的便签"] != 1 {
			t.Fatalf("第 %d 轮后「导入的便签」应归档为 1 条历史版本，实际 %d", round, countByContent["导入的便签"])
		}
		if countByContent["历史版本A"] != 1 {
			t.Fatalf("第 %d 轮后「历史版本A」应只有 1 条（重复跳过），实际 %d", round, countByContent["历史版本A"])
		}
		if countByContent["历史版本B"] != 1 {
			t.Fatalf("第 %d 轮后「历史版本B」应只有 1 条，实际 %d", round, countByContent["历史版本B"])
		}
	}

	// 收尾：关库、退出临时目录后清理（Windows 上 cwd 与未释放的句柄都会阻止删除）
	database.DB.SetMaxIdleConns(0)
	if err := database.DB.Close(); err != nil {
		t.Fatalf("关闭数据库失败: %v", err)
	}
	if err := os.Chdir(os.TempDir()); err != nil {
		t.Fatal(err)
	}
	var rmErr error
	for i := 0; i < 50; i++ {
		if rmErr = os.RemoveAll(tmpDir); rmErr == nil {
			break
		}
		runtime.GC()
		time.Sleep(100 * time.Millisecond)
	}
	if rmErr != nil {
		t.Fatalf("清理临时目录失败: %v", rmErr)
	}
}

// 导入工具时的分类合并：
// 普通用户导入自己的备份（备份里不含共享分类）时，工具挂在同名的共享分类下应复用共享分类，
// 不能再补建一份同名私有分类；修复前已经导入产生的同名分类也会在下次导入时并入共享分类。
func TestImportToolsMergesCatelogsByName(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminUser, ok := GetUserByID(database.AdminID())
	if !ok {
		t.Fatal("管理员账号不存在")
	}
	admin := actorOf(adminUser)
	shared := addSharedCatelog(t, admin, "置顶", -1)
	user, err := CreateUser("bob")
	if err != nil {
		t.Fatal(err)
	}
	bob := types.Actor{UserID: user.Id, Name: user.Name}

	catelogCount := func(name string) int {
		var count int
		if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_catelog WHERE name = ?;`, name).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}

	// bob 自己导出的备份：只含自己的数据（分类只导出自己的，工具挂在共享分类下时只有分类名）
	backup := types.BackupData{
		Version:        backupVersion,
		ExportedBy:     bob.Name,
		ExportedByRole: types.RoleUser,
		Tools: []types.Tool{{
			Name: "GitHub", Url: "https://github.com", Catelog: "置顶",
			OwnerId: user.Id, OwnerName: user.Name, Sort: 1, ShowInDefault: true,
		}},
	}
	if _, err := ImportBackupData(bob, backup); err != nil {
		t.Fatalf("导入失败: %v", err)
	}

	if count := catelogCount("置顶"); count != 1 {
		t.Fatalf("同名分类应合并为一条，实际 %d 条", count)
	}
	var toolId, catelogId, ownerId int
	if err := database.DB.QueryRow(`SELECT id, catelog_id, owner_id FROM nav_table WHERE name = 'GitHub';`).
		Scan(&toolId, &catelogId, &ownerId); err != nil {
		t.Fatal(err)
	}
	if catelogId != shared.Id || ownerId != user.Id {
		t.Fatalf("工具应归属 bob 并挂在共享分类上：catelog_id=%d owner_id=%d", catelogId, ownerId)
	}

	// 模拟修复前已经导入过的数据：一条同名私有分类，工具也挂在它上面
	res, err := database.DB.Exec(`INSERT INTO nav_catelog (name, sort, "hide", owner_id) VALUES ('置顶', 2, 0, ?);`, user.Id)
	if err != nil {
		t.Fatal(err)
	}
	dupId, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.DB.Exec(`UPDATE nav_table SET catelog_id = ? WHERE id = ?;`, dupId, toolId); err != nil {
		t.Fatal(err)
	}

	// 再次导入（相同数据跳过）后，同名分类仍然应并回共享分类
	if _, err := ImportBackupData(bob, backup); err != nil {
		t.Fatalf("再次导入失败: %v", err)
	}
	if count := catelogCount("置顶"); count != 1 {
		t.Fatalf("再次导入后同名分类应合并为一条，实际 %d 条", count)
	}
	if err := database.DB.QueryRow(`SELECT catelog_id FROM nav_table WHERE id = ?;`, toolId).Scan(&catelogId); err != nil {
		t.Fatal(err)
	}
	if catelogId != shared.Id {
		t.Fatalf("工具应改挂到共享分类 %d，实际 %d", shared.Id, catelogId)
	}
}

// 备份数据的用户名称标识：备份文件带导出者用户名与角色，每条数据带归属用户名
func hasToolNamed(tools []types.Tool, name string) bool {
	for _, tool := range tools {
		if tool.Name == name {
			return true
		}
	}
	return false
}

// 导出范围：管理员导出全部用户与共享的数据，普通用户只导出自己的（不含共享数据）
func TestExportBackupScope(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminUser, ok := GetUserByID(database.AdminID())
	if !ok {
		t.Fatal("管理员账号不存在")
	}
	admin := actorOf(adminUser)
	addSharedCatelog(t, admin, "置顶", -1)
	addSharedTool(t, admin, types.AddToolDto{Name: "SharedTool", Url: "https://shared.example.com", Catelog: "置顶"})

	bobUser, err := CreateUser("bob")
	if err != nil {
		t.Fatal(err)
	}
	bob := types.Actor{UserID: bobUser.Id, Name: bobUser.Name}
	if err := AddCatelog(bob, types.AddCatelogDto{Name: "我的分类", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddTool(bob, types.AddToolDto{Name: "BobTool", Url: "https://bob.example.com", Catelog: "我的分类"}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddSearchEngine(bob, types.SearchEngine{Name: "BobSearch", BaseUrl: "https://bob.search", QueryParam: "q"}); err != nil {
		t.Fatal(err)
	}

	// 管理员：全部用户 + 共享的数据，导出者标识为管理员
	adminBackup := ExportBackupData(admin)
	if adminBackup.ExportedBy != admin.Name || adminBackup.ExportedByRole != types.RoleAdmin {
		t.Fatalf("管理员备份的导出者标识不对：%q / %q", adminBackup.ExportedBy, adminBackup.ExportedByRole)
	}
	if !hasToolNamed(adminBackup.Tools, "SharedTool") || !hasToolNamed(adminBackup.Tools, "BobTool") {
		t.Fatalf("管理员应导出所有用户与共享的工具，实际 %+v", adminBackup.Tools)
	}

	// 普通用户：只有自己的工具 / 分类 / 搜索引擎，不含共享数据
	bobBackup := ExportBackupData(bob)
	if bobBackup.ExportedBy != bob.Name || bobBackup.ExportedByRole != types.RoleUser {
		t.Fatalf("普通用户备份的导出者标识不对：%q / %q", bobBackup.ExportedBy, bobBackup.ExportedByRole)
	}
	if hasToolNamed(bobBackup.Tools, "SharedTool") {
		t.Fatalf("普通用户的备份不应包含共享工具：%+v", bobBackup.Tools)
	}
	if !hasToolNamed(bobBackup.Tools, "BobTool") || bobBackup.Tools[0].OwnerName != bob.Name {
		t.Fatalf("普通用户的备份应包含自己的工具并带归属用户名：%+v", bobBackup.Tools)
	}
	if len(bobBackup.Catelogs) != 1 || bobBackup.Catelogs[0].Name != "我的分类" {
		t.Fatalf("普通用户只应导出自己的分类，实际 %+v", bobBackup.Catelogs)
	}
	if len(bobBackup.SearchEngines) != 1 || bobBackup.SearchEngines[0].Name != "BobSearch" {
		t.Fatalf("普通用户只应导出自己的搜索引擎，实际 %+v", bobBackup.SearchEngines)
	}
}

// 导入校验：管理员只能导入管理员导出的备份，普通用户只能导入自己导出的备份
func TestImportBackupOwnership(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminUser, ok := GetUserByID(database.AdminID())
	if !ok {
		t.Fatal("管理员账号不存在")
	}
	admin := actorOf(adminUser)
	bobUser, err := CreateUser("bob")
	if err != nil {
		t.Fatal(err)
	}
	aliceUser, err := CreateUser("alice")
	if err != nil {
		t.Fatal(err)
	}
	bob := types.Actor{UserID: bobUser.Id, Name: bobUser.Name}
	alice := types.Actor{UserID: aliceUser.Id, Name: aliceUser.Name}

	bobBackup := types.BackupData{
		Version:        backupVersion,
		ExportedBy:     bob.Name,
		ExportedByRole: types.RoleUser,
		Tools: []types.Tool{{
			Name: "BobTool", Url: "https://bob.example.com", OwnerId: bob.UserID, OwnerName: bob.Name,
		}},
	}
	// 管理员不能导入普通用户导出的数据
	if _, err := ImportBackupData(admin, bobBackup); !errors.Is(err, ErrBackupNotOwned) {
		t.Fatalf("管理员导入普通用户的备份应被拒绝，实际 err=%v", err)
	}
	// 其他用户不能导入别人导出的数据
	if _, err := ImportBackupData(alice, bobBackup); !errors.Is(err, ErrBackupNotOwned) {
		t.Fatalf("导入别人的备份应被拒绝，实际 err=%v", err)
	}
	// 普通用户不能导入管理员导出的数据
	adminBackup := types.BackupData{
		Version:        backupVersion,
		ExportedBy:     admin.Name,
		ExportedByRole: types.RoleAdmin,
		Tools: []types.Tool{{
			Name: "SharedTool", Url: "https://shared.example.com", OwnerId: types.OwnerShared,
		}},
	}
	if _, err := ImportBackupData(bob, adminBackup); !errors.Is(err, ErrBackupNotOwned) {
		t.Fatalf("普通用户导入管理员的备份应被拒绝，实际 err=%v", err)
	}
	// 没有用户标识的旧备份同样拒绝
	if _, err := ImportBackupData(admin, types.BackupData{Version: 6}); !errors.Is(err, ErrBackupNotOwned) {
		t.Fatalf("缺少用户标识的备份应被拒绝，实际 err=%v", err)
	}

	// 自己导出的备份可以导入
	result, err := ImportBackupData(bob, bobBackup)
	if err != nil {
		t.Fatalf("导入自己的备份失败: %v", err)
	}
	if result.Tools != 1 || result.Skipped != 0 {
		t.Fatalf("应新增 1 条工具，实际 %+v", result)
	}
	var ownerId int
	if err := database.DB.QueryRow(`SELECT owner_id FROM nav_table WHERE name = 'BobTool';`).Scan(&ownerId); err != nil {
		t.Fatal(err)
	}
	if ownerId != bob.UserID {
		t.Fatalf("导入的工具应归 bob，实际 owner_id=%d", ownerId)
	}
}

// 导入相同数据只新增不同的：已有的跳过（不覆盖），重复导入不产生重复记录
func TestImportSkipsExistingData(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	bobUser, err := CreateUser("bob")
	if err != nil {
		t.Fatal(err)
	}
	bob := types.Actor{UserID: bobUser.Id, Name: bobUser.Name}
	if _, err := AddTool(bob, types.AddToolDto{Name: "GitHub", Url: "https://github.com", Desc: "原描述"}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddSearchEngine(bob, types.SearchEngine{Name: "Bing", BaseUrl: "https://bing.com", QueryParam: "q"}); err != nil {
		t.Fatal(err)
	}
	if err := AddCatelog(bob, types.AddCatelogDto{Name: "已有分类", Sort: -1}); err != nil {
		t.Fatal(err)
	}

	backup := types.BackupData{
		Version:        backupVersion,
		ExportedBy:     bob.Name,
		ExportedByRole: types.RoleUser,
		Catelogs: []types.Catelog{
			{Name: "已有分类", OwnerId: bob.UserID, OwnerName: bob.Name},
			{Name: "新分类", OwnerId: bob.UserID, OwnerName: bob.Name},
		},
		Tools: []types.Tool{
			{Name: "GitHub", Url: "https://github.com", Desc: "备份描述", OwnerId: bob.UserID, OwnerName: bob.Name},
			{Name: "NewTool", Url: "https://new.example.com", OwnerId: bob.UserID, OwnerName: bob.Name},
		},
		SearchEngines: []types.SearchEngine{
			{Name: "Bing", BaseUrl: "https://bing.com", OwnerId: bob.UserID, OwnerName: bob.Name},
			{Name: "NewSearch", BaseUrl: "https://new.search", QueryParam: "q", OwnerId: bob.UserID, OwnerName: bob.Name},
		},
	}

	counts := func() (tools, catelogs, engines int) {
		if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_table WHERE owner_id = ?;`, bob.UserID).Scan(&tools); err != nil {
			t.Fatal(err)
		}
		if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_catelog WHERE owner_id = ?;`, bob.UserID).Scan(&catelogs); err != nil {
			t.Fatal(err)
		}
		if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_search_engine WHERE owner_id = ?;`, bob.UserID).Scan(&engines); err != nil {
			t.Fatal(err)
		}
		return tools, catelogs, engines
	}

	result, err := ImportBackupData(bob, backup)
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if result.Tools != 1 || result.Catelogs != 1 || result.SearchEngines != 1 {
		t.Fatalf("只应新增不同的数据，实际 %+v", result)
	}
	if result.Skipped != 3 {
		t.Fatalf("已有数据应跳过 3 条，实际 %d", result.Skipped)
	}
	// 已有的工具不会被备份里的内容覆盖
	var desc string
	if err := database.DB.QueryRow(`SELECT "desc" FROM nav_table WHERE name = 'GitHub' AND owner_id = ?;`, bob.UserID).Scan(&desc); err != nil {
		t.Fatal(err)
	}
	if desc != "原描述" {
		t.Fatalf("已有工具的描述不应被覆盖，实际 %q", desc)
	}

	// 再导入一次：全部跳过，数量不变
	result, err = ImportBackupData(bob, backup)
	if err != nil {
		t.Fatalf("再次导入失败: %v", err)
	}
	if result.Tools != 0 || result.Catelogs != 0 || result.SearchEngines != 0 {
		t.Fatalf("重复导入不应新增数据，实际 %+v", result)
	}
	tools, catelogs, engines := counts()
	if tools != 2 || catelogs != 2 || engines != 2 {
		t.Fatalf("重复导入不应产生重复记录，实际 tools=%d catelogs=%d engines=%d", tools, catelogs, engines)
	}
}

// 管理员导入自己的全量备份时按原归属还原：数据仍然归各自的用户（换实例后 id 不同时按用户名找回）
func TestAdminImportKeepsOwners(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminUser, ok := GetUserByID(database.AdminID())
	if !ok {
		t.Fatal("管理员账号不存在")
	}
	admin := actorOf(adminUser)
	bobUser, err := CreateUser("bob")
	if err != nil {
		t.Fatal(err)
	}
	aliceUser, err := CreateUser("alice")
	if err != nil {
		t.Fatal(err)
	}

	backup := types.BackupData{
		Version:        backupVersion,
		ExportedBy:     admin.Name,
		ExportedByRole: types.RoleAdmin,
		Catelogs: []types.Catelog{
			{Name: "BobCate", OwnerId: bobUser.Id, OwnerName: bobUser.Name},
		},
		Tools: []types.Tool{
			{Name: "BobTool", Url: "https://bob.example.com", Catelog: "BobCate", OwnerId: bobUser.Id, OwnerName: bobUser.Name},
			// 备份来自另一台实例：id 对不上时按用户名找到用户
			{Name: "AliceTool", Url: "https://alice.example.com", OwnerId: 9001, OwnerName: aliceUser.Name},
			{Name: "SharedTool", Url: "https://shared.example.com", OwnerId: types.OwnerShared},
		},
	}
	if _, err := ImportBackupData(admin, backup); err != nil {
		t.Fatalf("管理员导入失败: %v", err)
	}

	owners := map[string]int{}
	rows, err := database.DB.Query(`SELECT name, owner_id FROM nav_table WHERE name IN ('BobTool', 'AliceTool', 'SharedTool');`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var ownerId int
		if err := rows.Scan(&name, &ownerId); err != nil {
			t.Fatal(err)
		}
		owners[name] = ownerId
	}
	if owners["BobTool"] != bobUser.Id {
		t.Fatalf("BobTool 应归 bob(%d)，实际 %d", bobUser.Id, owners["BobTool"])
	}
	if owners["AliceTool"] != aliceUser.Id {
		t.Fatalf("AliceTool 应归 alice(%d)，实际 %d", aliceUser.Id, owners["AliceTool"])
	}
	if owners["SharedTool"] != types.OwnerShared {
		t.Fatalf("SharedTool 应保持共享，实际 %d", owners["SharedTool"])
	}
	var cateOwner int
	if err := database.DB.QueryRow(`SELECT owner_id FROM nav_catelog WHERE name = 'BobCate';`).Scan(&cateOwner); err != nil {
		t.Fatal(err)
	}
	if cateOwner != bobUser.Id {
		t.Fatalf("BobCate 应归 bob(%d)，实际 %d", bobUser.Id, cateOwner)
	}
}
