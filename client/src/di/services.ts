import { getBackendBaseUrl, getBackendWsBaseUrl } from "@/config/backend"
import { AuthService, UNAUTHORIZED_EVENT } from "@/services/auth/AuthService"
import { DiskHealthService } from "@/services/disk-health/DiskHealthService"
import { HostInfoService } from "@/services/host-info/HostInfoService"
import { ApiClient } from "@/services/http/ApiClient"
import { MetricsHistoryService } from "@/services/metrics-history/MetricsHistoryService"
import { MonitoringService } from "@/services/monitoring/MonitoringService"
import { NetworkService } from "@/services/network/NetworkService"
import { PortsService } from "@/services/ports/PortsService"
import { ProcessesService } from "@/services/processes/ProcessesService"
import { MetricsRealtimeClient } from "@/services/realtime/MetricsRealtimeClient"
import { ProcessesRealtimeClient } from "@/services/realtime/ProcessesRealtimeClient"
import { RecordingService } from "@/services/recording/RecordingService"
import { SystemInfoService } from "@/services/system-info/SystemInfoService"
import { LoadingService } from "@/services/ui/LoadingService"
import { TimelineService } from "@/services/timeline/TimelineService"
import { VersionService } from "@/services/version/VersionService"
import type { AxiosInstance } from "axios"
import axios from "axios"

import { RootService } from "@/services/root-status/RootStatusService"

export type AppServices = {
	axios: AxiosInstance
	api: ApiClient
	loading: LoadingService
	auth: AuthService
	version: VersionService
	timeline: TimelineService
	monitoring: MonitoringService
	metricsHistory: MetricsHistoryService
	recording: RecordingService
	ports: PortsService
	metricsRealtime: MetricsRealtimeClient
	processesRealtime: ProcessesRealtimeClient
	processes: ProcessesService
	hostInfo: HostInfoService
	systemInfo: SystemInfoService
	network: NetworkService
	diskHealth: DiskHealthService
	rootService: RootService
}

/**
 * Фабрика DI-контейнера сервисов приложения.
 *
 */
export function createAppServices(): AppServices {
	const http = axios.create({
		baseURL: getBackendBaseUrl(),
		timeout: 15_000,
	})

	const api = new ApiClient(http)
	const loading = new LoadingService()
	const auth = new AuthService(api)

	http.interceptors.request.use(
		config => {
			loading.begin()
			const token = auth.getToken()
			if (token) config.headers.set("Authorization", `Bearer ${token}`)
			return config
		},
		error => {
			loading.end()
			return Promise.reject(error)
		}
	)

	http.interceptors.response.use(
		response => {
			loading.end()
			return response
		},
		error => {
			loading.end()

			// Сервер отклонил токен (сессия истекла или завершена): возвращаем на экран входа.
			// Сам вход и первичная настройка отвечают 401/403 на неверные данные, это не истечение сессии.
			const url = String(error?.config?.url ?? "")
			const isAuthForm =
				url.startsWith("/api/auth/login") || url.startsWith("/api/auth/setup")
			// Сообщаем только тем, у кого сессия была: без токена 401 это обычное «нужно войти»
			if (error?.response?.status === 401 && !isAuthForm && auth.getToken()) {
				auth.clearSession()
				window.dispatchEvent(new Event(UNAUTHORIZED_EVENT))
			}
			return Promise.reject(error)
		}
	)

	const getTicket = () => auth.fetchWebSocketTicket()

	return {
		axios: http,
		api,
		loading,
		auth,
		version: new VersionService(api),
		timeline: new TimelineService(api),
		monitoring: new MonitoringService(api),
		metricsHistory: new MetricsHistoryService(api),
		recording: new RecordingService(api),
		ports: new PortsService(api),
		metricsRealtime: new MetricsRealtimeClient(getTicket, getBackendWsBaseUrl()),
		processesRealtime: new ProcessesRealtimeClient(
			getTicket,
			getBackendWsBaseUrl()
		),
		processes: new ProcessesService(api, http),
		hostInfo: new HostInfoService(api),
		systemInfo: new SystemInfoService(api),
		network: new NetworkService(api),
		diskHealth: new DiskHealthService(api),
		rootService: new RootService(api),
	}
}
