//go:build windows

package desktop

import (
	_ "embed"
	"os/exec"

	"github.com/nickkk333/nav/logger"
)

// 托盘图标：沿用前端 favicon（ICO 格式，Windows 托盘要求）
//
//go:embed icon.ico
var icon []byte

// openURL 用系统默认浏览器打开地址；rundll32 不会像 cmd /c start 那样闪现控制台窗口
func openURL(url string) {
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start(); err != nil {
		logger.LogError("打开浏览器失败: %s", err)
	}
}
