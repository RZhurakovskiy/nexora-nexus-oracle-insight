import type { AuthStatus, UserRole } from "@/services/auth/AuthService"
import { useNotificationsStore } from "@/stores/notifications"
import { defineStore } from "pinia"

type AuthState = {
	isAuthenticated: boolean
	loading: boolean
	role: UserRole | null
	username: string | null
}

export const useAuthStore = defineStore("auth", {
	state: (): AuthState => ({
		isAuthenticated: false,
		loading: false,
		role: null,
		username: null,
	}),

	getters: {
		isAdmin: (state): boolean => state.role === "admin",
	},

	actions: {
		/**
		 * Проверить статус авторизации.
		 */
		checkAuth(): void {
			this.isAuthenticated = this.$services.auth.isAuthenticated()
			this.role = this.isAuthenticated ? this.$services.auth.getRole() : null
			this.username = this.isAuthenticated ? this.$services.auth.getLogin() : null
		},

		/**
		 * Нужна ли первичная настройка: на сервере ещё нет пользователей.
		 */
		async fetchStatus(): Promise<AuthStatus> {
			return this.$services.auth.getStatus()
		},

		/**
		 * Создать первого администратора по коду из консоли агента и сразу войти.
		 */
		async setup(
			setupCode: string,
			login: string,
			password: string
		): Promise<void> {
			this.loading = true
			const notifications = useNotificationsStore()

			try {
				await this.$services.auth.setup(setupCode, login, password)
				this.checkAuth()
				notifications.success("Администратор создан, вы вошли в систему")
			} catch (error) {
				const message =
					error instanceof Error ? error.message : "Не удалось завершить настройку"
				notifications.error(message, "Ошибка настройки")
				throw error
			} finally {
				this.loading = false
			}
		},

		/**
		 * Сессия закончилась на сервере: закрываем сокеты и показываем вход.
		 */
		async handleSessionExpired(): Promise<void> {
			const metrics = (await import("@/stores/metrics")).useMetricsStore()
			const processes = (await import("@/stores/processes")).useProcessesStore()
			const recording = (await import("@/stores/recording")).useRecordingStore()

			metrics.disconnectSockets()
			processes.disconnectSockets()
			recording.stopTick()

			this.checkAuth()
			useNotificationsStore().info("Сессия закончилась, войдите снова")
		},

		/**
		 * Выполнить вход в систему.
		 */
		async login(login: string, password: string): Promise<void> {
			this.loading = true
			const notifications = useNotificationsStore()

			try {
				await this.$services.auth.login(login, password)
				this.checkAuth()
				notifications.success("Успешный вход в систему")
			} catch (error) {
				const message =
					error instanceof Error ? error.message : "Ошибка авторизации"
				notifications.error(message, "Ошибка входа")
				throw error
			} finally {
				this.loading = false
			}
		},

		/**
		 * Выйти из системы.
		 */
		logout(): void {
			void this.$services.auth.logout()
			this.isAuthenticated = false
			this.role = null
			this.username = null
			const notifications = useNotificationsStore()
			notifications.info("Вы вышли из системы")
		},

		/**
		 * Полный выход из системы с остановкой всех процессов.
		 */
		async logoutWithCleanup(): Promise<void> {
			const metrics = (await import("@/stores/metrics")).useMetricsStore()
			const processes = (await import("@/stores/processes")).useProcessesStore()
			const recording = (await import("@/stores/recording")).useRecordingStore()

			if (metrics.monitoringEnabled) {
				await metrics.stopMonitoring()
			}
			metrics.disconnectSockets()

			if (processes.socketsConnected) {
				processes.disconnectSockets()
			}

			if (recording.active) {
				await recording.stop()
			}
			recording.stopTick()

			this.logout()
		},
	},
})

