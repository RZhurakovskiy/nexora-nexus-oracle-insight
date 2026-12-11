import { CLIENT_VERSION } from "@/config/version"
import { defineStore } from "pinia"

const SEEN_KEY = "nexora.whatsNew.seenVersion"

/**
 * Версии клиента и сервера для отображения в ui.
 */
export const useVersionStore = defineStore("version", {
	state: () => ({
		/**
		 * Версия клиента
		 */
		clientVersion: CLIENT_VERSION,
		/**
		 * Версия сервера
		 */
		serverVersion: null as string | null,
		/**
		 * Загрузка версии
		 */
		loading: false,
		/**
		 * Ошибка загрузки
		 */
		error: null as string | null,
		/**
		 * Чтобы вызывать API один раз при переключении страниц.
		 */
		initialized: false,
		/**
		 * Открыто ли окно «Что нового».
		 */
		whatsNewOpen: false,
	}),
	getters: {
		/**
		 * Сервер и клиент разных версий: обычно значит, что обновили только одну часть.
		 */
		versionsMismatch: (state): boolean =>
			state.serverVersion !== null &&
			state.serverVersion !== state.clientVersion,
	},
	actions: {
		/**
		 * Показывает окно сам один раз после обновления: если пользователь ещё не видел эту версию.
		 */
		openWhatsNewIfUpdated(): void {
			if (localStorage.getItem(SEEN_KEY) !== this.clientVersion) {
				this.whatsNewOpen = true
			}
		},

		openWhatsNew(): void {
			this.whatsNewOpen = true
		},

		closeWhatsNew(): void {
			this.whatsNewOpen = false
			localStorage.setItem(SEEN_KEY, this.clientVersion)
		},

		async init(): Promise<void> {
			if (this.initialized) return
			this.initialized = true
			await this.refresh()
		},

		/**
		 * Повторно запрашивает версию сервера.
		 */
		async refresh(): Promise<void> {
			this.loading = true
			this.error = null
			try {
				const res = await this.$services.version.getVersion()
				this.serverVersion = res.serverVersion
			} catch (e: any) {
				this.serverVersion = null
				this.error =
					typeof e?.message === "string"
						? e.message
						: "Не удалось получить версию сервера"
			} finally {
				this.loading = false
			}
		},
	},
})
