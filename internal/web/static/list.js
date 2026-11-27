import { api } from "./api.js";
import { commandBox, dialog, form, h, meter, status } from "./dom.js";
import { STATUS, duration } from "./format.js";

const COLUMNS = ["Nome", "Status", "CPU", "RAM", "Disco", "No ar há"];

function addServer() {
	dialog("Adicionar servidor", (close) => {
		const input = h("input", { id: "name", maxlength: 64, required: true, autocomplete: "off", autofocus: true });
		const body = h("div");
		body.append(
			form(
				async () => {
					const created = await api("POST", "/api/servers", { name: input.value });
					body.replaceChildren(...commandBox(created.command, close));
					dispatchEvent(new Event("refresh-now"));
				},
				h("label", { for: "name" }, "Nome do servidor"),
				input,
				h("div", { class: "actions" }, h("button", { type: "submit" }, "Adicionar"),
					h("button", { type: "button", class: "quiet", onclick: close }, "Cancelar")),
			),
		);
		return [body];
	});
}

function row(server) {
	const name = h("a", { href: `#/servidor/${server.id}` });
	const cells = COLUMNS.map((label, i) => h(i === 0 ? "th" : "td", { "data-label": label, scope: i === 0 && "row" }));
	cells[0].append(name);
	return { element: h("tr", {}, ...cells), name, cells };
}

function fill(r, s) {
	r.element.className = s.status;
	r.name.textContent = s.name;
	r.cells[1].replaceChildren(status(s.status));
	if (s.status === "online") {
		r.cells[2].replaceChildren(meter(s.cpu));
		r.cells[3].replaceChildren(meter(s.mem));
		r.cells[4].replaceChildren(meter(s.disk));
		r.cells[5].replaceChildren(duration(s.uptime_seconds));
	} else {
		const message = s.status === "offline" ? `sem dados há ${duration(s.seconds_since)}` : "ainda não enviou dados";
		r.cells[2].replaceChildren(h("span", { class: "silence" }, message));
	}
	// An idle server uses one wide cell for the message.
	const idle = s.status !== "online";
	r.cells[2].colSpan = idle ? 4 : 1;
	for (const cell of r.cells.slice(3)) cell.hidden = idle;
}

export function listView() {
	const rows = new Map();
	const fleet = h("div", { class: "fleet" });
	const counts = h("p", { class: "counts", role: "status" });
	const body = h("tbody");
	const table = h("table", { class: "servers" },
		h("thead", {}, h("tr", {}, ...COLUMNS.map((c) => h("th", { scope: "col" }, c)))), body);
	const empty = h("div", { class: "empty-state", hidden: true },
		h("h2", {}, "Nenhum servidor ainda"),
		h("p", {}, "Adicione o primeiro: o painel mostra um comando para instalar o agente nele."),
		h("button", { onclick: addServer }, "Adicionar servidor"));
	const content = h("div", { hidden: true }, counts, fleet, h("div", { class: "panel" }, table));
	const element = h("section", {},
		h("div", { class: "title" }, h("h1", {}, "Servidores"), h("button", { onclick: addServer }, "+ Adicionar servidor")),
		content, empty);

	function summary(servers) {
		const parts = ["offline", "online", "waiting"]
			.map((k) => [k, servers.filter((s) => s.status === k).length])
			.filter(([, n]) => n > 0)
			.map(([k, n]) => `${n} ${STATUS[k].label}`);
		const text = parts.join(", ");
		if (counts.textContent !== text) counts.textContent = text; // announced only on change
		fleet.replaceChildren(...servers.map((s) =>
			h("a", {
				href: `#/servidor/${s.id}`, class: s.status, tabindex: -1, "aria-hidden": "true",
				title: `${s.name}: ${STATUS[s.status].label}`,
			}, STATUS[s.status].symbol)));
	}

	return {
		element,
		async refresh() {
			const servers = await api("GET", "/api/servers");
			empty.hidden = servers.length > 0;
			content.hidden = servers.length === 0;
			summary(servers);
			const ids = new Set(servers.map((s) => s.id));
			for (const [id, r] of rows) {
				if (!ids.has(id)) {
					r.element.remove();
					rows.delete(id);
				}
			}
			servers.forEach((s, i) => {
				if (!rows.has(s.id)) rows.set(s.id, row(s));
				const r = rows.get(s.id);
				fill(r, s);
				// Moving a row drops keyboard focus, so only move when the order changed.
				if (body.children[i] !== r.element) body.insertBefore(r.element, body.children[i] ?? null);
			});
		},
	};
}
