/**
 * Строит функцию, которая перед каждым (пере)подключением WebSocket берёт новый одноразовый билет.
 * Браузер не умеет передавать заголовок Authorization при WS-рукопожатии, поэтому используется билет.
 */
export function ticketedUrl(
	wsBaseUrl: string,
	path: string,
	getTicket: () => Promise<string>
): () => Promise<string> {
	return async () =>
		`${wsBaseUrl}${path}?ticket=${encodeURIComponent(await getTicket())}`
}
