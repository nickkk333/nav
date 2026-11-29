//go:build !windows && !(darwin && cgo)

package desktop

// Available 非桌面平台没有系统托盘（Linux 服务端部署走 systemd / Docker 管理）
func Available() bool { return false }

// Run 非桌面平台不做任何事，仅阻塞保持服务常驻
func Run(opts Options) { select {} }

// Quit 非桌面平台没有托盘需要退出
func Quit() {}
