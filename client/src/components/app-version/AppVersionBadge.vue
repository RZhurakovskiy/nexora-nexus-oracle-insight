<script setup lang="ts">
import { useVersionStore } from "@/stores/version"
import { storeToRefs } from "pinia"
import { computed, onMounted } from "vue"
import WhatsNewModal from "@/components/whats-new/WhatsNewModal.vue"
import "./AppVersionBadge.css"

const version = useVersionStore()
const { clientVersion, serverVersion, loading, error, versionsMismatch } =
	storeToRefs(version)

const serverText = computed(() => {
	if (loading.value) return "..."
	if (serverVersion.value) return serverVersion.value
	if (error.value) return "недоступно"
	return "—"
})

onMounted(async () => {
	await version.init()
	version.openWhatsNewIfUpdated()
})
</script>

<template>
	<button
		type="button"
		class="app-version-badge"
		:class="{ 'app-version-badge--mismatch': versionsMismatch }"
		:title="
			error
				? `Ошибка: ${error}`
				: versionsMismatch
					? 'Версии клиента и сервера различаются. Нажмите, чтобы открыть «Что нового»'
					: 'Нажмите, чтобы открыть «Что нового»'
		"
		@click="version.openWhatsNew()"
	>
		<span class="app-version-badge__label">Клиент</span>
		<span class="app-version-badge__value">{{ clientVersion }}</span>
		<span class="app-version-badge__sep">•</span>
		<span class="app-version-badge__label">Сервер</span>
		<span class="app-version-badge__value">{{ serverText }}</span>
	</button>
	<WhatsNewModal />
</template>
