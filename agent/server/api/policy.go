/* Политика доступа к маршрутам: кто что может вызывать */
package api

import (
	"net/http"
	"strings"

	"github.com/RZhurakovskiy/agent/server/auth"
)

/* Маршруты, которые меняют состояние системы или данные: только администратор (любой метод) */
var adminOnlyPaths = map[string]bool{
	"/api/kill-process-by-id": true,
	"/api/start-processes":    true,
	"/api/clear-metrics":      true,
	"/api/start-recording":    true,
	"/api/stop-recording":     true,
	"/api/alerts/acknowledge": true,
	"/api/users":              true,
}

/* Маршруты с чтением (GET) для любого пользователя и изменением (остальные методы) только для администратора */
var adminOnPostPaths = map[string]bool{
	"/api/alerts/thresholds": true,
	"/api/monitoring-status": true,
}

/*
AccessPolicy определяет уровень доступа. Всё, что не указано явно, требует входа (viewer):
забытый маршрут по умолчанию закрыт, а не открыт.
*/
func AccessPolicy(r *http.Request) auth.Access {
	path := r.URL.Path

	switch {
	case path == "/api/version" && r.Method == http.MethodGet,
		path == "/api/auth/status" && r.Method == http.MethodGet,
		path == "/api/auth/login",
		path == "/api/auth/setup":
		return auth.AccessPublic
	case strings.HasPrefix(path, "/ws/"):
		return auth.AccessWebSocket
	case adminOnlyPaths[path]:
		return auth.AccessAdmin
	case adminOnPostPaths[path] && r.Method != http.MethodGet:
		return auth.AccessAdmin
	default:
		return auth.AccessViewer
	}
}
