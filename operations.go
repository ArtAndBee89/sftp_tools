package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sftp-gui/internal/client"
	"sftp-gui/internal/updater"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// ---------- Обновление приложения ----------
func checkForUpdates() {
	dialog.ShowInformation("Обновление", "Проверка наличия обновлений...", mainWindow)
	go func() {
		info, err := updater.CheckLatest()
		if err != nil {
			fyne.Do(func() {
				dialog.ShowError(fmt.Errorf("ошибка проверки обновления: %v", err), mainWindow)
			})
			return
		}
		latest := strings.TrimPrefix(info.TagName, "v")
		current := strings.TrimPrefix(appVersion, "v")
		if latest == current || !updater.NewerThan(current, latest) {
			fyne.Do(func() {
				dialog.ShowInformation("Обновление", "Установлена последняя версия ("+appVersion+")", mainWindow)
			})
			return
		}
		dialog.ShowConfirm("Доступно обновление",
			fmt.Sprintf("Текущая версия: %s\nДоступна: %s\n\nСкачать и установить?", appVersion, info.TagName),
			func(ok bool) {
				if !ok {
					return
				}
				performUpdate(info)
			}, mainWindow)
	}()
}

func performUpdate(info *updater.ReleaseInfo) {
	assetURL, err := info.FindAsset()
	if err != nil {
		dialog.ShowError(err, mainWindow)
		return
	}
	// скачиваем в директорию запуска с суффиксом .new
	exePath, err := os.Executable()
	if err != nil {
		dialog.ShowError(fmt.Errorf("не удалось определить путь к приложению: %v", err), mainWindow)
		return
	}
	newPath := exePath + ".new"
	statusWin := appInstance.NewWindow("Обновление")
	statusLabel := widget.NewLabel("Скачивание обновления...")
	statusWin.SetContent(statusLabel)
	statusWin.Resize(fyne.NewSize(320, 80))
	statusWin.Show()

	go func() {
		if err := updater.Download(assetURL, newPath); err != nil {
			fyne.Do(func() {
				statusWin.Close()
				dialog.ShowError(err, mainWindow)
			})
			return
		}
		// на Windows нельзя заменить работающий exe — удаляем старый и переименовываем
		backupPath := exePath + ".old"
		_ = os.Remove(backupPath)
		if err := os.Rename(exePath, backupPath); err != nil {
			fyne.Do(func() {
				statusWin.Close()
				dialog.ShowError(fmt.Errorf("не удалось заменить файл: %v", err), mainWindow)
			})
			return
		}
		if err := os.Rename(newPath, exePath); err != nil {
			os.Rename(backupPath, exePath) // откат
			fyne.Do(func() {
				statusWin.Close()
				dialog.ShowError(fmt.Errorf("не удалось установить обновление: %v", err), mainWindow)
			})
			return
		}
		fyne.Do(func() {
			statusWin.Close()
			dialog.ShowInformation("Обновление", "Обновление установлено. Перезапустите приложение.", mainWindow)
		})
	}()
}

// ---------- Сортировка ----------
func sortItems(items []client.Item) {
	sort.SliceStable(items, func(i, j int) bool {
		// папки всегда первыми
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		cmp := 0
		switch sortField {
		case "size":
			cmp = cmpInt64(items[i].Size, items[j].Size)
		case "date":
			cmp = cmpString(items[i].ModTime, items[j].ModTime)
		default:
			cmp = cmpString(strings.ToLower(items[i].Name), strings.ToLower(items[j].Name))
		}
		if cmp == 0 {
			cmp = cmpString(strings.ToLower(items[i].Name), strings.ToLower(items[j].Name))
		}
		if !sortAsc {
			cmp = -cmp
		}
		return cmp < 0
	})
}

func cmpString(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// ---------- Удаление выбранных элементов ----------
func deleteSelectedItems() {
	if cli == nil || len(selectedIds) == 0 {
		return
	}
	type delItem struct {
		path string
		dir  bool
		name string
	}
	var items []delItem
	for i, it := range currentItems {
		if selectedIds[i] {
			items = append(items, delItem{
				path: filepath.Join(currentDir, it.Name),
				dir:  it.IsDir,
				name: it.Name,
			})
		}
	}
	if len(items) == 0 {
		return
	}
	msg := fmt.Sprintf("Удалить %d выбранных элементов?", len(items))
	dialog.ShowConfirm("Подтверждение", msg,
		func(ok bool) {
			if !ok {
				return
			}
			go func() {
				for _, it := range items {
					var err error
					if it.dir {
						err = cli.RemoveDir(it.path)
					} else {
						err = cli.Remove(it.path)
					}
					if err != nil {
						fyne.Do(func() {
							dialog.ShowError(fmt.Errorf("ошибка удаления «%s»: %v", it.name, err), mainWindow)
						})
						return
					}
				}
				fyne.Do(func() {
					loadDir(currentDir)
				})
			}()
		}, mainWindow)
}

func showNewFolderDialog() {
	entry := widget.NewEntry()
	dialog.ShowCustomConfirm("Новая папка", "Создать", "Отмена", entry,
		func(ok bool) {
			if !ok || entry.Text == "" {
				return
			}
			path := filepath.Join(currentDir, entry.Text)
			go func() {
				if err := cli.Mkdir(path); err != nil {
					fyne.Do(func() {
						dialog.ShowError(fmt.Errorf("ошибка создания папки: %v", err), mainWindow)
					})
					return
				}
				fyne.Do(func() {
					loadDir(currentDir)
				})
			}()
		}, mainWindow)
}

func showNewFileDialog() {
	entry := widget.NewEntry()
	entry.SetText("new_file.txt")
	dialog.ShowCustomConfirm("Новый файл", "Создать", "Отмена", entry,
		func(ok bool) {
			if !ok || entry.Text == "" {
				return
			}
			path := filepath.Join(currentDir, entry.Text)
			go func() {
				if err := cli.CreateEmptyFile(path); err != nil {
					fyne.Do(func() {
						dialog.ShowError(fmt.Errorf("ошибка создания файла: %v", err), mainWindow)
					})
					return
				}
				fyne.Do(func() {
					loadDir(currentDir)
				})
			}()
		}, mainWindow)
}

func showRenameDialog(oldPath string) {
	entry := widget.NewEntry()
	entry.SetText(filepath.Base(oldPath))
	dialog.ShowCustomConfirm("Переименовать", "Переименовать", "Отмена", entry,
		func(ok bool) {
			if !ok || entry.Text == "" {
				return
			}
			newName := entry.Text
			newPath := filepath.Join(filepath.Dir(oldPath), newName)
			if newPath == oldPath {
				return
			}
			go func() {
				if err := cli.Rename(oldPath, newPath); err != nil {
					fyne.Do(func() {
						dialog.ShowError(fmt.Errorf("ошибка переименования: %v", err), mainWindow)
					})
					return
				}
				fyne.Do(func() {
					loadDir(currentDir)
				})
			}()
		}, mainWindow)
}

// ---------- Загрузка на сервер ----------
func showUploadDialog() {
	var paths []string
	var d dialog.Dialog

	var showNext func()
	showNext = func() {
		d = dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				return
			}
			if reader == nil {
				startUpload(paths)
				return
			}
			paths = append(paths, reader.URI().Path())
			reader.Close()
			dialog.ShowConfirm("Добавить ещё?", "Выбрать ещё один файл?",
				func(ok bool) {
					if ok {
						showNext()
					} else {
						startUpload(paths)
					}
				}, mainWindow)
		}, mainWindow)
		d.(*dialog.FileDialog).SetConfirmText("Загрузить")
		d.Show()
	}

	showNext()
}

func startUpload(paths []string) {
	go func() {
		for _, lp := range paths {
			rp := filepath.Join(currentDir, filepath.Base(lp))
			if err := cli.Upload(lp, rp); err != nil {
				fyne.Do(func() {
					dialog.ShowError(fmt.Errorf("ошибка загрузки %s: %v", filepath.Base(lp), err), mainWindow)
				})
				return
			}
		}
		fyne.Do(func() {
			loadDir(currentDir)
			dialog.ShowInformation("Успех", fmt.Sprintf("Загружено %d файлов", len(paths)), mainWindow)
		})
	}()
}

// ---------- Скачивание одного или нескольких файлов ----------
func downloadFile(remotePath string) {
	dialog.ShowFolderOpen(func(list fyne.ListableURI, err error) {
		if err != nil || list == nil {
			return
		}
		localPath := filepath.Join(list.Path(), filepath.Base(remotePath))
		go func() {
			data, err := cli.ReadFile(remotePath)
			if err != nil {
				fyne.Do(func() {
					dialog.ShowError(err, mainWindow)
				})
				return
			}
			if err := os.WriteFile(localPath, data, 0644); err != nil {
				fyne.Do(func() {
					dialog.ShowError(fmt.Errorf("запись файла: %v", err), mainWindow)
				})
				return
			}
			fyne.Do(func() {
				dialog.ShowInformation("Успех", "Файл скачан", mainWindow)
			})
		}()
	}, mainWindow)
}

func downloadMultiple(basePath string, items []client.Item) {
	dialog.ShowFolderOpen(func(list fyne.ListableURI, err error) {
		if err != nil || list == nil {
			return
		}
		localDir := list.Path()
		go func() {
			for _, it := range items {
				data, err := cli.ReadFile(filepath.Join(basePath, it.Name))
				if err != nil {
					fyne.Do(func() {
						dialog.ShowError(fmt.Errorf("%s: %v", it.Name, err), mainWindow)
					})
					return
				}
				if err := os.WriteFile(filepath.Join(localDir, it.Name), data, 0644); err != nil {
					fyne.Do(func() {
						dialog.ShowError(fmt.Errorf("%s: %v", it.Name, err), mainWindow)
					})
					return
				}
			}
			fyne.Do(func() {
				dialog.ShowInformation("Успех", fmt.Sprintf("Скачано %d файлов", len(items)), mainWindow)
			})
		}()
	}, mainWindow)
}