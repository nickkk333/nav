package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveBingWallpaperDailyCopy(t *testing.T) {
	// 壁纸目录默认是相对路径 ./data，切到临时目录后测试不会碰到真实数据
	t.Chdir(t.TempDir())

	path, err := saveBingWallpaperDailyCopy([]byte("day one"), ".jpg")
	if err != nil {
		t.Fatalf("保存每日壁纸副本失败: %v", err)
	}
	if want := filepath.Join(DefaultBingWallpaperDir, BingWallpaperDailyBaseName+".jpg"); path != want {
		t.Fatalf("副本路径 = %q, want %q", path, want)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "day one" {
		t.Fatalf("副本内容 = %q, err = %v", data, err)
	}

	// 旧扩展名的副本应被清理，同前缀的普通文件不受影响
	stale := filepath.Join(DefaultBingWallpaperDir, BingWallpaperDailyBaseName+".png")
	if err := os.WriteFile(stale, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(DefaultBingWallpaperDir, BingWallpaperDailyBaseName+"说明.txt")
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
	if err := os.MkdirAll(DefaultBingWallpaperDir, 0o755); err != nil {
		t.Fatal(err)
	}

	source := filepath.Join(DefaultBingWallpaperDir, BingWallpaperBaseName+"-20261120-测试.jpg")
	if err := os.WriteFile(source, []byte("wallpaper"), 0o644); err != nil {
		t.Fatal(err)
	}
	ensureBingWallpaperDailyCopy()

	target := filepath.Join(DefaultBingWallpaperDir, BingWallpaperDailyBaseName+".jpg")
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
	if want := filepath.Join(DefaultBingWallpaperDir, BingWallpaperDailyBaseName+".jpg"); dailyPath != want {
		t.Fatalf("固定副本路径 = %q, want %q", dailyPath, want)
	}
	if data, err := os.ReadFile(dailyPath); err != nil || string(data) != "today" {
		t.Fatalf("固定副本内容 = %q, err = %v", data, err)
	}

	history, err := filepath.Glob(filepath.Join(DefaultBingWallpaperDir, BingWallpaperBaseName+"-*.jpg"))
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

// TestSaveBingWallpaperNoHistory 关闭「保存必应壁纸」：只留固定副本，历史壁纸被删除，
// 标题改为从元数据读取
func TestSaveBingWallpaperNoHistory(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(DefaultBingWallpaperDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// 先放一张上次保留下来的历史壁纸
	stale := filepath.Join(DefaultBingWallpaperDir, BingWallpaperBaseName+"-20261129-旧图.jpg")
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
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("历史壁纸未被删除: %v", err)
	}
	if history, _ := filepath.Glob(filepath.Join(DefaultBingWallpaperDir, BingWallpaperBaseName+"-*")); len(history) != 0 {
		t.Fatalf("关闭历史后仍存在 %d 张日期壁纸", len(history))
	}
	// 关掉历史后没有按日期命名的文件可解析，标题只能来自元数据
	if got := BingWallpaperTitle(); got != "雪山日出" {
		t.Fatalf("壁纸描述 = %q, want 雪山日出", got)
	}
	if path, ok := GetBingWallpaperPath(); !ok || path != dailyPath {
		t.Fatalf("首页壁纸路径 = %q, ok = %v, want %q", path, ok, dailyPath)
	}
}
