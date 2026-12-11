/* Точка входа в приложение агента мониторинга системы */
package main

import (
	"fmt"
	"os"

	"github.com/RZhurakovskiy/agent/cpu"
	"github.com/RZhurakovskiy/agent/server/api"
	"github.com/RZhurakovskiy/agent/server/config"

	"github.com/RZhurakovskiy/agent/ui"
)

/* Запускает главное меню и обрабатывает выбор пользователя */
func main() {
	/* Неинтерактивная команда: go run . add-user <логин> <admin|viewer> */
	if len(os.Args) > 1 && os.Args[1] == "add-user" {
		if err := api.AddUserCommand(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "Ошибка:", err)
			os.Exit(1)
		}
		return
	}

	ui.ShowBanner()

	action := ui.ShowMainMenu()

	switch action {
	case 1:
		cpu.ProcessMenu()
	case 2:
		fmt.Println("Раздел в разработке")
		return
	case 3:
		api.StartServer(config.Load("8080"))

		return
	case 4:
		cpu.ToggleMonitoringMenu()
	case 0:
		fmt.Println("Выход...")
		return
	}

}
