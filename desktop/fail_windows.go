//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"github.com/nyange33/darts/internal/config"
)

func reportStartError(err error) {
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("MessageBoxW")
	title, _ := syscall.UTF16PtrFromString("DARTS")
	text := config.ConnectionErrorText(err, config.Load())
	body, _ := syscall.UTF16PtrFromString(text)
	proc.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x10)
}
