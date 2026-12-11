/* Сервисы для запуска и мониторинга процессов по заранее заданным профилям */
package services

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	runningProcesses = make(map[int32]*exec.Cmd)
	procMutex        = sync.RWMutex{}
)

/* Предел накопленного вывода запущенного процесса, чтобы он не съел память */
const maxCapturedOutputBytes = 64 * 1024

var (
	ErrLaunchDisabled = errors.New("запуск процессов отключён: не задан файл профилей (NEXORA_LAUNCH_PROFILES)")
	ErrUnknownProfile = errors.New("профиль запуска не найден")
)

/* Структура для хранения результата запуска процесса */
type ProcessLaunchResult struct {
	PID   int32
	Msg   string
	Error error
}

/* Буфер с ограничением размера: лишние данные отбрасываются */
type limitedBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if room := maxCapturedOutputBytes - b.buf.Len(); room > 0 {
		if len(p) > room {
			b.buf.Write(p[:room])
		} else {
			b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *limitedBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Len()
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

/* Извлекает номер порта из аргументов команды */
/* Возвращает строку с номером порта или пустую строку если порт не найден */
func extractPortFromArgs(args []string) string {
	if len(args) == 0 {
		return ""
	}

	last := args[len(args)-1]
	if port, err := strconv.Atoi(last); err == nil && port >= 1024 && port <= 65535 {
		return strconv.Itoa(port)
	}

	for _, arg := range args {
		if strings.HasPrefix(arg, "--port=") {
			portStr := strings.TrimPrefix(arg, "--port=")
			if port, err := strconv.Atoi(portStr); err == nil && port >= 1024 && port <= 65535 {
				return portStr
			}
		}
	}
	return ""
}

/*
Запускает процесс по профилю. Команда, аргументы и рабочая папка берутся из профиля,
клиент выбирает только его идентификатор.
*/
func StartProfile(profileID string) (*ProcessLaunchResult, *LaunchProfile, error) {
	if !LaunchEnabled() {
		return nil, nil, ErrLaunchDisabled
	}
	profile, ok := findProfile(profileID)
	if !ok {
		return nil, nil, ErrUnknownProfile
	}

	cmd := exec.Command(profile.Command, profile.Args...)
	if profile.Cwd != "" {
		cmd.Dir = profile.Cwd
	}

	stdout := &limitedBuffer{}
	stderr := &limitedBuffer{}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("не удалось запустить: %w", err)
	}

	pid := int32(cmd.Process.Pid)

	procMutex.Lock()
	runningProcesses[pid] = cmd
	procMutex.Unlock()

	port := extractPortFromArgs(profile.Args)

	go monitorProcess(cmd, pid, profile.ID, port, stdout, stderr)

	msg := fmt.Sprintf("Процесс запущен по профилю %q (PID=%d). Статус проверяется в фоне.", profile.ID, pid)
	if port != "" {
		msg = fmt.Sprintf("Процесс запущен по профилю %q (PID=%d). Ожидается сервер на порту %s. Статус проверяется в фоне.", profile.ID, pid, port)
	}

	return &ProcessLaunchResult{PID: pid, Msg: msg}, &profile, nil
}

/* Мониторит запущенный процесс, проверяет доступность порта если указан и логирует результат завершения */
func monitorProcess(cmd *exec.Cmd, pid int32, profileID, port string, stdout, stderr *limitedBuffer) {
	defer func() {
		procMutex.Lock()
		delete(runningProcesses, pid)
		procMutex.Unlock()
	}()

	time.Sleep(500 * time.Millisecond)

	if port != "" {
		addr := "127.0.0.1:" + port
		conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond)
		if err != nil {
			log.Printf("Процесс PID=%d (профиль %s) запущен, но порт %s недоступен: %v", pid, profileID, port, err)
		} else {
			conn.Close()
			log.Printf("Процесс PID=%d (профиль %s) работает на порту %s", pid, profileID, port)
		}
	}

	err := cmd.Wait()
	exitStatus := "успешно"
	if err != nil {
		exitStatus = fmt.Sprintf("с ошибкой: %v", err)
	}

	log.Printf("Процесс завершён PID=%d (профиль %s) → %s", pid, profileID, exitStatus)
	if stderr.Len() > 0 {
		log.Printf("stderr PID=%d: %s", pid, strings.TrimSpace(stderr.String()))
	}
	if stdout.Len() > 0 {
		log.Printf("stdout PID=%d: %s", pid, strings.TrimSpace(stdout.String()))
	}
}
