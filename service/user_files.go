package service

import (
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/utils"
)

// ==================== 用户数据目录 ====================
//
// 每个用户的数据在服务端放在自己的目录里，不同用户互不混在一起：
//
//	<用户数据目录>/users/<uid>/images        上传的图片、工具与搜索引擎的图标
//	<用户数据目录>/users/<uid>/imgcache      外链图标缓存
//	<用户数据目录>/users/<uid>/memo-files    便签附件
//	<用户数据目录>/users/<uid>/nav-backup.json 自动备份
//
// 用户数据目录默认是 <文件目录>（NAV_FILES_DIR，默认与数据目录相同）下的 users；
// 管理员在系统设置里配置了「用户数据目录」时，以配置的目录为根（见 RefreshUsersRoot）。
// 必应壁纸固定放在升级前的「便签附件存储目录」下的「每日壁纸」里（见 BingWallpaperDir）。
// 升级前放在数据目录根下的 images / imgcache / memo-files / nav-backup.json 属于管理员，
// 启动时由 MigrateLegacyUserFiles 搬到管理员的目录；搬迁失败时读取侧还会回落到旧位置（见 legacyPath）

// usersRoot 用户数据目录的根（<uid> 目录的父目录），由 RefreshUsersRoot 计算
var usersRoot = filepath.Join(utils.FilesDir(), "users")

// configuredStorageDir 管理员在系统设置的「用户数据目录」里配置的目录，留空表示用默认位置
func configuredStorageDir() string {
	if database.DB == nil {
		return ""
	}
	adminID := database.AdminID()
	if adminID <= 0 {
		return ""
	}
	return GetSetting(adminID).MemoFileDir
}

// storageRoot 升级前的「便签附件存储目录」：必应壁纸固定放在它下面的「每日壁纸」里。
// 用户数据目录在它旁边（默认 <文件目录>/users，配置了存储目录时是 <存储目录>/users，见 RefreshUsersRoot）
func storageRoot() string {
	return resolveStorageDir(configuredStorageDir(), filepath.Join(utils.FilesDir(), "memo-files"))
}

// RefreshUsersRoot 重新计算用户数据目录的根目录（启动时以及管理员修改存储目录后调用）
func RefreshUsersRoot() {
	usersRoot = resolveStorageDir(configuredStorageDir(), filepath.Join(utils.FilesDir(), "users"))
}

// UsersRoot 用户数据目录的根目录，所有用户的目录都在它下面
func UsersRoot() string {
	return usersRoot
}

// UserRoot 单个用户的数据目录
func UserRoot(userID int) string {
	return filepath.Join(usersRoot, strconv.Itoa(userID))
}

// UserImageDir 用户上传的图片、工具 / 搜索引擎图标的保存目录
func UserImageDir(userID int) string {
	return filepath.Join(UserRoot(userID), "images")
}

// UserImgCacheDir 用户外链图标的缓存目录
func UserImgCacheDir(userID int) string {
	return filepath.Join(UserRoot(userID), "imgcache")
}

// MemoFileDir 用户的便签附件存储目录
func MemoFileDir(userID int) string {
	return filepath.Join(UserRoot(userID), "memo-files")
}

// UserBackupDir 用户自动备份文件的保存目录
func UserBackupDir(userID int) string {
	return UserRoot(userID)
}

// InitUserDirs 初始化用户数据目录：计算根目录、为每个用户建好目录、迁移升级前的旧文件。
// 在数据库初始化之后调用
func InitUserDirs() {
	RefreshUsersRoot()
	if err := MigrateLegacyUserFiles(); err != nil {
		logger.LogError("迁移旧版用户文件失败: %s", err)
	}
	for _, uid := range database.UserIDs() {
		EnsureUserDirs(uid)
	}
}

// EnsureUserDirs 确保用户的数据目录存在（创建用户时调用）
func EnsureUserDirs(userID int) {
	for _, dir := range []string{UserImageDir(userID), UserImgCacheDir(userID), MemoFileDir(userID)} {
		utils.PathExistsOrCreate(dir)
	}
}

// legacyPath 升级前文件所在的位置（都属于管理员）：搬迁没成功时读取侧用它兜底
func legacyPath(subDir string) string {
	if subDir == "memo-files" {
		// 升级前便签附件直接放在「便签附件存储目录」下（其中的「每日壁纸」子目录是全局的，保持原位）
		return storageRoot()
	}
	return filepath.Join(utils.DataDir(), subDir)
}

// userFile 只在用户自己的数据目录里找文件（便签附件等私有文件用它，不会回落到别人的目录）。
// 管理员找不到时回落到升级前的旧位置。返回空字符串表示不存在，name 必须已经过文件名安全校验
func userFile(userID int, subDir string, name string) string {
	candidates := []string{filepath.Join(UserRoot(userID), subDir, name)}
	if userID == database.AdminID() {
		candidates = append(candidates, filepath.Join(legacyPath(subDir), name))
	}
	return firstExisting(candidates)
}

// sharedFile 先在用户自己的数据目录里找，找不到再找管理员的数据目录：
// admin 维护的共享工具 / 搜索引擎的图标文件都保存在管理员的目录里，其他用户访问共享内容时
// 按同一个地址（/api/uploadedImage/图片名、/api/img?url=图标网址）取图，需要能读到这里。
// 管理员自己找不到时回落到升级前的旧位置。只用于图片与图标缓存，私有文件（便签附件）不能用它
func sharedFile(userID int, subDir string, name string) string {
	candidates := []string{filepath.Join(UserRoot(userID), subDir, name)}
	if adminID := database.AdminID(); adminID > 0 && userID != adminID {
		candidates = append(candidates, filepath.Join(UserRoot(adminID), subDir, name))
	}
	if userID == database.AdminID() {
		candidates = append(candidates, filepath.Join(legacyPath(subDir), name))
	}
	return firstExisting(candidates)
}

// firstExisting 返回第一个存在的文件路径，都不存在时返回空字符串
func firstExisting(paths []string) string {
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// userDirExists 用户目录里（不含旧位置）是否存在该文件
func userDirHasFile(userID int, subDir string, name string) bool {
	info, err := os.Stat(filepath.Join(UserRoot(userID), subDir, name))
	return err == nil && !info.IsDir()
}

// RemoveUserDir 删除用户的整个数据目录（删除用户时调用），目录不存在时忽略
func RemoveUserDir(userID int) {
	if err := os.RemoveAll(UserRoot(userID)); err != nil {
		logger.LogError("删除用户数据目录失败（uid=%d）: %s", userID, err)
	}
}

// MigrateLegacyUserFiles 把升级前放在根目录的文件搬到管理员的数据目录：
// 图片目录、图标缓存目录整体改名；便签附件逐个文件搬迁（「每日壁纸」子目录是全局的，保持原位）；
// 自动备份文件一并搬迁。目标已存在时跳过，保证重复启动是安全的
func MigrateLegacyUserFiles() error {
	adminID := database.AdminID()
	if adminID <= 0 {
		return nil
	}
	if err := migrateLegacyDir(legacyPath("images"), UserImageDir(adminID)); err != nil {
		return err
	}
	if err := migrateLegacyDir(legacyPath("imgcache"), UserImgCacheDir(adminID)); err != nil {
		return err
	}
	// 便签附件：旧目录里除了「每日壁纸」子目录以外的文件都搬到管理员的便签附件目录
	legacyMemo := legacyPath("memo-files")
	if entries, err := os.ReadDir(legacyMemo); err == nil {
		target := MemoFileDir(adminID)
		utils.PathExistsOrCreate(target)
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			migrateLegacyFile(filepath.Join(legacyMemo, entry.Name()), filepath.Join(target, entry.Name()))
		}
	}
	// 升级前的自动备份
	migrateLegacyFile(filepath.Join(utils.DataDir(), BackupFileName), filepath.Join(UserBackupDir(adminID), BackupFileName))
	return nil
}

// migrateLegacyDir 整体搬迁目录：目标不存在时直接改名，改不了（跨盘、被占用等）就逐个文件复制
func migrateLegacyDir(oldDir, newDir string) error {
	info, err := os.Stat(oldDir)
	if err != nil || !info.IsDir() {
		return nil
	}
	if _, err := os.Stat(newDir); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(newDir), 0o755); err != nil {
		return err
	}
	if err := os.Rename(oldDir, newDir); err == nil {
		logger.LogInfo("已迁移旧版数据目录 %s -> %s", oldDir, newDir)
		return nil
	}
	if err := copyDir(oldDir, newDir); err != nil {
		return err
	}
	logger.LogInfo("已复制旧版数据目录 %s -> %s（原目录保留）", oldDir, newDir)
	return nil
}

// migrateLegacyFile 搬单个文件，目标已存在时跳过
func migrateLegacyFile(oldPath, newPath string) {
	if _, err := os.Stat(oldPath); err != nil {
		return
	}
	if _, err := os.Stat(newPath); err == nil {
		return
	}
	utils.PathExistsOrCreate(filepath.Dir(newPath))
	if err := os.Rename(oldPath, newPath); err != nil {
		logger.LogError("迁移旧版文件失败 %s -> %s: %s", oldPath, newPath, err)
		return
	}
	logger.LogInfo("已迁移旧版文件 %s -> %s", oldPath, newPath)
}

// copyDir 递归复制目录
func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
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
