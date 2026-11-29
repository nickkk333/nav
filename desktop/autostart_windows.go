//go:build windows

package desktop

import (
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	// autostartRegKey 开机自启动写在这里（HKCU 下的 Run 项，不需要管理员权限）
	autostartRegKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	// autostartValueName 注册表值名，卸载时按这个名字清理
	autostartValueName = "Nav"
)

// autostartCommand 返回写入注册表的启动命令：当前可执行文件 + 当前启动参数（比如 -port）
func autostartCommand() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	parts := []string{windowsQuote(exe)}
	for _, arg := range os.Args[1:] {
		parts = append(parts, windowsQuote(arg))
	}
	return strings.Join(parts, " "), nil
}

// windowsQuote 按 Windows 命令行规则给参数加引号，只有含空格 / 制表符时才加。
// 不能用 fmt 的 %q：那是 Go 语法转义，会把路径里的反斜杠写成 \\，注册表里的启动命令会失效。
func windowsQuote(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t") {
		return arg
	}
	return `"` + arg + `"`
}

// AutostartEnabled 是否已经写入开机自启动项
func AutostartEnabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartRegKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	value, _, err := key.GetStringValue(autostartValueName)
	return err == nil && value != ""
}

// SetAutostart 开启 / 关闭开机自启动
func SetAutostart(enabled bool) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartRegKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if !enabled {
		if err := key.DeleteValue(autostartValueName); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	command, err := autostartCommand()
	if err != nil {
		return err
	}
	return key.SetStringValue(autostartValueName, command)
}
