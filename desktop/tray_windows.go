//go:build windows

package desktop

import (
	_ "embed"
	"os/exec"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/nickkk333/nav/logger"
)

// 托盘图标：沿用前端 favicon（ICO 格式，Windows 托盘要求）
//
//go:embed icon.ico
var icon []byte

var procFindWindow = windows.NewLazySystemDLL("user32.dll").NewProc("FindWindowW")

// waitForShell 等任务栏（explorer）的通知区域就绪后再注册托盘图标。
// 开机自启动时程序可能先于 explorer 起来，这时 Shell_NotifyIcon 会失败，
// 整个运行期间都不会出现图标，所以这里最多等 timeout。
func waitForShell(timeout time.Duration) {
	name, err := windows.UTF16PtrFromString("Shell_TrayWnd")
	if err != nil {
		return
	}
	deadline := time.Now().Add(timeout)
	for {
		if hwnd, _, _ := procFindWindow.Call(0, uintptr(unsafe.Pointer(name)), 0); hwnd != 0 {
			return
		}
		if time.Now().After(deadline) {
			logger.LogInfo("等待任务栏就绪超时，仍尝试注册托盘图标")
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// openURL 用系统默认浏览器打开地址；rundll32 不会像 cmd /c start 那样闪现控制台窗口
func openURL(url string) {
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start(); err != nil {
		logger.LogError("打开浏览器失败: %s", err)
	}
}
