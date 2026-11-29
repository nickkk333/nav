//go:build windows || (darwin && cgo)

package desktop

import (
	"fmt"
	"time"

	"fyne.io/systray"

	"github.com/nickkk333/nav/logger"
)

// Available 当前平台是否提供系统托盘（Windows，以及带 cgo 构建的 macOS）
func Available() bool { return true }

// Run 在系统托盘 / 菜单栏显示图标，阻塞直到用户选择「退出」。
// 必须在主 goroutine 上调用：macOS 的菜单栏要求在主线程运行。
func Run(opts Options) {
	// 开机自启动时程序可能比桌面 shell 先起来，等它就绪再注册图标，避免整次运行都没有图标
	waitForShell(30 * time.Second)
	systray.Run(func() { onReady(opts) }, func() {})
}

// Quit 请求托盘退出（供系统信号处理调用，保证托盘图标能跟着一起消失）
func Quit() {
	systray.Quit()
}

func onReady(opts Options) {
	systray.SetIcon(icon)
	systray.SetTooltip("Nav " + opts.Version)

	openItem := systray.AddMenuItem("打开管理页面", opts.URL)
	autostartItem := systray.AddMenuItemCheckbox("开机自启动", "登录系统后自动启动 Nav", AutostartEnabled())
	systray.AddSeparator()
	versionItem := systray.AddMenuItem(fmt.Sprintf("Nav %s", opts.Version), "")
	versionItem.Disable()
	quitItem := systray.AddMenuItem("退出", "退出 Nav")

	go func() {
		for {
			select {
			case <-openItem.ClickedCh:
				openURL(opts.URL)
			case <-autostartItem.ClickedCh:
				toggleAutostart(autostartItem)
			case <-quitItem.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

// toggleAutostart 切换开机自启动；写入失败时保持原来的勾选状态
func toggleAutostart(item *systray.MenuItem) {
	enable := !item.Checked()
	if err := SetAutostart(enable); err != nil {
		logger.LogError("设置开机自启动失败: %s", err)
		return
	}
	if enable {
		item.Check()
		logger.LogInfo("已开启开机自启动")
		return
	}
	item.Uncheck()
	logger.LogInfo("已关闭开机自启动")
}
