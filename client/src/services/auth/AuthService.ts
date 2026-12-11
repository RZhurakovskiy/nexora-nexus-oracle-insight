import type { ApiClient } from "@/services/http/ApiClient"

const TOKEN_KEY = "nexora_token"
const EXPIRES_KEY = "nexora_token_expires"
const ROLE_KEY = "nexora_role"
const LOGIN_KEY = "nexora_login"

/** Событие, которое генерируется, когда сервер ответил 401 на запрос с токеном. */
export const UNAUTHORIZED_EVENT = "nexora:unauthorized"

export type UserRole = "admin" | "viewer"

type SessionResponse = {
	token: string
	expiresAt: string
	login: string
	role: UserRole
}

export type AuthStatus = {
	setupRequired: boolean
}

/**
 * Авторизация через бэкенд.
 *
 * Логин и пароль проверяет только сервер (PBKDF2), клиент хранит лишь токен сессии.
 * Токен лежит в sessionStorage: он исчезает при закрытии вкладки.
 */
export class AuthService {
	private readonly api: ApiClient

	constructor(api: ApiClient) {
		this.api = api
	}

	/** Нужна ли первичная настройка (на сервере ещё нет ни одного пользователя). */
	getStatus(): Promise<AuthStatus> {
		return this.api.getJson<AuthStatus>("/api/auth/status")
	}

	async login(login: string, password: string): Promise<void> {
		const session = await this.api.postJson<SessionResponse>("/api/auth/login", {
			login,
			password,
		})
		this.saveSession(session)
	}

	/** Создаёт первого администратора. Код выводится в консоли агента. */
	async setup(
		setupCode: string,
		login: string,
		password: string
	): Promise<void> {
		const session = await this.api.postJson<SessionResponse>(
			"/api/auth/setup",
			{ setupCode, login, password }
		)
		this.saveSession(session)
	}

	/** Завершает сессию на сервере (если получится) и очищает локальные данные. */
	async logout(): Promise<void> {
		const token = this.getToken()
		// Локальные данные стираем сразу, не дожидаясь ответа сервера
		this.clearSession()
		if (!token) return

		try {
			await this.api.postJson(
				"/api/auth/logout",
				{},
				{ headers: { Authorization: `Bearer ${token}` } }
			)
		} catch {
			// Сервер может быть недоступен или токен уже недействителен.
		}
	}

	/** Одноразовый билет для подключения WebSocket (живёт около 30 секунд). */
	async fetchWebSocketTicket(): Promise<string> {
		const res = await this.api.postJson<{ ticket: string }>(
			"/api/auth/ws-ticket",
			{}
		)
		return res.ticket
	}

	/** Токен, если он есть и не истёк. */
	getToken(): string | null {
		const token = sessionStorage.getItem(TOKEN_KEY)
		if (!token) return null

		const expires = Date.parse(sessionStorage.getItem(EXPIRES_KEY) ?? "")
		if (Number.isFinite(expires) && Date.now() >= expires) {
			this.clearSession()
			return null
		}
		return token
	}

	isAuthenticated(): boolean {
		return this.getToken() !== null
	}

	getRole(): UserRole | null {
		const role = sessionStorage.getItem(ROLE_KEY)
		return role === "admin" || role === "viewer" ? role : null
	}

	getLogin(): string | null {
		return sessionStorage.getItem(LOGIN_KEY)
	}

	clearSession(): void {
		sessionStorage.removeItem(TOKEN_KEY)
		sessionStorage.removeItem(EXPIRES_KEY)
		sessionStorage.removeItem(ROLE_KEY)
		sessionStorage.removeItem(LOGIN_KEY)
	}

	private saveSession(session: SessionResponse): void {
		sessionStorage.setItem(TOKEN_KEY, session.token)
		sessionStorage.setItem(EXPIRES_KEY, session.expiresAt)
		sessionStorage.setItem(ROLE_KEY, session.role)
		sessionStorage.setItem(LOGIN_KEY, session.login)
	}
}
