import type { ApiClient } from "@/services/http/ApiClient"
import type {
	LaunchProfilesResponse,
	ListeningPort,
	StartProcessRequest,
	StartProcessResponse,
} from "@/types/ports"

export class PortsService {
	private readonly api: ApiClient

	constructor(api: ApiClient) {
		this.api = api
	}

	/**
	 * Получить список TCP соединений/портов с привязкой к PID и процессу.
	 */
	getListeningPorts(): Promise<ListeningPort[]> {
		return this.api.getJson<ListeningPort[]>("/api/listening-ports")
	}

	/**
	 * Профили запуска, которые разрешил владелец сервера.
	 */
	getLaunchProfiles(): Promise<LaunchProfilesResponse> {
		return this.api.getJson<LaunchProfilesResponse>("/api/launch-profiles")
	}

	/**
	 * Запустить процесс по профилю на вкладке "Сетевые порты".
	 */
	startProcess(req: StartProcessRequest): Promise<StartProcessResponse> {
		if (!req.profileId) {
			throw new Error("Выберите профиль запуска")
		}
		return this.api.postJson<StartProcessResponse>("/api/start-processes", req)
	}
}
