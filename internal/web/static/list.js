// The home page of the desktop mode: a compact table.
import { addServer } from "./add.js";
import { ageText, aging } from "./age.js";
import { api } from "./api.js";
import { h, meter, status } from "./dom.js";
import { STATUS, duration } from "./format.js";

const COLUMNS = ["Nome", "Status", "CPU", "RAM", "Disco", "No ar há"];

function row(server) {
	const name = h("a", { href: `#/servidor/${server.id}` });
	const failed = h("span", { class: "flag" });
	const ip = h("small", { class: "ip" });
	const age = h("small", { class: "age" });
	const silence = h("span", { class: "silence" });
	const cells = COLUMNS.map((label, i) => h(i === 0 ? "th" : "td", { "data-label": label, scope: i === 0 && "row" }));
	cells[0].append(name, failed, ip);
	return { element: h("tr", {}, ...cells), name, failed, ip, age, silence, cells, data: server };
}

function fill(r, s) {
	r.data = s;
	r.element.className = s.status;
	r.name.textContent = s.name;
	r.ip.textContent = s.ip ?? "";
	const n = s.status === "online" ? s.failed_services : 0;
	r.failed.hidden = !n;
	r.failed.textContent = `⚠ ${n}`;
	r.failed.title = n === 1 ? "1 serviço com falha" : `${n} serviços com falha`;
	r.age.hidden = s.status !== "online";
	r.cells[1].replaceChildren(status(s.status), r.age);
	if (s.status === "online") {
		r.cells[2].replaceChildren(meter(s.cpu));
		r.cells[3].replaceChildren(meter(s.mem));
		r.cells[4].replaceChildren(meter(s.disk));
		r.cells[5].replaceChildren(duration(s.uptime_seconds));
	} else {
		r.cells[2].replaceChildren(r.silence);
	}
	// An idle server uses one wide cell for the message.
	const idle = s.status !== "online";
	r.cells[2].colSpan = idle ? 4 : 1;
	for (const cell of r.cells.slice(3)) cell.hidden = idle;
}

export function listView() {
	const rows = new Map();
	const fleet = h("div", { class: "fleet" });
	const tally = h("p", { class: "tally", role: "status" });
	const body = h("tbody");
	const table = h("table", { class: "servers" },
		h("thead", {}, h("tr", {}, ...COLUMNS.map((c) => h("th", { scope: "col" }, c)))), body);
	const empty = h("div", { class: "empty-state", hidden: true },
		h("h2", {}, "Nenhum servidor ainda"),
		h("p", {}, "Adicione o primeiro: o painel mostra um comando para instalar o agente nele."),
		h("button", { onclick: addServer }, "Adicionar servidor"));
	const content = h("div", { hidden: true }, tally, fleet, h("div", { class: "panel" }, table));
	const element = h("section", {},
		h("div", { class: "title" }, h("h1", {}, "Servidores"), h("button", { onclick: addServer }, "+ Adicionar servidor")),
		content, empty);

	function summary(servers) {
		const text = ["offline", "online", "waiting"]
			.map((k) => [k, servers.filter((s) => s.status === k).length])
			.filter(([, n]) => n > 0)
			.map(([k, n]) => `${n} ${STATUS[k].label}`)
			.join(", ");
		if (tally.textContent !== text) tally.textContent = text; // announced only on change
		fleet.replaceChildren(...servers.map((s) =>
			h("a", {
				href: `#/servidor/${s.id}`, class: s.status, tabindex: -1, "aria-hidden": "true",
				title: `${s.name}: ${STATUS[s.status].label}`,
			}, STATUS[s.status].symbol)));
	}

	const ages = aging((now) => {
		for (const r of rows.values()) {
			const text = ageText(r.data.status, now(r.data.seconds_since));
			r.age.textContent = r.silence.textContent = text;
		}
	});

	return {
		element,
		destroy: ages.stop,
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
			ages.received();
		},
	};
}
