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

// findToolById 在工具列表里按 id 找工具
func findToolById(tools []types.Tool, id int) (types.Tool, bool) {
	for _, tool := range tools {
		if tool.Id == id {
			return tool, true
		}
	}
	return types.Tool{}, false
}

// addSharedCatelog 管理员新建分类（默认归自己）并设为共享，返回共享后的分类记录
func addSharedCatelog(t *testing.T, admin types.Actor, name string, sortValue int) types.Catelog {
	t.Helper()
	if err := AddCatelog(admin, types.AddCatelogDto{Name: name, Sort: sortValue}); err != nil {
		t.Fatalf("添加分类 %s 失败: %v", name, err)
	}
	mine, ok := getCatelogWhere(`name = ? AND owner_id = ?`, name, admin.UserID)
	if !ok {
		t.Fatalf("管理员新建的分类 %s 应归属管理员自己", name)
	}
	if err := SetCatelogShared(admin, mine.Id, true); err != nil {
		t.Fatalf("共享分类 %s 失败: %v", name, err)
	}
	shared, ok := getCatelogWhere(`name = ? AND owner_id = 0`, name)
	if !ok {
		t.Fatalf("共享后分类 %s 的归属应为共享", name)
	}
	return shared
}

// addSharedTool 管理员新建工具（默认归自己）并设为共享，返回工具 id
func addSharedTool(t *testing.T, admin types.Actor, data types.AddToolDto) int {
	t.Helper()
	id, err := AddTool(admin, data)
	if err != nil {
		t.Fatalf("添加工具 %s 失败: %v", data.Name, err)
	}
	tool, ok := GetTool(int(id))
	if !ok || tool.OwnerId != admin.UserID {
		t.Fatalf("管理员新建的工具 %s 应归属管理员自己: %+v", data.Name, tool)
	}
	if err := SetToolShared(admin, int(id), true); err != nil {
		t.Fatalf("共享工具 %s 失败: %v", data.Name, err)
	}
	return int(id)
}

// addSharedSearchEngine 管理员新增搜索引擎（默认归自己）并设为共享，返回引擎 id
func addSharedSearchEngine(t *testing.T, admin types.Actor, engine types.SearchEngine) int {
	t.Helper()
	id, err := AddSearchEngine(admin, engine)
	if err != nil {
		t.Fatalf("添加搜索引擎 %s 失败: %v", engine.Name, err)
	}
	saved, ok := GetSearchEngineById(int(id))
	if !ok || saved.OwnerId != admin.UserID {
		t.Fatalf("管理员新增的搜索引擎 %s 应归属管理员自己: %+v", engine.Name, saved)
	}
	if err := SetSearchEngineShared(admin, int(id), true); err != nil {
		t.Fatalf("共享搜索引擎 %s 失败: %v", engine.Name, err)
	}
	return int(id)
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

	// 管理员新建的内容默认归自己（私有）：一个分类、两张工具（其中一张隐藏）
	if err := AddCatelog(admin, types.AddCatelogDto{Name: "共享分类", Sort: -1}); err != nil {
		t.Fatalf("添加分类失败: %v", err)
	}
	privateCate, ok := getCatelogWhere(`name = ? AND owner_id = ?`, "共享分类", adminID)
	if !ok {
		t.Fatal("管理员新建的分类应归属管理员自己")
	}
	privateTool, err := AddTool(admin, types.AddToolDto{Name: "GitHub", Url: "https://github.com", Catelog: "共享分类", Sort: -1})
	if err != nil {
		t.Fatalf("添加工具失败: %v", err)
	}
	hiddenTool, err := AddTool(admin, types.AddToolDto{Name: "Hidden", Url: "https://example.org", Catelog: "共享分类", Sort: -1, Hide: true})
	if err != nil {
		t.Fatalf("添加隐藏工具失败: %v", err)
	}
	if tool, _ := GetTool(int(privateTool)); tool.OwnerId != adminID || tool.CatelogId != privateCate.Id {
		t.Fatalf("管理员新建的工具应归属自己并挂在自己的分类上: %+v", tool)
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

	// 还没共享：普通用户看不到管理员的私有内容（首页、管理页、搜索都不出现）
	if tools, catelogs := HomeView(alice); len(tools) != 0 || len(catelogs) != 0 {
		t.Fatalf("管理员未共享的内容普通用户不应看到，实际工具 %+v 分类 %+v", tools, catelogs)
	}
	if got := GetAdminTools(alice); len(got) != 0 {
		t.Fatalf("管理页也不应看到管理员的私有内容，实际 %+v", got)
	}

	// 管理员把这三条内容共享出去：归属变为「共享」，普通用户立刻可见
	if err := SetCatelogShared(admin, privateCate.Id, true); err != nil {
		t.Fatalf("共享分类失败: %v", err)
	}
	if err := SetToolShared(admin, int(privateTool), true); err != nil {
		t.Fatalf("共享工具失败: %v", err)
	}
	if err := SetToolShared(admin, int(hiddenTool), true); err != nil {
		t.Fatalf("共享隐藏工具失败: %v", err)
	}
	shared := privateTool
	if tool, _ := GetTool(int(shared)); tool.OwnerId != types.OwnerShared {
		t.Fatalf("共享后工具归属应为共享: %+v", tool)
	}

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
	if err := UpdateUserCatelogsSort(alice, []types.UpdateCatelogsSortDto{{Id: catelogs[0].Id, Sort: 1}}); err != nil {
		t.Fatalf("保存分类个人排序失败: %v", err)
	}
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
	// 管理页的「默认页显示」开关要显示当前用户实际生效的值，否则会和首页默认栏不一致
	if viewTool, ok := findToolById(GetAdminToolsView(alice), int(shared)); !ok || viewTool.ShowInDefault {
		t.Fatalf("普通用户的管理页应显示个人配置（不在默认页显示）: %+v", viewTool)
	}
	if viewTool, ok := findToolById(GetAdminToolsView(admin), int(shared)); !ok || !viewTool.ShowInDefault {
		t.Fatalf("管理员的管理页不应受普通用户的个人配置影响: %+v", viewTool)
	}
	if err := SetToolShowInDefault(admin, int(shared), false); err != nil {
		t.Fatalf("管理员设置默认页显示失败: %v", err)
	}
	if sharedTool, _ := GetTool(int(shared)); sharedTool.ShowInDefault {
		t.Fatal("管理员的设置应改动工具自身的默认值")
	}

	// 管理员残留的个人配置（历史数据）会在设置「默认页显示」时被清掉：管理页与首页始终一致
	if _, err := database.DB.Exec(`INSERT INTO nav_user_tool (user_id, tool_id, sort, show_in_default) VALUES (?, ?, NULL, 1)
		ON CONFLICT(user_id, tool_id) DO UPDATE SET show_in_default = 1;`, adminID, int(shared)); err != nil {
		t.Fatalf("写入管理员个人配置失败: %v", err)
	}
	if viewTool, _ := findToolById(GetAdminToolsView(admin), int(shared)); !viewTool.ShowInDefault {
		t.Fatal("管理员管理页应优先显示个人配置")
	}
	if err := SetToolShowInDefault(admin, int(shared), false); err != nil {
		t.Fatalf("管理员再次设置默认页显示失败: %v", err)
	}
	if adminTools, _ := HomeView(admin); len(adminTools) == 0 || adminTools[0].ShowInDefault {
		t.Fatalf("管理员设置后首页应跟随工具自身的默认值: %+v", adminTools)
	}
	if viewTool, _ := findToolById(GetAdminToolsView(admin), int(shared)); viewTool.ShowInDefault {
		t.Fatal("清理后管理员管理页应与首页一致（不在默认页显示）")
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
	var personalCount int
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_user_catelog WHERE user_id = ?;`, user.Id).Scan(&personalCount); err != nil {
		t.Fatal(err)
	}
	if personalCount != 0 {
		t.Fatalf("删除用户后其分类个人顺序应一并清理，实际剩 %d 条", personalCount)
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
	addSharedCatelog(t, admin, "常用", -1)
	var ids []int
	for _, name := range []string{"A", "B", "C"} {
		ids = append(ids, addSharedTool(t, admin, types.AddToolDto{Name: name, Url: "https://" + name + ".com", Catelog: "常用", Sort: -1}))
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

// 分类个人排序：共享分类和自己的分类可以混排，只影响自己，其他用户仍是默认顺序
func TestUserCatelogsSortIsPersonal(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminID := database.AdminID()
	admin := types.Actor{UserID: adminID, IsAdmin: true}
	user, err := CreateUser("dave")
	if err != nil {
		t.Fatal(err)
	}
	dave := types.Actor{UserID: user.Id}

	sharedA := addSharedCatelog(t, admin, "共享甲", -1)
	sharedB := addSharedCatelog(t, admin, "共享乙", -1)
	if err := AddCatelog(dave, types.AddCatelogDto{Name: "我的丙", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	mine, _ := getCatelogWhere(`name = ? AND owner_id = ?`, "我的丙", user.Id)

	// 没拖动过时保持默认顺序（共享在前、自己的在后），不会出现个人排序值
	before := GetAdminCatelogs(dave)
	if len(before) != 3 || before[0].Id != sharedA.Id || before[1].Id != sharedB.Id || before[2].Id != mine.Id {
		t.Fatalf("未设置个人顺序时应保持默认顺序，实际 %+v", before)
	}
	for _, cate := range before {
		if cate.UserSort != 0 {
			t.Fatalf("未设置个人顺序时 userSort 应为 0，实际 %+v", cate)
		}
	}

	// dave 把共享乙拖到最前、自己的分类排中间、共享甲最后（共享与自己的分类混排）
	if err := UpdateUserCatelogsSort(dave, []types.UpdateCatelogsSortDto{
		{Id: sharedB.Id, Sort: 1},
		{Id: mine.Id, Sort: 2},
		{Id: sharedA.Id, Sort: 3},
	}); err != nil {
		t.Fatalf("保存分类个人排序失败: %v", err)
	}
	catelogs := GetAdminCatelogs(dave)
	if len(catelogs) != 3 || catelogs[0].Id != sharedB.Id || catelogs[1].Id != mine.Id || catelogs[2].Id != sharedA.Id {
		t.Fatalf("分类管理应按个人顺序混排，实际 %+v", catelogs)
	}
	for i, cate := range catelogs {
		if cate.UserSort != i+1 {
			t.Fatalf("个人排序值应为 1..n，实际 %+v", catelogs)
		}
	}
	if _, homeCatelogs := HomeView(dave); len(homeCatelogs) != 3 || homeCatelogs[0].Id != sharedB.Id {
		t.Fatalf("首页分类标签也应按个人顺序，实际 %+v", homeCatelogs)
	}
	// 其他用户（管理员）看到的分类顺序不受影响
	adminCatelogs := GetAdminCatelogs(admin)
	if adminCatelogs[0].Id != sharedA.Id || adminCatelogs[1].Id != sharedB.Id || adminCatelogs[2].Id != mine.Id {
		t.Fatalf("dave 的个人顺序不应影响管理员看到的顺序，实际 %+v", adminCatelogs)
	}

	// 删除自己的分类后，个人顺序记录一并清理
	if err := DeleteCatelog(dave, mine.Id); err != nil {
		t.Fatalf("删除自己的分类失败: %v", err)
	}
	var count int
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_user_catelog WHERE catelog_id = ?;`, mine.Id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("删除分类后应清理它的个人顺序记录，实际剩 %d 条", count)
	}
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_user_catelog WHERE user_id = ?;`, user.Id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("共享分类的个人顺序记录应保留，实际 %d 条", count)
	}
}

// 工具个人排序：共享工具和自己的工具可以混排，只影响自己；删除工具后个人配置清理
func TestUserToolsSortMixesSharedAndOwn(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminID := database.AdminID()
	admin := types.Actor{UserID: adminID, IsAdmin: true}
	user, err := CreateUser("erin")
	if err != nil {
		t.Fatal(err)
	}
	erin := types.Actor{UserID: user.Id}

	addSharedCatelog(t, admin, "共享", -1)
	sharedIDs := make([]int, 0, 2)
	for _, name := range []string{"共享一", "共享二"} {
		sharedIDs = append(sharedIDs, addSharedTool(t, admin, types.AddToolDto{Name: name, Url: "https://s.example.com", Catelog: "共享", Sort: -1}))
	}
	if err := AddCatelog(erin, types.AddCatelogDto{Name: "私有", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	mine, err := AddTool(erin, types.AddToolDto{Name: "私有卡片", Url: "https://p.example.com", Catelog: "私有", Sort: -1})
	if err != nil {
		t.Fatal(err)
	}
	mineID := int(mine)

	// 没拖动过时保持默认顺序
	before := GetAdminTools(erin)
	if len(before) != 3 || before[0].Id != sharedIDs[0] || before[1].Id != sharedIDs[1] || before[2].Id != mineID {
		t.Fatalf("未设置个人顺序时应保持默认顺序，实际 %v", toolIds(before))
	}

	// erin 把私有卡片、共享二、共享一依次混排
	if err := UpdateUserToolsSort(erin, []types.UpdateUserToolsSortDto{
		{Id: mineID, Sort: 1},
		{Id: sharedIDs[1], Sort: 2},
		{Id: sharedIDs[0], Sort: 3},
	}); err != nil {
		t.Fatalf("保存工具个人排序失败: %v", err)
	}
	tools := GetAdminTools(erin)
	if got := toolIds(tools); len(got) != 3 || got[0] != mineID || got[1] != sharedIDs[1] || got[2] != sharedIDs[0] {
		t.Fatalf("工具管理应按个人顺序混排共享与自己的工具，实际 %v", got)
	}
	for i, tool := range tools {
		if tool.UserSort != i+1 {
			t.Fatalf("个人排序值应为 1..n，实际 %+v", tools)
		}
	}
	if homeTools, _ := HomeView(erin); len(homeTools) != 3 || homeTools[0].Id != mineID || homeTools[1].Id != sharedIDs[1] {
		t.Fatalf("首页卡片也应按个人顺序，实际 %v", toolIds(homeTools))
	}
	// 管理员看到的默认顺序不受影响
	if got := toolIds(GetAdminTools(admin)); len(got) != 3 || got[0] != sharedIDs[0] || got[1] != sharedIDs[1] || got[2] != mineID {
		t.Fatalf("erin 的个人顺序不应影响管理员看到的顺序，实际 %v", got)
	}

	// 删除工具后个人配置一并清理
	if err := DeleteTool(erin, mineID); err != nil {
		t.Fatalf("删除自己的工具失败: %v", err)
	}
	var count int
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_user_tool WHERE tool_id = ?;`, mineID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("删除工具后应清理它的个人配置，实际剩 %d 条", count)
	}
}

// 搜索引擎个人排序：共享引擎和自己的引擎可以混排，只影响自己；删除引擎后个人配置清理
func TestUserSearchEnginesSortIsPersonal(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminID := database.AdminID()
	admin := types.Actor{UserID: adminID, IsAdmin: true}
	addEngine := func(actor types.Actor, name string) int {
		t.Helper()
		id, err := AddSearchEngine(actor, types.SearchEngine{
			Name: name, BaseUrl: "https://" + name + ".example.com/s", QueryParam: "q", Enabled: true, Sort: -1,
		})
		if err != nil {
			t.Fatalf("添加搜索引擎 %s 失败: %v", name, err)
		}
		return int(id)
	}
	sharedA := addEngine(admin, "共享一")
	sharedB := addEngine(admin, "共享二")
	// 管理员新增的引擎默认归自己，共享后普通用户才可见
	for _, id := range []int{sharedA, sharedB} {
		if err := SetSearchEngineShared(admin, id, true); err != nil {
			t.Fatalf("共享搜索引擎失败: %v", err)
		}
	}

	user, err := CreateUser("frank")
	if err != nil {
		t.Fatal(err)
	}
	frank := types.Actor{UserID: user.Id}
	privateC := addEngine(frank, "私有三")

	// 没拖动过时保持默认顺序（共享在前、自己的在后）
	before := GetAdminSearchEngines(frank)
	lastThree := before[len(before)-3:]
	if len(lastThree) != 3 || lastThree[0].Id != sharedA || lastThree[1].Id != sharedB || lastThree[2].Id != privateC {
		t.Fatalf("搜索引擎默认顺序不对，实际 %+v", lastThree)
	}
	for _, engine := range before {
		if engine.UserSort != 0 {
			t.Fatalf("未设置个人顺序时 userSort 应为 0，实际 %+v", before)
		}
	}

	// frank 把共享二拖到最前、自己的引擎排中间、共享一最后（共享与自己的引擎混排）
	if err := UpdateUserSearchEnginesSort(frank, []types.UpdateUserSearchEnginesSortDto{
		{Id: sharedB, Sort: 1},
		{Id: privateC, Sort: 2},
		{Id: sharedA, Sort: 3},
	}); err != nil {
		t.Fatalf("保存搜索引擎个人排序失败: %v", err)
	}
	frankEngines := GetAdminSearchEngines(frank)
	if len(frankEngines) != len(before) {
		t.Fatalf("搜索引擎数量不应变化: %d -> %d", len(before), len(frankEngines))
	}
	if frankEngines[0].Id != sharedB || frankEngines[1].Id != privateC || frankEngines[2].Id != sharedA {
		t.Fatalf("搜索引擎管理应按个人顺序混排，实际 %+v", frankEngines)
	}
	for i := 0; i < 3; i++ {
		if frankEngines[i].UserSort != i+1 {
			t.Fatalf("个人排序值应为 1..n，实际 %+v", frankEngines)
		}
	}
	enabled := GetEnabledSearchEngines(frank)
	if len(enabled) != len(frankEngines) || enabled[0].Id != sharedB || enabled[1].Id != privateC {
		t.Fatalf("首页搜索卡片也应按个人顺序，实际 %+v", enabled)
	}
	// 默认搜索引擎解析取「第一个启用的」，也应跟随个人顺序
	if usable := GetUsableSearchEngines(frank); len(usable) == 0 || usable[0].Id != sharedB {
		t.Fatalf("默认搜索引擎应取个人顺序的第一个，实际 %+v", usable)
	}
	// 管理员看到的顺序不受影响
	adminEngines := GetAdminSearchEngines(admin)
	if adminEngines[0].UserSort != 0 || adminEngines[len(adminEngines)-1].UserSort != 0 {
		t.Fatalf("frank 的个人顺序不应写到管理员名下，实际 %+v", adminEngines)
	}
	order := map[int]int{}
	for i, engine := range adminEngines {
		order[engine.Id] = i
	}
	if !(order[sharedA] < order[sharedB] && order[sharedB] < order[privateC]) {
		t.Fatalf("frank 的个人顺序不应改变管理员的默认顺序，实际 %+v", adminEngines)
	}

	// 删除引擎后个人配置一并清理
	if err := DeleteSearchEngine(frank, privateC); err != nil {
		t.Fatalf("删除自己的引擎失败: %v", err)
	}
	var count int
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_user_search_engine WHERE search_engine_id = ?;`, privateC).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("删除引擎后应清理它的个人配置，实际剩 %d 条", count)
	}
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_user_search_engine WHERE user_id = ?;`, user.Id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("共享引擎的个人顺序记录应保留，实际 %d 条", count)
	}
}

// 新增工具 / 分类 / 搜索引擎时：排序 -1 排到最后，0 排到最前（即使当前用户已有个人顺序）
func TestAddWithSortZeroFirstAndMinusOneLast(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminID := database.AdminID()
	admin := types.Actor{UserID: adminID, IsAdmin: true}
	user, err := CreateUser("gina")
	if err != nil {
		t.Fatal(err)
	}
	gina := types.Actor{UserID: user.Id}

	sharedCate := addSharedCatelog(t, admin, "共享分类", -1)
	sharedToolID := addSharedTool(t, admin, types.AddToolDto{Name: "共享工具", Url: "https://shared.example.com", Catelog: "共享分类", Sort: -1})
	sharedEngineID := addSharedSearchEngine(t, admin, types.SearchEngine{
		Name: "共享引擎", BaseUrl: "https://shared-engine.example.com/s", QueryParam: "q", Enabled: true, Sort: -1,
	})

	// 先给共享条目设置个人顺序，模拟用户已经拖动过
	if err := UpdateUserCatelogsSort(gina, []types.UpdateCatelogsSortDto{{Id: sharedCate.Id, Sort: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := UpdateUserToolsSort(gina, []types.UpdateUserToolsSortDto{{Id: sharedToolID, Sort: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := UpdateUserSearchEnginesSort(gina, []types.UpdateUserSearchEnginesSortDto{{Id: sharedEngineID, Sort: 1}}); err != nil {
		t.Fatal(err)
	}

	// 分类
	if err := AddCatelog(gina, types.AddCatelogDto{Name: "最前分类", Sort: 0}); err != nil {
		t.Fatal(err)
	}
	if err := AddCatelog(gina, types.AddCatelogDto{Name: "最后分类", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	cateNames := make([]string, 0)
	for _, cate := range GetAdminCatelogs(gina) {
		cateNames = append(cateNames, cate.Name)
	}
	if cateNames[0] != "最前分类" || cateNames[len(cateNames)-1] != "最后分类" {
		t.Fatalf("分类排序应 0 排最前、-1 排最后，实际 %v", cateNames)
	}

	// 工具
	if _, err := AddTool(gina, types.AddToolDto{Name: "中间工具", Url: "https://mid.example.com", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddTool(gina, types.AddToolDto{Name: "最前工具", Url: "https://first.example.com", Sort: 0}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddTool(gina, types.AddToolDto{Name: "最后工具", Url: "https://last.example.com", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	ginaTools := GetAdminTools(gina)
	if ginaTools[0].Name != "最前工具" || ginaTools[len(ginaTools)-1].Name != "最后工具" {
		t.Fatalf("工具排序应 0 排最前、-1 排最后，实际 %+v", ginaTools)
	}

	// 搜索引擎
	addEngine := func(name string, sortValue int) {
		t.Helper()
		if _, err := AddSearchEngine(gina, types.SearchEngine{
			Name: name, BaseUrl: "https://" + name + ".example.com/s", QueryParam: "q", Enabled: true, Sort: sortValue,
		}); err != nil {
			t.Fatalf("添加搜索引擎 %s 失败: %v", name, err)
		}
	}
	addEngine("中间引擎", -1)
	addEngine("最前引擎", 0)
	addEngine("最后引擎", -1)
	ginaEngines := GetAdminSearchEngines(gina)
	if ginaEngines[0].Name != "最前引擎" || ginaEngines[len(ginaEngines)-1].Name != "最后引擎" {
		t.Fatalf("搜索引擎排序应 0 排最前、-1 排最后，实际 %+v", ginaEngines)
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

	sharedCate := addSharedCatelog(t, admin, "工具", -1)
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

// 管理员新建的内容默认归自己（私有），可以在操作列「共享 / 取消共享」：
// 共享后归属「共享」、所有用户可见；取消共享后归属回到管理员、普通用户不可见，
// 并清掉普通用户留下的个人配置（排序 / 默认页显示），避免以后重新共享时旧设置复活
func TestAdminOwnedContentSharedToggle(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminID := database.AdminID()
	admin := types.Actor{UserID: adminID, IsAdmin: true}
	user, err := CreateUser("hank")
	if err != nil {
		t.Fatal(err)
	}
	hank := types.Actor{UserID: user.Id}

	// 管理员新建分类、工具、搜索引擎：全部默认归自己
	if err := AddCatelog(admin, types.AddCatelogDto{Name: "我的工具箱", Sort: -1}); err != nil {
		t.Fatalf("添加分类失败: %v", err)
	}
	cate, ok := getCatelogWhere(`name = ?`, "我的工具箱")
	if !ok || cate.OwnerId != adminID {
		t.Fatalf("管理员新建的分类应归属自己: %+v", cate)
	}
	toolID, err := AddTool(admin, types.AddToolDto{Name: "私有工具", Url: "https://private.example.com", Catelog: "我的工具箱", Sort: -1})
	if err != nil {
		t.Fatalf("添加工具失败: %v", err)
	}
	if tool, _ := GetTool(int(toolID)); tool.OwnerId != adminID || tool.CatelogId != cate.Id {
		t.Fatalf("管理员新建的工具应归属自己并挂在自己的分类上: %+v", tool)
	}
	engineID, err := AddSearchEngine(admin, types.SearchEngine{
		Name: "私有引擎", BaseUrl: "https://private-engine.example.com/s", QueryParam: "q", Enabled: true, Sort: -1,
	})
	if err != nil {
		t.Fatalf("添加搜索引擎失败: %v", err)
	}
	if engine, _ := GetSearchEngineById(int(engineID)); engine.OwnerId != adminID {
		t.Fatalf("管理员新增的搜索引擎应归属自己: %+v", engine)
	}

	assertVisible := func(visible bool) {
		t.Helper()
		tools, catelogs := HomeView(hank)
		engines := GetEnabledSearchEngines(hank)
		// 默认数据里带了百度 / Bing / Google 共享引擎，这里只看管理员新建的这一条
		engineFound := false
		for _, engine := range engines {
			if engine.Id == int(engineID) {
				engineFound = true
			}
		}
		if visible {
			if len(tools) != 1 || tools[0].Id != int(toolID) {
				t.Fatalf("共享后普通用户应看到工具，实际 %v", toolIds(tools))
			}
			if len(catelogs) != 1 || catelogs[0].Id != cate.Id {
				t.Fatalf("共享后普通用户应看到分类，实际 %+v", catelogs)
			}
			if !engineFound {
				t.Fatalf("共享后普通用户应看到引擎，实际 %+v", engines)
			}
			return
		}
		if len(tools) != 0 || len(catelogs) != 0 || engineFound {
			t.Fatalf("未共享时普通用户不应看到内容，实际工具 %v 分类 %+v 引擎 %+v", toolIds(tools), catelogs, engines)
		}
	}

	// 默认不共享：普通用户什么都看不到，管理员自己能看到
	assertVisible(false)
	if tools, catelogs := HomeView(admin); len(tools) != 1 || len(catelogs) != 1 {
		t.Fatalf("管理员应始终看到自己的内容，实际工具 %v 分类 %+v", toolIds(tools), catelogs)
	}

	// 共享：归属变为「共享」（0）
	if err := SetCatelogShared(admin, cate.Id, true); err != nil {
		t.Fatalf("共享分类失败: %v", err)
	}
	if err := SetToolShared(admin, int(toolID), true); err != nil {
		t.Fatalf("共享工具失败: %v", err)
	}
	if err := SetSearchEngineShared(admin, int(engineID), true); err != nil {
		t.Fatalf("共享搜索引擎失败: %v", err)
	}
	if got, _ := getCatelogById(cate.Id); got.OwnerId != types.OwnerShared {
		t.Fatalf("共享后分类归属应为共享: %+v", got)
	}
	if got, _ := GetTool(int(toolID)); got.OwnerId != types.OwnerShared {
		t.Fatalf("共享后工具归属应为共享: %+v", got)
	}
	if got, _ := GetSearchEngineById(int(engineID)); got.OwnerId != types.OwnerShared {
		t.Fatalf("共享后引擎归属应为共享: %+v", got)
	}
	assertVisible(true)

	// 普通用户看到后留下的个人配置
	if err := UpdateUserToolsSort(hank, []types.UpdateUserToolsSortDto{{Id: int(toolID), Sort: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := UpdateUserCatelogsSort(hank, []types.UpdateCatelogsSortDto{{Id: cate.Id, Sort: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := UpdateUserSearchEnginesSort(hank, []types.UpdateUserSearchEnginesSortDto{{Id: int(engineID), Sort: 1}}); err != nil {
		t.Fatal(err)
	}

	// 取消共享：归属回到管理员，普通用户不再可见
	if err := SetCatelogShared(admin, cate.Id, false); err != nil {
		t.Fatalf("取消共享分类失败: %v", err)
	}
	if err := SetToolShared(admin, int(toolID), false); err != nil {
		t.Fatalf("取消共享工具失败: %v", err)
	}
	if err := SetSearchEngineShared(admin, int(engineID), false); err != nil {
		t.Fatalf("取消共享搜索引擎失败: %v", err)
	}
	if got, _ := getCatelogById(cate.Id); got.OwnerId != adminID {
		t.Fatalf("取消共享后分类归属应回到管理员: %+v", got)
	}
	if got, _ := GetTool(int(toolID)); got.OwnerId != adminID {
		t.Fatalf("取消共享后工具归属应回到管理员: %+v", got)
	}
	if got, _ := GetSearchEngineById(int(engineID)); got.OwnerId != adminID {
		t.Fatalf("取消共享后引擎归属应回到管理员: %+v", got)
	}
	assertVisible(false)

	// 普通用户对这个分类 / 工具 / 引擎的个人配置应被清理
	counts := []struct {
		label string
		sql   string
		args  []any
	}{
		{"工具排序", `SELECT COUNT(*) FROM nav_user_tool WHERE tool_id = ? AND user_id = ?;`, []any{int(toolID), user.Id}},
		{"分类顺序", `SELECT COUNT(*) FROM nav_user_catelog WHERE catelog_id = ? AND user_id = ?;`, []any{cate.Id, user.Id}},
		{"引擎顺序", `SELECT COUNT(*) FROM nav_user_search_engine WHERE search_engine_id = ? AND user_id = ?;`, []any{int(engineID), user.Id}},
	}
	for _, item := range counts {
		var count int
		if err := database.DB.QueryRow(item.sql, item.args...).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("取消共享后普通用户的%s应被清理，实际剩 %d 条", item.label, count)
		}
	}

	// 重新共享：普通用户能看到，但旧的个人顺序不会复活
	if err := SetToolShared(admin, int(toolID), true); err != nil {
		t.Fatalf("重新共享工具失败: %v", err)
	}
	if tools, _ := HomeView(hank); len(tools) != 1 || tools[0].UserSort != 0 {
		t.Fatalf("重新共享后不应恢复旧的个人排序，实际 %+v", tools)
	}

	// 只有管理员能切换共享，且只能切换共享记录或自己的记录
	if err := SetToolShared(hank, int(toolID), false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("普通用户不能取消共享，实际 %v", err)
	}
	if err := SetCatelogShared(hank, cate.Id, false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("普通用户不能取消共享分类，实际 %v", err)
	}
	if err := SetSearchEngineShared(hank, int(engineID), true); !errors.Is(err, ErrForbidden) {
		t.Fatalf("普通用户不能共享搜索引擎，实际 %v", err)
	}
	hankTool, err := AddTool(hank, types.AddToolDto{Name: "hank 的", Url: "https://hank.example.com", Sort: -1})
	if err != nil {
		t.Fatal(err)
	}
	if err := SetToolShared(admin, int(hankTool), true); !errors.Is(err, ErrForbidden) {
		t.Fatalf("管理员不能把其他用户的私有工具改为共享，实际 %v", err)
	}
	if got, _ := GetTool(int(hankTool)); got.OwnerId != user.Id {
		t.Fatalf("被拒绝后工具的归属不应变化: %+v", got)
	}
}

// 分类不能与共享分类重名：管理员自己的私有分类同样不能与共享分类同名（否则共享后会出现同名共享分类）；
// 不同用户之间可以有同名分类
func TestCatelogNameUniqueAgainstShared(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminUser, ok := GetUserByID(database.AdminID())
	if !ok {
		t.Fatal("管理员账号不存在")
	}
	admin := actorOf(adminUser)
	addSharedCatelog(t, admin, "共享分类", -1)

	if err := AddCatelog(admin, types.AddCatelogDto{Name: "共享分类", Sort: -1}); err == nil {
		t.Fatal("管理员不应创建与共享分类同名的私有分类")
	}
	bobUser, err := CreateUser("bob")
	if err != nil {
		t.Fatal(err)
	}
	bob := types.Actor{UserID: bobUser.Id, Name: bobUser.Name}
	if err := AddCatelog(bob, types.AddCatelogDto{Name: "共享分类", Sort: -1}); err == nil {
		t.Fatal("普通用户不应创建与共享分类同名的私有分类")
	}

	// 不同用户之间可以有同名分类
	if err := AddCatelog(admin, types.AddCatelogDto{Name: "私有分类", Sort: -1}); err != nil {
		t.Fatalf("管理员新增私有分类失败: %v", err)
	}
	if err := AddCatelog(bob, types.AddCatelogDto{Name: "私有分类", Sort: -1}); err != nil {
		t.Fatalf("普通用户应能创建与其他用户同名的私有分类: %v", err)
	}

	// 改名同样不能与共享分类重名
	adminCate, ok := getCatelogWhere(`name = ? AND owner_id = ?`, "私有分类", admin.UserID)
	if !ok {
		t.Fatal("管理员的私有分类不存在")
	}
	if err := UpdateCatelog(admin, types.UpdateCatelogDto{Id: adminCate.Id, Name: "共享分类", Sort: adminCate.Sort}); err == nil {
		t.Fatal("分类改名不应与共享分类重名")
	}
}

// 共享工具时它的分类自动转为共享：分类下其他工具仍归管理员，之后添加的工具归添加者自己；
// 取消共享工具不会把分类收回（其他用户可能也在用这个分类）
func TestShareToolSharesCatelog(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminUser, ok := GetUserByID(database.AdminID())
	if !ok {
		t.Fatal("管理员账号不存在")
	}
	admin := actorOf(adminUser)
	if err := AddCatelog(admin, types.AddCatelogDto{Name: "开发", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	cate, ok := getCatelogWhere(`name = ? AND owner_id = ?`, "开发", admin.UserID)
	if !ok {
		t.Fatal("管理员的分类不存在")
	}
	firstId, err := AddTool(admin, types.AddToolDto{Name: "A", Url: "https://a.example.com", CatelogId: cate.Id})
	if err != nil {
		t.Fatal(err)
	}
	secondId, err := AddTool(admin, types.AddToolDto{Name: "B", Url: "https://b.example.com", CatelogId: cate.Id})
	if err != nil {
		t.Fatal(err)
	}

	if err := SetToolShared(admin, int(firstId), true); err != nil {
		t.Fatalf("共享工具失败: %v", err)
	}
	if got, ok := getCatelogById(cate.Id); !ok || got.OwnerId != types.OwnerShared {
		t.Fatalf("共享工具后分类应转为共享，实际 %+v", got)
	}
	if tool, _ := GetTool(int(firstId)); tool.OwnerId != types.OwnerShared {
		t.Fatalf("共享工具的归属应为共享，实际 %d", tool.OwnerId)
	}
	if tool, _ := GetTool(int(secondId)); tool.OwnerId != admin.UserID {
		t.Fatalf("同一分类下其他工具的归属应仍归管理员，实际 %d", tool.OwnerId)
	}

	// 管理员在共享分类下继续添加工具：归属是管理员自己，分类归属不变
	thirdId, err := AddTool(admin, types.AddToolDto{Name: "C", Url: "https://c.example.com", CatelogId: cate.Id})
	if err != nil {
		t.Fatalf("在共享分类下添加工具失败: %v", err)
	}
	if tool, _ := GetTool(int(thirdId)); tool.OwnerId != admin.UserID {
		t.Fatalf("管理员新加的工具应归自己，实际 %d", tool.OwnerId)
	}
	// 普通用户也可以在共享分类下添加自己的工具（按分类名称选择，与扩展提交方式一致）
	bobUser, err := CreateUser("bob")
	if err != nil {
		t.Fatal(err)
	}
	bob := types.Actor{UserID: bobUser.Id, Name: bobUser.Name}
	bobToolId, err := AddTool(bob, types.AddToolDto{Name: "D", Url: "https://d.example.com", Catelog: "开发"})
	if err != nil {
		t.Fatalf("普通用户在共享分类下添加工具失败: %v", err)
	}
	if tool, _ := GetTool(int(bobToolId)); tool.OwnerId != bob.UserID || tool.CatelogId != cate.Id {
		t.Fatalf("普通用户的工具应归自己并挂到共享分类: %+v", tool)
	}
	if got, _ := getCatelogById(cate.Id); got.OwnerId != types.OwnerShared {
		t.Fatalf("添加工具不应改变分类归属，实际 %d", got.OwnerId)
	}

	// 取消共享工具：它是这个共享分类里唯一的共享工具，分类自动取消共享、归属收回管理员
	if err := SetToolShared(admin, int(firstId), false); err != nil {
		t.Fatalf("取消共享工具失败: %v", err)
	}
	if got, _ := getCatelogById(cate.Id); got.OwnerId != admin.UserID {
		t.Fatalf("共享分类里没有共享工具时应收回分类，实际 %d", got.OwnerId)
	}
	if tool, _ := GetTool(int(firstId)); tool.OwnerId != admin.UserID {
		t.Fatalf("取消共享后工具应归管理员，实际 %d", tool.OwnerId)
	}
	// 其他用户放在共享分类里的工具不受影响
	if tool, _ := GetTool(int(bobToolId)); tool.OwnerId != bob.UserID {
		t.Fatalf("其他用户的工具不应因分类收回而改变归属: %+v", tool)
	}
}

// 共享分类时，其他用户同名的私有分类合并进来：工具改挂到共享分类，个人顺序转移，同名分类删除
func TestShareCatelogMergesOtherUsersSameName(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminUser, ok := GetUserByID(database.AdminID())
	if !ok {
		t.Fatal("管理员账号不存在")
	}
	admin := actorOf(adminUser)
	if err := AddCatelog(admin, types.AddCatelogDto{Name: "开发", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	adminCate, ok := getCatelogWhere(`name = ? AND owner_id = ?`, "开发", admin.UserID)
	if !ok {
		t.Fatal("管理员的分类不存在")
	}
	adminToolId, err := AddTool(admin, types.AddToolDto{Name: "A", Url: "https://a.example.com", CatelogId: adminCate.Id})
	if err != nil {
		t.Fatal(err)
	}

	// 其他用户也建了同名分类（此时还没有共享分类，允许）
	bobUser, err := CreateUser("bob")
	if err != nil {
		t.Fatal(err)
	}
	bob := types.Actor{UserID: bobUser.Id, Name: bobUser.Name}
	if err := AddCatelog(bob, types.AddCatelogDto{Name: "开发", Sort: -1}); err != nil {
		t.Fatalf("普通用户应能创建与管理员私有分类同名的分类: %v", err)
	}
	bobCate, ok := getCatelogWhere(`name = ? AND owner_id = ?`, "开发", bob.UserID)
	if !ok {
		t.Fatal("bob 的分类不存在")
	}
	bobToolId, err := AddTool(bob, types.AddToolDto{Name: "B", Url: "https://b.example.com", CatelogId: bobCate.Id})
	if err != nil {
		t.Fatal(err)
	}
	// bob 给这个分类排过个人顺序，合并后应转移到共享分类上
	if _, err := database.DB.Exec(`INSERT INTO nav_user_catelog (user_id, catelog_id, sort) VALUES (?, ?, 1);`,
		bob.UserID, bobCate.Id); err != nil {
		t.Fatal(err)
	}

	// 管理员共享工具：分类转为共享，bob 的同名分类被合并
	if err := SetToolShared(admin, int(adminToolId), true); err != nil {
		t.Fatalf("共享工具失败: %v", err)
	}

	var catelogCount int
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_catelog WHERE name = '开发';`).Scan(&catelogCount); err != nil {
		t.Fatal(err)
	}
	if catelogCount != 1 {
		t.Fatalf("同名分类应合并为一条，实际 %d 条", catelogCount)
	}
	if cate, ok := getCatelogById(adminCate.Id); !ok || cate.OwnerId != types.OwnerShared {
		t.Fatalf("分类应转为共享，实际 %+v", cate)
	}
	// bob 的工具改挂到共享分类上，归属不变
	bobTool, _ := GetTool(int(bobToolId))
	if bobTool.CatelogId != adminCate.Id || bobTool.OwnerId != bob.UserID {
		t.Fatalf("bob 的工具应改挂到共享分类并保持归属: %+v", bobTool)
	}
	// bob 的个人顺序转移到共享分类
	var userSortCatelogID int
	if err := database.DB.QueryRow(`SELECT catelog_id FROM nav_user_catelog WHERE user_id = ?;`, bob.UserID).
		Scan(&userSortCatelogID); err != nil {
		t.Fatal(err)
	}
	if userSortCatelogID != adminCate.Id {
		t.Fatalf("个人顺序应转移到共享分类 %d，实际 %d", adminCate.Id, userSortCatelogID)
	}
}

// 取消共享工具时：分类里还有其他共享工具就保持共享；最后一个共享工具取消后分类收回管理员
func TestUnshareLastToolUnsharesCatelog(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()

	adminUser, ok := GetUserByID(database.AdminID())
	if !ok {
		t.Fatal("管理员账号不存在")
	}
	admin := actorOf(adminUser)
	if err := AddCatelog(admin, types.AddCatelogDto{Name: "工具", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	cate, ok := getCatelogWhere(`name = ? AND owner_id = ?`, "工具", admin.UserID)
	if !ok {
		t.Fatal("管理员的分类不存在")
	}
	firstId, err := AddTool(admin, types.AddToolDto{Name: "A", Url: "https://a.example.com", CatelogId: cate.Id})
	if err != nil {
		t.Fatal(err)
	}
	secondId, err := AddTool(admin, types.AddToolDto{Name: "B", Url: "https://b.example.com", CatelogId: cate.Id})
	if err != nil {
		t.Fatal(err)
	}
	if err := SetToolShared(admin, int(firstId), true); err != nil {
		t.Fatal(err)
	}
	if err := SetToolShared(admin, int(secondId), true); err != nil {
		t.Fatal(err)
	}
	if got, _ := getCatelogById(cate.Id); got.OwnerId != types.OwnerShared {
		t.Fatalf("共享工具后分类应为共享，实际 %d", got.OwnerId)
	}

	// 还有另一个共享工具：分类保持共享
	if err := SetToolShared(admin, int(firstId), false); err != nil {
		t.Fatal(err)
	}
	if got, _ := getCatelogById(cate.Id); got.OwnerId != types.OwnerShared {
		t.Fatalf("分类里还有共享工具时应保持共享，实际 %d", got.OwnerId)
	}

	// 最后一个共享工具取消共享：分类收回管理员
	if err := SetToolShared(admin, int(secondId), false); err != nil {
		t.Fatal(err)
	}
	if got, _ := getCatelogById(cate.Id); got.OwnerId != admin.UserID {
		t.Fatalf("最后一个共享工具取消后分类应收回管理员，实际 %d", got.OwnerId)
	}
}

// TestUseBingWallpaperPerUser 「使用必应壁纸」按用户独立配置（默认开启）：
// 一个用户关闭不影响其他用户；壁纸目录始终是全局同一个，不按用户保存多份
func TestUseBingWallpaperPerUser(t *testing.T) {
	cleanup := setupMultiUserDB(t)
	defer cleanup()
	adminID := database.AdminID()
	admin := types.Actor{UserID: adminID, IsAdmin: true}
	user, err := CreateUser("wallpaper-user")
	if err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	alice := types.Actor{UserID: user.Id}

	if !GetSetting(adminID).UseBingWallpaper || !GetSetting(user.Id).UseBingWallpaper {
		t.Fatalf("默认应开启使用必应壁纸: admin=%v user=%v", GetSetting(adminID).UseBingWallpaper, GetSetting(user.Id).UseBingWallpaper)
	}
	setting := GetSetting(user.Id)
	setting.UseBingWallpaper = false
	if err := UpdateSetting(alice, setting); err != nil {
		t.Fatalf("保存用户设置失败: %v", err)
	}
	if GetSetting(user.Id).UseBingWallpaper {
		t.Fatal("用户关闭使用必应壁纸后应保存为关闭")
	}
	if !GetSetting(adminID).UseBingWallpaper {
		t.Fatal("普通用户关闭使用必应壁纸不应影响管理员")
	}

	// 壁纸保存目录与用户无关：所有用户共用同一个全局目录
	if got, want := BingWallpaperDir(), filepath.Join(storageRoot(), bingWallpaperSubDir); got != want {
		t.Fatalf("壁纸目录 = %q, want %q", got, want)
	}
	// 全局设置（用户数据目录、保存壁纸历史）仍只有管理员能改
	adminSetting := GetSetting(adminID)
	adminSetting.MemoFileDir = filepath.Join(t.TempDir(), "shared")
	adminSetting.SaveBingWallpaper = true
	if err := UpdateSetting(admin, adminSetting); err != nil {
		t.Fatalf("管理员保存设置失败: %v", err)
	}
	userSetting := GetSetting(user.Id)
	userSetting.MemoFileDir = filepath.Join(t.TempDir(), "hack")
	userSetting.SaveBingWallpaper = false
	if err := UpdateSetting(alice, userSetting); err != nil {
		t.Fatalf("普通用户保存设置失败: %v", err)
	}
	if got := GetSetting(adminID); got.MemoFileDir != adminSetting.MemoFileDir || !got.SaveBingWallpaper {
		t.Fatalf("普通用户不能修改服务器级设置: %+v", got)
	}
}
