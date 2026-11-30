import { api } from "./api.js";
import { commandBox, dialog, form, h, status } from "./dom.js";
import { STATUS, duration, isHigh, percent } from "./format.js";
import { layout, sparkPath } from "./layout.js";

const SVG = "http://www.w3.org/2000/svg";
const METRICS = [["CPU", "cpu"], ["RAM", "mem"], ["Disco", "disk"]];
const GAP = 16;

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

function sparkline() {
	const svg = document.createElementNS(SVG, "svg");
	svg.setAttribute("viewBox", "0 0 100 100");
	svg.setAttribute("preserveAspectRatio", "none");
	svg.setAttribute("aria-hidden", "true");
	const path = document.createElementNS(SVG, "path");
	svg.append(path);
	return { element: h("div", { class: "spark" }, svg, h("span", {}, "CPU, última hora")), path };
}

function card(server) {
	const name = h("h2");
	const state = h("span");
	const metrics = METRICS.map(([label]) => {
		const warn = h("span", { class: "warn", role: "img", "aria-label": "alto", title: "90% ou mais", hidden: true }, " ⚠");
		const value = h("b");
		return { element: h("div", { class: "metric" }, h("span", { class: "label" }, label, warn), value), value, warn };
	});
	const numbers = h("div", { class: "metrics" }, ...metrics.map((m) => m.element));
	const spark = sparkline();
	const silence = h("p", { class: "silence" });
	const failed = h("p", { class: "failing" });
	const element = h("a", { class: "card", href: `#/servidor/${server.id}` },
		h("div", { class: "head" }, name, state), numbers, spark.element, silence, failed);
	return { element, name, state, metrics, numbers, spark, silence, failed };
}

function fill(c, s) {
	c.element.className = `card ${s.status}`;
	c.name.textContent = c.name.title = s.name;
	c.state.replaceChildren(status(s.status));
	const online = s.status === "online";
	c.numbers.hidden = c.spark.element.hidden = !online;
	c.silence.hidden = online;
	// Old numbers are never shown for a silent server.
	c.silence.textContent = s.status === "offline" ? `sem dados há ${duration(s.seconds_since)}` : "ainda não enviou dados";
	METRICS.forEach(([, key], i) => {
		const m = c.metrics[i];
		const value = online ? s[key] : null;
		m.value.textContent = percent(value);
		m.warn.hidden = !isHigh(value);
		m.element.classList.toggle("high", isHigh(value));
	});
	c.spark.path.setAttribute("d", online ? sparkPath(s.cpu_history) : "");
	const n = online ? s.failed_services : 0;
	c.failed.hidden = !n;
	c.failed.textContent = n === 1 ? "⚠ 1 serviço com falha" : `⚠ ${n} serviços com falha`;
}

export function wallView() {
	const cards = new Map();
	const counts = h("p", { class: "counts", role: "status" });
	const clock = h("time", { class: "clock" });
	const wall = h("div", { class: "wall" });
	const empty = h("div", { class: "empty-state", hidden: true },
		h("h2", {}, "Nenhum servidor ainda"),
		h("p", {}, "Adicione o primeiro: o painel mostra um comando para instalar o agente nele."),
		h("button", { onclick: addServer }, "Adicionar servidor"));
	const element = h("section", { class: "wall-view" }, h("h1", { class: "sr-only" }, "Servidores"), wall, empty);

	function arrange() {
		if (!wall.isConnected || wall.hidden) return;
		const top = wall.getBoundingClientRect().top + scrollY;
		const margin = parseFloat(getComputedStyle(element.parentElement).paddingBottom) || 0;
		const plan = layout(cards.size, wall.clientWidth, innerHeight - top - margin, GAP);
		wall.style.gridTemplateColumns = `repeat(${plan.columns}, minmax(0, 1fr))`;
		wall.style.setProperty("--card-height", `${plan.cardHeight}px`);
		wall.classList.toggle("compact", !plan.spark);
	}
	const observer = new ResizeObserver(arrange);
	observer.observe(wall);
	addEventListener("resize", arrange); // the height alone may change

	const tickClock = () => {
		const now = new Date();
		clock.textContent = now.toLocaleTimeString("pt-BR", { hour: "2-digit", minute: "2-digit" });
		clock.dateTime = now.toISOString();
	};
	tickClock();
	const clockTimer = setInterval(tickClock, 1000);

	function summary(servers) {
		const parts = ["offline", "online", "waiting"]
			.map((k) => [k, servers.filter((s) => s.status === k).length])
			.filter(([, n]) => n > 0)
			.map(([k, n]) => h("span", { class: `count ${k}` }, `${STATUS[k].symbol} ${n} ${STATUS[k].label}`));
		const text = parts.map((p) => p.textContent).join("");
		if (counts.textContent !== text) counts.replaceChildren(...parts); // announced only on change
	}

	return {
		element,
		tools: [counts, clock, h("button", { onclick: addServer }, "Adicionar servidor")],
		async refresh() {
			const servers = await api("GET", "/api/servers");
			empty.hidden = servers.length > 0;
			wall.hidden = servers.length === 0;
			summary(servers);
			const ids = new Set(servers.map((s) => s.id));
			for (const [id, c] of cards) {
				if (!ids.has(id)) {
					c.element.remove();
					cards.delete(id);
				}
			}
			servers.forEach((s, i) => {
				if (!cards.has(s.id)) cards.set(s.id, card(s));
				const c = cards.get(s.id);
				fill(c, s);
				// Moving a card drops keyboard focus, so only move when the order changed.
				if (wall.children[i] !== c.element) wall.insertBefore(c.element, wall.children[i] ?? null);
			});
			arrange();
		},
		destroy() {
			observer.disconnect();
			removeEventListener("resize", arrange);
			clearInterval(clockTimer);
		},
	};
}
