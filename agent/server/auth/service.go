/* Сервис авторизации: первичная настройка, вход, выход, билеты WebSocket, создание пользователей */
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

/* Уровень доступа к маршруту */
type Access int

const (
	/* Без авторизации: вход, первичная настройка, версия */
	AccessPublic Access = iota
	/* Любой авторизованный пользователь (admin или viewer) */
	AccessViewer
	/* Только администратор */
	AccessAdmin
	/* WebSocket: одноразовый билет вместо заголовка Authorization */
	AccessWebSocket
)

/* Определяет уровень доступа для запроса */
type Policy func(r *http.Request) Access

type contextKey struct{}

/* Возвращает сессию, которую Middleware положил в контекст запроса */
func SessionFromContext(ctx context.Context) (Session, bool) {
	session, ok := ctx.Value(contextKey{}).(Session)
	return session, ok
}

type Service struct {
	store    UserStore
	sessions *SessionManager
	limiter  *LoginLimiter

	setupMu   sync.Mutex
	setupCode string
	/* Хеш-пустышка: проверка пароля для несуществующего логина занимает столько же времени */
	dummyHash string
}

func NewService(store UserStore, sessions *SessionManager, limiter *LoginLimiter) (*Service, error) {
	dummy, err := HashPassword("nexora-timing-equalizer")
	if err != nil {
		return nil, err
	}
	service := &Service{store: store, sessions: sessions, limiter: limiter, dummyHash: dummy}

	count, err := store.Count()
	if err != nil {
		return nil, err
	}
	if count == 0 {
		code, err := generateSetupCode()
		if err != nil {
			return nil, err
		}
		service.setupCode = code
	}
	return service, nil
}

/* Код первичной настройки. Пустая строка, если пользователи уже есть */
func (s *Service) SetupCode() string {
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	return s.setupCode
}

/* Код выводится в консоль агента, чтобы создать первого администратора мог только тот, кто видит консоль */
func generateSetupCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	raw := make([]byte, 10)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	out := make([]byte, len(raw))
	for i, b := range raw {
		out[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(out), nil
}

/* ---------- Middleware ---------- */

/* Проверяет авторизацию по политике доступа до передачи запроса дальше */
func (s *Service) Middleware(policy Policy) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}

			switch policy(r) {
			case AccessPublic:
				next.ServeHTTP(w, r)
			case AccessWebSocket:
				session, ok := s.sessions.ConsumeTicket(r.URL.Query().Get("ticket"))
				if !ok {
					writeError(w, http.StatusUnauthorized, "Нужен действующий билет WebSocket")
					return
				}
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contextKey{}, session)))
			case AccessAdmin:
				session, ok := s.sessionFromRequest(r)
				if !ok {
					writeError(w, http.StatusUnauthorized, "Требуется вход")
					return
				}
				if session.Role != RoleAdmin {
					writeError(w, http.StatusForbidden, "Недостаточно прав: нужна роль admin")
					return
				}
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contextKey{}, session)))
			default:
				session, ok := s.sessionFromRequest(r)
				if !ok {
					writeError(w, http.StatusUnauthorized, "Требуется вход")
					return
				}
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contextKey{}, session)))
			}
		})
	}
}

func bearerToken(r *http.Request) string {
	header := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(header) > len(prefix) && strings.EqualFold(header[:len(prefix)], prefix) {
		return strings.TrimSpace(header[len(prefix):])
	}
	return ""
}

func (s *Service) sessionFromRequest(r *http.Request) (Session, bool) {
	return s.sessions.Lookup(bearerToken(r))
}

/* ---------- Обработчики ---------- */

type tokenResponse struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
	Login     string `json:"login"`
	Role      Role   `json:"role"`
}

/* GET /api/auth/status: нужна ли первичная настройка */
func (s *Service) Status(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Используйте GET")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"setupRequired": s.SetupCode() != ""})
}

/* POST /api/auth/setup: создаёт первого администратора по коду из консоли агента */
func (s *Service) Setup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Используйте POST")
		return
	}

	key := clientKey(r)
	if !s.limiter.Allowed(key) {
		writeError(w, http.StatusTooManyRequests, "Слишком много попыток. Подождите несколько минут")
		return
	}

	var req struct {
		SetupCode string `json:"setupCode"`
		Login     string `json:"login"`
		Password  string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Неверный JSON")
		return
	}

	s.setupMu.Lock()
	defer s.setupMu.Unlock()

	if s.setupCode == "" {
		writeError(w, http.StatusConflict, "Первичная настройка уже выполнена")
		return
	}
	if subtle.ConstantTimeCompare([]byte(strings.ToUpper(strings.TrimSpace(req.SetupCode))), []byte(s.setupCode)) != 1 {
		s.limiter.Fail(key)
		writeError(w, http.StatusForbidden, "Неверный код настройки. Он выводится в консоли агента")
		return
	}

	login := NormalizeLogin(req.Login)
	if err := ValidateLogin(login); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := ValidatePassword(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	hash, err := HashPassword(req.Password)
	if err != nil {
		log.Printf("Ошибка хеширования пароля: %v", err)
		writeError(w, http.StatusInternalServerError, "Внутренняя ошибка")
		return
	}
	user, err := s.store.Create(login, hash, RoleAdmin)
	if err != nil {
		log.Printf("Ошибка создания администратора: %v", err)
		writeError(w, http.StatusInternalServerError, "Не удалось создать пользователя")
		return
	}

	s.setupCode = ""
	s.limiter.Success(key)
	log.Printf("Создан первый администратор %q", user.Login)
	s.respondWithSession(w, user)
}

/* POST /api/auth/login */
func (s *Service) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Используйте POST")
		return
	}

	key := clientKey(r)
	if !s.limiter.Allowed(key) {
		writeError(w, http.StatusTooManyRequests, "Слишком много попыток. Подождите несколько минут")
		return
	}

	var req struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Неверный JSON")
		return
	}
	if len(req.Password) > MaxPasswordLength*4 {
		s.limiter.Fail(key)
		writeError(w, http.StatusUnauthorized, "Неверный логин или пароль")
		return
	}

	user, err := s.store.FindByLogin(NormalizeLogin(req.Login))
	hash := s.dummyHash
	if err == nil {
		hash = user.PasswordHash
	} else if !errors.Is(err, ErrUserNotFound) {
		log.Printf("Ошибка поиска пользователя: %v", err)
		writeError(w, http.StatusInternalServerError, "Внутренняя ошибка")
		return
	}

	passwordOK := VerifyPassword(req.Password, hash)
	if err != nil || !passwordOK {
		s.limiter.Fail(key)
		writeError(w, http.StatusUnauthorized, "Неверный логин или пароль")
		return
	}

	s.limiter.Success(key)
	s.respondWithSession(w, user)
}

func (s *Service) respondWithSession(w http.ResponseWriter, user *User) {
	token, expires, err := s.sessions.Create(user.Login, user.Role)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Не удалось создать сессию")
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse{
		Token:     token,
		ExpiresAt: expires.UTC().Format(time.RFC3339),
		Login:     user.Login,
		Role:      user.Role,
	})
}

/* POST /api/auth/logout */
func (s *Service) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Используйте POST")
		return
	}
	s.sessions.Revoke(bearerToken(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

/* GET /api/auth/me */
func (s *Service) Me(w http.ResponseWriter, r *http.Request) {
	session, ok := SessionFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Требуется вход")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"login": session.Login, "role": session.Role})
}

/* POST /api/auth/ws-ticket: одноразовый билет для WebSocket на 30 секунд */
func (s *Service) WebSocketTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Используйте POST")
		return
	}
	session, ok := SessionFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Требуется вход")
		return
	}
	value, err := s.sessions.IssueTicket(session)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Не удалось выдать билет")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ticket":           value,
		"expiresInSeconds": int(ticketTTL.Seconds()),
	})
}

/* POST /api/users: администратор создаёт пользователя. Открытой саморегистрации нет */
func (s *Service) CreateUser(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Используйте POST")
		return
	}

	var req struct {
		Login    string `json:"login"`
		Password string `json:"password"`
		Role     Role   `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Неверный JSON")
		return
	}
	if req.Role == "" {
		req.Role = RoleViewer
	}
	if !req.Role.Valid() {
		writeError(w, http.StatusBadRequest, "Роль: admin или viewer")
		return
	}

	login := NormalizeLogin(req.Login)
	if err := ValidateLogin(login); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := ValidatePassword(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	hash, err := HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Внутренняя ошибка")
		return
	}
	user, err := s.store.Create(login, hash, req.Role)
	if errors.Is(err, ErrUserExists) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		log.Printf("Ошибка создания пользователя: %v", err)
		writeError(w, http.StatusInternalServerError, "Не удалось создать пользователя")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"login": user.Login, "role": user.Role})
}

/* Создаёт пользователя напрямую в хранилище: для команды add-user в консоли агента */
func (s *Service) CreateUserDirect(login, password string, role Role) error {
	login = NormalizeLogin(login)
	if err := ValidateLogin(login); err != nil {
		return err
	}
	if err := ValidatePassword(password); err != nil {
		return err
	}
	if !role.Valid() {
		return errors.New("роль: admin или viewer")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	_, err = s.store.Create(login, hash, role)
	return err
}

/* ---------- Вспомогательное ---------- */

/* Адрес клиента берётся только из соединения. Заголовки X-Forwarded-For не учитываются: их присылает сам клиент */
func clientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"message": message})
}
