package services

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func goBinary(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go не найден в PATH")
	}
	return path
}

func writeProfiles(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profiles.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLaunchDisabledWithoutProfiles(t *testing.T) {
	SetLaunchProfiles(nil)
	if LaunchEnabled() {
		t.Error("без профилей запуск должен быть отключён")
	}
	if _, _, err := StartProfile("anything"); err != ErrLaunchDisabled {
		t.Errorf("ожидали ErrLaunchDisabled, получили %v", err)
	}
	if err := LoadLaunchProfiles(""); err != nil || LaunchEnabled() {
		t.Error("пустой путь должен отключать запуск без ошибки")
	}
}

func TestLoadProfilesValidation(t *testing.T) {
	good := `[{"id":"go-version","name":"Версия Go","command":"go","args":["version"]}]`
	t.Cleanup(func() { SetLaunchProfiles(nil) })
	goBinary(t)

	if err := LoadLaunchProfiles(writeProfiles(t, good)); err != nil {
		t.Fatalf("корректный файл отклонён: %v", err)
	}
	if list := ListLaunchProfiles(); len(list) != 1 || list[0].ID != "go-version" {
		t.Fatalf("неверный список профилей: %+v", list)
	}

	bad := map[string]string{
		"плохой id":         `[{"id":"Bad ID","command":"go"}]`,
		"дубликат":          `[{"id":"a","command":"go"},{"id":"a","command":"go"}]`,
		"нет команды":       `[{"id":"a"}]`,
		"неизвестная cmd":   `[{"id":"a","command":"definitely-not-a-real-command-xyz"}]`,
		"относительный cwd": `[{"id":"a","command":"go","cwd":"relative/dir"}]`,
		"cwd не существует": `[{"id":"a","command":"go","cwd":"/definitely/not/here"}]`,
		"не JSON":           `not json`,
	}
	for name, content := range bad {
		if err := LoadLaunchProfiles(writeProfiles(t, content)); err == nil {
			t.Errorf("%s: файл должен отклоняться", name)
		}
	}
}

func TestProfilesHidePrivateFields(t *testing.T) {
	t.Cleanup(func() { SetLaunchProfiles(nil) })
	SetLaunchProfiles([]LaunchProfile{{ID: "p", Name: "P", Description: "d", Command: "/bin/secret", Args: []string{"--token=abc"}, Cwd: "/srv/private"}})

	info := ListLaunchProfiles()
	if len(info) != 1 || info[0].ID != "p" || info[0].Name != "P" {
		t.Fatalf("неверное описание: %+v", info)
	}
}

func TestStartUnknownProfile(t *testing.T) {
	t.Cleanup(func() { SetLaunchProfiles(nil) })
	SetLaunchProfiles([]LaunchProfile{{ID: "known", Command: "go"}})
	if _, _, err := StartProfile("../../etc/passwd"); err != ErrUnknownProfile {
		t.Errorf("ожидали ErrUnknownProfile, получили %v", err)
	}
	if _, _, err := StartProfile("python3 -c print(1)"); err != ErrUnknownProfile {
		t.Errorf("сырая команда вместо id должна отклоняться, получили %v", err)
	}
}

func TestStartKnownProfileRunsFixedCommand(t *testing.T) {
	t.Cleanup(func() { SetLaunchProfiles(nil) })
	path := goBinary(t)
	SetLaunchProfiles([]LaunchProfile{{ID: "go-version", Name: "v", Command: path, Args: []string{"version"}}})

	result, profile, err := StartProfile("go-version")
	if err != nil {
		t.Fatalf("запуск по профилю не удался: %v", err)
	}
	if result.PID <= 0 || profile.ID != "go-version" {
		t.Errorf("неверный результат: %+v %+v", result, profile)
	}
}

func TestLimitedBufferCapsOutput(t *testing.T) {
	var b limitedBuffer
	chunk := make([]byte, 40*1024)
	for i := 0; i < 5; i++ {
		if n, err := b.Write(chunk); err != nil || n != len(chunk) {
			t.Fatalf("Write вернул %d, %v", n, err)
		}
	}
	if b.Len() != maxCapturedOutputBytes {
		t.Errorf("буфер должен обрезаться до %d, получили %d", maxCapturedOutputBytes, b.Len())
	}
}
