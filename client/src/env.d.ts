/** Версия клиента из package.json (подставляется Vite при сборке). */
declare const __APP_VERSION__: string

declare module "*.vue" {
	import type { DefineComponent } from "vue"
	const component: DefineComponent<
		Record<string, never>,
		Record<string, never>,
		any
	>
	export default component
}
