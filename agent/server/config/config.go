/* Конфигурация сервера: адрес прослушивания, разрешённые Origin/Host, файл профилей запуска */
package config

import (
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

/* Настройки безопасности и запуска сервера, читаются из переменных окружения */
type Config struct {
	/* Адрес прослушивания. По умолчанию только loopback: 127.0.0.1 */
	BindAddr string
	Port     string
	/* Origin-ы браузера, которым разрешено обращаться к API (например адрес Vite или панели) */
	AllowedOrigins []string
	/* Имена хостов, допустимые в заголовке Host (защита от DNS rebinding) */
	AllowedHosts []string
	/* Путь к JSON-файлу с профилями запуска процессов. Пусто = запуск процессов отключён */
	LaunchProfilesPath string
	/* Время жизни сессии */
	SessionTTL time.Duration
	/* Сколько дней хранить хронологию для разбора момента. 0 = хронология выключена */
	TimelineDays int
}

const (
	defaultBindAddr   = "127.0.0.1"
	defaultOrigins    = "http://localhost:5173,http://127.0.0.1:5173"
	defaultSessionTTL = 12 * time.Hour
	defaultTimelineDays = 7
)

/* Читает конфигурацию из окружения. Безопасные значения по умолчанию: только localhost */
func Load(defaultPort string) Config {
	bind := strings.TrimSpace(os.Getenv("NEXORA_BIND_ADDR"))
	if bind == "" {
		bind = defaultBindAddr
	}

	port := strings.TrimSpace(os.Getenv("NEXORA_PORT"))
	if port == "" {
		port = defaultPort
	}

	originsRaw := os.Getenv("NEXORA_ALLOWED_ORIGINS")
	if strings.TrimSpace(originsRaw) == "" {
		originsRaw = defaultOrigins
	}

	hosts := []string{"localhost", "127.0.0.1", "::1"}
	if bind != "0.0.0.0" && bind != "::" && bind != "" {
		hosts = append(hosts, bind)
	}
	hosts = append(hosts, splitList(os.Getenv("NEXORA_ALLOWED_HOSTS"))...)

	ttl := defaultSessionTTL
	if raw := strings.TrimSpace(os.Getenv("NEXORA_SESSION_TTL_HOURS")); raw != "" {
		if hours, err := strconv.Atoi(raw); err == nil && hours > 0 && hours <= 24*30 {
			ttl = time.Duration(hours) * time.Hour
		}
	}

	timelineDays := defaultTimelineDays
	if raw := strings.TrimSpace(os.Getenv("NEXORA_TIMELINE_DAYS")); raw != "" {
		if days, err := strconv.Atoi(raw); err == nil && days >= 0 && days <= 365 {
			timelineDays = days
		}
	}

	return Config{
		BindAddr:           bind,
		Port:               port,
		AllowedOrigins:     normalizeOrigins(splitList(originsRaw)),
		AllowedHosts:       lowerAll(hosts),
		LaunchProfilesPath: strings.TrimSpace(os.Getenv("NEXORA_LAUNCH_PROFILES")),
		SessionTTL:         ttl,
		TimelineDays:       timelineDays,
	}
}

/* Возвращает true, если адрес прослушивания доступен только с этой машины */
func (c Config) IsLoopbackBind() bool {
	ip := net.ParseIP(strings.Trim(c.BindAddr, "[]"))
	if ip != nil {
		return ip.IsLoopback()
	}
	return strings.EqualFold(c.BindAddr, "localhost")
}

/* Адрес для net.Listen/http.Server */
func (c Config) ListenAddress() string {
	return net.JoinHostPort(strings.Trim(c.BindAddr, "[]"), c.Port)
}

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func lowerAll(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, strings.ToLower(strings.Trim(item, "[]")))
	}
	return out
}

/* Приводит Origin к виду "схема://хост[:порт]" без завершающего слэша */
func normalizeOrigins(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, strings.ToLower(strings.TrimRight(item, "/")))
	}
	return out
}
