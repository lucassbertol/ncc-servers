// How long to wait for an answer; a busy disk on the panel can take seconds.
export const TIMEOUT = 15_000;

export class ApiError extends Error {
	constructor(status, message) {
		super(message);
		this.status = status;
	}
}

// api calls the panel. Status 0 means it could not be reached.
export async function api(method, path, body) {
	const options = { method, signal: AbortSignal.timeout(TIMEOUT) };
	if (method !== "GET") {
		options.headers = { "Content-Type": "application/json" };
		options.body = JSON.stringify(body ?? {});
	}
	let response, data;
	try {
		response = await fetch(path, options);
		data = response.status === 204 ? null : await response.json();
	} catch {
		throw new ApiError(response?.status ?? 0, "Sem contato com o painel.");
	}
	if (!response.ok) {
		if (response.status === 401 && path !== "/api/login") dispatchEvent(new Event("session-ended"));
		const message = data?.error ?? "erro inesperado";
		throw new ApiError(response.status, message[0].toUpperCase() + message.slice(1) + ".");
	}
	return data;
}
