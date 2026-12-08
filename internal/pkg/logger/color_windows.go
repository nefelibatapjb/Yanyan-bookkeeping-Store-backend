//go:build windows

package logger

import "syscall"

// initWindowsConsole 开启 Windows 控制台的 ANSI 颜色支持
func initWindowsConsole() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	proc := kernel32.NewProc("SetConsoleMode")
	handle, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE)
	if err != nil {
		return
	}

	var mode uint32
	err = syscall.GetConsoleMode(handle, &mode)
	if err != nil {
		return
	}

	// 开启 ENABLE_VIRTUAL_TERMINAL_PROCESSING (0x0004)
	mode |= 0x0004
	_, _, _ = proc.Call(uintptr(handle), uintptr(mode))
}
