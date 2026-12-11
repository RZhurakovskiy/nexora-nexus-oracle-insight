/* Консольная команда add-user: создаёт пользователя напрямую в базе, без сети */
package api

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/RZhurakovskiy/agent/server/auth"
	"github.com/RZhurakovskiy/agent/server/config"
	"github.com/RZhurakovskiy/agent/server/services"
)

/*
AddUserCommand: nexora add-user <логин> <admin|viewer>
Пароль читается из переменной NEXORA_NEW_PASSWORD или первой строки stdin, в аргументах командной строки его нет.
*/
func AddUserCommand(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("использование: add-user <логин> <admin|viewer>; пароль в NEXORA_NEW_PASSWORD или в stdin")
	}
	login, role := args[0], auth.Role(strings.ToLower(args[1]))

	password := os.Getenv("NEXORA_NEW_PASSWORD")
	if password == "" {
		fmt.Fprint(os.Stderr, "Пароль (виден при вводе): ")
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return fmt.Errorf("не удалось прочитать пароль: %w", err)
		}
		password = strings.TrimRight(line, "\r\n")
	}

	sqlDB, err := InitDB("./monitor.db")
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	services.SetDB(sqlDB)

	authService, err := newAuthService(config.Load("8080"))
	if err != nil {
		return err
	}
	if err := authService.CreateUserDirect(login, password, role); err != nil {
		return err
	}
	fmt.Printf("Пользователь %q (%s) создан\n", strings.ToLower(login), role)
	return nil
}
