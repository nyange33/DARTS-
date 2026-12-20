package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/nyange33/darts/internal/files"
	"github.com/nyange33/darts/internal/store"
)

// PickAndUploadLogo открывает системный диалог и читает файл в Go.
// Так путь с кириллицей и крупное фото не проходят через строку окна.
func (a *App) PickAndUploadLogo() (st store.Settings, err error) {
	defer recoverBound("PickAndUploadLogo", &err)
	if a.ctx == nil {
		return store.Settings{}, errors.New("окно ещё не готово")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Выберите знак",
		Filters: []runtime.FileFilter{
			{DisplayName: "Картинки", Pattern: "*.png;*.jpg;*.jpeg;*.webp"},
		},
	})
	if err != nil {
		writeCrashLog("PickAndUploadLogo", err)
		return store.Settings{}, errors.New("не удалось открыть выбор файла")
	}
	if path == "" {
		return a.Settings()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return store.Settings{}, errors.New("не удалось прочитать файл")
	}
	name := filepath.Base(path)
	prepared, ext, err := files.Prepare(name, raw)
	if err != nil {
		return store.Settings{}, err
	}
	err = a.upload("/api/shop/logo", "logo"+ext, prepared, &st)
	return st, err
}
