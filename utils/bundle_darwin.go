//go:build darwin

package utils

import (
	"os"
	"path/filepath"
	"strings"
)

// bundleDataDir 从 .app 包（DMG 安装版）启动时返回
// ~/Library/Application Support/Nav/data；普通二进制（便携版）返回空字符串。
//
// 安装版的可执行文件在 Nav.app/Contents/MacOS/nav 里，应用包可能是只读的，
// 而且升级时会整包替换，所以数据不能放在包内。
func bundleDataDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	// .app 可能通过符号链接启动，先解析成真实路径再判断
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if !strings.Contains(exe, ".app"+string(os.PathSeparator)+"Contents"+string(os.PathSeparator)+"MacOS"+string(os.PathSeparator)) {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "Application Support", "Nav", "data")
}
