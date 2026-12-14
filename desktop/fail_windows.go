//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

func reportStartError(err error) {
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("MessageBoxW")
	title, _ := syscall.UTF16PtrFromString("Поток")
	body, _ := syscall.UTF16PtrFromString("Не удалось открыть базу.\n\n" + err.Error() + "\n\nНужен PostgreSQL на этом компьютере: пользователь darts, пароль darts, база darts, порт 5432.")
	proc.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x10)
}
