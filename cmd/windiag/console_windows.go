//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

const (
	cpUTF8                         = 65001
	enableVirtualTerminalProcess   = 0x0004
	enableVirtualTerminalInput     = 0x0200
	stdOutputHandle                = ^uintptr(11 - 1) // -11
	stdInputHandle                 = ^uintptr(10 - 1) // -10
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procSetConsoleOutputCP = kernel32.NewProc("SetConsoleOutputCP")
	procSetConsoleCP       = kernel32.NewProc("SetConsoleCP")
	procGetStdHandle       = kernel32.NewProc("GetStdHandle")
	procGetConsoleMode     = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode     = kernel32.NewProc("SetConsoleMode")
)

// initPlatformConsole enables UTF-8 codepage and VT100 escape processing on Windows CMD/PowerShell.
func initPlatformConsole() {
	_, _, _ = procSetConsoleOutputCP.Call(uintptr(cpUTF8))
	_, _, _ = procSetConsoleCP.Call(uintptr(cpUTF8))

	outH, _, _ := procGetStdHandle.Call(stdOutputHandle)
	if outH != 0 && outH != ^uintptr(0) {
		var mode uint32
		if r, _, _ := procGetConsoleMode.Call(outH, uintptr(unsafe.Pointer(&mode))); r != 0 {
			mode |= enableVirtualTerminalProcess
			_, _, _ = procSetConsoleMode.Call(outH, uintptr(mode))
		}
	}

	inH, _, _ := procGetStdHandle.Call(stdInputHandle)
	if inH != 0 && inH != ^uintptr(0) {
		var mode uint32
		if r, _, _ := procGetConsoleMode.Call(inH, uintptr(unsafe.Pointer(&mode))); r != 0 {
			mode |= enableVirtualTerminalInput
			_, _, _ = procSetConsoleMode.Call(inH, uintptr(mode))
		}
	}
}
