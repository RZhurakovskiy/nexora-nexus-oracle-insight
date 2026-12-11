/* Защитный слой HTTP: проверка Host и Origin, строгий CORS, обязательный JSON, лимит тела запроса */
package middleware

import (
	"mime"
	"net"
	"net/http"
	"strings"
)

/* Максимальный размер тела запроса */
const maxBodyBytes = 1 << 20

type SecurityOptions struct {
	/* Origin-ы браузера, которым разрешён доступ к API, например "http://localhost:5173" */
	AllowedOrigins []string
	/* Допустимые имена хоста в заголовке Host, без порта */
	AllowedHosts []string
}

type security struct {
	origins map[string]bool
	hosts   map[string]bool
}

func newSecurity(options SecurityOptions) *security {
	s := &security{origins: map[string]bool{}, hosts: map[string]bool{}}
	for _, origin := range options.AllowedOrigins {
		s.origins[strings.ToLower(strings.TrimRight(origin, "/"))] = true
	}
	for _, host := range options.AllowedHosts {
		s.hosts[strings.ToLower(strings.Trim(host, "[]"))] = true
	}
	return s
}

/* Возвращает функцию проверки Origin для WebSocket: пустой Origin (не браузер) допускается, остальные только из списка */
func OriginChecker(options SecurityOptions) func(r *http.Request) bool {
	s := newSecurity(options)
	return func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		return origin == "" || s.origins[strings.ToLower(origin)]
	}
}

/*
Оборачивает обработчик в защитный слой.

Порядок проверок:
 1. Host из списка (защита от DNS rebinding: чужой сайт не сможет достучаться до localhost под своим именем)
 2. Origin, если он есть, должен быть в списке (чужие сайты получают 403, в том числе на предзапросе)
 3. Предзапрос OPTIONS обрабатывается здесь
 4. Запросы с телом (POST и т.п.) обязаны иметь Content-Type: application/json, иначе браузер мог бы
    отправить «простой» кросс-сайтовый запрос без предзапроса
 5. Размер тела ограничен
*/
func Security(options SecurityOptions) func(http.Handler) http.Handler {
	s := newSecurity(options)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !s.hosts[hostname(r.Host)] {
				http.Error(w, "Недопустимый заголовок Host", http.StatusForbidden)
				return
			}

			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "no-store")

			origin := r.Header.Get("Origin")
			if origin != "" {
				if !s.origins[strings.ToLower(origin)] {
					http.Error(w, "Origin не разрешён", http.StatusForbidden)
					return
				}
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Add("Vary", "Origin")
			}

			if r.Method == http.MethodOptions {
				if origin != "" {
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
					w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
					w.Header().Set("Access-Control-Max-Age", "600")
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}

			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				if !isJSON(r.Header.Get("Content-Type")) {
					http.Error(w, "Нужен Content-Type: application/json", http.StatusUnsupportedMediaType)
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
			}

			next.ServeHTTP(w, r)
		})
	}
}

func isJSON(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && mediaType == "application/json"
}

/* Выделяет имя хоста из значения заголовка Host (с портом или без, в том числе IPv6) */
func hostname(hostHeader string) string {
	host := strings.ToLower(strings.TrimSpace(hostHeader))
	if h, _, err := net.SplitHostPort(host); err == nil {
		return strings.Trim(h, "[]")
	}
	return strings.Trim(host, "[]")
}
