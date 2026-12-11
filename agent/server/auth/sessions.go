/* Сессии и одноразовые WebSocket-билеты в памяти процесса */
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"sync"
	"time"
)

/* Время жизни одноразового билета для WebSocket */
const ticketTTL = 30 * time.Second

/* Данные авторизованного пользователя */
type Session struct {
	Login   string
	Role    Role
	Expires time.Time
}

type ticket struct {
	session Session
	expires time.Time
}

/* Хранит сессии и билеты. Сами токены не хранятся: в карте лежит только их SHA-256 */
type SessionManager struct {
	mu       sync.Mutex
	ttl      time.Duration
	now      func() time.Time
	sessions map[[32]byte]Session
	tickets  map[[32]byte]ticket
}

func NewSessionManager(ttl time.Duration) *SessionManager {
	return &SessionManager{
		ttl:      ttl,
		now:      time.Now,
		sessions: make(map[[32]byte]Session),
		tickets:  make(map[[32]byte]ticket),
	}
}

func randomToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func tokenKey(token string) [32]byte {
	return sha256.Sum256([]byte(token))
}

/* Создаёт сессию и возвращает токен и время истечения */
func (m *SessionManager) Create(login string, role Role) (string, time.Time, error) {
	token, err := randomToken()
	if err != nil {
		return "", time.Time{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.purgeLocked()

	expires := m.now().Add(m.ttl)
	m.sessions[tokenKey(token)] = Session{Login: login, Role: role, Expires: expires}
	return token, expires, nil
}

/* Возвращает сессию по токену, если она действует */
func (m *SessionManager) Lookup(token string) (Session, bool) {
	if token == "" {
		return Session{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	session, ok := m.sessions[tokenKey(token)]
	if !ok {
		return Session{}, false
	}
	if !m.now().Before(session.Expires) {
		delete(m.sessions, tokenKey(token))
		return Session{}, false
	}
	return session, true
}

/* Завершает сессию */
func (m *SessionManager) Revoke(token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, tokenKey(token))
}

/* Выдаёт одноразовый билет для подключения WebSocket: браузер не умеет слать заголовки при WS-рукопожатии */
func (m *SessionManager) IssueTicket(session Session) (string, error) {
	value, err := randomToken()
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.purgeLocked()
	m.tickets[tokenKey(value)] = ticket{session: session, expires: m.now().Add(ticketTTL)}
	return value, nil
}

/* Принимает билет ровно один раз */
func (m *SessionManager) ConsumeTicket(value string) (Session, bool) {
	if value == "" {
		return Session{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	key := tokenKey(value)
	found, ok := m.tickets[key]
	if !ok {
		return Session{}, false
	}
	delete(m.tickets, key)
	if !m.now().Before(found.expires) || !m.now().Before(found.session.Expires) {
		return Session{}, false
	}
	return found.session, true
}

func (m *SessionManager) purgeLocked() {
	now := m.now()
	for key, session := range m.sessions {
		if !now.Before(session.Expires) {
			delete(m.sessions, key)
		}
	}
	for key, t := range m.tickets {
		if !now.Before(t.expires) {
			delete(m.tickets, key)
		}
	}
}
