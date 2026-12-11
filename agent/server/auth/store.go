/* Хранилище пользователей: интерфейс и реализация поверх database/sql (SQLite) */
package auth

import (
	"database/sql"
	"errors"
	"strings"
)

type Role string

const (
	/* Администратор: чтение, завершение процессов, запуск по профилям, очистка данных, создание пользователей */
	RoleAdmin Role = "admin"
	/* Наблюдатель: только чтение */
	RoleViewer Role = "viewer"
)

func (r Role) Valid() bool {
	return r == RoleAdmin || r == RoleViewer
}

type User struct {
	ID           int64
	Login        string
	PasswordHash string
	Role         Role
}

var (
	ErrUserExists   = errors.New("пользователь с таким логином уже существует")
	ErrUserNotFound = errors.New("пользователь не найден")
)

type UserStore interface {
	Count() (int, error)
	Create(login, passwordHash string, role Role) (*User, error)
	FindByLogin(login string) (*User, error)
}

/* Реализация UserStore на SQLite */
type SQLUserStore struct {
	db *sql.DB
}

func NewSQLUserStore(db *sql.DB) *SQLUserStore {
	return &SQLUserStore{db: db}
}

func (s *SQLUserStore) Count() (int, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	return count, err
}

func (s *SQLUserStore) Create(login, passwordHash string, role Role) (*User, error) {
	result, err := s.db.Exec(
		"INSERT INTO users (login, password_hash, role) VALUES (?, ?, ?)",
		login, passwordHash, string(role),
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrUserExists
		}
		return nil, err
	}
	id, _ := result.LastInsertId()
	return &User{ID: id, Login: login, PasswordHash: passwordHash, Role: role}, nil
}

func (s *SQLUserStore) FindByLogin(login string) (*User, error) {
	var user User
	var role string
	err := s.db.QueryRow(
		"SELECT id, login, password_hash, role FROM users WHERE login = ?", login,
	).Scan(&user.ID, &user.Login, &user.PasswordHash, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	user.Role = Role(role)
	return &user, nil
}
