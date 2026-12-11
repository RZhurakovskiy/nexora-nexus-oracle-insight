/* Хеширование и проверка паролей: PBKDF2-HMAC-SHA256 из стандартной библиотеки Go */
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	/* Число итераций по рекомендации OWASP для PBKDF2-HMAC-SHA256 */
	pbkdf2Iterations = 600_000
	pbkdf2KeyLength  = 32
	pbkdf2SaltLength = 16
	hashScheme       = "pbkdf2-sha256"

	MinPasswordLength = 10
	/* Верхняя граница защищает от дорогих вычислений на огромных паролях */
	MaxPasswordLength = 128
)

var loginPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,63}$`)

/* Приводит логин к нижнему регистру без пробелов по краям */
func NormalizeLogin(login string) string {
	return strings.ToLower(strings.TrimSpace(login))
}

/* Проверяет, что логин допустим: 3–64 символа, латиница, цифры, точка, дефис, подчёркивание */
func ValidateLogin(login string) error {
	if !loginPattern.MatchString(login) {
		return errors.New("логин: 3–64 символа, латиница, цифры, '.', '-', '_', начинается с буквы или цифры")
	}
	return nil
}

/* Проверяет длину пароля */
func ValidatePassword(password string) error {
	length := utf8.RuneCountInString(password)
	if length < MinPasswordLength {
		return fmt.Errorf("пароль должен быть не короче %d символов", MinPasswordLength)
	}
	if length > MaxPasswordLength {
		return fmt.Errorf("пароль должен быть не длиннее %d символов", MaxPasswordLength)
	}
	return nil
}

/* Возвращает строку вида "pbkdf2-sha256$итерации$соль$хеш" со случайной солью */
func HashPassword(password string) (string, error) {
	salt := make([]byte, pbkdf2SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return encodeHash(password, salt, pbkdf2Iterations)
}

func encodeHash(password string, salt []byte, iterations int) (string, error) {
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, pbkdf2KeyLength)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s$%d$%s$%s",
		hashScheme,
		iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

/* Сравнивает пароль с сохранённым хешем за постоянное время */
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != hashScheme {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < 1 || iterations > 10_000_000 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return false
	}
	actual, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1
}
