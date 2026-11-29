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
	// startupApprovedRegKey Windows「启动」开关的状态，首字节为奇数表示被禁用：
	// 在任务管理器「启动」里关掉后，Run 项仍然存在，但系统不会再自动启动
	startupApprovedRegKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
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

// AutostartEnabled 是否已经写入开机自启动项，且没有被 Windows「启动」开关禁用
func AutostartEnabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartRegKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	value, _, err := key.GetStringValue(autostartValueName)
	if err != nil || value == "" {
		return false
	}
	return !startupApprovedDisabled()
}

// startupApprovedDisabled 判断系统「启动」开关是否把 Nav 关掉了
// （StartupApproved 里没有这个值表示启用；首字节为奇数表示禁用，偶数为启用）
func startupApprovedDisabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, startupApprovedRegKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	state, _, err := key.GetBinaryValue(autostartValueName)
	if err != nil || len(state) == 0 {
		return false
	}
	return state[0]&1 == 1
}

// clearStartupApproved 删掉系统「启动」开关里记录的状态，恢复为默认的启用；
// 键或值不存在时直接忽略（没被禁用过就不会有这个值）
func clearStartupApproved() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, startupApprovedRegKey, registry.SET_VALUE)
	if err != nil {
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	defer key.Close()
	if err := key.DeleteValue(autostartValueName); err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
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
		return clearStartupApproved()
	}
	command, err := autostartCommand()
	if err != nil {
		return err
	}
	if err := key.SetStringValue(autostartValueName, command); err != nil {
		return err
	}
	// 勾选时顺手清掉禁用标记：用户在任务管理器里关掉过也能重新生效
	return clearStartupApproved()
}
