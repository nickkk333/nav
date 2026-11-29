//go:build !windows && !darwin

package desktop

// AutostartEnabled 非桌面平台没有开机自启动项（由 systemd / Docker 管理）
func AutostartEnabled() bool { return false }

// SetAutostart 非桌面平台不做任何事
func SetAutostart(enabled bool) error { return nil }
