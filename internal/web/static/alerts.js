// The alerts of a server: one row per monitored item.
import { api } from "./api.js";
import { form, h } from "./dom.js";

const minutes = (n) => n * 60;
const AFTER = [0, 60, 120, 300, 600, 900, 1800, 3600].map(Number);
const AFTER_OFFLINE = [30, 60, 120, 300, 600, 900, 1800, 3600];
const REMIND = [0, 300, 600, 900, 1800, minutes(60), minutes(120), minutes(360), minutes(720), minutes(1440)];

function span(seconds, zero) {
	if (seconds === 0) return zero;
	if (seconds < 60) return `${seconds} s`;
	if (seconds < 3600) return `${seconds / 60} min`;
	return `${seconds / 3600} h`;
}

function select(values, current, zero, label) {
	const list = values.includes(current) ? values : [...values, current].sort((a, b) => a - b);
	const el = h("select", { "aria-label": label },
		...list.map((v) => h("option", { value: v }, span(v, zero))));
	el.value = String(current);
	return el;
}

// timeOfDay turns "08:30" into seconds after midnight.
const timeOfDay = (text) => {
	const [hours, mins] = text.split(":").map(Number);
	return hours * 3600 + mins * 60;
};

const clock = (iso) => new Date(iso).toLocaleString("pt-BR", { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit" });

export function alertsSection(id) {
	const rows = new Map(); // item -> controls
	const body = h("tbody");
	const notice = h("p", { class: "notice", role: "status" });
	const destination = h("p", { class: "muted" });
	const missing = h("p", { class: "caution", hidden: true },
		"O Telegram ainda não está configurado: os avisos não são enviados. ",
		h("a", { href: "#/configuracoes" }, "Configurar"));
	const say = (text) => (notice.textContent = text);
	let telegramReady = false;

	function row(item) {
		const enabled = h("input", { type: "checkbox", "aria-label": `Aviso de ${item.label}` });
		enabled.checked = item.enabled;
		const threshold = item.threshold == null ? null
			: h("input", { type: "number", min: 1, max: 100, step: 1, value: item.threshold, "aria-label": `Limite de ${item.label}` });
		// The daily check has a time of day instead of a delay and reminders.
		const daily = item.item === "daily";
		const pad = (n) => String(n).padStart(2, "0");
		const after = daily
			? h("input", { type: "time", step: 60, required: true, "aria-label": "Horário da verificação diária",
				value: `${pad(Math.floor(item.after_s / 3600))}:${pad(Math.floor(item.after_s % 3600 / 60))}` })
			: select(item.item === "offline" ? AFTER_OFFLINE : AFTER, item.after_s, "na hora", `Avisar após, ${item.label}`);
		const remind = daily ? null : select(REMIND, item.remind_s, "nunca", `Lembrar a cada, ${item.label}`);
		const firing = h("span", { class: "firing" });
		const test = h("button", {
			type: "button", class: "quiet",
			onclick: async () => {
				say(`Enviando teste de ${item.label}…`);
				try {
					await api("POST", `/api/servers/${id}/alerts/test`, { item: item.item });
					say(`Teste de ${item.label} na fila de envio. Confira no Telegram.`);
				} catch (e) {
					say(e.message);
				}
			},
		}, "Testar");
		const element = h("tr", {},
			h("td", {}, enabled),
			h("th", { scope: "row" }, item.label, firing),
			h("td", { "data-label": "Limite" }, threshold ? h("span", { class: "limit" }, threshold, " %") : "—"),
			h("td", { "data-label": daily ? "Horário (todo dia)" : "Avisar após" }, after, daily ? h("small", { class: "muted" }, " todo dia") : null),
			h("td", { "data-label": "Lembrar a cada" }, remind ?? "—"),
			h("td", {}, test));
		return { item: item.item, daily, element, enabled, threshold, after, remind, firing, test };
	}

	function paint(data) {
		telegramReady = data.telegram.configured;
		missing.hidden = telegramReady;
		destination.textContent = telegramReady ? `Enviados para: ${data.telegram.chat || "chat configurado"}` : "";
		data.items.forEach((item, i) => {
			if (!rows.has(item.item)) {
				const r = row(item);
				rows.set(item.item, r);
				body.insertBefore(r.element, body.children[i] ?? null);
			}
			const r = rows.get(item.item);
			r.firing.textContent = item.firing_since ? ` 🔴 em alerta desde ${clock(item.firing_since)}` : "";
			r.test.disabled = !telegramReady;
		});
	}

	const save = form(
		async () => {
			const items = [...rows.values()].map((r) => ({
				item: r.item,
				enabled: r.enabled.checked,
				threshold: r.threshold ? Number(r.threshold.value) : 0,
				after_s: r.daily ? timeOfDay(r.after.value) : Number(r.after.value),
				remind_s: r.remind ? Number(r.remind.value) : 0,
			}));
			paint(await api("PUT", `/api/servers/${id}/alerts`, { items }));
			say("Avisos salvos.");
		},
		h("div", { class: "alert-table" }, h("table", { class: "alerts" },
			h("thead", {}, h("tr", {},
				h("th", { scope: "col" }, "Ligado"), h("th", { scope: "col" }, "Item"), h("th", { scope: "col" }, "Limite"),
				h("th", { scope: "col" }, "Avisar após"), h("th", { scope: "col" }, "Lembrar a cada"), h("th", {}))),
			body)),
		h("div", { class: "actions" }, h("button", { type: "submit" }, "Salvar avisos"), notice),
	);

	const element = h("section", { class: "panel alerts-panel" },
		h("div", { class: "title" }, h("h2", {}, "Avisos"), destination),
		missing, save);

	return {
		element,
		// Only adds items and updates the alert marks: what is being edited stays.
		async refresh() {
			paint(await api("GET", `/api/servers/${id}/alerts`));
		},
	};
}
