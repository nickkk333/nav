// Package desktop 提供桌面端（Windows / macOS）的系统托盘菜单与开机自启动设置。
// 非桌面平台编译成空实现（见 tray_stub.go / autostart_stub.go），不影响 Linux 服务端部署。
package desktop

// Options 托盘菜单需要的运行时信息
type Options struct {
	// URL 打开管理页面的地址
	URL string
	// Version 构建版本号，显示在托盘菜单里
	Version string
}
