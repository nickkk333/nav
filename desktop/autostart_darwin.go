//go:build darwin

package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// launchAgentLabel LaunchAgent 的标识，同时也是 plist 文件名
const launchAgentLabel = "com.nickkk333.nav"

// launchAgentPath 开机自启动的 plist 路径：~/Library/LaunchAgents/com.nickkk333.nav.plist
func launchAgentPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", launchAgentLabel+".plist"), nil
}

// xmlEscape 转义 plist 里 <string> 内的特殊字符
func xmlEscape(s string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return replacer.Replace(s)
}

// AutostartEnabled 是否已经写入 LaunchAgent
func AutostartEnabled() bool {
	path, err := launchAgentPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// SetAutostart 开启 / 关闭开机自启动（写入或删除 LaunchAgent，下次登录生效）
func SetAutostart(enabled bool) error {
	path, err := launchAgentPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := append([]string{exe}, os.Args[1:]...)
	var programArguments strings.Builder
	for _, arg := range args {
		fmt.Fprintf(&programArguments, "        <string>%s</string>\n", xmlEscape(arg))
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>%s</string>
    <key>ProgramArguments</key>
    <array>
%s    </array>
    <key>RunAtLoad</key>
    <true/>
</dict>
</plist>
`, launchAgentLabel, programArguments.String())
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(plist), 0o644)
}
