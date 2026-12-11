package auth

import (
	"strings"
	"testing"
	"time"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "pbkdf2-sha256$600000$") {
		t.Fatalf("неожиданный формат хеша: %s", hash)
	}
	if !VerifyPassword("correct horse battery", hash) {
		t.Error("верный пароль не прошёл проверку")
	}
	if VerifyPassword("wrong password!!", hash) {
		t.Error("неверный пароль прошёл проверку")
	}
	other, _ := HashPassword("correct horse battery")
	if other == hash {
		t.Error("соль должна быть случайной: два хеша одного пароля совпали")
	}
}

func TestVerifyPasswordRejectsMalformed(t *testing.T) {
	for _, bad := range []string{"", "plain", "a$b$c$d", "pbkdf2-sha256$0$AA$AA", "pbkdf2-sha256$x$AA$AA", "pbkdf2-sha256$600000$!!$!!"} {
		if VerifyPassword("whatever-long-password", bad) {
			t.Errorf("повреждённый хеш %q принят", bad)
		}
	}
}

func TestValidation(t *testing.T) {
	if ValidateLogin("ab") == nil || ValidateLogin("Admin User") == nil || ValidateLogin("-bad") == nil {
		t.Error("плохие логины должны отклоняться")
	}
	if ValidateLogin("roman.z-1") != nil {
		t.Error("нормальный логин отклонён")
	}
	if NormalizeLogin("  Roman ") != "roman" {
		t.Error("логин должен приводиться к нижнему регистру")
	}
	if ValidatePassword("short") == nil || ValidatePassword(strings.Repeat("a", MaxPasswordLength+1)) == nil {
		t.Error("слишком короткий и слишком длинный пароли должны отклоняться")
	}
	if ValidatePassword("long-enough-password") != nil {
		t.Error("нормальный пароль отклонён")
	}
}

func TestSessionLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	manager := NewSessionManager(time.Hour)
	manager.now = func() time.Time { return now }

	token, _, err := manager.Create("roman", RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	if session, ok := manager.Lookup(token); !ok || session.Login != "roman" || session.Role != RoleAdmin {
		t.Fatalf("сессия не найдена или неверна: %+v", session)
	}
	if _, ok := manager.Lookup(token + "x"); ok {
		t.Error("чужой токен принят")
	}

	now = now.Add(2 * time.Hour)
	if _, ok := manager.Lookup(token); ok {
		t.Error("просроченная сессия принята")
	}

	fresh, _, _ := manager.Create("roman", RoleAdmin)
	manager.Revoke(fresh)
	if _, ok := manager.Lookup(fresh); ok {
		t.Error("завершённая сессия принята")
	}
}

func TestTicketIsSingleUseAndExpires(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	manager := NewSessionManager(time.Hour)
	manager.now = func() time.Time { return now }
	session := Session{Login: "roman", Role: RoleViewer, Expires: now.Add(time.Hour)}

	ticket, _ := manager.IssueTicket(session)
	if _, ok := manager.ConsumeTicket(ticket); !ok {
		t.Fatal("свежий билет не принят")
	}
	if _, ok := manager.ConsumeTicket(ticket); ok {
		t.Error("билет принят повторно")
	}

	expired, _ := manager.IssueTicket(session)
	now = now.Add(time.Minute)
	if _, ok := manager.ConsumeTicket(expired); ok {
		t.Error("просроченный билет принят")
	}
	if _, ok := manager.ConsumeTicket(""); ok {
		t.Error("пустой билет принят")
	}
}

func TestLoginLimiterLocksAndRecovers(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	limiter := NewLoginLimiter()
	limiter.now = func() time.Time { return now }

	for i := 0; i < maxFailures; i++ {
		if !limiter.Allowed("1.2.3.4") {
			t.Fatalf("заблокировано слишком рано, попытка %d", i)
		}
		limiter.Fail("1.2.3.4")
	}
	if limiter.Allowed("1.2.3.4") {
		t.Error("после серии неудач адрес должен блокироваться")
	}
	if !limiter.Allowed("5.6.7.8") {
		t.Error("другой адрес блокироваться не должен")
	}

	now = now.Add(lockPeriod + time.Second)
	if !limiter.Allowed("1.2.3.4") {
		t.Error("блокировка должна сниматься по времени")
	}

	limiter.Fail("9.9.9.9")
	limiter.Success("9.9.9.9")
	for i := 0; i < maxFailures-1; i++ {
		limiter.Fail("9.9.9.9")
	}
	if !limiter.Allowed("9.9.9.9") {
		t.Error("успешный вход должен сбрасывать счётчик")
	}
}
