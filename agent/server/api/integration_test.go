package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RZhurakovskiy/agent/server/auth"
	"github.com/RZhurakovskiy/agent/server/config"
	"github.com/RZhurakovskiy/agent/server/services"
)

/* Хранилище пользователей в памяти: тесты не требуют SQLite и CGO */
type memoryStore struct {
	mu    sync.Mutex
	users map[string]*auth.User
}

func (m *memoryStore) Count() (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.users), nil
}

func (m *memoryStore) Create(login, hash string, role auth.Role) (*auth.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[login]; ok {
		return nil, auth.ErrUserExists
	}
	user := &auth.User{ID: int64(len(m.users) + 1), Login: login, PasswordHash: hash, Role: role}
	m.users[login] = user
	return user, nil
}

func (m *memoryStore) FindByLogin(login string) (*auth.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if user, ok := m.users[login]; ok {
		return user, nil
	}
	return nil, auth.ErrUserNotFound
}

type testServer struct {
	handler http.Handler
	service *auth.Service
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	services.SetLaunchProfiles(nil)
	cfg := config.Config{
		AllowedOrigins: []string{"http://localhost:5173"},
		AllowedHosts:   []string{"localhost", "127.0.0.1"},
		SessionTTL:     time.Hour,
	}
	service, err := auth.NewService(&memoryStore{users: map[string]*auth.User{}}, auth.NewSessionManager(time.Hour), auth.NewLoginLimiter())
	if err != nil {
		t.Fatal(err)
	}
	return &testServer{handler: BuildHandler(cfg, service), service: service}
}

func (s *testServer) do(method, path, token, body string, extra map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = "localhost:8080"
	req.RemoteAddr = "127.0.0.1:50000"
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec
}

func tokenFrom(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var payload struct{ Token string }
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil || payload.Token == "" {
		t.Fatalf("в ответе нет токена: код %d, тело %s", rec.Code, rec.Body.String())
	}
	return payload.Token
}

/* Создаёт администратора через первичную настройку и возвращает его токен */
func (s *testServer) setupAdmin(t *testing.T) string {
	t.Helper()
	code := s.service.SetupCode()
	rec := s.do("POST", "/api/auth/setup", "", `{"setupCode":"`+code+`","login":"Roman","password":"very-long-password"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("первичная настройка: код %d, тело %s", rec.Code, rec.Body.String())
	}
	return tokenFrom(t, rec)
}

func TestProtectedRoutesRequireLogin(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/system-info"},
		{"GET", "/api/processes"},
		{"GET", "/api/export/processes"},
		{"POST", "/api/kill-process-by-id"},
		{"POST", "/api/start-processes"},
		{"POST", "/api/clear-metrics"},
		{"GET", "/api/launch-profiles"},
		{"GET", "/api/неизвестный-маршрут"},
	} {
		body := ""
		if tc.method == "POST" {
			body = "{}"
		}
		if got := s.do(tc.method, tc.path, "", body, nil).Code; got != http.StatusUnauthorized {
			t.Errorf("%s %s без входа: ожидали 401, получили %d", tc.method, tc.path, got)
		}
		if got := s.do(tc.method, tc.path, "forged-token", body, nil).Code; got != http.StatusUnauthorized {
			t.Errorf("%s %s с поддельным токеном: ожидали 401, получили %d", tc.method, tc.path, got)
		}
	}
}

func TestPublicRoutesAreOpen(t *testing.T) {
	s := newTestServer(t)
	rec := s.do("GET", "/api/auth/status", "", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"setupRequired":true`) {
		t.Errorf("status: код %d, тело %s", rec.Code, rec.Body.String())
	}
}

func TestSetupFlow(t *testing.T) {
	s := newTestServer(t)

	if code := s.do("POST", "/api/auth/setup", "", `{"setupCode":"WRONGCODE","login":"roman","password":"very-long-password"}`, nil).Code; code != http.StatusForbidden {
		t.Errorf("неверный код настройки: ожидали 403, получили %d", code)
	}
	if code := s.do("POST", "/api/auth/setup", "", `{"setupCode":"`+s.service.SetupCode()+`","login":"roman","password":"short"}`, nil).Code; code != http.StatusBadRequest {
		t.Errorf("короткий пароль: ожидали 400, получили %d", code)
	}

	token := s.setupAdmin(t)

	if s.service.SetupCode() != "" {
		t.Error("после создания администратора код настройки должен гаснуть")
	}
	if code := s.do("POST", "/api/auth/setup", "", `{"setupCode":"ANYTHING","login":"second","password":"very-long-password"}`, nil).Code; code != http.StatusConflict {
		t.Errorf("повторная настройка: ожидали 409, получили %d", code)
	}
	if rec := s.do("GET", "/api/auth/me", token, "", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"roman"`) {
		t.Errorf("me: код %d, тело %s", rec.Code, rec.Body.String())
	}
}

func TestLoginAndLogout(t *testing.T) {
	s := newTestServer(t)
	s.setupAdmin(t)

	if code := s.do("POST", "/api/auth/login", "", `{"login":"roman","password":"wrong-password-here"}`, nil).Code; code != http.StatusUnauthorized {
		t.Errorf("неверный пароль: ожидали 401, получили %d", code)
	}
	if code := s.do("POST", "/api/auth/login", "", `{"login":"nobody","password":"wrong-password-here"}`, nil).Code; code != http.StatusUnauthorized {
		t.Errorf("неизвестный логин: ожидали 401, получили %d", code)
	}

	rec := s.do("POST", "/api/auth/login", "", `{"login":"ROMAN","password":"very-long-password"}`, nil)
	token := tokenFrom(t, rec)
	if s.do("GET", "/api/auth/me", token, "", nil).Code != http.StatusOK {
		t.Error("токен после входа должен работать")
	}
	s.do("POST", "/api/auth/logout", token, "{}", nil)
	if s.do("GET", "/api/auth/me", token, "", nil).Code != http.StatusUnauthorized {
		t.Error("токен после выхода должен перестать работать")
	}
}

func TestLoginRateLimit(t *testing.T) {
	s := newTestServer(t)
	s.setupAdmin(t)

	var last int
	for i := 0; i < 8; i++ {
		last = s.do("POST", "/api/auth/login", "", `{"login":"roman","password":"wrong-password-here"}`, nil).Code
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("после серии неудач ожидали 429, получили %d", last)
	}
	if code := s.do("POST", "/api/auth/login", "", `{"login":"roman","password":"very-long-password"}`, nil).Code; code != http.StatusTooManyRequests {
		t.Errorf("во время блокировки даже верный пароль не принимается, получили %d", code)
	}
}

func TestRolesViewerCannotMutate(t *testing.T) {
	s := newTestServer(t)
	admin := s.setupAdmin(t)

	if code := s.do("POST", "/api/users", admin, `{"login":"viewer1","password":"another-long-password","role":"viewer"}`, nil).Code; code != http.StatusCreated {
		t.Fatalf("создание пользователя администратором: ожидали 201, получили %d", code)
	}
	viewer := tokenFrom(t, s.do("POST", "/api/auth/login", "", `{"login":"viewer1","password":"another-long-password"}`, nil))

	for _, tc := range []struct{ method, path string }{
		{"POST", "/api/kill-process-by-id"},
		{"POST", "/api/start-processes"},
		{"POST", "/api/clear-metrics"},
		{"POST", "/api/start-recording"},
		{"POST", "/api/alerts/thresholds"},
		{"POST", "/api/monitoring-status"},
		{"POST", "/api/users"},
	} {
		if got := s.do(tc.method, tc.path, viewer, "{}", nil).Code; got != http.StatusForbidden {
			t.Errorf("viewer: %s %s ожидали 403, получили %d", tc.method, tc.path, got)
		}
	}
	if code := s.do("GET", "/api/launch-profiles", viewer, "", nil).Code; code != http.StatusOK {
		t.Errorf("viewer должен читать профили, получили %d", code)
	}
}

func TestAdminPassesButActionsStayGuarded(t *testing.T) {
	s := newTestServer(t)
	admin := s.setupAdmin(t)

	/* PID 0 отклоняется самим обработчиком до любого вызова kill: в тесте ничего не завершается */
	if code := s.do("POST", "/api/kill-process-by-id", admin, `{"pid":0}`, nil).Code; code != http.StatusBadRequest {
		t.Errorf("admin kill pid=0: ожидали 400, получили %d", code)
	}
	/* Профили не заданы: запуск отключён, а не «любая команда» */
	if code := s.do("POST", "/api/start-processes", admin, `{"profileId":"x"}`, nil).Code; code != http.StatusForbidden {
		t.Errorf("запуск без профилей: ожидали 403, получили %d", code)
	}
	/* Старый формат запроса с сырой командой больше не даёт запуск */
	if code := s.do("POST", "/api/start-processes", admin, `{"command":"python3","args":"-c print(1)"}`, nil).Code; code == http.StatusOK {
		t.Error("сырая команда от клиента не должна запускаться")
	}
}

func TestDriveByAttacksAreBlocked(t *testing.T) {
	s := newTestServer(t)
	admin := s.setupAdmin(t)

	evil := map[string]string{"Origin": "https://evil.example"}
	if code := s.do("POST", "/api/kill-process-by-id", admin, `{"pid":1}`, evil).Code; code != http.StatusForbidden {
		t.Errorf("запрос с чужого Origin даже с токеном: ожидали 403, получили %d", code)
	}
	if code := s.do("OPTIONS", "/api/kill-process-by-id", "", "", evil).Code; code != http.StatusForbidden {
		t.Errorf("предзапрос с чужого Origin: ожидали 403, получили %d", code)
	}

	rebinding := map[string]string{"Host": "attacker.example:8080"}
	req := httptest.NewRequest("GET", "/api/version", nil)
	req.Host = "attacker.example:8080"
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("DNS rebinding (чужой Host): ожидали 403, получили %d", rec.Code)
	}
	_ = rebinding

	/* «Простой» запрос без предзапроса: text/plain */
	req = httptest.NewRequest("POST", "/api/kill-process-by-id", strings.NewReader(`{"pid":1}`))
	req.Host = "localhost:8080"
	req.Header.Set("Content-Type", "text/plain")
	rec = httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: ожидали 415, получили %d", rec.Code)
	}
}

func TestWebSocketTicketFlow(t *testing.T) {
	s := newTestServer(t)
	admin := s.setupAdmin(t)

	if code := s.do("GET", "/ws/cpu", "", "", nil).Code; code != http.StatusUnauthorized {
		t.Errorf("WS без билета: ожидали 401, получили %d", code)
	}
	if code := s.do("GET", "/ws/cpu?ticket=forged", "", "", nil).Code; code != http.StatusUnauthorized {
		t.Errorf("WS с поддельным билетом: ожидали 401, получили %d", code)
	}
	/* Токен сессии в роли билета не годится */
	if code := s.do("GET", "/ws/cpu?ticket="+admin, "", "", nil).Code; code != http.StatusUnauthorized {
		t.Errorf("токен сессии вместо билета: ожидали 401, получили %d", code)
	}

	rec := s.do("POST", "/api/auth/ws-ticket", admin, "{}", nil)
	var payload struct{ Ticket string }
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil || payload.Ticket == "" {
		t.Fatalf("билет не выдан: %d %s", rec.Code, rec.Body.String())
	}

	first := s.do("GET", "/ws/cpu?ticket="+payload.Ticket, "", "", nil).Code
	if first == http.StatusUnauthorized {
		t.Error("действующий билет должен пройти проверку авторизации (дальше ждётся Upgrade)")
	}
	if second := s.do("GET", "/ws/cpu?ticket="+payload.Ticket, "", "", nil).Code; second != http.StatusUnauthorized {
		t.Errorf("повторное использование билета: ожидали 401, получили %d", second)
	}
}

func TestAccessPolicyDefaultsToClosed(t *testing.T) {
	for path, want := range map[string]auth.Access{
		"/api/version":            auth.AccessPublic,
		"/api/auth/login":         auth.AccessPublic,
		"/api/auth/setup":         auth.AccessPublic,
		"/api/kill-process-by-id": auth.AccessAdmin,
		"/api/start-processes":    auth.AccessAdmin,
		"/api/clear-metrics":      auth.AccessAdmin,
		"/api/users":              auth.AccessAdmin,
		"/ws/processes":           auth.AccessWebSocket,
		"/api/что-то-новое":       auth.AccessViewer,
		"/api/export/metrics":     auth.AccessViewer,
	} {
		req := httptest.NewRequest("GET", path, nil)
		if path == "/api/kill-process-by-id" || path == "/api/start-processes" || path == "/api/clear-metrics" || path == "/api/users" {
			req.Method = "POST"
		}
		if got := AccessPolicy(req); got != want {
			t.Errorf("%s: получили %v, ожидали %v", path, got, want)
		}
	}
	get := httptest.NewRequest("GET", "/api/monitoring-status", nil)
	post := httptest.NewRequest("POST", "/api/monitoring-status", nil)
	if AccessPolicy(get) != auth.AccessViewer || AccessPolicy(post) != auth.AccessAdmin {
		t.Error("monitoring-status: GET для viewer, POST только для admin")
	}
}
