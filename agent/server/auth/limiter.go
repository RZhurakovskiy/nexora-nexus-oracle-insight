/* Ограничитель числа неудачных попыток входа */
package auth

import (
	"sync"
	"time"
)

const (
	maxFailures = 5
	failWindow  = 10 * time.Minute
	lockPeriod  = 10 * time.Minute
	/* Верхняя граница размера карты, чтобы поток разных адресов не раздул память */
	maxTrackedKeys = 10_000
)

type attempt struct {
	failures    int
	firstFailed time.Time
	lockedUntil time.Time
}

/* Блокирует ключ (адрес клиента) после серии неудачных попыток */
type LoginLimiter struct {
	mu       sync.Mutex
	now      func() time.Time
	attempts map[string]*attempt
}

func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{now: time.Now, attempts: make(map[string]*attempt)}
}

/* Можно ли сейчас пробовать войти с этого ключа */
func (l *LoginLimiter) Allowed(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.attempts[key]
	if !ok {
		return true
	}
	return !l.now().Before(a.lockedUntil)
}

/* Фиксирует неудачную попытку */
func (l *LoginLimiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if len(l.attempts) >= maxTrackedKeys {
		l.purgeLocked(now)
	}

	a, ok := l.attempts[key]
	if !ok || now.Sub(a.firstFailed) > failWindow {
		a = &attempt{firstFailed: now}
		l.attempts[key] = a
	}
	a.failures++
	if a.failures >= maxFailures {
		a.lockedUntil = now.Add(lockPeriod)
		a.failures = 0
		a.firstFailed = now
	}
}

/* Сбрасывает счётчик после успешного входа */
func (l *LoginLimiter) Success(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, key)
}

func (l *LoginLimiter) purgeLocked(now time.Time) {
	for key, a := range l.attempts {
		if now.After(a.lockedUntil) && now.Sub(a.firstFailed) > failWindow {
			delete(l.attempts, key)
		}
	}
}
