<script setup lang="ts">
import AppHeader from "@/components/app-header/AppHeader.vue"
import AppLoader from "@/components/app-loader/AppLoader.vue"
import AppNav from "@/components/app-nav/AppNav.vue"
import AppVersionBadge from "@/components/app-version/AppVersionBadge.vue"
import NotificationsHost from "@/components/notifications/NotificationsHost.vue"
import RecordingFab from "@/components/recording-fab/RecordingFab.vue"
import { UNAUTHORIZED_EVENT } from "@/services/auth/AuthService"
import { useAuthStore } from "@/stores/auth"
import { useRootStatusStore } from "@/stores/rootStatus"
import { computed, onBeforeUnmount, onMounted } from "vue"
import { useRoute, useRouter } from "vue-router"

const authStore = useAuthStore()
const rootStatus = useRootStatusStore()
const route = useRoute()
const router = useRouter()

const isLoginPage = computed(() => route.path === "/login")

// Сервер ответил 401: сессия закончилась, возвращаем на экран входа
const onUnauthorized = async () => {
	await authStore.handleSessionExpired()
	router.push("/login")
}

onMounted(async () => {
	authStore.checkAuth()
	window.addEventListener(UNAUTHORIZED_EVENT, onUnauthorized)
	if (authStore.isAuthenticated) {
		await rootStatus.init()
	}
})

onBeforeUnmount(() => {
	window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized)
})
</script>

<template>
	<div class="app">
		<AppLoader />
		<NotificationsHost />
		<template v-if="!isLoginPage">
			<RecordingFab />
			<AppVersionBadge />
			<AppHeader />
			<AppNav />
		</template>
		<main class="app-main" :class="{ 'app-main--login': isLoginPage }">
			<div class="monitor-container">
				<router-view />
			</div>
		</main>
	</div>
</template>
