import type { MomentReport, TimelinePoint } from "@/types/timeline"
import { defineStore } from "pinia"

export const RANGE_OPTIONS = [
	{ hours: 1, label: "1 час" },
	{ hours: 6, label: "6 часов" },
	{ hours: 24, label: "24 часа" },
	{ hours: 168, label: "7 дней" },
] as const

type TimelineState = {
	hours: number
	enabled: boolean
	points: TimelinePoint[]
	loading: boolean
	error: string | null
	selectedAt: string | null
	report: MomentReport | null
	reportLoading: boolean
	reportError: string | null
}

/**
 * Хронология: график и разбор выбранного момента.
 */
export const useTimelineStore = defineStore("timeline", {
	state: (): TimelineState => ({
		hours: 6,
		enabled: true,
		points: [],
		loading: false,
		error: null,
		selectedAt: null,
		report: null,
		reportLoading: false,
		reportError: null,
	}),

	actions: {
		async load(): Promise<void> {
			this.loading = true
			this.error = null
			try {
				const res = await this.$services.timeline.getTimeline(this.hours)
				this.enabled = res.enabled
				this.points = Array.isArray(res.points) ? res.points : []
			} catch (e: any) {
				this.points = []
				this.error = e?.message ?? "Не удалось загрузить хронологию"
			} finally {
				this.loading = false
			}
		},

		async setRange(hours: number): Promise<void> {
			if (this.hours === hours) return
			this.hours = hours
			await this.load()
		},

		/**
		 * Разобрать момент времени. Повторный выбор того же момента ничего не перезапрашивает.
		 */
		async selectMoment(at: string): Promise<void> {
			this.selectedAt = at
			this.report = null
			this.reportError = null
			this.reportLoading = true
			try {
				const report = await this.$services.timeline.getMoment(at)
				// Пока шёл запрос, мог быть выбран другой момент: устаревший ответ отбрасываем
				if (this.selectedAt === at) this.report = report
			} catch (e: any) {
				if (this.selectedAt === at) {
					this.reportError =
						e?.message ?? "Не удалось получить данные на этот момент"
				}
			} finally {
				if (this.selectedAt === at) this.reportLoading = false
			}
		},

		clearSelection(): void {
			this.selectedAt = null
			this.report = null
			this.reportError = null
			this.reportLoading = false
		},
	},
})
