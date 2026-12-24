package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSaveBingWallpaperDailyCopy(t *testing.T) {
	// 壁纸目录默认是相对路径 ./data，切到临时目录后测试不会碰到真实数据
	t.Chdir(t.TempDir())

	path, err := saveBingWallpaperDailyCopy([]byte("day one"), ".jpg")
	if err != nil {
		t.Fatalf("保存每日壁纸副本失败: %v", err)
	}
	if want := filepath.Join(BingWallpaperDir(), BingWallpaperDailyBaseName+".jpg"); path != want {
		t.Fatalf("副本路径 = %q, want %q", path, want)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "day one" {
		t.Fatalf("副本内容 = %q, err = %v", data, err)
	}

	// 旧扩展名的副本应被清理，同前缀的普通文件不受影响
	stale := filepath.Join(BingWallpaperDir(), BingWallpaperDailyBaseName+".png")
	if err := os.WriteFile(stale, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(BingWallpaperDir(), BingWallpaperDailyBaseName+"说明.txt")
	if err := os.WriteFile(keep, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := saveBingWallpaperDailyCopy([]byte("day two"), ".jpg"); err != nil {
		t.Fatalf("覆盖每日壁纸副本失败: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "day two" {
		t.Fatalf("覆盖后副本内容 = %q, err = %v", data, err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("旧扩展名副本未被清理: %v", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("同前缀普通文件被误删: %v", err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("临时文件未清理: %v", err)
	}
}

func TestEnsureBingWallpaperDailyCopy(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(BingWallpaperDir(), 0o755); err != nil {
		t.Fatal(err)
	}

	source := filepath.Join(BingWallpaperDir(), BingWallpaperBaseName+"-20261120-测试.jpg")
	if err := os.WriteFile(source, []byte("wallpaper"), 0o644); err != nil {
		t.Fatal(err)
	}
	ensureBingWallpaperDailyCopy()

	target := filepath.Join(BingWallpaperDir(), BingWallpaperDailyBaseName+".jpg")
	if data, err := os.ReadFile(target); err != nil || string(data) != "wallpaper" {
		t.Fatalf("每日壁纸副本内容 = %q, err = %v", data, err)
	}
}

// TestSaveBingWallpaperKeepHistory 开启「保存必应壁纸」：固定副本与按日期命名的历史壁纸都写入
func TestSaveBingWallpaperKeepHistory(t *testing.T) {
	t.Chdir(t.TempDir())

	dailyPath, err := saveBingWallpaper([]byte("today"), ".jpg", "山间晨雾", true)
	if err != nil {
		t.Fatalf("保存壁纸失败: %v", err)
	}
	if want := filepath.Join(BingWallpaperDir(), BingWallpaperDailyBaseName+".jpg"); dailyPath != want {
		t.Fatalf("固定副本路径 = %q, want %q", dailyPath, want)
	}
	if data, err := os.ReadFile(dailyPath); err != nil || string(data) != "today" {
		t.Fatalf("固定副本内容 = %q, err = %v", data, err)
	}

	history, err := filepath.Glob(filepath.Join(BingWallpaperDir(), BingWallpaperBaseName+"-*.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 {
		t.Fatalf("历史壁纸数量 = %d, want 1", len(history))
	}
	if data, err := os.ReadFile(history[0]); err != nil || string(data) != "today" {
		t.Fatalf("历史壁纸内容 = %q, err = %v", data, err)
	}
	if got := BingWallpaperTitle(); got != "山间晨雾" {
		t.Fatalf("壁纸描述 = %q, want 山间晨雾", got)
	}
	if !BingWallpaperDownloadedToday() {
		t.Fatal("刚保存的壁纸应视为今天已下载")
	}
	if path, ok := GetBingWallpaperPath(); !ok || path != dailyPath {
		t.Fatalf("首页壁纸路径 = %q, ok = %v, want %q", path, ok, dailyPath)
	}
}

// TestEnsureBingWallpaperKeepsHistoryWhenDisabled 开关关闭状态下启动/访问不该清理已有日期壁纸，
// 只把最新的一张同步成固定副本
func TestEnsureBingWallpaperKeepsHistoryWhenDisabled(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(BingWallpaperDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	// 文件名用今天的日期：视为今天已经下载过，不会触发网络下载
	history := filepath.Join(BingWallpaperDir(), BingWallpaperBaseName+"-"+time.Now().Format("20060102")+"-旧图.jpg")
	if err := os.WriteFile(history, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 测试环境没有数据库，BingWallpaperHistoryEnabled 按默认（关闭）处理
	EnsureBingWallpaper()

	if data, err := os.ReadFile(history); err != nil || string(data) != "old" {
		t.Fatalf("启动后历史壁纸被删除或改写: %q, err = %v", data, err)
	}
	daily := filepath.Join(BingWallpaperDir(), BingWallpaperDailyBaseName+".jpg")
	if data, err := os.ReadFile(daily); err != nil || string(data) != "old" {
		t.Fatalf("固定副本内容 = %q, err = %v", data, err)
	}
}

// TestSaveBingWallpaperNoHistory 关闭「保存必应壁纸」：只写固定副本，不新增日期壁纸，
// 已有的历史壁纸保持原样（启动/下载都不清理，只有后台把开关切到关时才会清理）
func TestSaveBingWallpaperNoHistory(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(BingWallpaperDir(), 0o755); err != nil {
		t.Fatal(err)
	}

	// 先放一张之前保留下来的历史壁纸
	stale := filepath.Join(BingWallpaperDir(), BingWallpaperBaseName+"-20261129-旧图.jpg")
	if err := os.WriteFile(stale, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	dailyPath, err := saveBingWallpaper([]byte("today"), ".jpg", "雪山日出", false)
	if err != nil {
		t.Fatalf("保存壁纸失败: %v", err)
	}
	if data, err := os.ReadFile(dailyPath); err != nil || string(data) != "today" {
		t.Fatalf("固定副本内容 = %q, err = %v", data, err)
	}
	if data, err := os.ReadFile(stale); err != nil || string(data) != "old" {
		t.Fatalf("已有历史壁纸被删除或改写: %q, err = %v", data, err)
	}
	if history, _ := filepath.Glob(filepath.Join(BingWallpaperDir(), BingWallpaperBaseName+"-*")); len(history) != 1 {
		t.Fatalf("关闭保存后新增了日期壁纸，现有 %d 张", len(history))
	}
	// 关掉历史后没有按日期命名的文件可解析，标题只能来自元数据
	if got := BingWallpaperTitle(); got != "雪山日出" {
		t.Fatalf("壁纸描述 = %q, want 雪山日出", got)
	}
	if path, ok := GetBingWallpaperPath(); !ok || path != dailyPath {
		t.Fatalf("首页壁纸路径 = %q, ok = %v, want %q", path, ok, dailyPath)
	}
}

// TestEnsureBingWallpaperUpdatesOnVisit 首页访问时如果今天还没下载过当天壁纸，就自动拉取一次；
// 下载成功后当天再次访问不再重复访问必应（修复每日壁纸不自动更新的问题）
func TestEnsureBingWallpaperUpdatesOnVisit(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(BingWallpaperDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	// 目录里只有昨天的历史壁纸：今天还没更新
	yesterday := time.Now().AddDate(0, 0, -1).Format("20060102")
	old := filepath.Join(BingWallpaperDir(), BingWallpaperBaseName+"-"+yesterday+"-昨天的图.jpg")
	if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	origFetch, origDownload := fetchBingWallpaperInfoFn, downloadBingWallpaperImageFn
	defer func() {
		fetchBingWallpaperInfoFn = origFetch
		downloadBingWallpaperImageFn = origDownload
		lastBingWallpaperTry = time.Time{}
	}()
	fetches := 0
	fetchBingWallpaperInfoFn = func() (bingWallpaperInfo, error) {
		fetches++
		return bingWallpaperInfo{Url: "/today.jpg", Urlbase: "/today", Title: "今日壁纸"}, nil
	}
	downloadBingWallpaperImageFn = func(url string) ([]byte, string, error) {
		return []byte("today"), ".jpg", nil
	}
	lastBingWallpaperTry = time.Time{}

	EnsureBingWallpaper()

	if fetches != 1 {
		t.Fatalf("今天还没下载过时，首次访问应拉取一次当天壁纸，实际请求 %d 次", fetches)
	}
	daily := filepath.Join(BingWallpaperDir(), BingWallpaperDailyBaseName+".jpg")
	if data, err := os.ReadFile(daily); err != nil || string(data) != "today" {
		t.Fatalf("每日壁纸未更新为今天的内容: %q, err = %v", data, err)
	}
	if got := BingWallpaperTitle(); got != "今日壁纸" {
		t.Fatalf("壁纸描述 = %q, want 今日壁纸", got)
	}
	// 今天已经更新过，后续访问直接复用，不再请求必应
	EnsureBingWallpaper()
	if fetches != 1 {
		t.Fatalf("当天已更新后不应重复访问必应，实际请求 %d 次", fetches)
	}
}

// TestEnsureBingWallpaperDailyCopyKeepsNewerDaily 关闭「保存必应壁纸」后目录里还留着旧的历史壁纸，
// 固定副本「每日壁纸.后缀」已经是今天刚下载的新图（修改时间更新、大小也与旧图不同），
// 同步副本时不能被旧历史壁纸覆盖回去（修复每日壁纸看起来不更新的问题）
func TestEnsureBingWallpaperDailyCopyKeepsNewerDaily(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(BingWallpaperDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	history := filepath.Join(BingWallpaperDir(), BingWallpaperBaseName+"-20261208-旧图.jpg")
	if err := os.WriteFile(history, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(history, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	daily := filepath.Join(BingWallpaperDir(), BingWallpaperDailyBaseName+".jpg")
	if err := os.WriteFile(daily, []byte("today-new-wallpaper"), 0o644); err != nil {
		t.Fatal(err)
	}

	ensureBingWallpaperDailyCopy()

	if data, err := os.ReadFile(daily); err != nil || string(data) != "today-new-wallpaper" {
		t.Fatalf("固定副本被旧历史壁纸覆盖: %q, err = %v", data, err)
	}
}

// TestBingWallpaperDownloadedTodayDetectsOverwrittenCopy 元数据记录今天已下载，但固定副本被旧图覆盖（大小不符）时，
// 应视为未下载并触发重新下载修复；副本与元数据一致时才算今天已下载
func TestBingWallpaperDownloadedTodayDetectsOverwrittenCopy(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(BingWallpaperDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	daily := filepath.Join(BingWallpaperDir(), BingWallpaperDailyBaseName+".jpg")
	if err := writeBingWallpaperMeta("今日", ".jpg", int64(len("today-wall"))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(daily, []byte("today-new-wallpaper"), 0o644); err != nil {
		t.Fatal(err)
	}
	if BingWallpaperDownloadedToday() {
		t.Fatal("固定副本大小与元数据不一致时应视为未下载")
	}
	if err := os.WriteFile(daily, []byte("today-wall"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !BingWallpaperDownloadedToday() {
		t.Fatal("固定副本与元数据一致时应视为今天已下载")
	}
}
