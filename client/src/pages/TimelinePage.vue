<script setup lang="ts">
import { ensureChartJsRegistered } from "@/lib/chartjs"
import { RANGE_OPTIONS, useTimelineStore } from "@/stores/timeline"
import type { TimelineEvent, TimelineProcess } from "@/types/timeline"
import { Chart, type ChartEvent } from "chart.js"
import { storeToRefs } from "pinia"
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue"
import "./timeline/TimelinePage.css"

ensureChartJsRegistered()

const store = useTimelineStore()
const {
	hours,
	enabled,
	points,
	loading,
	error,
	selectedAt,
	report,
	reportLoading,
	reportError,
} = storeToRefs(store)

const canvasRef = ref<HTMLCanvasElement | null>(null)
let chart: Chart<"line"> | null = null

// Значение поля datetime-local (локальное время, с секундами)
const manualAt = ref("")

const selectedIndex = computed(() =>
	selectedAt.value
		? points.value.findIndex(p => p.at === selectedAt.value)
		: -1
)

const shortLabel = (at: string): string =>
	hours.value > 24 ? at.slice(5, 16) : at.slice(11, 19)

const buildChart = () => {
	if (!canvasRef.value) return
	Chart.getChart(canvasRef.value)?.destroy()

	chart = new Chart(canvasRef.value, {
		type: "line",
		data: {
			labels: [],
			datasets: [
				{
					label: "CPU (%)",
					data: [],
					borderColor: "rgb(10, 132, 255)",
					backgroundColor: "rgba(10, 132, 255, 0.12)",
					fill: true,
					tension: 0.25,
					borderWidth: 2,
					pointRadius: ctx => (ctx.dataIndex === selectedIndex.value ? 7 : 0),
					pointHoverRadius: 5,
					pointBackgroundColor: "#fff",
					pointBorderColor: "rgb(10, 132, 255)",
					pointBorderWidth: 3,
				},
				{
					label: "Память (%)",
					data: [],
					borderColor: "rgb(191, 90, 242)",
					backgroundColor: "rgba(191, 90, 242, 0.08)",
					fill: true,
					tension: 0.25,
					borderWidth: 2,
					pointRadius: ctx => (ctx.dataIndex === selectedIndex.value ? 7 : 0),
					pointHoverRadius: 5,
					pointBackgroundColor: "#fff",
					pointBorderColor: "rgb(191, 90, 242)",
					pointBorderWidth: 3,
				},
			],
		},
		options: {
			responsive: true,
			maintainAspectRatio: false,
			animation: false,
			interaction: { mode: "index", intersect: false },
			onClick: (event: ChartEvent) => {
				if (!chart) return
				const hit = chart.getElementsAtEventForMode(
					event.native as Event,
					"index",
					{ intersect: false },
					true
				)
				const index = hit[0]?.index
				if (index === undefined) return
				const point = points.value[index]
				if (point) void pick(point.at)
			},
			plugins: {
				legend: {
					labels: { color: "#e5e5e7", usePointStyle: true, padding: 14 },
				},
				tooltip: {
					backgroundColor: "rgba(28, 28, 30, 0.95)",
					borderColor: "rgba(255,255,255,0.1)",
					borderWidth: 1,
					padding: 10,
					callbacks: {
						title: items => points.value[items[0]?.dataIndex ?? 0]?.at ?? "",
						footer: () => "Нажмите, чтобы разобрать этот момент",
					},
					footerColor: "rgba(142,142,147,0.95)",
				},
			},
			scales: {
				x: {
					ticks: { color: "rgba(142,142,147,0.95)", maxTicksLimit: 12 },
					grid: { color: "rgba(255,255,255,0.05)" },
					border: { display: false },
				},
				y: {
					min: 0,
					max: 100,
					ticks: { color: "rgba(142,142,147,0.95)" },
					grid: { color: "rgba(255,255,255,0.05)" },
					border: { display: false },
				},
			},
		},
	})
}

const syncChart = () => {
	if (!chart) return
	chart.data.labels = points.value.map(p => shortLabel(p.at))
	const [cpuSet, memorySet] = chart.data.datasets
	if (!cpuSet || !memorySet) return
	cpuSet.data = points.value.map(p => p.cpuPercent)
	memorySet.data = points.value.map(p => p.memoryPercent)
	chart.update("none")
}

const pick = async (at: string) => {
	// Не перезапрашиваем тот же момент
	if (selectedAt.value === at && (report.value || reportLoading.value)) return
	await store.selectMoment(at)
	chart?.update("none")
}

const analyzeManual = async () => {
	if (!manualAt.value) return
	// datetime-local без секунд приходит как "ГГГГ-ММ-ДДTЧЧ:ММ": сервер понимает оба формата
	await store.selectMoment(manualAt.value.replace("T", " ") + (manualAt.value.length === 16 ? ":00" : ""))
}

const jumpToPeak = () => {
	if (points.value.length === 0) return
	const peak = points.value.reduce((best, p) =>
		p.cpuPercent > best.cpuPercent ? p : best
	)
	void pick(peak.at)
}

const setRange = async (value: number) => {
	store.clearSelection()
	await store.setRange(value)
}

watch(points, async () => {
	await nextTick()
	syncChart()
})
watch(enabled, async () => {
	await nextTick()
	if (!chart) buildChart()
	syncChart()
})

onMounted(async () => {
	buildChart()
	await store.load()
	syncChart()
})

onBeforeUnmount(() => {
	chart?.destroy()
	chart = null
})

/* Оформление отчёта */

const formatBytes = (bytes: number): string => {
	if (bytes >= 1024 ** 3) return `${(bytes / 1024 ** 3).toFixed(1)} ГБ`
	return `${Math.round(bytes / 1024 ** 2)} МБ`
}

const delta = (now: number, before: number | null) => {
	if (before === null) return null
	const diff = now - before
	if (Math.abs(diff) < 1) return null
	return { text: `${diff > 0 ? "+" : "−"}${Math.abs(diff).toFixed(0)}`, up: diff > 0 }
}

const cpuDelta = computed(() =>
	report.value ? delta(report.value.cpuPercent, report.value.cpuBefore) : null
)
const memDelta = computed(() =>
	report.value
		? delta(report.value.memoryPercent, report.value.memoryBefore)
		: null
)

const level = (value: number): "ok" | "warn" | "crit" =>
	value >= 80 ? "crit" : value >= 50 ? "warn" : "ok"

const EVENT_LABEL: Record<TimelineEvent["kind"], string> = {
	process_started: "Запущен процесс",
	process_exited: "Завершён процесс",
	port_opened: "Открыт порт",
	port_closed: "Закрыт порт",
}

type EventGroup = {
	key: string
	kind: TimelineEvent["kind"]
	port: number
	name: string
	pid: number
	count: number
	firstAt: string
}

/**
 * Одинаковые события сворачиваются в одну строку ("запущен bash.exe ×14"):
 * короткоживущие процессы иначе заполняют весь список.
 * Порты показываются выше процессов, внутри группы порядок по времени.
 */
const groupedEvents = computed<EventGroup[]>(() => {
	const groups = new Map<string, EventGroup>()
	for (const e of report.value?.events ?? []) {
		const key = `${e.kind}|${e.name}|${e.port}`
		const existing = groups.get(key)
		if (existing) {
			existing.count += 1
		} else {
			groups.set(key, {
				key,
				kind: e.kind,
				port: e.port,
				name: e.name,
				pid: e.pid,
				count: 1,
				firstAt: e.at,
			})
		}
	}
	const isPort = (g: EventGroup) => g.kind.startsWith("port_")
	return [...groups.values()].sort(
		(a, b) =>
			Number(isPort(b)) - Number(isPort(a)) || a.firstAt.localeCompare(b.firstAt)
	)
})

const groupTitle = (g: EventGroup): string =>
	g.kind === "port_opened" || g.kind === "port_closed"
		? `${EVENT_LABEL[g.kind]} ${g.port}`
		: EVENT_LABEL[g.kind]

const groupDetail = (g: EventGroup): string => {
	const who = g.name || "неизвестно"
	if (g.count > 1) return `${who} ×${g.count}`
	return g.pid > 0 ? `${who} (PID ${g.pid})` : who
}

// CPU процесса считается от одного ядра, поэтому может быть больше 100%
const cpuText = (percent: number, name: string): string =>
	percent > 100
		? `${name} занимает ${percent.toFixed(0)}% ядра (≈ ${(percent / 100).toFixed(1)} ядра)`
		: `${name} занимает ${percent.toFixed(0)}% ядра`

const suspectText = computed(() => {
	const s: TimelineProcess | null | undefined = report.value?.suspect
	if (!s || !report.value) return ""
	return report.value.suspectReason === "memory"
		? `${s.name} занимает ${formatBytes(s.memoryRss)} памяти`
		: cpuText(s.cpuPercent, s.name)
})
</script>

<template>
	<div class="timeline">
		<div class="timeline__header">
			<div>
				<h2 class="timeline__title">Хронология</h2>
				<p class="timeline__subtitle">
					Выберите момент на графике, чтобы увидеть, что происходило в системе:
					какие процессы нагружали её, что запустилось и какие порты открылись.
				</p>
			</div>
			<div class="timeline__ranges" role="group" aria-label="Период">
				<button
					v-for="option in RANGE_OPTIONS"
					:key="option.hours"
					type="button"
					class="timeline__range"
					:class="{ 'timeline__range--active': hours === option.hours }"
					@click="setRange(option.hours)"
				>
					{{ option.label }}
				</button>
			</div>
		</div>

		<div v-if="!enabled" class="timeline__notice">
			Хронология выключена на сервере. Чтобы включить её, задайте переменную
			<code>NEXORA_TIMELINE_DAYS</code> больше нуля (по умолчанию 7) и
			перезапустите агент.
		</div>

		<template v-else>
			<div v-if="error" class="timeline__notice timeline__notice--error">
				{{ error }}
			</div>

			<div class="timeline__chart-card">
				<div class="timeline__chart-wrap">
					<canvas ref="canvasRef"></canvas>
				</div>
				<div v-if="!loading && points.length === 0 && !error" class="timeline__empty">
					За этот период данных нет. Хронология пишется, пока включён
					мониторинг: нажмите «Включить мониторинг» и подождите около минуты.
				</div>
			</div>

			<div class="timeline__tools">
				<label class="timeline__field">
					<span>Перейти к моменту</span>
					<input
						v-model="manualAt"
						type="datetime-local"
						step="1"
						class="timeline__input"
					/>
				</label>
				<button
					type="button"
					class="timeline__button"
					:disabled="!manualAt || reportLoading"
					@click="analyzeManual"
				>
					Разобрать
				</button>
				<button
					type="button"
					class="timeline__button timeline__button--ghost"
					:disabled="points.length === 0 || reportLoading"
					@click="jumpToPeak"
				>
					Показать пик CPU
				</button>
			</div>
		</template>

		<section v-if="selectedAt" class="moment" aria-live="polite">
			<div class="moment__head">
				<h3 class="moment__title">
					Что происходило в
					<time>{{ report?.snapshotAt ?? selectedAt }}</time>
				</h3>
				<button
					type="button"
					class="timeline__button timeline__button--ghost"
					@click="store.clearSelection()"
				>
					Закрыть
				</button>
			</div>

			<div v-if="reportLoading" class="timeline__empty">Загрузка…</div>
			<div v-else-if="reportError" class="timeline__notice timeline__notice--error">
				{{ reportError }}
			</div>

			<template v-else-if="report">
				<div class="moment__stats">
					<div class="stat" :class="`stat--${level(report.cpuPercent)}`">
						<div class="stat__label">CPU</div>
						<div class="stat__value">{{ report.cpuPercent.toFixed(0) }}%</div>
						<div v-if="cpuDelta" class="stat__delta" :class="{ 'stat__delta--up': cpuDelta.up }">
							{{ cpuDelta.text }} п.п. к предыдущему снимку
							({{ report.cpuBefore?.toFixed(0) }}%)
						</div>
					</div>
					<div class="stat" :class="`stat--${level(report.memoryPercent)}`">
						<div class="stat__label">Память</div>
						<div class="stat__value">{{ report.memoryPercent.toFixed(0) }}%</div>
						<div v-if="memDelta" class="stat__delta" :class="{ 'stat__delta--up': memDelta.up }">
							{{ memDelta.text }} п.п. к предыдущему снимку
							({{ report.memoryBefore?.toFixed(0) }}%)
						</div>
					</div>
					<div v-if="report.suspect" class="stat stat--suspect">
						<div class="stat__label">Главный подозреваемый</div>
						<div class="stat__value stat__value--text">{{ report.suspect.name }}</div>
						<div class="stat__delta">{{ suspectText }} (PID {{ report.suspect.pid }})</div>
					</div>
					<div v-else class="stat">
						<div class="stat__label">Вывод</div>
						<div class="stat__value stat__value--text">Система была спокойна</div>
						<div class="stat__delta">Нагрузка ниже порогов, виновного нет</div>
					</div>
				</div>

				<div class="moment__grid">
					<div class="panel">
						<h4 class="panel__title">Топ по CPU</h4>
						<table class="panel__table">
							<thead>
								<tr><th>Процесс</th><th>PID</th><th class="num">CPU, % ядра</th></tr>
							</thead>
							<tbody>
								<tr v-for="p in report.topCpu" :key="`c${p.pid}`">
									<td>{{ p.name }}</td>
									<td class="mono">{{ p.pid }}</td>
									<td class="num">{{ p.cpuPercent.toFixed(1) }}%</td>
								</tr>
							</tbody>
						</table>
					</div>
					<div class="panel">
						<h4 class="panel__title">Топ по памяти</h4>
						<table class="panel__table">
							<thead>
								<tr><th>Процесс</th><th>PID</th><th class="num">Память</th></tr>
							</thead>
							<tbody>
								<tr v-for="p in report.topMemory" :key="`m${p.pid}`">
									<td>{{ p.name }}</td>
									<td class="mono">{{ p.pid }}</td>
									<td class="num">{{ formatBytes(p.memoryRss) }}</td>
								</tr>
							</tbody>
						</table>
					</div>
					<div class="panel panel--events">
						<h4 class="panel__title">События рядом (−2 мин … +1 мин)</h4>
						<p v-if="groupedEvents.length === 0" class="panel__empty">
							Запусков, завершений и изменений портов не было.
						</p>
						<ul v-else class="events">
							<li v-for="g in groupedEvents" :key="g.key" class="event">
								<span class="event__tag" :class="`event__tag--${g.kind}`">
									{{ groupTitle(g) }}
								</span>
								<span class="event__detail">{{ groupDetail(g) }}</span>
								<time class="event__time">{{ g.firstAt.slice(11) }}</time>
							</li>
						</ul>
					</div>
				</div>
			</template>
		</section>
	</div>
</template>
