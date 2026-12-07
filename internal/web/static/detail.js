import { ageText, aging } from "./age.js";
import { alertsSection } from "./alerts.js";
import { api } from "./api.js";
import { chart } from "./charts.js";
import { commandBox, dialog, form, h, meter, status } from "./dom.js";
import { bytes, duration, percent, rate, share } from "./format.js";

const RANGES = ["1h", "6h", "24h", "7d", "30d"];
let chosenRange = "1h"; // kept while navigating

const agentCommands = () => api("GET", "/api/agent-commands");

function actions(id, current) {
	const buttons = (close, label, danger) =>
		h("div", { class: "actions" }, h("button", { type: "submit", class: danger && "danger" }, label),
			h("button", { type: "button", class: "quiet", onclick: close }, "Cancelar"));

	const rename = () => dialog("Renomear servidor", (close) => {
		const input = h("input", { id: "name", maxlength: 64, required: true, autofocus: true });
		input.value = current().name;
		return [form(async () => {
			await api("PATCH", `/api/servers/${id}`, { name: input.value });
			close();
			dispatchEvent(new Event("refresh-now"));
		}, h("label", { for: "name" }, "Nome do servidor"), input, buttons(close, "Salvar nome"))];
	});

	const rotate = () => dialog("Gerar novo código", (close) => {
		const body = h("div");
		body.append(
			h("p", {}, `O código atual de “${current().name}” deixa de funcionar. O servidor fica offline até você executar o novo comando nele.`),
			form(async () => {
				const made = await api("POST", `/api/servers/${id}/token`);
				body.replaceChildren(...commandBox(made.command, close));
			}, buttons(close, "Gerar novo código")),
		);
		return [body];
	});

	const update = () => dialog("Atualizar agente", (close) => {
		const body = h("div", {}, h("p", {}, "Carregando…"));
		agentCommands().then(
			(commands) => body.replaceChildren(
				h("p", {}, "Atualiza o programa no servidor e mantém o código."),
				...commandBox(commands.update, close, false)),
			(error) => body.replaceChildren(h("p", { class: "error" }, error.message)),
		);
		return [body];
	});

	const remove = () => dialog("Remover servidor", (close) => {
		const command = h("code", {}, "Carregando…");
		agentCommands().then(
			(commands) => (command.textContent = commands.uninstall),
			(error) => (command.textContent = error.message),
		);
		return [
			h("p", {}, `Remover “${current().name}” apaga todo o histórico e invalida o código. Não é possível desfazer.`),
			h("p", {}, "O agente continua instalado no servidor. Para removê-lo, execute nele:"),
			h("pre", {}, command),
			form(async () => {
				await api("DELETE", `/api/servers/${id}`);
				close();
				location.hash = "#/";
			}, buttons(close, "Remover servidor", true)),
		];
	});

	return h("div", { class: "actions" },
		h("button", { class: "quiet", onclick: rename }, "Renomear"),
		h("button", { class: "quiet", onclick: rotate }, "Gerar novo código"),
		h("button", { class: "quiet", onclick: update }, "Atualizar agente"),
		h("button", { class: "quiet danger-text", onclick: remove }, "Remover"));
}

function facts(latest) {
	const y = latest?.system;
	const load = latest?.load;
	const number = (v) => v.toLocaleString("pt-BR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
	return [
		["Nome da máquina", y?.hostname],
		["Endereço IP", y?.ip],
		["Sistema", y?.distro],
		["Kernel", y?.kernel],
		["No ar há", y && duration(y.uptime_seconds)],
		["Núcleos", load?.cores],
		["Carga (1, 5 e 15 min)", load && [load.load1, load.load5, load.load15].map(number).join("  ")],
	].flatMap(([label, value]) => [h("dt", {}, label), h("dd", {}, String(value || "—"))]);
}

function usage(latest) {
	const m = latest?.memory;
	const net = latest?.net;
	const item = (label, value, note) => h("tr", {}, h("th", { scope: "row" }, label), h("td", {}, value), h("td", { class: "note" }, note));
	const of = (used, total) => `${bytes(used)} de ${bytes(total)}`;
	return [
		item("CPU", meter(latest?.cpu_percent), ""),
		item("RAM", meter(m ? share(m.used, m.total) : null), m ? of(m.used, m.total) : ""),
		item("Swap", meter(m ? share(m.swap_used, m.swap_total) : null), m ? (m.swap_total ? of(m.swap_used, m.swap_total) : "sem swap") : ""),
		...(latest?.disks ?? []).map((d) => item(`Disco ${d.mount}`, meter(share(d.used, d.total)), of(d.used, d.total))),
		item("Rede", "", net ? `recebendo ${rate(net.rx_bps)}, enviando ${rate(net.tx_bps)}` : "—"),
	];
}

function services(latest) {
	const failed = latest?.failed_services;
	if (!latest) return h("p", { class: "muted" }, "Ainda sem dados.");
	// The panel omits the field when the agent could not list the services.
	if (!failed) return h("p", { class: "muted" }, "O agente não conseguiu consultar os serviços.");
	if (failed.length === 0) return h("p", {}, "Nenhum serviço com falha.");
	return h("ul", { class: "failed" }, ...failed.map((name) => h("li", {}, h("span", { "aria-hidden": "true" }, "⚠ "), name)));
}

export function detailView(id) {
	let server = null;
	let loaded = 0; // number of the newest history request
	const charts = {
		cpu: chart("CPU", { format: percent, max: 100 }),
		memory: chart("RAM e swap", { format: percent, max: 100 }),
		disk: chart("Disco", { format: percent, max: 100 }),
		net: chart("Rede", { format: rate }),
	};
	const warnings = alertsSection(id);
	const name = h("h1");
	const state = h("p", { class: "state" });
	const since = h("span", { class: "age" });
	const ages = aging((now) => {
		since.textContent = !server || server.status === "waiting" ? "" : `${ageText(server.status, now(server.seconds_since))}.`;
	});
	const list = h("dl", { class: "facts" });
	const table = h("tbody");
	const failed = h("div");
	const more = h("p", { class: "muted", hidden: true });
	const picker = h("div", { class: "ranges", role: "group", "aria-label": "Período dos gráficos" },
		...RANGES.map((r) => h("button", {
			"aria-pressed": String(r === chosenRange),
			onclick: async (event) => {
				chosenRange = r;
				for (const b of picker.children) b.setAttribute("aria-pressed", String(b === event.target));
				await history().catch(() => dispatchEvent(new Event("refresh-now")));
			},
		}, r)));
	const content = h("div", { hidden: true },
		h("div", { class: "title" }, h("div", {}, name, state), actions(id, () => server)),
		h("div", { class: "columns" },
			h("section", { class: "panel" }, h("h2", {}, "Uso atual"), h("table", { class: "usage" }, table)),
			h("section", { class: "panel" }, h("h2", {}, "Sistema"), list, h("h2", {}, "Serviços"), failed)),
		warnings.element,
		h("div", { class: "title" }, h("h2", {}, "Histórico"), picker),
		h("div", { class: "charts" }, ...Object.values(charts).map((c) => c.element)),
		more);
	const gone = h("div", { class: "empty-state", hidden: true }, h("h2", {}, "Servidor não encontrado"),
		h("p", {}, "Ele pode ter sido removido."));
	const element = h("section", {}, h("p", {}, h("a", { class: "back", href: "#/" }, "‹ Todos os servidores")), content, gone);

	async function history() {
		const request = ++loaded;
		const range = chosenRange;
		const data = await api("GET", `/api/servers/${id}/history?range=${range}`);
		if (request !== loaded) return; // a newer choice is on its way
		const long = range === "7d" || range === "30d";
		charts.cpu.update(data.t, [["CPU", data.cpu]], long);
		charts.memory.update(data.t, [["RAM", data.mem], ["Swap", data.swap]], long);
		// Colors follow the partition names; with too many, chart the fullest.
		const last = (v) => v.findLast((x) => x != null) ?? -1;
		const mounts = Object.entries(data.disks).sort((a, b) => last(b[1]) - last(a[1])).slice(0, 8)
			.sort((a, b) => a[0].localeCompare(b[0]));
		charts.disk.update(data.t, mounts, long);
		const hidden = Object.keys(data.disks).length - mounts.length;
		more.hidden = hidden <= 0;
		more.textContent = `O gráfico de disco mostra as 8 partições mais cheias; ${hidden} ficaram de fora e aparecem em “Uso atual”.`;
		charts.net.update(data.t, [["Recebido", data.rx], ["Enviado", data.tx]], long);
	}

	return {
		element,
		async refresh() {
			try {
				server = await api("GET", `/api/servers/${id}`);
			} catch (error) {
				if (error.status !== 404) throw error;
				content.hidden = true;
				gone.hidden = false;
				return;
			}
			content.hidden = false;
			document.title = `${server.name} · Monitor de servidores`;
			name.textContent = server.name;
			state.replaceChildren(status(server.status), " ", since, " ", {
				online: "", waiting: "Execute o comando de instalação no servidor.",
				offline: "Os valores abaixo são os últimos recebidos.",
			}[server.status]);
			ages.received();
			content.classList.toggle("stale", server.status === "offline");
			list.replaceChildren(...facts(server.latest));
			table.replaceChildren(...usage(server.latest));
			failed.replaceChildren(services(server.latest));
			await Promise.all([history(), warnings.refresh()]);
		},
		destroy() {
			loaded++;
			ages.stop();
			document.title = "Monitor de servidores";
			Object.values(charts).forEach((c) => c.destroy());
		},
	};
}
