import type { ApiClient } from "@/services/http/ApiClient"
import type { MomentReport, TimelineResponse } from "@/types/timeline"

/**
 * Хронология: график нагрузки и разбор конкретного момента времени.
 */
export class TimelineService {
	private readonly api: ApiClient

	constructor(api: ApiClient) {
		this.api = api
	}

	/** Точки графика за последние `hours` часов. */
	getTimeline(hours: number): Promise<TimelineResponse> {
		const to = new Date()
		const from = new Date(to.getTime() - hours * 3600_000)
		const qs = new URLSearchParams({
			from: formatLocal(from),
			to: formatLocal(to),
		})
		return this.api.getJson<TimelineResponse>(`/api/timeline?${qs}`)
	}

	/** Что происходило в указанный момент ("ГГГГ-ММ-ДД ЧЧ:ММ:СС" или значение datetime-local). */
	getMoment(at: string): Promise<MomentReport> {
		const qs = new URLSearchParams({ at })
		return this.api.getJson<MomentReport>(`/api/timeline/moment?${qs}`)
	}
}

/** Локальное время в формате, который понимает сервер. */
export function formatLocal(date: Date): string {
	const p = (n: number) => String(n).padStart(2, "0")
	return (
		`${date.getFullYear()}-${p(date.getMonth() + 1)}-${p(date.getDate())} ` +
		`${p(date.getHours())}:${p(date.getMinutes())}:${p(date.getSeconds())}`
	)
}
