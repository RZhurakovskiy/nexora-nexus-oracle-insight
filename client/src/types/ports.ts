export type ListeningPort = {
	port: number
	protocol: string
	pid: number
	process: string
	status: string
	localAddr: string
	remoteAddr: string
}

/**
 * Профиль запуска задаёт владелец сервера (файл NEXORA_LAUNCH_PROFILES).
 * Клиент видит только id, название и описание: команда и аргументы остаются на сервере.
 */
export type LaunchProfileInfo = {
	id: string
	name: string
	description: string
}

export type LaunchProfilesResponse = {
	enabled: boolean
	profiles: LaunchProfileInfo[]
}

export type StartProcessRequest = {
	profileId: string
}

export type StartProcessResponse = {
	pid: number
	profileId: string
	name: string
	msg: string
}
