package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// setupMultiUserDB 在独立的临时目录里初始化数据库与用户数据目录，返回清理函数
func setupMultiUserDB(t *testing.T) func() {
	t.Helper()
	tmpDir := filepath.Join(os.TempDir(), fmt.Sprintf("nav-multiuser-test-%d", os.Getpid()))
	_ = os.RemoveAll(tmpDir)
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	database.InitDB()
	InitUserDirs()
	return func() {
		database.DB.SetMaxIdleConns(0)
		if err := database.DB.Close(); err != nil {
			t.Fatalf("关闭数据库失败: %v", err)
		}
		_ = os.Chdir(os.TempDir())
		var rmErr error
		for i := 0; i < 50; i++ {
			if rmErr = os.RemoveAll(tmpDir); rmErr == nil {
				break
			}
			runtime.GC()
		}
		if rmErr != nil {
			t.Fatalf("清理临时目录失败: %v", rmErr)
		}
	}
}

func toolIds(tools []types.Tool) []int {
	ids := make([]int, 0, len(tools))
	for _, tool := range tools {
		ids = append(ids, tool.Id)
	}
	return ids
}

// 多用户隔离：admin 的内容所有人可见，普通用户只能管理自己的数据，首页的个人配置互不影响
func TestMultiUserIsolation(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminID := database.AdminID()
	if adminID <= 0 {
		t.Fatal("初始化后应该有管理员账号")
	}
	admin := types.Actor{UserID: adminID, IsAdmin: true}

	// 管理员维护共享内容：一个分类、两张工具（其中一张隐藏）
	if err := AddCatelog(admin, types.AddCatelogDto{Name: "共享分类", Sort: -1}); err != nil {
		t.Fatalf("添加共享分类失败: %v", err)
	}
	shared, err := AddTool(admin, types.AddToolDto{Name: "GitHub", Url: "https://github.com", Catelog: "共享分类", Sort: -1})
	if err != nil {
		t.Fatalf("添加共享工具失败: %v", err)
	}
	if _, err := AddTool(admin, types.AddToolDto{Name: "Hidden", Url: "https://example.org", Catelog: "共享分类", Sort: -1, Hide: true}); err != nil {
		t.Fatalf("添加隐藏工具失败: %v", err)
	}

	// 管理员创建新用户：唯一识别码由服务端生成，并作为初始密码
	user, err := CreateUser("alice")
	if err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	if user.Role != types.RoleUser || len(user.UniqueCode) != utils.UniqueCodeLength {
		t.Fatalf("新用户应该是普通用户并带唯一识别码: %+v", user)
	}
	if got := GetUser("alice"); !utils.CheckPassword(user.UniqueCode, got.Password) {
		t.Fatal("唯一识别码应该可以作为初始密码")
	}
	if _, err := CreateUser("alice"); err == nil {
		t.Fatal("重复的用户名不应该创建成功")
	}
	alice := types.Actor{UserID: user.Id}

	// 新用户首次登录：只看得到管理员未隐藏的共享内容
	tools, catelogs := HomeView(alice)
	if len(tools) != 1 || tools[0].Name != "GitHub" || tools[0].Hide {
		t.Fatalf("新用户应该只看到未隐藏的共享工具，实际 %+v", tools)
	}
	if len(catelogs) != 1 || catelogs[0].Name != "共享分类" {
		t.Fatalf("新用户应该只看到共享分类，实际 %+v", catelogs)
	}

	// 普通用户新增的是只有自己可见的分类和工具（分类名称可以和共享分类不同，也可以重名）
	if err := AddCatelog(alice, types.AddCatelogDto{Name: "我的分类", Sort: -1}); err != nil {
		t.Fatalf("添加私有分类失败: %v", err)
	}
	mine, err := AddTool(alice, types.AddToolDto{Name: "私有小站", Url: "https://mine.local", Catelog: "我的分类", Sort: -1, Hide: true})
	if err != nil {
		t.Fatalf("添加私有工具失败: %v", err)
	}
	private, ok := GetTool(int(mine))
	if !ok || private.OwnerId != user.Id || private.Hide {
		t.Fatalf("普通用户的工具应归属自己，且「隐藏」不被采纳: %+v", private)
	}

	// 管理员能看到所有用户的数据；普通用户看不到别人的私有数据，也看不到隐藏的共享内容
	if got := len(GetAdminTools(admin)); got != 3 {
		t.Fatalf("管理员应看到全部 3 个工具，实际 %d", got)
	}
	if got := len(GetAdminTools(alice)); got != 2 {
		t.Fatalf("普通用户应看到 2 个工具（共享 + 自己的），实际 %d", got)
	}
	if got := len(GetAdminCatelogs(alice)); got != 2 {
		t.Fatalf("普通用户应看到 2 个分类，实际 %d", got)
	}

	// 普通用户不能删除、修改 admin 共享的卡片，只能删除自己添加的
	if err := DeleteTool(alice, int(shared)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("普通用户删除共享工具应被拒绝，实际 %v", err)
	}
	if err := UpdateTool(alice, types.UpdateToolDto{Id: int(shared), Name: "改名", Url: "https://x"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("普通用户修改共享工具应被拒绝，实际 %v", err)
	}
	if err := DeleteCatelog(alice, catelogs[0].Id); !errors.Is(err, ErrForbidden) {
		t.Fatalf("普通用户删除共享分类应被拒绝，实际 %v", err)
	}
	if err := DeleteTool(alice, int(mine)); err != nil {
		t.Fatalf("删除自己的工具应该成功: %v", err)
	}
	if _, ok := GetTool(int(mine)); ok {
		t.Fatal("自己的工具删除后应该被永久删除")
	}

	// 「是否在默认页显示」：普通用户对共享卡片的设置只对自己生效
	if err := SetToolShowInDefault(alice, int(shared), false); err != nil {
		t.Fatalf("设置默认页显示失败: %v", err)
	}
	if tools, _ = HomeView(alice); len(tools) != 1 || tools[0].ShowInDefault {
		t.Fatalf("普通用户自己的首页应按个人配置不再默认显示该卡片: %+v", tools)
	}
	if sharedTool, _ := GetTool(int(shared)); !sharedTool.ShowInDefault {
		t.Fatalf("普通用户的设置不应改动共享工具本身的默认值: %+v", sharedTool)
	}
	if err := SetToolShowInDefault(admin, int(shared), false); err != nil {
		t.Fatalf("管理员设置默认页显示失败: %v", err)
	}
	if sharedTool, _ := GetTool(int(shared)); sharedTool.ShowInDefault {
		t.Fatal("管理员的设置应改动工具自身的默认值")
	}

	// 便签按用户隔离：连管理员也看不到别人的
	SaveMemo(user.Id, "alice 的便签", "simple")
	if got := GetMemo(adminID).Content; got != "" {
		t.Fatalf("管理员的便签不应看到普通用户的内容: %q", got)
	}
	if got := GetMemo(user.Id).Content; got != "alice 的便签" {
		t.Fatalf("普通用户应读到自己的便签: %q", got)
	}

	// 站点设置按用户隔离
	if err := UpdateSetting(alice, types.Setting{Title: "Alice 的导航", JumpTargetBlank: true}); err != nil {
		t.Fatalf("保存用户设置失败: %v", err)
	}
	if GetSetting(adminID).Title == "Alice 的导航" || GetSetting(user.Id).Title != "Alice 的导航" {
		t.Fatal("站点设置应按用户隔离")
	}

	// API Token：管理员为用户生成，用该用户的唯一识别码派生签名密钥
	token, err := CreateApiToken(admin, "扩展", user.Id)
	if err != nil {
		t.Fatalf("生成 Token 失败: %v", err)
	}
	aliceRow, _ := GetUserByID(user.Id)
	adminRow, _ := GetUserByID(adminID)
	if !utils.VerifyAPIToken(token.Value, aliceRow.UniqueCode, false) {
		t.Fatal("Token 应能用所属用户的唯一识别码校验通过")
	}
	if utils.VerifyAPIToken(token.Value, adminRow.UniqueCode, false) {
		t.Fatal("Token 不应与其他用户的唯一识别码匹配")
	}
	if _, err := CreateApiToken(alice, "冒用", adminID); err == nil {
		t.Fatal("普通用户不能为其他用户生成 Token")
	}
	if got := ListTokens(alice); len(got) != 1 || got[0].Value != token.Value {
		t.Fatalf("普通用户应只看到属于自己的 Token，实际 %+v", got)
	}
	if got := ListTokens(admin); len(got) != 1 || got[0].OwnerName != "alice" {
		t.Fatalf("管理员应看到全部 Token 及其归属，实际 %+v", got)
	}

	// 删除用户：私有数据、设置、便签一并删除
	if err := DeleteUser(adminID); err == nil {
		t.Fatal("不能删除管理员")
	}
	if err := DeleteUser(user.Id); err != nil {
		t.Fatalf("删除用户失败: %v", err)
	}
	if _, ok := GetUserByID(user.Id); ok {
		t.Fatal("删除后用户不应存在")
	}
	if _, ok := getCatelogWhere(`name = ?`, "我的分类"); ok {
		t.Fatal("删除用户后其私有分类应一并删除")
	}
	if _, err := os.Stat(UserRoot(user.Id)); !os.IsNotExist(err) {
		t.Fatal("删除用户后其数据目录应一并删除")
	}
}

// 首页个人排序：拖动后只影响自己，其他用户看到的仍是默认顺序
func TestUserToolsSortIsPersonal(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminID := database.AdminID()
	admin := types.Actor{UserID: adminID, IsAdmin: true}
	user, err := CreateUser("bob")
	if err != nil {
		t.Fatal(err)
	}
	bob := types.Actor{UserID: user.Id}
	if err := AddCatelog(admin, types.AddCatelogDto{Name: "常用", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	var ids []int
	for _, name := range []string{"A", "B", "C"} {
		id, err := AddTool(admin, types.AddToolDto{Name: name, Url: "https://" + name + ".com", Catelog: "常用", Sort: -1})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, int(id))
	}
	// bob 把 C 拖到最前
	if err := UpdateUserToolsSort(bob, []types.UpdateUserToolsSortDto{{Id: ids[2], Sort: 1}, {Id: ids[0], Sort: 2}, {Id: ids[1], Sort: 3}}); err != nil {
		t.Fatalf("保存个人排序失败: %v", err)
	}
	bobTools, _ := HomeView(bob)
	if got := toolIds(bobTools); got[0] != ids[2] || got[1] != ids[0] || got[2] != ids[1] {
		t.Fatalf("bob 的首页应按个人顺序展示，实际 %v", got)
	}
	adminTools, _ := HomeView(admin)
	if got := toolIds(adminTools); got[0] != ids[0] || got[1] != ids[1] || got[2] != ids[2] {
		t.Fatalf("bob 的排序不应影响管理员看到的顺序，实际 %v", got)
	}
	// 不是自己可见的卡片不会写入个人配置（这里用管理员之外的不可见 id 验证不报错）
	if err := UpdateUserToolsSort(bob, []types.UpdateUserToolsSortDto{{Id: 999999, Sort: 1}}); err != nil {
		t.Fatalf("忽略不可见卡片时不应报错: %v", err)
	}
}

// 分类按 id 关联：不同用户可以有同名分类，重命名共享分类不影响别人的私有分类
func TestCatelogScopedByNameAndId(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminID := database.AdminID()
	admin := types.Actor{UserID: adminID, IsAdmin: true}
	user, err := CreateUser("carol")
	if err != nil {
		t.Fatal(err)
	}
	carol := types.Actor{UserID: user.Id}

	if err := AddCatelog(admin, types.AddCatelogDto{Name: "工具", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	if err := AddCatelog(carol, types.AddCatelogDto{Name: "工具", Sort: -1}); err == nil {
		t.Fatal("普通用户不应创建与共享分类同名的分类（扩展按名称选择分类时会有歧义）")
	}
	if err := AddCatelog(carol, types.AddCatelogDto{Name: "Carol 的", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	// 扩展提交的是分类名称：解析到当前用户自己的分类
	tool, err := AddTool(carol, types.AddToolDto{Name: "T", Url: "https://t.com", Catelog: "Carol 的", Sort: -1})
	if err != nil {
		t.Fatal(err)
	}
	row, _ := GetTool(int(tool))
	carolCate, _ := getCatelogWhere(`name = ?`, "Carol 的")
	if row.CatelogId != carolCate.Id {
		t.Fatalf("工具应按分类 id 关联: %+v", row)
	}
	if _, err := AddTool(carol, types.AddToolDto{Name: "X", Url: "https://x.com", Catelog: "不存在的分类", Sort: -1}); err == nil {
		t.Fatal("分类不存在时应报错")
	}

	// 管理员重命名共享分类：只影响共享工具，其他用户放在该分类里的工具也跟着改名
	sharedCate, _ := getCatelogWhere(`name = ? AND owner_id = 0`, "工具")
	if err := UpdateCatelog(admin, types.UpdateCatelogDto{Id: sharedCate.Id, Name: "工具箱", Sort: sharedCate.Sort}); err != nil {
		t.Fatalf("重命名共享分类失败: %v", err)
	}
	if _, ok := getCatelogWhere(`name = ?`, "Carol 的"); !ok {
		t.Fatal("重命名共享分类不应影响其他用户的分类")
	}
	if _, ok := getCatelogWhere(`name = ? AND owner_id = 0`, "工具箱"); !ok {
		t.Fatal("共享分类应已重命名")
	}
}
