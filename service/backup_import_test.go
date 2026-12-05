package service

// 导入备份时便签的合并行为测试：
// 保留现有数据，备份内容追加进来，重复的跳过（不整表替换），且重复导入幂等。

import (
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
	adminID := database.AdminID()
	admin := types.Actor{UserID: adminID, IsAdmin: true}

	// 当前数据：便签有内容
	SaveMemo(adminID, "当前便签", "simple")

	backup := types.BackupData{
		Version: 5,
		Memo:    &types.Memo{Id: 1, Content: "导入的便签", Mode: "simple", UpdatedAt: 1000},
		MemoVersions: []types.MemoVersion{
			{Content: "历史版本A", Mode: "simple", CreatedAt: 1000},
			{Content: "历史版本A", Mode: "simple", CreatedAt: 1000}, // 重复条目，应跳过
			{Content: "历史版本B", Mode: "simple", CreatedAt: 2000},
		},
	}

	for round := 1; round <= 2; round++ { // 导入两轮，验证幂等（重复导入不翻倍）
		if err := ImportBackupData(admin, backup); err != nil {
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
// 普通用户导入管理员备份（分类/工具都是共享归属）时应复用已有的同名共享分类，
// 不能再补建一份同名私有分类；修复前已经导入产生的同名分类也会在下次导入时并入共享分类。
func TestImportToolsMergesCatelogsByName(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminID := database.AdminID()
	admin := types.Actor{UserID: adminID, IsAdmin: true}
	if err := AddCatelog(admin, types.AddCatelogDto{Name: "置顶", Sort: -1}); err != nil {
		t.Fatalf("添加共享分类失败: %v", err)
	}
	shared, ok := getCatelogWhere(`name = ? AND owner_id = 0`, "置顶")
	if !ok {
		t.Fatal("共享分类应已创建")
	}
	user, err := CreateUser("bob")
	if err != nil {
		t.Fatal(err)
	}
	bob := types.Actor{UserID: user.Id}

	catelogCount := func(name string) int {
		var count int
		if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_catelog WHERE name = ?;`, name).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}

	// 管理员导出的备份：分类与工具都带共享归属
	backup := types.BackupData{
		Version:  backupVersion,
		Catelogs: []types.Catelog{{Name: "置顶", Sort: 1, OwnerId: types.OwnerShared}},
		Tools: []types.Tool{{
			Name: "GitHub", Url: "https://github.com", Catelog: "置顶", CatelogId: shared.Id,
			OwnerId: types.OwnerShared, Sort: 1, ShowInDefault: true,
		}},
	}
	if err := ImportBackupData(bob, backup); err != nil {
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

	// 再次导入（同 id 覆盖）后，同名分类应并回共享分类
	backup.Tools[0].Id = toolId
	if err := ImportBackupData(bob, backup); err != nil {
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
