package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/utils"
)

const (
	// BingWallpaperBaseName 必应每日壁纸的文件名（不含扩展名，扩展名按下载到的图片格式决定）
	BingWallpaperBaseName = "必应壁纸"
	// BingWallpaperDailyBaseName 每日壁纸副本的文件名（不含扩展名）：
	// 每次下载/更新后都会把最新壁纸写成「每日壁纸.扩展名」，覆盖旧文件，前台首页固定读取它
	BingWallpaperDailyBaseName = "每日壁纸"
	// bingWallpaperMetaName 壁纸元数据文件名：记录当天壁纸的标题、日期与扩展名。
	// 关闭「保存必应壁纸」后目录里只剩固定副本，标题无法再从文件名解析，只能从这里读
	bingWallpaperMetaName = BingWallpaperDailyBaseName + ".json"
	// bingWallpaperApi 必应每日壁纸信息接口，返回当天的壁纸信息
	bingWallpaperApi = "https://www.bing.com/HPImageArchive.aspx?format=js&idx=0&n=1&mkt=zh-CN"
	// bingWallpaperHost 必应图片的域名前缀（接口返回的图片地址是相对路径）
	bingWallpaperHost = "https://www.bing.com"
	// bingWallpaperUserAgent 请求必应接口使用的浏览器标识
	bingWallpaperUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/100.0.4896.88 Safari/537.36"
	// bingWallpaperTimeout 请求必应接口的超时时间
	bingWallpaperTimeout = 8 * time.Second
	// bingWallpaperFetchHour 每天固定拉取壁纸的整点（本地时区，0-23）
	bingWallpaperFetchHour = 8
	// bingWallpaperRetryInterval 下载失败后的重试间隔，避免离线时每次请求都去访问必应
	bingWallpaperRetryInterval = 10 * time.Minute
	// bingWallpaperRetryCheckInterval 定时任务到点没下载成功时，当天内的重试间隔
	bingWallpaperRetryCheckInterval = 30 * time.Minute
)

var (
	// bingWallpaperMu 保证同一时间只有一个下载任务，避免并发重复下载
	bingWallpaperMu sync.Mutex
	// lastBingWallpaperTry 上一次尝试下载的时间
	lastBingWallpaperTry time.Time
	// fetchBingWallpaperInfoFn 获取当天壁纸信息，单元测试可替换
	fetchBingWallpaperInfoFn = fetchBingWallpaperInfo
	// downloadBingWallpaperImageFn 下载壁纸图片，单元测试可替换
	downloadBingWallpaperImageFn = utils.DownloadImage
)

// bingWallpaperInfo 必应接口返回的单张壁纸信息
type bingWallpaperInfo struct {
	// Url 标准尺寸壁纸地址（相对路径）
	Url string `json:"url"`
	// Urlbase 壁纸地址前缀（相对路径），加上尺寸后缀可以获取其他尺寸
	Urlbase string `json:"urlbase"`
	// Title 壁纸标题
	Title string `json:"title"`
}

// bingWallpaperFileName 生成壁纸文件名（不含扩展名）：必应壁纸-YYYYMMDD-图片描述
// 例：必应壁纸-20261004-秋日晨曦中的黄山；描述清洗掉非法字符，为空时只保留日期段
// 格式与 BingWallpaperTitle 的解析保持一致，保证存下去能再读出来
func bingWallpaperFileName(title string) string {
	name := BingWallpaperBaseName + "-" + time.Now().Format("20060102")
	// 必应标题可能带 / : * ? 等文件名非法字符，复用统一的清洗逻辑（去非法字符、防路径穿越、限长）
	if desc := SafeImageFileName(title, ""); desc != "" {
		name += "-" + desc
	}
	return name
}

// DownloadBingWallpaper 下载必应每日壁纸到壁纸存储目录，并更新固定文件「每日壁纸.后缀」
// （前台首页固定读取它）。开启「保存必应壁纸」时另存一份按日期命名的历史壁纸；
// 关闭时只写固定副本，不新增日期壁纸，也不会删除已有的历史壁纸。
// 当天已经下载过、或距离上次失败尝试过近时直接跳过；下载失败只记录日志，不影响服务启动
func DownloadBingWallpaper() {
	bingWallpaperMu.Lock()
	defer bingWallpaperMu.Unlock()
	keepHistory := BingWallpaperHistoryEnabled()
	if BingWallpaperDownloadedToday() {
		// 升级后首次启动时，历史壁纸可能还没有固定文件名的副本，这里补一份
		ensureBingWallpaperDailyCopy()
		logger.LogInfo("必应每日壁纸今天已经下载过，跳过下载")
		return
	}
	if time.Since(lastBingWallpaperTry) < bingWallpaperRetryInterval {
		return
	}
	lastBingWallpaperTry = time.Now()

	info, err := fetchBingWallpaperInfoFn()
	if err != nil {
		logger.LogError("获取必应每日壁纸信息失败: %s", err)
		return
	}
	for _, url := range bingWallpaperUrls(info) {
		logger.LogInfo("开始下载必应每日壁纸: %s", url)
		data, ext, err := downloadBingWallpaperImageFn(url)
		if err != nil {
			logger.LogError("下载必应每日壁纸失败(%s): %s", url, err)
			continue
		}
		dailyPath, err := saveBingWallpaper(data, ext, info.Title, keepHistory)
		if err != nil {
			logger.LogError("保存必应每日壁纸失败: %s", err)
			return
		}
		logger.LogInfo("必应每日壁纸已更新: %s %s", dailyPath, info.Title)
		// 下载成功后清空重试计时：这样切换壁纸目录后，下一次请求可以立即在新目录下载，
		// 而不是被失败重试的 10 分钟间隔挡住
		lastBingWallpaperTry = time.Time{}
		return
	}
}

// saveBingWallpaper 保存下载到的壁纸，返回固定副本的路径：
//   - 始终把最新图片写成「每日壁纸.扩展名」，并记录标题 / 日期等元数据（前台首页与标题都依赖它）；
//   - keepHistory 为 true 时另存一份按日期命名的历史壁纸；
//   - keepHistory 为 false 时只写固定副本，不新增日期壁纸，已有的历史壁纸保持不动
//     （自动清理会让默认关闭的用户丢掉旧壁纸，历史文件只由用户自己管理）。
func saveBingWallpaper(data []byte, ext, title string, keepHistory bool) (string, error) {
	dir := BingWallpaperDir()
	utils.PathExistsOrCreate(dir)
	// 先写按日期的历史壁纸（如果开启），最后写固定副本：
	// 固定副本的修改时间最新，启动时的 ensureBingWallpaperDailyCopy 就不会每次都重写一遍
	if keepHistory {
		name := filepath.Join(dir, bingWallpaperFileName(title)+ext)
		if err := os.WriteFile(name, data, 0o644); err != nil {
			// 固定副本还没写，历史壁纸存不下时只记录日志，不影响前台背景
			logger.LogError("保存必应壁纸历史失败: %s", err)
		} else {
			logger.LogInfo("必应壁纸历史已保存: %s", name)
		}
	}
	dailyPath, err := saveBingWallpaperDailyCopy(data, ext)
	if err != nil {
		return "", err
	}
	if err := writeBingWallpaperMeta(title, ext, int64(len(data))); err != nil {
		// 元数据只影响搜索框的壁纸描述，写失败不影响壁纸本身
		logger.LogError("保存必应壁纸信息失败: %s", err)
	}
	return dailyPath, nil
}

// saveBingWallpaperDailyCopy 把当天壁纸复制为固定文件「每日壁纸.扩展名」，覆盖旧文件。
// 下载到的图片格式变化时（例如 jpg 变成 png），顺带删除其它扩展名的旧副本，保证只保留一个。
func saveBingWallpaperDailyCopy(data []byte, ext string) (string, error) {
	dir := BingWallpaperDir()
	utils.PathExistsOrCreate(dir)
	path := filepath.Join(dir, BingWallpaperDailyBaseName+ext)
	// 先写临时文件再原子替换，避免其它程序正好读取时拿到只写了一半的图片
	tmp := path + ".tmp"
	defer os.Remove(tmp)
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	// 只清理「每日壁纸.图片后缀」这类副本，不碰用户放在壁纸目录里的其它文件
	matches, err := filepath.Glob(filepath.Join(dir, BingWallpaperDailyBaseName+".*"))
	if err != nil {
		return path, nil
	}
	for _, old := range matches {
		if old == path {
			continue
		}
		info, err := os.Stat(old)
		if err != nil || info.IsDir() {
			continue
		}
		if allowedUploadExt[strings.ToLower(filepath.Ext(old))] {
			_ = os.Remove(old)
		}
	}
	return path, nil
}

// bingWallpaperMeta 记录当天壁纸的元数据：关闭「保存必应壁纸」后目录里没有按日期命名的文件，
// 标题与下载日期只能从这里读取（文件名为「每日壁纸.json」，与固定副本放在一起）
type bingWallpaperMeta struct {
	// Title 必应返回的图片描述（可能为空）
	Title string `json:"title"`
	// Date 下载日期，格式 YYYYMMDD
	Date string `json:"date"`
	// Ext 图片扩展名（含点），例如 .jpg
	Ext string `json:"ext"`
	// Size 当天保存的固定副本大小（字节）：用于校验副本是否被改动/覆盖（老版本元数据没有该字段，为 0）
	Size int64 `json:"size,omitempty"`
}

// bingWallpaperMetaPath 元数据文件路径
func bingWallpaperMetaPath() string {
	return filepath.Join(BingWallpaperDir(), bingWallpaperMetaName)
}

// writeBingWallpaperMeta 写入当天的壁纸元数据（先写临时文件再原子替换）
func writeBingWallpaperMeta(title, ext string, size int64) error {
	utils.PathExistsOrCreate(BingWallpaperDir())
	data, err := json.Marshal(bingWallpaperMeta{
		Title: title,
		Date:  time.Now().Format("20060102"),
		Ext:   ext,
		Size:  size,
	})
	if err != nil {
		return err
	}
	path := bingWallpaperMetaPath()
	tmp := path + ".tmp"
	defer os.Remove(tmp)
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// readBingWallpaperMeta 读取壁纸元数据，文件不存在或内容损坏时返回 false
func readBingWallpaperMeta() (bingWallpaperMeta, bool) {
	data, err := os.ReadFile(bingWallpaperMetaPath())
	if err != nil {
		return bingWallpaperMeta{}, false
	}
	var meta bingWallpaperMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return bingWallpaperMeta{}, false
	}
	return meta, true
}

// ensureBingWallpaperDailyCopy 检查固定文件「每日壁纸.扩展名」是否存在且不旧于最新历史壁纸：
// 副本不存在、或比最新历史壁纸旧时才复制，避免前台每次请求壁纸都重复写入整张大图。
// 只比较修改时间：关闭「保存必应壁纸」后目录里的历史壁纸会停留在旧日期，
// 此时固定副本已经是最新壁纸（修改时间更新），不能再拿旧历史覆盖它
func ensureBingWallpaperDailyCopy() {
	source, ok := newestBingWallpaperHistory()
	if !ok {
		return
	}
	sourceInfo, err := os.Stat(source)
	if err != nil {
		return
	}
	ext := strings.ToLower(filepath.Ext(source))
	target := filepath.Join(BingWallpaperDir(), BingWallpaperDailyBaseName+ext)
	if targetInfo, err := os.Stat(target); err == nil &&
		!targetInfo.ModTime().Before(sourceInfo.ModTime()) {
		return
	}
	data, err := os.ReadFile(source)
	if err != nil {
		logger.LogError("读取必应每日壁纸失败: %s", err)
		return
	}
	dailyPath, err := saveBingWallpaperDailyCopy(data, ext)
	if err != nil {
		logger.LogError("更新每日壁纸副本失败: %s", err)
		return
	}
	logger.LogInfo("每日壁纸副本已更新: %s", dailyPath)
}

// BingWallpaperHistoryEnabled 是否保留必应壁纸历史（后台「保存必应壁纸」开关，默认关闭）。
// 这是服务器级的全局设置，只有管理员那一份生效
func BingWallpaperHistoryEnabled() bool {
	if database.DB == nil {
		return false
	}
	return GetSetting(database.AdminID()).SaveBingWallpaper
}

// bingWallpaperDailyCopyPath 固定副本「每日壁纸.后缀」的路径，不存在时返回 false
func bingWallpaperDailyCopyPath() (string, bool) {
	matches, err := filepath.Glob(filepath.Join(BingWallpaperDir(), BingWallpaperDailyBaseName+".*"))
	if err != nil {
		return "", false
	}
	for _, path := range matches {
		if !allowedUploadExt[strings.ToLower(filepath.Ext(path))] {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		return path, true
	}
	return "", false
}

// GetBingWallpaperPath 获取首页背景使用的壁纸路径：固定副本「每日壁纸.后缀」优先，
// 副本还没生成时（老版本升级后的第一次启动）回落到最新的历史壁纸；都不存在时返回 false
func GetBingWallpaperPath() (string, bool) {
	if path, ok := bingWallpaperDailyCopyPath(); ok {
		return path, true
	}
	return newestBingWallpaperHistory()
}

// newestBingWallpaperHistory 取日期最新的历史壁纸（必应壁纸-YYYYMMDD-描述.后缀），没有时返回 false
func newestBingWallpaperHistory() (string, bool) {
	files := bingWallpaperFiles()
	if len(files) == 0 {
		return "", false
	}
	newest := files[0]
	newestDate := bingWallpaperDateOf(newest)
	for _, path := range files[1:] {
		if date := bingWallpaperDateOf(path); date.After(newestDate) {
			newest = path
			newestDate = date
		}
	}
	return newest, true
}

// BingWallpaperTitle 当前壁纸的图片描述，供前台搜索框 placeholder 显示
// 优先读元数据（关闭「保存必应壁纸」后没有按日期命名的文件可解析）；
// 老版本没有元数据时从最新历史壁纸的文件名解析：必应壁纸-YYYYMMDD-图片描述.后缀；
// 没有描述、或还是旧命名（必应壁纸.后缀）时返回空字符串
func BingWallpaperTitle() string {
	if meta, ok := readBingWallpaperMeta(); ok && meta.Title != "" {
		return meta.Title
	}
	path, ok := newestBingWallpaperHistory()
	if !ok {
		return ""
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	rest, found := strings.CutPrefix(base, BingWallpaperBaseName+"-")
	if !found {
		return "" // 旧命名：必应壁纸
	}
	// 再剥掉 YYYYMMDD- 日期段（8 位数字 + 连字符），剩下的就是图片描述
	if len(rest) >= 9 && isASCIIDigits(rest[:8]) && rest[8] == '-' {
		return rest[9:]
	}
	return ""
}

// bingWallpaperDateOf 取壁纸文件对应的日期：优先从文件名里解析 YYYYMMDD，
// 兼容旧命名（必应壁纸.后缀）时回落到文件修改时间
func bingWallpaperDateOf(path string) time.Time {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	rest, found := strings.CutPrefix(base, BingWallpaperBaseName+"-")
	if found && len(rest) >= 8 && isASCIIDigits(rest[:8]) {
		if parsed, err := time.Parse("20060102", rest[:8]); err == nil {
			return parsed
		}
	}
	if info, err := os.Stat(path); err == nil {
		return info.ModTime()
	}
	return time.Time{}
}

// isASCIIDigits 判断字符串是否全部是 ASCII 数字（用于识别文件名里的 YYYYMMDD 日期段）
func isASCIIDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

// BingWallpaperDownloadedToday 判断必应每日壁纸是否已经下载过（每天只需要下载一次）：
// 优先用元数据里的下载日期（关闭「保存必应壁纸」时唯一可靠的信息），
// 老版本没有元数据时回落到最新历史壁纸的日期；
// 元数据记录了当天副本大小（Size > 0）时同时校验固定副本是否存在且大小一致，
// 副本缺失或被覆盖（例如被旧版本写回旧图）视为未下载，会自动重新下载修复
func BingWallpaperDownloadedToday() bool {
	today := time.Now().Format("20060102")
	if meta, ok := readBingWallpaperMeta(); ok && meta.Date != "" {
		if meta.Date != today {
			return false
		}
		if meta.Size > 0 {
			path, ok := bingWallpaperDailyCopyPath()
			if !ok {
				return false
			}
			info, err := os.Stat(path)
			if err != nil || info.Size() != meta.Size {
				return false
			}
		}
		return true
	}
	path, ok := newestBingWallpaperHistory()
	if !ok {
		return false
	}
	date := bingWallpaperDateOf(path)
	if date.IsZero() {
		return false
	}
	return date.Format("20060102") == today
}

// bingWallpaperFiles 列出壁纸存储目录下所有必应壁纸文件
// 两个模式分别匹配旧命名（必应壁纸.jpg）与新命名（必应壁纸-YYYYMMDD-描述.jpg）；
// 固定副本「每日壁纸.扩展名」不参与匹配，避免被当成最新壁纸影响标题解析；
// 不用宽泛的「必应壁纸*」，避免误伤用户手工放进壁纸目录的同前缀文件
func bingWallpaperFiles() []string {
	dir := BingWallpaperDir()
	patterns := []string{
		filepath.Join(dir, BingWallpaperBaseName+".*"),
		filepath.Join(dir, BingWallpaperBaseName+"-*"),
	}
	files := make([]string, 0, 2)
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		for _, path := range matches {
			info, err := os.Stat(path)
			if err != nil || info.IsDir() {
				continue
			}
			if !allowedUploadExt[strings.ToLower(filepath.Ext(path))] {
				continue
			}
			files = append(files, path)
		}
	}
	return files
}

// EnsureBingWallpaper 供前台每天首次访问时兜底调用：
// 今天还没下载过当天壁纸就触发一次下载（内部有并发保护与失败重试间隔，不会每次请求都访问必应）；
// 已经下载过只确保固定副本存在。这样即使定时任务错过（进程晚启动、到点下载失败等），
// 打开首页时也能自动更新到当天壁纸。下载失败只记录日志，沿用已有图片，不影响页面返回
func EnsureBingWallpaper() {
	if BingWallpaperDownloadedToday() {
		ensureBingWallpaperDailyCopy()
		return
	}
	DownloadBingWallpaper()
}

// StartBingWallpaperScheduler 每天在固定整点触发一次壁纸下载；
// 到点没下载成功时（离线、接口异常等）当天内每隔 bingWallpaperRetryCheckInterval 重试一次，
// 直到成功或跨天，避免一整天都停留在旧壁纸。
// 与 EnsureBingWallpaper 的首次访问兜底互为补充：
// 机器长期不重启且无人访问时，靠这里的定时器把当天壁纸拉下来；
// 是否真的下载由 DownloadBingWallpaper 内部判断，重复触发是安全的
func StartBingWallpaperScheduler() {
	hour := bingWallpaperFetchHour
	for {
		now := time.Now()
		next := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
		if !next.After(now) {
			next = next.AddDate(0, 0, 1)
		}
		<-time.After(time.Until(next))
		DownloadBingWallpaper()
		for !BingWallpaperDownloadedToday() {
			day := time.Now().Format("20060102")
			<-time.After(bingWallpaperRetryCheckInterval)
			if time.Now().Format("20060102") != day {
				break
			}
			DownloadBingWallpaper()
		}
	}
}

// fetchBingWallpaperInfo 请求必应接口，获取当天壁纸的信息
func fetchBingWallpaperInfo() (bingWallpaperInfo, error) {
	req, err := http.NewRequest("GET", bingWallpaperApi, nil)
	if err != nil {
		return bingWallpaperInfo{}, err
	}
	req.Header.Add("User-Agent", bingWallpaperUserAgent)
	client := &http.Client{Timeout: bingWallpaperTimeout}
	res, err := client.Do(req)
	if err != nil {
		return bingWallpaperInfo{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return bingWallpaperInfo{}, fmt.Errorf("请求必应接口失败，状态码 %d", res.StatusCode)
	}
	var result struct {
		Images []bingWallpaperInfo `json:"images"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result); err != nil {
		return bingWallpaperInfo{}, err
	}
	if len(result.Images) == 0 {
		return bingWallpaperInfo{}, fmt.Errorf("必应接口没有返回壁纸信息")
	}
	info := result.Images[0]
	if info.Url == "" && info.Urlbase == "" {
		return bingWallpaperInfo{}, fmt.Errorf("必应接口返回的壁纸地址为空")
	}
	return info, nil
}

// bingWallpaperUrls 必应壁纸的候选地址：优先 4K 大图，失败时回落到接口返回的标准尺寸图
func bingWallpaperUrls(info bingWallpaperInfo) []string {
	urls := make([]string, 0, 2)
	if info.Urlbase != "" {
		urls = append(urls, bingWallpaperHost+info.Urlbase+"_UHD.jpg")
	}
	if info.Url != "" {
		urls = append(urls, bingWallpaperHost+info.Url)
	}
	return urls
}
