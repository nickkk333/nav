package service

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/utils"
)

// ==================== 多用户文件目录 ====================
//
// 每个用户的数据放在独立目录里，互不混在一起：
//
//	<数据目录>/users/<uid>/images         图片（背景图、logo 等）
//	<数据目录>/users/<uid>/nav-backup.json 自动导出的备份
//	<文件目录>/users/<uid>/memo-files      便签附件（默认）
//
// admin 使用 uid=0。旧版本的数据在 data/images、data/memo-files 等根目录，
// 启动时由 MigrateLegacyUserFiles 搬到 users/0 下，文件名不加前缀继续兼容。

// UserRootDir 用户数据目录（数据库同级的 users/<uid>）
func UserRootDir(userID int) string {
	if userID < 0 {
		userID = 0
	}
	return filepath.Join(utils.DataDir(), "users", strconv.Itoa(userID))
}

// UserImageDir 用户图片目录
func UserImageDir(userID int) string {
	return filepath.Join(UserRootDir(userID), "images")
}

// UserBackupDir 用户自动备份目录
func UserBackupDir(userID int) string {
	return UserRootDir(userID)
}

// UserMemoFileDir 用户便签附件的默认目录
func UserMemoFileDir(userID int) string {
	if userID < 0 {
		userID = 0
	}
	return filepath.Join(utils.FilesDir(), "users", strconv.Itoa(userID), "memo-files")
}

// UserFilePrefix 用户文件名前缀：u<uid>_，让公开的图片/附件地址能定位到对应用户目录
func UserFilePrefix(userID int) string {
	if userID < 0 {
		userID = 0
	}
	return "u" + strconv.Itoa(userID) + "_"
}

// SplitUserFilePrefix 解析文件名里的用户前缀，返回 uid 与去掉前缀后的名字；
// 没有前缀时按 admin（uid 0）处理，兼容旧版本的文件。
func SplitUserFilePrefix(name string) (int, string) {
	if !strings.HasPrefix(name, "u") {
		return 0, name
	}
	rest := name[1:]
	idx := strings.IndexByte(rest, '_')
	if idx <= 0 {
		return 0, name
	}
	digits := rest[:idx]
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, name
		}
	}
	uid, err := strconv.Atoi(digits)
	if err != nil || uid < 0 {
		return 0, name
	}
	return uid, rest[idx+1:]
}

// userIDOfFileName 取文件名对应的用户 id（无前缀按 0）
func userIDOfFileName(name string) int {
	uid, _ := SplitUserFilePrefix(name)
	return uid
}

// LocalFilePathByName 根据带用户前缀的文件名返回用户目录下的实际路径
func LocalFilePathByName(name string, subDir string) string {
	uid, base := SplitUserFilePrefix(name)
	return filepath.Join(UserRootDir(uid), subDir, base)
}

// MigrateLegacyUserFiles 把旧版本放在数据目录根下的用户文件搬到 users/0，
// 保证升级后旧图片、旧附件、旧备份仍然可读。已存在目标目录时跳过（不覆盖用户改过的数据）。
func MigrateLegacyUserFiles() {
	migrateDir(filepath.Join(utils.DataDir(), "images"), UserImageDir(0))
	migrateDir(filepath.Join(utils.FilesDir(), "memo-files"), UserMemoFileDir(0))
	migrateFile(filepath.Join(utils.DataDir(), BackupFileName), filepath.Join(UserBackupDir(0), BackupFileName))
	// 保证 admin 的目录一定存在（全新安装或迁移被跳过时）
	utils.PathExistsOrCreate(UserImageDir(0))
	utils.PathExistsOrCreate(UserMemoFileDir(0))
}

func migrateDir(oldDir, newDir string) {
	info, err := os.Stat(oldDir)
	if err != nil || !info.IsDir() {
		return
	}
	if _, err := os.Stat(newDir); err == nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(newDir), 0o755); err != nil {
		logger.LogError("创建用户数据目录失败: %s", err)
		return
	}
	if err := os.Rename(oldDir, newDir); err == nil {
		logger.LogInfo("已迁移旧数据目录 %s -> %s", oldDir, newDir)
		return
	}
	// Windows 上跨盘/被占用时 Rename 会失败，退回复制
	if err := copyDir(oldDir, newDir); err != nil {
		logger.LogError("迁移旧数据目录失败 %s -> %s: %s", oldDir, newDir, err)
		return
	}
	logger.LogInfo("已复制旧数据目录 %s -> %s（原目录保留）", oldDir, newDir)
}

func migrateFile(oldPath, newPath string) {
	if _, err := os.Stat(oldPath); err != nil {
		return
	}
	if _, err := os.Stat(newPath); err == nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		return
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		logger.LogError("迁移旧备份文件失败 %s -> %s: %s", oldPath, newPath, err)
	}
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}
