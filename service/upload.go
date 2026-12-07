package service

import (
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

const (
	// UploadUrlPrefix 上传图片的访问前缀，需与 main.go 中的路由保持一致
	UploadUrlPrefix = "/api/uploadedImage/"
	// MaxUploadSize 单张图片大小上限：5MB
	MaxUploadSize = 5 << 20
	// uploadNamePrefix 上传文件名前缀，用于识别哪些文件是后台上传的
	uploadNamePrefix = "upload_"
	// uploadExtTips 允许上传的图片格式提示
	uploadExtTips = "png / jpg / jpeg / webp / gif / svg / ico"
	// imageSubDir 图片在用户数据目录下的子目录
	imageSubDir = "images"
)

// allowedUploadExt 允许上传的图片后缀
var allowedUploadExt = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".webp": true,
	".gif":  true,
	".svg":  true,
	".ico":  true,
}

// SaveUploadedImage 保存上传的图片到该用户的数据目录，返回可直接访问的 url
func SaveUploadedImage(userID int, file *multipart.FileHeader) (string, error) {
	ext, err := validateUploadedImage(file)
	if err != nil {
		return "", err
	}
	dir := UserImageDir(userID)
	utils.PathExistsOrCreate(dir)
	name := fmt.Sprintf("%s%d%s", uploadNamePrefix, time.Now().UnixNano(), ext)
	if err := copyUploadedFile(file, filepath.Join(dir, name)); err != nil {
		logger.LogError("保存上传图片失败: %s", err)
		return "", fmt.Errorf("保存图片失败")
	}
	logger.LogInfo("图片上传成功: %s", name)
	return UploadUrlPrefix + name, nil
}

// validateUploadedImage 校验上传的图片（非空、大小、后缀、真实内容），返回小写图片后缀
func validateUploadedImage(file *multipart.FileHeader) (string, error) {
	if file == nil || file.Size == 0 {
		return "", fmt.Errorf("请选择要上传的图片")
	}
	if file.Size > MaxUploadSize {
		return "", fmt.Errorf("图片大小不能超过 %d MB", MaxUploadSize>>20)
	}
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !allowedUploadExt[ext] {
		return "", fmt.Errorf("不支持的图片格式 %s，仅支持 %s", ext, uploadExtTips)
	}
	// 只看后缀不够：改个 .png 后缀就能上传任意文件。这里读文件头做真实类型校验，
	// 用 http.DetectContentType 嗅探（只读前 512 字节，常数开销）
	src, err := file.Open()
	if err != nil {
		return "", fmt.Errorf("读取上传文件失败")
	}
	defer src.Close()
	head := make([]byte, 512)
	n, err := io.ReadFull(src, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", fmt.Errorf("读取上传文件失败")
	}
	head = head[:n]
	contentType := http.DetectContentType(head)
	if !utils.IsImageContentType(contentType) {
		// svg 是纯文本，嗅探出来是 text/*：单独放行，靠后缀 + 后续落盘校验兜底
		if ext != ".svg" {
			logger.LogError("上传文件内容不是图片（Content-Type=%s，文件名=%s），已拒绝", contentType, file.Filename)
			return "", fmt.Errorf("文件内容不是图片，仅支持 %s", uploadExtTips)
		}
	}
	return ext, nil
}

// copyUploadedFile 把上传的文件写入目标路径
func copyUploadedFile(file *multipart.FileHeader, dst string) error {
	src, err := file.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, src)
	return err
}

// GetUploadedImagePath 校验并返回本地图片的磁盘路径（上传的图片、搜索引擎 logo、工具 logo 等）：
// 先在该用户的数据目录里找；管理员（共享数据的图标都在他的目录里）找不到时回落到升级前的旧位置
func GetUploadedImagePath(userID int, name string) (string, bool) {
	if !isSafeImageFileName(name) {
		return "", false
	}
	path := sharedFile(userID, imageSubDir, name)
	return path, path != ""
}

// LocalImageName 从 url 中取出本地图片文件名（上传的图片、按名称保存的 logo 等），不合法时返回空字符串
func LocalImageName(url string) string {
	if !strings.HasPrefix(url, UploadUrlPrefix) {
		return ""
	}
	name := strings.TrimPrefix(url, UploadUrlPrefix)
	if !isSafeImageFileName(name) {
		return ""
	}
	return name
}

// LocalImageExist 判断 url 是否指向该用户数据目录里实际存在的本地图片
// 换机器导入备份后，本地图片文件并不存在，需要用这个判断决定是否重新获取图片
func LocalImageExist(userID int, url string) bool {
	return LocalImageNameExist(userID, LocalImageName(url))
}

// LocalImageNameExist 判断该用户的数据目录（images）下是否存在该文件名的图片
// 工具表里的 logo_name 字段存的就是文件名，用它判断本机有没有这张图片
func LocalImageNameExist(userID int, name string) bool {
	if !isSafeImageFileName(name) {
		return false
	}
	_, ok := GetUploadedImagePath(userID, name)
	return ok
}

// isSafeImageFileName 校验文件名：只能是数据目录下的文件名，且是允许的图片格式，避免路径穿越
func isSafeImageFileName(name string) bool {
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return false
	}
	return allowedUploadExt[strings.ToLower(filepath.Ext(name))]
}

// UploadedImageName 从 url 中取出后台上传的图片文件名，非上传图片返回空字符串（用于清理上传图片）
func UploadedImageName(url string) string {
	name := LocalImageName(url)
	if name == "" || !strings.HasPrefix(name, uploadNamePrefix) {
		return ""
	}
	return name
}

// RemoveUploadedImage 删除后台上传的图片，外链地址不做处理
func RemoveUploadedImage(userID int, url string) {
	name := UploadedImageName(url)
	if name == "" {
		return
	}
	RemoveLocalImageByName(userID, name)
}

// RemoveLocalImage 删除本地保存的图片（上传的图片、搜索引擎 logo 等），外链地址不做处理
func RemoveLocalImage(userID int, url string) {
	RemoveLocalImageByName(userID, LocalImageName(url))
}

// RemoveLocalImageByName 按文件名删除该用户数据目录下的图片（工具表 logo_name 字段的清理方式），
// 文件名为空或不合法时不做处理；管理员的文件还可能留在升级前的旧位置，一并清理
func RemoveLocalImageByName(userID int, name string) {
	if !isSafeImageFileName(name) {
		return
	}
	paths := []string{filepath.Join(UserImageDir(userID), name)}
	if userID == database.AdminID() {
		paths = append(paths, filepath.Join(legacyPath(imageSubDir), name))
	}
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			logger.LogError("删除本地图片失败: %s", err)
		}
	}
}

// RemoveLocalImageIfUnused 删除不再被引用的本地图片（搜索引擎 logo 等）：
// 同一数据目录里还有工具或搜索引擎在用这张图片时不删；外链地址不做处理
func RemoveLocalImageIfUnused(userID int, url string) {
	name := LocalImageName(url)
	if name == "" {
		return
	}
	ownerCond, ownerArgs := ownerInDirSql(userID)
	var toolCount, engineCount int
	toolArgs := append(append([]any{}, ownerArgs...), name, UploadUrlPrefix+name)
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_table WHERE `+ownerCond+` AND (logo_name = ? OR logo = ?);`,
		toolArgs...).Scan(&toolCount); err != nil {
		utils.CheckErr(err)
		return
	}
	engineArgs := append(append([]any{}, ownerArgs...), UploadUrlPrefix+name)
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM nav_search_engine WHERE `+ownerCond+` AND logo = ?;`,
		engineArgs...).Scan(&engineCount); err != nil {
		utils.CheckErr(err)
		return
	}
	if toolCount > 0 || engineCount > 0 {
		return
	}
	RemoveLocalImageByName(userID, name)
}

// SaveSearchEngineLogo 把搜索引擎的 logo 外链下载保存到本地，文件名使用搜索引擎名称，返回可访问 url。
// userID 是搜索引擎归属对应的数据目录（见 ownerDirUid）。
// 传入的 logo 不是外链（内置图标文件名或已保存到本地的地址）时不做处理，返回空字符串
func SaveSearchEngineLogo(userID int, engineName string, logoUrl string) (string, error) {
	name, err := saveRemoteImageLocal(userID, SafeImageFileName(engineName, "engine"), logoUrl, false)
	if err != nil || name == "" {
		return "", err
	}
	return UploadUrlPrefix + name, nil
}

// SaveToolLogo 把工具 logo 的图片下载保存到本地（用户数据目录 images），文件名使用工具名称去掉特殊字符后的结果，
// 返回保存后的文件名（工具表的 logo_name 字段），图片后缀保持不变（网址里的后缀优先）
// 传入的 logo 不是外链（已保存到本地的地址）时不做处理，返回空字符串
func SaveToolLogo(userID int, toolName string, logoUrl string) (string, error) {
	return saveRemoteImageLocal(userID, SafeImageFileName(toolName, "tool"), logoUrl, true)
}

// SaveToolLogoFromImageUrl 把 logo 网址当图片下载保存到本地（用户数据目录 images），
// 返回保存后的文件名（工具表的 logo_name 字段）；只在网址确实是图片地址时保存：
// 网址后缀是允许的图片格式，或下载到的内容 Content-Type 是图片（很多图标接口的地址不带后缀）。
// 不是图片地址（例如普通网页）时不做处理，返回空字符串与 nil，由调用方按原有规则处理
func SaveToolLogoFromImageUrl(userID int, toolName string, logoUrl string) (string, error) {
	logoUrl = strings.TrimSpace(logoUrl)
	if !isRemoteImageUrl(logoUrl) {
		return "", nil
	}
	// 网址后缀就是图片格式时直接下载保存（后缀保持不变）
	if isImageFileUrl(logoUrl) {
		return SaveToolLogo(userID, toolName, logoUrl)
	}
	// 后缀判断不出来时先下载，再看响应内容是不是图片
	data, ext, contentType, err := utils.DownloadImageWithType(logoUrl)
	if err != nil {
		return "", err
	}
	if !utils.IsImageContentType(contentType) {
		return "", nil
	}
	return writeLocalImage(userID, SafeImageFileName(toolName, "tool"), data, ext)
}

// SaveToolLogoFromUpload 把后台上传的图片保存成工具的图标，返回保存后的文件名（工具表的 logo_name 字段）
// 文件名与按网址下载的图标保持一致（工具名称去掉特殊字符 + 图片后缀），保存在用户数据目录（images）
func SaveToolLogoFromUpload(userID int, toolName string, file *multipart.FileHeader) (string, error) {
	ext, err := validateUploadedImage(file)
	if err != nil {
		return "", err
	}
	data, err := readUploadedFile(file)
	if err != nil {
		logger.LogError("读取上传的图标失败: %s", err)
		return "", fmt.Errorf("读取图片失败")
	}
	return writeLocalImage(userID, SafeImageFileName(toolName, "tool"), data, ext)
}

// readUploadedFile 读出上传文件的内容（图片有 5MB 上限，直接读进内存）
func readUploadedFile(file *multipart.FileHeader) ([]byte, error) {
	src, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer src.Close()
	return io.ReadAll(src)
}

// isImageFileUrl 判断地址是否是以允许的图片格式结尾的 http(s) 地址（忽略查询串与 hash）
func isImageFileUrl(imgUrl string) bool {
	path := strings.Split(strings.Split(strings.TrimSpace(imgUrl), "#")[0], "?")[0]
	if !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://") {
		return false
	}
	return allowedUploadExt[strings.ToLower(filepath.Ext(path))]
}

// saveRemoteImageLocal 把外链图片下载保存到本地（用户数据目录 images），返回保存后的文件名
// keepUrlExt 为 true 时优先使用网址里的图片后缀（图片后缀不变），否则按下载到的图片格式决定后缀
func saveRemoteImageLocal(userID int, baseName string, imgUrl string, keepUrlExt bool) (string, error) {
	imgUrl = strings.TrimSpace(imgUrl)
	if imgUrl == "" {
		return "", fmt.Errorf("logo 地址不能为空")
	}
	if !strings.HasPrefix(imgUrl, "http://") && !strings.HasPrefix(imgUrl, "https://") {
		return "", nil
	}
	data, ext, err := utils.DownloadImage(imgUrl)
	if err != nil {
		logger.LogError("下载 logo 失败: %s", err)
		return "", fmt.Errorf("下载 logo 失败：%s", err)
	}
	if keepUrlExt {
		ext = urlImageExt(imgUrl, ext)
	}
	return writeLocalImage(userID, baseName, data, ext)
}

// writeLocalImage 把图片内容写入用户数据目录（images），返回保存后的文件名
func writeLocalImage(userID int, baseName string, data []byte, ext string) (string, error) {
	if int64(len(data)) > MaxUploadSize {
		return "", fmt.Errorf("图片大小不能超过 %d MB", MaxUploadSize>>20)
	}
	dir := UserImageDir(userID)
	utils.PathExistsOrCreate(dir)
	name := baseName + ext
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		logger.LogError("保存 logo 失败: %s", err)
		return "", fmt.Errorf("保存 logo 失败")
	}
	logger.LogInfo("logo 已保存到本地: %s", name)
	return name, nil
}

// urlImageExt 取网址里的图片后缀（保证「图片后缀不变」），网址里没有合法后缀时用下载内容判断出的后缀
func urlImageExt(imgUrl string, fallback string) string {
	suffix := strings.ToLower(filepath.Ext(strings.Split(imgUrl, "?")[0]))
	if allowedUploadExt[suffix] {
		return suffix
	}
	return fallback
}

// SafeImageFileName 把名称清洗成安全的文件名（去掉路径分隔符、Windows 非法字符与首尾空白）
// 清洗后为空时使用 fallback
func SafeImageFileName(name string, fallback string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	// 文件名不宜过长（多数文件系统单个文件名上限 255 字节），先截断再统一清洗
	if runes := []rune(cleaned); len(runes) > 50 {
		cleaned = string(runes[:50])
	}
	// 连续的点会被文件访问校验当成路径穿越（含 ".."），折叠成单个点；
	// 截断处可能正好落在点上，若留着会在拼接扩展名（.jpg 等）时形成 ".."，导致「存得下但读不出」
	for strings.Contains(cleaned, "..") {
		cleaned = strings.ReplaceAll(cleaned, "..", ".")
	}
	cleaned = strings.Trim(cleaned, " .")
	if cleaned == "" {
		return fallback
	}
	return cleaned
}

// CleanupReplacedUploadedImages 设置更新后清理被替换掉的上传图片，避免无用文件堆积
func CleanupReplacedUploadedImages(userID int, oldSetting types.Setting, newSetting types.Setting) {
	inUse := []string{
		newSetting.BackgroundImage,
		newSetting.DefaultLogo,
		newSetting.Favicon,
		newSetting.Logo192,
		newSetting.Logo512,
	}
	for _, url := range []string{
		oldSetting.BackgroundImage,
		oldSetting.DefaultLogo,
		oldSetting.Favicon,
		oldSetting.Logo192,
		oldSetting.Logo512,
	} {
		if url == "" || utils.In(url, inUse) {
			continue
		}
		RemoveUploadedImage(userID, url)
	}
}
