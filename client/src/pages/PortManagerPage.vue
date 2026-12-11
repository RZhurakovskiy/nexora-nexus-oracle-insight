<script setup lang="ts">
import ConfirmModal from "@/components/confirm-modal/ConfirmModal.vue"
import BaseModal from "@/components/modal/BaseModal.vue"
import Button from "@/components/ui/Button.vue"
import "@/pages/port-manager/PortManager.css"
import { useNetworkStore } from "@/stores/network"
import { usePortsStore } from "@/stores/ports"
import { storeToRefs } from "pinia"
import { computed, onBeforeUnmount, onMounted, ref } from "vue"

const portsStore = usePortsStore()
const networkStore = useNetworkStore()

const { loading, error, starting, lastStartResult, killingPid } =
	storeToRefs(portsStore)
const { filteredConnections, topProcesses, interfaces } =
	storeToRefs(networkStore)

const showOnlyListening = computed({
	get: () => networkStore.showOnlyListen,
	set: v => (networkStore.showOnlyListen = v),
})
const isModalOpen = ref(false)
// Выбор профиля запуска: команду, аргументы и папку задаёт владелец сервера
const selectedProfileId = ref("")
const profiles = computed(() => portsStore.profiles)
const launchEnabled = computed(() => portsStore.launchEnabled)
const selectedProfile = computed(() =>
	profiles.value.find(profile => profile.id === selectedProfileId.value)
)

const openModal = () => {
	isModalOpen.value = true
}

const closeModal = () => {
	isModalOpen.value = false
}

const resetForm = () => {
	selectedProfileId.value = ""
}

const fetchPorts = async () => {
	await networkStore.refreshAll()
}

const isConfirmOpen = ref(false)
const confirmPid = ref<number | null>(null)
const confirmTitle = ref("Подтверждение завершения процесса")
const confirmMessage = ref("")
const confirmText = ref("Завершить процесс")
const cancelText = ref("Отмена")

const requestKillProcess = (pid: number, processName: string) => {
	confirmPid.value = pid
	confirmMessage.value = `Вы уверены, что хотите завершить процесс?\n\nPID: ${pid}\nПроцесс: ${
		processName || "—"
	}\n\nЭто действие нельзя отменить.`
	isConfirmOpen.value = true
}

const confirmKill = async () => {
	const pid = confirmPid.value
	isConfirmOpen.value = false
	confirmPid.value = null
	if (!pid) return
	await portsStore.killProcess(pid)
}

const cancelKill = () => {
	isConfirmOpen.value = false
	confirmPid.value = null
}

const handleSubmit = async () => {
	if (!selectedProfileId.value) return

	const res = await portsStore.startProcess({
		profileId: selectedProfileId.value,
	})
	if (res.ok) {
		closeModal()
		resetForm()
	}
}

onMounted(async () => {
	await portsStore.loadProfiles()
	await portsStore.init()
	await networkStore.init()
})

onBeforeUnmount(() => {
	networkStore.setAutoRefresh(false)
})

const renderStatusTitle = (status: string): string => {
	return status === "LISTEN"
		? "Сервер: порт занят"
		: "Клиент: порт можно использовать"
}
</script>

<template>
	<div class="portManager">
		<div class="portManagerHeader">
			<div class="portManagerTitleWrapper">
				<svg
					class="portManagerTitleIcon"
					width="24"
					height="24"
					viewBox="0 0 24 24"
					fill="none"
					xmlns="http://www.w3.org/2000/svg"
				>
					<rect
						x="4"
						y="5"
						width="12"
						height="10"
						rx="2"
						stroke="currentColor"
						stroke-width="1.5"
						fill="none"
					/>
					<circle cx="6" cy="8" r="1" fill="currentColor" />
					<circle cx="6" cy="12" r="1" fill="currentColor" />
					<circle cx="14" cy="8" r="1" fill="currentColor" />
					<circle cx="14" cy="12" r="1" fill="currentColor" />
					<line
						x1="16"
						y1="10"
						x2="19"
						y2="10"
						stroke="currentColor"
						stroke-width="1.5"
						stroke-linecap="round"
					/>
				</svg>
				<h2>Сетевые соединения</h2>
			</div>

			<div class="portManagerActions">
				<button
					class="portManagerButton"
					type="button"
					title="Обновить сетевую статистику"
					@click="fetchPorts"
				>
					<svg
						width="16"
						height="16"
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
					>
						<polyline points="23 4 23 10 17 10" />
						<polyline points="1 20 1 14 7 14" />
						<path
							d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"
						/>
					</svg>
					<span>Обновить</span>
				</button>
				<button
					class="portManagerButton portManagerButtonPrimary"
					type="button"
					@click="openModal"
				>
					<svg
						width="16"
						height="16"
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
					>
						<line x1="12" y1="5" x2="12" y2="19" />
						<line x1="5" y1="12" x2="19" y2="12" />
					</svg>
					<span>Запустить процесс</span>
				</button>
			</div>
		</div>

		<div class="processesCard" style="margin-bottom: 16px">
			<div
				style="
					padding: 14px 16px;
					display: flex;
					gap: 12px;
					align-items: center;
					justify-content: space-between;
					flex-wrap: wrap;
				"
			>
				<div style="font-weight: 800; color: rgba(245, 245, 247, 0.92)">
					Сетевые интерфейсы (I/O)
				</div>
				<label class="portFilterLabel" style="margin: 0">
					<input
						:checked="networkStore.autoRefresh"
						@change="
							networkStore.setAutoRefresh(
								($event.target as HTMLInputElement).checked
							)
						"
						type="checkbox"
						class="portFilterCheckbox"
					/>
					<span class="portFilterCheckmark" />
					<span class="portFilterText">Автообновление (5с)</span>
				</label>
			</div>
			<div class="processesTableWrapper">
				<table class="processesTable">
					<thead>
						<tr>
							<th>Интерфейс</th>
							<th>RX</th>
							<th>TX</th>
							<th>Ошибки</th>
							<th>Drop</th>
						</tr>
					</thead>
					<tbody class="processesTableBody">
						<tr v-for="int in interfaces" :key="int.name">
							<td>
								<span class="portAddress">{{ int.name }}</span>
							</td>
							<td>{{ (int.bytesRecv / 1024 / 1024).toFixed(1) }} MB</td>
							<td>{{ (int.bytesSent / 1024 / 1024).toFixed(1) }} MB</td>
							<td>{{ int.errIn }} / {{ int.errOut }}</td>
							<td>{{ int.dropIn }} / {{ int.dropOut }}</td>
						</tr>
					</tbody>
				</table>
			</div>
		</div>

		<div class="portFilters">
			<label class="portFilterLabel">
				<input
					v-model="showOnlyListening"
					type="checkbox"
					class="portFilterCheckbox"
				/>
				<span class="portFilterCheckmark" />
				<span class="portFilterText">Только серверы (LISTEN)</span>
				<span v-if="filteredConnections.length > 0" class="portFilterCount"
					>({{ filteredConnections.length }})</span
				>
			</label>
		</div>

		<div v-if="loading" class="processesCard">
			<div class="spinnerOverlay">
				<div class="spinnerSystem" />
				<div class="spinnerText">Загрузка сетевой статистики…</div>
			</div>
		</div>

		<div v-else-if="filteredConnections.length === 0" class="portManagerEmpty">
			<svg
				class="portManagerEmptyIcon"
				width="64"
				height="64"
				viewBox="0 0 24 24"
				fill="none"
				stroke="currentColor"
				stroke-width="1.5"
			>
				<rect x="4" y="5" width="12" height="10" rx="2" opacity="0.3" />
				<line x1="4" y1="10" x2="16" y2="10" opacity="0.3" />
				<circle cx="6" cy="8" r="1" />
				<circle cx="6" cy="12" r="1" />
				<circle cx="14" cy="8" r="1" />
				<circle cx="14" cy="12" r="1" />
			</svg>
			<p class="portManagerEmptyText">
				{{
					showOnlyListening ? "Нет активных серверов" : "Нет сетевых соединений"
				}}
			</p>
			<p class="portManagerEmptyHint">
				{{
					showOnlyListening
						? "Попробуйте снять фильтр, чтобы увидеть все соединения"
						: "Запустите процесс, чтобы увидеть сетевые соединения"
				}}
			</p>
			<p v-if="error" class="portManagerEmptyHint">
				<b>Ошибка:</b> {{ error }}
			</p>
		</div>

		<div v-else class="processesCard">
			<div
				style="
					padding: 12px 16px;
					display: flex;
					gap: 10px;
					align-items: center;
					flex-wrap: wrap;
					border-bottom: 1px solid rgba(255, 255, 255, 0.05);
				"
			>
				<input
					v-model="networkStore.filter.query"
					class="addProcessFieldInput"
					style="max-width: 340px"
					type="text"
					placeholder="Фильтр: PID / процесс / порт / адрес / статус"
				/>
				<input
					v-model="networkStore.filter.status"
					class="addProcessFieldInput"
					style="max-width: 180px"
					type="text"
					placeholder="Статус (LISTEN/ESTABLISHED)"
				/>
				<Button
					variant="ghost"
					size="sm"
					@click="networkStore.filter = { query: '', status: '' }"
					>Сброс</Button
				>
			</div>
			<div class="processesTableWrapper">
				<table class="processesTable">
					<thead>
						<tr>
							<th>Локальный адрес</th>
							<th>Удалённый адрес</th>
							<th>Протокол</th>
							<th>Статус</th>
							<th>PID</th>
							<th>Процесс</th>
							<th style="text-align: right">Действия</th>
						</tr>
					</thead>

					<tbody class="processesTableBody">
						<tr
							v-for="item in filteredConnections"
							:key="`${item.localAddr}-${item.remoteAddr}-${item.pid}-${item.status}`"
							:class="
								item.status === 'LISTEN' ? 'portRowListen' : 'portRowOther'
							"
						>
							<td>
								<span class="portAddress">{{ item.localAddr }}</span>
							</td>
							<td>
								<span class="portAddress">{{
									item.remoteAddr === "-" ? "—" : item.remoteAddr
								}}</span>
							</td>
							<td>
								<span class="portProtocol">{{ item.protocol }}</span>
							</td>
							<td>
								<div class="portStatusWrapper">
									<span
										class="portStatus"
										:class="
											item.status === 'LISTEN'
												? 'portStatusListen'
												: 'portStatusOther'
										"
										:title="renderStatusTitle(item.status)"
									/>
									<span class="portStatusText">{{ item.status }}</span>
								</div>
							</td>
							<td>
								<span class="portPid">{{ item.pid }}</span>
							</td>
							<td>
								<span class="portProcess">{{ item.process }}</span>
							</td>
							<td>
								<div class="portActions">
									<button
										type="button"
										class="portActionBtn portActionBtn--kill"
										:disabled="killingPid != null"
										title="Завершить процесс"
										@click="requestKillProcess(item.pid, item.process)"
									>
										{{ killingPid === item.pid ? "Завершение…" : "Завершить" }}
									</button>
								</div>
							</td>
						</tr>
					</tbody>
				</table>
			</div>

			<div class="portLegend">
				<div class="legendItem">
					<span class="portStatus portStatusListen" />
					<span>Сервер (порт занят — нельзя запустить другой)</span>
				</div>
				<div class="legendItem">
					<span class="portStatus portStatusOther" />
					<span>Клиент (временное соединение — порт можно использовать)</span>
				</div>
			</div>
		</div>

		<div class="processesCard" style="margin-top: 16px">
			<div
				style="
					padding: 14px 16px;
					font-weight: 800;
					color: rgba(245, 245, 247, 0.92);
					border-bottom: 1px solid rgba(255, 255, 255, 0.05);
				"
			>
				Топ процессов по сетевой активности (по числу соединений)
			</div>
			<div class="processesTableWrapper">
				<table class="processesTable">
					<thead>
						<tr>
							<th>PID</th>
							<th>Процесс</th>
							<th>Пользователь</th>
							<th>ESTABLISHED</th>
							<th>LISTEN</th>
							<th>Другие</th>
							<th>Всего</th>
						</tr>
					</thead>
					<tbody class="processesTableBody">
						<tr v-for="proc in topProcesses" :key="proc.pid">
							<td>
								<span class="portPid">{{ proc.pid }}</span>
							</td>
							<td>
								<span class="portProcess">{{ proc.process }}</span>
							</td>
							<td>
								<span class="portAddress">{{ proc.username || "—" }}</span>
							</td>
							<td>{{ proc.established }}</td>
							<td>{{ proc.listening }}</td>
							<td>{{ proc.otherStates }}</td>
							<td>
								<b>{{ proc.connections }}</b>
							</td>
						</tr>
					</tbody>
				</table>
			</div>
		</div>

		<BaseModal
			:is-open="isModalOpen"
			title="Запустить новый процесс"
			width="760px"
			@close="closeModal"
		>
			<form
				id="launchProcessForm"
				class="processModalBody"
				@submit.prevent="handleSubmit"
			>
				<div v-if="!launchEnabled" class="addProcessHint">
					Запуск процессов отключён на сервере. Чтобы включить, владелец агента
					создаёт файл профилей и указывает его в переменной
					<code>NEXORA_LAUNCH_PROFILES</code> (формат описан в README).
				</div>

				<div v-else class="addProcessField">
					<label class="addProcessFieldLabel" for="launchProfile">
						Профиль запуска *
					</label>
					<select
						id="launchProfile"
						v-model="selectedProfileId"
						name="profileId"
						class="addProcessFieldInput"
					>
						<option value="" disabled>Выберите профиль</option>
						<option
							v-for="profile in profiles"
							:key="profile.id"
							:value="profile.id"
						>
							{{ profile.name }}
						</option>
					</select>
				</div>

				<div v-if="selectedProfile?.description" class="addProcessHint">
					{{ selectedProfile.description }}
				</div>

				<div
					v-if="portsStore.error"
					class="addProcessHint"
					style="color: #ff453a"
				>
					<b>Ошибка</b>: {{ portsStore.error }}
				</div>
				<div
					v-else-if="lastStartResult"
					class="addProcessHint"
					style="color: rgba(96, 255, 165, 0.95)"
				>
					Процесс запущен. PID: <b>{{ lastStartResult.pid }}</b>
				</div>
			</form>
			<template #footer>
				<button
					type="button"
					class="processModalButton processModalButtonCancel"
					@click="closeModal"
				>
					Отмена
				</button>
				<button
					type="submit"
					form="launchProcessForm"
					class="processModalButton processModalButtonConfirm"
					:disabled="starting || !selectedProfileId"
				>
					{{ starting ? "Запуск…" : "Запустить" }}
				</button>
			</template>
		</BaseModal>

		<ConfirmModal
			:is-open="isConfirmOpen"
			:title="confirmTitle"
			:message="confirmMessage"
			:confirm-text="confirmText"
			:cancel-text="cancelText"
			@confirm="confirmKill"
			@cancel="cancelKill"
		/>
	</div>
</template>
