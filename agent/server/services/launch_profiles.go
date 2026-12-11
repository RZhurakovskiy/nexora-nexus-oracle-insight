/* Профили запуска: единственный способ запустить процесс через HTTP API */
package services

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sync"
)

/*
Профиль задаётся владельцем сервера в JSON-файле и никогда не принимается от клиента:
клиент передаёт только идентификатор профиля. Команда, аргументы и рабочая папка фиксированы.
*/
type LaunchProfile struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Command     string   `json:"command"`
	Args        []string `json:"args"`
	Cwd         string   `json:"cwd"`
}

/* Публичное описание профиля для клиента: без команды, аргументов и путей */
type LaunchProfileInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

var (
	profilesMu     sync.RWMutex
	launchProfiles = map[string]LaunchProfile{}
	profileOrder   []string

	profileIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
)

/* Загружает и проверяет профили из JSON-файла. Пустой путь отключает запуск процессов */
func LoadLaunchProfiles(path string) error {
	if path == "" {
		SetLaunchProfiles(nil)
		return nil
	}

	if err := checkProfilesFileMode(path); err != nil {
		return err
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("не удалось прочитать файл профилей: %w", err)
	}

	var profiles []LaunchProfile
	if err := json.Unmarshal(raw, &profiles); err != nil {
		return fmt.Errorf("файл профилей: неверный JSON: %w", err)
	}

	validated, err := validateProfiles(profiles)
	if err != nil {
		return err
	}
	SetLaunchProfiles(validated)
	return nil
}

/* На Unix файл профилей не должен быть доступен на запись всем: это граница доверия */
func checkProfilesFileMode(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("файл профилей: %w", err)
	}
	if info.Mode().Perm()&0o002 != 0 {
		return fmt.Errorf("файл профилей %s доступен на запись всем пользователям; выполните chmod o-w", path)
	}
	return nil
}

func validateProfiles(profiles []LaunchProfile) ([]LaunchProfile, error) {
	seen := map[string]bool{}
	out := make([]LaunchProfile, 0, len(profiles))

	for _, profile := range profiles {
		if !profileIDPattern.MatchString(profile.ID) {
			return nil, fmt.Errorf("профиль %q: id должен быть из строчных латинских букв, цифр, '-' и '_' (до 64 символов)", profile.ID)
		}
		if seen[profile.ID] {
			return nil, fmt.Errorf("профиль %q указан дважды", profile.ID)
		}
		seen[profile.ID] = true

		if profile.Name == "" {
			profile.Name = profile.ID
		}
		if profile.Command == "" {
			return nil, fmt.Errorf("профиль %q: не задана команда", profile.ID)
		}

		resolved, err := exec.LookPath(profile.Command)
		if err != nil {
			return nil, fmt.Errorf("профиль %q: команда %q не найдена: %w", profile.ID, profile.Command, err)
		}
		/* Полный путь фиксируется один раз при загрузке, чтобы подмена PATH позже ничего не меняла */
		profile.Command = resolved

		if profile.Cwd != "" {
			if !filepath.IsAbs(profile.Cwd) {
				return nil, fmt.Errorf("профиль %q: cwd должен быть абсолютным путём", profile.ID)
			}
			info, err := os.Stat(profile.Cwd)
			if err != nil || !info.IsDir() {
				return nil, fmt.Errorf("профиль %q: cwd %q не существует или не папка", profile.ID, profile.Cwd)
			}
		}

		out = append(out, profile)
	}
	return out, nil
}

/* Заменяет набор профилей (используется при загрузке и в тестах) */
func SetLaunchProfiles(profiles []LaunchProfile) {
	profilesMu.Lock()
	defer profilesMu.Unlock()
	launchProfiles = make(map[string]LaunchProfile, len(profiles))
	profileOrder = profileOrder[:0]
	for _, profile := range profiles {
		launchProfiles[profile.ID] = profile
		profileOrder = append(profileOrder, profile.ID)
	}
}

/* Список профилей для клиента */
func ListLaunchProfiles() []LaunchProfileInfo {
	profilesMu.RLock()
	defer profilesMu.RUnlock()
	out := make([]LaunchProfileInfo, 0, len(profileOrder))
	for _, id := range profileOrder {
		profile := launchProfiles[id]
		out = append(out, LaunchProfileInfo{ID: profile.ID, Name: profile.Name, Description: profile.Description})
	}
	return out
}

/* Есть ли хотя бы один профиль, то есть включён ли запуск процессов */
func LaunchEnabled() bool {
	profilesMu.RLock()
	defer profilesMu.RUnlock()
	return len(launchProfiles) > 0
}

func findProfile(id string) (LaunchProfile, bool) {
	profilesMu.RLock()
	defer profilesMu.RUnlock()
	profile, ok := launchProfiles[id]
	return profile, ok
}
