/* Запуск и управление HTTP сервером с поддержкой graceful shutdown */
package api

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/RZhurakovskiy/agent/server/auth"
	"github.com/RZhurakovskiy/agent/server/config"
	"github.com/RZhurakovskiy/agent/server/middleware"
	"github.com/RZhurakovskiy/agent/server/services"
	"github.com/RZhurakovskiy/agent/server/ws"
)

/* Создаёт сервис авторизации поверх базы данных */
func newAuthService(cfg config.Config) (*auth.Service, error) {
	return auth.NewService(
		auth.NewSQLUserStore(services.GetDB()),
		auth.NewSessionManager(cfg.SessionTTL),
		auth.NewLoginLimiter(),
	)
}

/*
Собирает обработчик: Security (Host/Origin/CORS/JSON) → авторизация → маршруты.
Вынесено отдельно, чтобы цепочку можно было проверить тестами.
*/
func BuildHandler(cfg config.Config, authService *auth.Service) http.Handler {
	mux := http.NewServeMux()
	SetupRoutes(mux, authService)

	securityOptions := middleware.SecurityOptions{
		AllowedOrigins: cfg.AllowedOrigins,
		AllowedHosts:   cfg.AllowedHosts,
	}
	ws.SetOriginCheck(middleware.OriginChecker(securityOptions))

	var handler http.Handler = mux
	handler = authService.Middleware(AccessPolicy)(handler)
	handler = middleware.Security(securityOptions)(handler)
	return handler
}

/*
Инициализирует базу данных, настраивает роуты и запускает HTTP сервер

	Ожидает сигналы SIGINT или SIGTERM
*/
func StartServer(cfg config.Config) {

	sqlDB, err := InitDB("./monitor.db")
	if err != nil {
		log.Fatalf("Ошибка инициализации БД: %v", err)
	}
	defer sqlDB.Close()

	services.SetDB(sqlDB)

	services.InitTimeline(sqlDB, cfg.TimelineDays)

	if err := services.LoadLaunchProfiles(cfg.LaunchProfilesPath); err != nil {
		log.Fatalf("Ошибка профилей запуска: %v", err)
	}

	authService, err := newAuthService(cfg)
	if err != nil {
		log.Fatalf("Ошибка инициализации авторизации: %v", err)
	}

	server := &http.Server{
		Addr:         cfg.ListenAddress(),
		Handler:      BuildHandler(cfg, authService),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.SetFlags(0)
		log.Println("==========================================")
		log.Printf("Proctl Server v1.0")
		log.Println("   Системный мониторинг и управление")
		log.Println("------------------------------------------")
		log.Printf("Сервер запущен на: http://%s", cfg.ListenAddress())
		if !cfg.IsLoopbackBind() {
			log.Println("ВНИМАНИЕ: сервер доступен из сети. Пароли и токены идут без шифрования,")
			log.Println("          поставьте перед ним обратный прокси с TLS и задайте NEXORA_ALLOWED_HOSTS/ORIGINS.")
		}
		if services.GetTimelineStore() != nil {
			log.Printf("Хронология для разбора момента: включена, хранится дней: %d", cfg.TimelineDays)
		} else {
			log.Println("Хронология для разбора момента: отключена")
		}
		if services.LaunchEnabled() {
			log.Printf("Запуск процессов: включён, профилей: %d", len(services.ListLaunchProfiles()))
		} else {
			log.Println("Запуск процессов: отключён (профили не заданы)")
		}
		if code := authService.SetupCode(); code != "" {
			log.Println("------------------------------------------")
			log.Println("Первичная настройка: пользователей ещё нет.")
			log.Printf("Код для создания администратора: %s", code)
			log.Println("Введите его в окне входа клиента. Код действует до создания первого пользователя.")
		}
		log.Println("==========================================")

		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Ошибка запуска сервера: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("\nПолучен сигнал завершения. Останавливаем сервер...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Ошибка при остановке сервера: %v", err)
	}

	log.Println("Сервер успешно остановлен")
}
