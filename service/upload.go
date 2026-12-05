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
)

// UploadDir admin 上传图片的存放目录（兼容旧代码；多用户实际使用 UserImageDir(uid)）
var UploadDir = UserImageDir(0)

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

// SaveUploadedImage 保存某个用户上传的图片，返回可直接访问的 url
func SaveUploadedImage(file *multipart.FileHeader, ownerKey int) (string, error) {
	ext, err := validateUploadedImage(file)
	if err != nil {
		return "", err
	}
	dir := UserImageDir(ownerKey)
	utils.PathExistsOrCreate(dir)
	fileName := fmt.Sprintf("%s%d%s", uploadNamePrefix, time.Now().UnixNano(), ext)
	if err := copyUploadedFile(file, filepath.Join(dir, fileName)); err != nil {
		logger.LogError("保存上传图片失败: %s", err)
		return "", fmt.Errorf("保存图片失败")
	}
	name := UserFilePrefix(ownerKey) + fileName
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

// GetUploadedImagePath 校验并返回本地图片的磁盘路径（后台上传的图片、搜索引擎 logo、工具 logo 等）
// 文件名带 u<uid>_ 前缀时去对应用户的目录里找，旧文件没有前缀时按 admin 目录处理
func GetUploadedImagePath(name string) (string, bool) {
	if !isSafeImageFileName(name) {
		return "", false
	}
	path := LocalFilePathByName(name, "images")
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", false
	}
	return path, true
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

// LocalImageExist 判断 url 是否指向本机实际存在的本地图片（上传的图片、按名称保存的 logo 等）
// 换机器导入备份后，本地图片文件并不存在，需要用这个判断决定是否重新获取图片
func LocalImageExist(url string) bool {
	return LocalImageNameExist(LocalImageName(url))
}

// LocalImageNameExist 判断 data/images 下是否存在该文件名的图片
// 工具表里的 logo_name 字段存的就是文件名，用它判断本机有没有这张图片
func LocalImageNameExist(name string) bool {
	if !isSafeImageFileName(name) {
		return false
	}
	_, ok := GetUploadedImagePath(name)
	return ok
}

// isSafeImageFileName 校验文件名：只能是 UploadDir 下的文件名，且是允许的图片格式，避免路径穿越
func isSafeImageFileName(name string) bool {
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return false
	}
	return allowedUploadExt[strings.ToLower(filepath.Ext(name))]
}

// UploadedImageName 从 url 中取出后台上传的图片文件名，非上传图片返回空字符串（用于清理上传图片）
// 文件名可能带 u<uid>_ 前缀，判断时先去掉前缀
func UploadedImageName(url string) string {
	name := LocalImageName(url)
	if name == "" {
		return ""
	}
	_, base := SplitUserFilePrefix(name)
	if !strings.HasPrefix(base, uploadNamePrefix) {
		return ""
	}
	return name
}

// RemoveUploadedImage 删除后台上传的图片，外链地址不做处理
func RemoveUploadedImage(url string) {
	name := UploadedImageName(url)
	if name == "" {
		return
	}
	if err := os.Remove(LocalFilePathByName(name, "images")); err != nil && !os.IsNotExist(err) {
		logger.LogError("删除上传图片失败: %s", err)
	}
}

// RemoveLocalImage 删除本地保存的图片（上传的图片、搜索引擎 logo 等），外链地址不做处理
func RemoveLocalImage(url string) {
	RemoveLocalImageByName(LocalImageName(url))
}

// RemoveLocalImageByName 按文件名删除 data/images 下的图片（工具表 logo_name 字段的清理方式），
// 文件名为空或不合法时不做处理
func RemoveLocalImageByName(name string) {
	if !isSafeImageFileName(name) {
		return
	}
	if err := os.Remove(LocalFilePathByName(name, "images")); err != nil && !os.IsNotExist(err) {
		logger.LogError("删除本地图片失败: %s", err)
	}
}

// SaveSearchEngineLogo 把搜索引擎的 logo 外链下载保存到本地，文件名使用搜索引擎名称，返回可访问 url
// 传入的 logo 不是外链（内置图标文件名或已保存到本地的地址）时不做处理，返回空字符串
func SaveSearchEngineLogo(engineName string, logoUrl string, ownerKey int) (string, error) {
	name, err := saveRemoteImageLocal(SafeImageFileName(engineName, "engine"), logoUrl, false, ownerKey)
	if err != nil || name == "" {
		return "", err
	}
	return UploadUrlPrefix + name, nil
}

// SaveToolLogo 把工具 logo 的图片下载保存到本地（该用户的 images 目录），文件名使用工具名称去掉特殊字符后的结果，
// 返回保存后的文件名（工具表的 logo_name 字段，带 u<uid>_ 前缀），图片后缀保持不变（网址里的后缀优先）
// 传入的 logo 不是外链（已保存到本地的地址）时不做处理，返回空字符串
func SaveToolLogo(toolName string, logoUrl string, ownerKey int) (string, error) {
	return saveRemoteImageLocal(SafeImageFileName(toolName, "tool"), logoUrl, true, ownerKey)
}

// SaveToolLogoFromImageUrl 把 logo 网址当图片下载保存到本地（data/images），
// 返回保存后的文件名（工具表的 logo_name 字段）；只在网址确实是图片地址时保存：
// 网址后缀是允许的图片格式，或下载到的内容 Content-Type 是图片（很多图标接口的地址不带后缀）。
// 不是图片地址（例如普通网页）时不做处理，返回空字符串与 nil，由调用方按原有规则处理
func SaveToolLogoFromImageUrl(toolName string, logoUrl string, ownerKey int) (string, error) {
	logoUrl = strings.TrimSpace(logoUrl)
	if !isRemoteImageUrl(logoUrl) {
		return "", nil
	}
	// 网址后缀就是图片格式时直接下载保存（后缀保持不变）
	if isImageFileUrl(logoUrl) {
		return SaveToolLogo(toolName, logoUrl, ownerKey)
	}
	// 后缀判断不出来时先下载，再看响应内容是不是图片
	data, ext, contentType, err := utils.DownloadImageWithType(logoUrl)
	if err != nil {
		return "", err
	}
	if !utils.IsImageContentType(contentType) {
		return "", nil
	}
	return writeLocalImage(SafeImageFileName(toolName, "tool"), data, ext, ownerKey)
}

// SaveToolLogoFromUpload 把后台上传的图片保存成工具的图标，返回保存后的文件名（工具表的 logo_name 字段）
// 文件名与按网址下载的图标保持一致（u<uid>_ + 工具名称去掉特殊字符 + 图片后缀），保存在该用户的 images 目录
func SaveToolLogoFromUpload(toolName string, file *multipart.FileHeader, ownerKey int) (string, error) {
	ext, err := validateUploadedImage(file)
	if err != nil {
		return "", err
	}
	data, err := readUploadedFile(file)
	if err != nil {
		logger.LogError("读取上传的图标失败: %s", err)
		return "", fmt.Errorf("读取图片失败")
	}
	return writeLocalImage(SafeImageFileName(toolName, "tool"), data, ext, ownerKey)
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

// saveRemoteImageLocal 把外链图片下载保存到本地（data/images），返回保存后的文件名
// keepUrlExt 为 true 时优先使用网址里的图片后缀（图片后缀不变），否则按下载到的图片格式决定后缀
func saveRemoteImageLocal(baseName string, imgUrl string, keepUrlExt bool, ownerKey int) (string, error) {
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
	return writeLocalImage(baseName, data, ext, ownerKey)
}

// writeLocalImage 把图片内容写入该用户的 images 目录，返回带用户前缀的保存文件名
func writeLocalImage(baseName string, data []byte, ext string, ownerKey int) (string, error) {
	if int64(len(data)) > MaxUploadSize {
		return "", fmt.Errorf("图片大小不能超过 %d MB", MaxUploadSize>>20)
	}
	dir := UserImageDir(ownerKey)
	utils.PathExistsOrCreate(dir)
	fileName := baseName + ext
	if err := os.WriteFile(filepath.Join(dir, fileName), data, 0o644); err != nil {
		logger.LogError("保存 logo 失败: %s", err)
		return "", fmt.Errorf("保存 logo 失败")
	}
	name := UserFilePrefix(ownerKey) + fileName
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
func CleanupReplacedUploadedImages(oldSetting types.Setting, newSetting types.Setting) {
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
		RemoveUploadedImage(url)
	}
}
