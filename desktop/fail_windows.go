//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/nyange33/darts/internal/config"
)

func reportStartError(err error) {
	cfg := config.Load()
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("MessageBoxW")
	title, _ := syscall.UTF16PtrFromString("DARTS")
	text := fmt.Sprintf("Не удалось открыть базу.\n\n%s\n\nПроверь config.env рядом с программой.\nСейчас: пользователь %s, пароль %s, база %s, порт %s.\nЕсли пользователь уже есть со старым паролем, в psql: ALTER USER %s WITH PASSWORD '%s';", err.Error(), cfg.User, cfg.Password, cfg.Name, cfg.Port, cfg.User, cfg.Password)
	body, _ := syscall.UTF16PtrFromString(text)
	proc.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x10)
}
