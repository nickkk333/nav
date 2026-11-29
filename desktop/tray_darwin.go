//go:build darwin && cgo

package desktop

import (
	_ "embed"
	"os/exec"
	"time"

	"github.com/nickkk333/nav/logger"
)

// 菜单栏图标：PNG（macOS 的 systray 要求位图）
//
//go:embed icon.png
var icon []byte

// waitForShell macOS 菜单栏跟随登录会话创建，不需要额外等待
func waitForShell(timeout time.Duration) {}

// openURL 用系统默认浏览器打开地址
func openURL(url string) {
	if err := exec.Command("open", url).Start(); err != nil {
		logger.LogError("打开浏览器失败: %s", err)
	}
}
