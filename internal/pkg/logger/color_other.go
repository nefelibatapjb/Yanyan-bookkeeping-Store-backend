//go:build !windows

package logger

// initWindowsConsole 在非 Windows 平台空实现
func initWindowsConsole() {
	// 非 Windows 平台原生支持 ANSI 颜色，无需处理
}
