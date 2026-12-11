export type TimelinePoint = {
	/** Локальное время сервера, "ГГГГ-ММ-ДД ЧЧ:ММ:СС" */
	at: string
	cpuPercent: number
	memoryPercent: number
}

export type TimelineResponse = {
	enabled: boolean
	points: TimelinePoint[]
}

export type TimelineProcess = {
	pid: number
	name: string
	cpuPercent: number
	memoryPercent: number
	memoryRss: number
}

export type TimelineEventKind =
	| "process_started"
	| "process_exited"
	| "port_opened"
	| "port_closed"

export type TimelineEvent = {
	at: string
	kind: TimelineEventKind
	pid: number
	name: string
	port: number
	protocol: string
}

export type MomentReport = {
	at: string
	snapshotAt: string
	cpuPercent: number
	memoryPercent: number
	cpuBefore: number | null
	memoryBefore: number | null
	beforeAt?: string
	topCpu: TimelineProcess[]
	topMemory: TimelineProcess[]
	events: TimelineEvent[]
	suspect: TimelineProcess | null
	suspectReason?: "cpu" | "memory"
}
