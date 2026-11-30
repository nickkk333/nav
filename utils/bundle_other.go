//go:build !darwin

package utils

// bundleDataDir 非 macOS 平台没有 .app 包，数据目录继续跟着可执行文件走
func bundleDataDir() string { return "" }
