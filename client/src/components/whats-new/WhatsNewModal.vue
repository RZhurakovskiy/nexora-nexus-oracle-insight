<script setup lang="ts">
import BaseModal from "@/components/modal/BaseModal.vue"
import {
	CHANGE_KIND_LABEL,
	RELEASES,
	type Release,
} from "@/config/changelog"
import { useVersionStore } from "@/stores/version"
import { storeToRefs } from "pinia"
import { computed } from "vue"
import "./WhatsNewModal.css"

const version = useVersionStore()
const { clientVersion, serverVersion, whatsNewOpen, versionsMismatch } =
	storeToRefs(version)

const latest = computed<Release | undefined>(() => RELEASES[0])
const earlier = computed(() => RELEASES.slice(1))

const formatDate = (iso: string): string =>
	new Intl.DateTimeFormat("ru-RU", {
		day: "numeric",
		month: "long",
		year: "numeric",
	}).format(new Date(`${iso}T00:00:00`))
</script>

<template>
	<BaseModal
		:is-open="whatsNewOpen"
		title="Что нового"
		width="720px"
		@close="version.closeWhatsNew()"
	>
		<div class="whats-new">
			<div class="whats-new__versions">
				<div class="whats-new__chip">
					<span class="whats-new__chip-label">Клиент</span>
					<span class="whats-new__chip-value">{{ clientVersion }}</span>
				</div>
				<div class="whats-new__chip">
					<span class="whats-new__chip-label">Сервер</span>
					<span class="whats-new__chip-value">{{ serverVersion ?? "—" }}</span>
				</div>
			</div>

			<p v-if="versionsMismatch" class="whats-new__warning">
				Версии клиента и сервера различаются. Обновите оба компонента, иначе
				часть функций может работать некорректно.
			</p>

			<section v-if="latest" class="whats-new__hero">
				<div class="whats-new__hero-top">
					<span class="whats-new__version">v{{ latest.version }}</span>
					<span class="whats-new__badge">Последняя версия</span>
					<time class="whats-new__date">{{ formatDate(latest.date) }}</time>
				</div>
				<h4 class="whats-new__headline">{{ latest.headline }}</h4>
				<p class="whats-new__summary">{{ latest.summary }}</p>

				<div v-if="latest.upgradeNotes?.length" class="whats-new__notes">
					<div class="whats-new__notes-title">При обновлении</div>
					<ul>
						<li v-for="note in latest.upgradeNotes" :key="note">{{ note }}</li>
					</ul>
				</div>

				<ul class="whats-new__list">
					<li
						v-for="change in latest.changes"
						:key="change.title"
						class="whats-new__item"
					>
						<span class="whats-new__tag" :class="`whats-new__tag--${change.kind}`">
							{{ CHANGE_KIND_LABEL[change.kind] }}
						</span>
						<div class="whats-new__item-body">
							<div class="whats-new__item-title">{{ change.title }}</div>
							<div class="whats-new__item-text">{{ change.text }}</div>
						</div>
					</li>
				</ul>
			</section>

			<section v-if="earlier.length" class="whats-new__history">
				<h4 class="whats-new__history-title">Предыдущие версии</h4>
				<details
					v-for="release in earlier"
					:key="release.version"
					class="whats-new__past"
				>
					<summary>
						<span class="whats-new__past-version">v{{ release.version }}</span>
						<span class="whats-new__past-headline">{{ release.headline }}</span>
						<time class="whats-new__date">{{ formatDate(release.date) }}</time>
					</summary>
					<p class="whats-new__summary">{{ release.summary }}</p>
					<ul class="whats-new__list">
						<li
							v-for="change in release.changes"
							:key="change.title"
							class="whats-new__item"
						>
							<span
								class="whats-new__tag"
								:class="`whats-new__tag--${change.kind}`"
							>
								{{ CHANGE_KIND_LABEL[change.kind] }}
							</span>
							<div class="whats-new__item-body">
								<div class="whats-new__item-title">{{ change.title }}</div>
								<div class="whats-new__item-text">{{ change.text }}</div>
							</div>
						</li>
					</ul>
				</details>
			</section>
		</div>

		<template #footer>
			<button
				type="button"
				class="whats-new__button"
				@click="version.closeWhatsNew()"
			>
				Понятно
			</button>
		</template>
	</BaseModal>
</template>
