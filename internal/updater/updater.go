package updater

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// RepoOwner и RepoName — репозиторий на GitHub.
const (
	RepoOwner = "ArtAndBee89"
	RepoName  = "sftp_tools"
)

// ReleaseInfo описывает ответ GitHub API на запрос последнего релиза.
type ReleaseInfo struct {
	TagName string `json:"tag_name"`
	Name    string `json:"name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// AssetName возвращает ожидаемое имя бинарника для текущей ОС и архитектуры.
func AssetName() string {
	switch runtime.GOOS {
	case "windows":
		return "sftp-gui.exe"
	default:
		return "sftp-gui"
	}
}

// CheckLatest запрашивает информацию о последнем релизе из GitHub API.
func CheckLatest() (*ReleaseInfo, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", RepoOwner, RepoName)
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("ошибка запроса к GitHub: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("в репозитории ещё нет релизов")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub ответил кодом %d", resp.StatusCode)
	}
	var info ReleaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, fmt.Errorf("ошибка разбора ответа: %v", err)
	}
	return &info, nil
}

// FindAsset возвращает URL для скачивания нужного бинарника из релиза.
func (r *ReleaseInfo) FindAsset() (string, error) {
	assetName := AssetName()
	for _, a := range r.Assets {
		if strings.EqualFold(a.Name, assetName) {
			return a.BrowserDownloadURL, nil
		}
	}
	return "", fmt.Errorf("в релизе %s не найден файл %q", r.TagName, assetName)
}

// Download скачивает файл по url и сохраняет в destPath.
func Download(url, destPath string) error {
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("ошибка скачивания: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("скачивание ответило кодом %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return fmt.Errorf("не удалось создать директорию: %v", err)
	}
	out, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("не удалось создать файл: %v", err)
	}
	defer out.Close()
	if _, err := io.Copy(out, resp.Body); err != nil {
		return fmt.Errorf("ошибка записи файла: %v", err)
	}
	return nil
}

// NewerThan сравнивает версии вида "v1.2.3". Разные префиксы игнорируются.
func NewerThan(current, latest string) bool {
	cur := trimVersion(current)
	lat := trimVersion(latest)
	// простое лексикографическое сравнение (работает для семантических версий равной длины)
	return lat > cur
}

func trimVersion(v string) string {
	v = strings.TrimPrefix(v, "v")
	parts := strings.SplitN(v, ".", 3)
	for i := range parts {
		if len(parts[i]) < 4 {
			parts[i] = strings.Repeat("0", 4-len(parts[i])) + parts[i]
		}
	}
	return strings.Join(parts, ".")
}