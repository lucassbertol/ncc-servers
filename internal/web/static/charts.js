import { h } from "./dom.js";

const MAX_SERIES = 8; // the number of fixed series colors
const POWERS = Array.from({ length: 50 }, (_, i) => 2 ** i);

const css = (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();

const clock = (ts, long) =>
	new Date(ts * 1000).toLocaleString("pt-BR", long
		? { day: "2-digit", month: "2-digit" }
		: { hour: "2-digit", minute: "2-digit" });

const moment = (ts) =>
	new Date(ts * 1000).toLocaleString("pt-BR", { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit" });

// On the TV the height follows the window; on the desktop it is fixed.
const chartHeight = () =>
	document.documentElement.classList.contains("tv")
		? Math.round(Math.min(340, Math.max(200, innerHeight * 0.28)))
		: 180;

const latest = (values) => {
	for (let i = values.length - 1; i >= 0; i--) if (values[i] != null) return i;
	return null;
};

// chart is a line chart with its own legend, which shows the values under the
// pointer or, without a pointer, the newest ones.
export function chart(title, { format, max }) {
	const legend = h("ul", { class: "legend" });
	const when = h("p", { class: "when" });
	const plot = h("div", { class: "plot" });
	const empty = h("p", { class: "no-data", hidden: true }, "Sem dados neste período.");
	const element = h("figure", { class: "panel chart" }, h("figcaption", {}, title), legend, plot, empty, when);
	let u = null;
	let data = null;
	let names = [];
	let signature = "";
	let long = false;

	function read(index) {
		let shown = null;
		names.forEach((_, i) => {
			const at = index ?? latest(data[i + 1]);
			if (at != null) shown = Math.max(shown ?? 0, at);
			legend.children[i].lastChild.textContent = format(at == null ? null : data[i + 1][at]);
		});
		when.textContent = shown == null ? "" : moment(data[0][shown]);
	}

	function build() {
		u?.destroy();
		const root = parseFloat(getComputedStyle(document.documentElement).fontSize); // 1rem in pixels
		const axis = { stroke: css("--muted"), grid: { stroke: css("--grid"), width: 1 }, ticks: { show: false }, font: `${Math.round(root * 0.8)}px ${css("--font")}` };
		u = new uPlot({
			width: Math.max(plot.clientWidth, 200),
			height: chartHeight(),
			legend: { show: false },
			cursor: { drag: { x: false, y: false }, y: false },
			scales: { y: { range: max ? [0, max] : (_, __, high) => [0, Math.max(high || 0, 1024) * 1.1] } },
			axes: [
				{ ...axis, values: (_, ticks) => ticks.map((t) => clock(t, long)), space: root * 5, size: root * 2.5 },
				// Without a fixed maximum the values are bytes: tick on powers of two.
				{ ...axis, values: (_, ticks) => ticks.map(format), size: root * 5.5, ...(!max && { incrs: POWERS }) },
			],
			series: [{}, ...names.map((name, i) => ({ label: name, stroke: css(`--series-${i + 1}`), width: 2, points: { size: 6 } }))],
			hooks: { setCursor: [(self) => read(self.cursor.idx)] },
		}, data, plot);
	}

	const resize = () => {
		empty.style.height = `${chartHeight()}px`;
		if (u && plot.clientWidth > 0) u.setSize({ width: Math.max(plot.clientWidth, 200), height: chartHeight() });
	};
	const observer = new ResizeObserver(resize);
	observer.observe(plot);
	addEventListener("resize", resize); // the height alone may change
	resize();
	const theme = matchMedia("(prefers-color-scheme: dark)");
	// A chart without data has no legend yet, so it is only redrawn when it
	// gets data again.
	const repaint = () => {
		signature = "";
		if (u && !plot.hidden) {
			signature = JSON.stringify([names, long]);
			build();
		}
	};
	theme.addEventListener("change", repaint);

	return {
		element,
		// update takes the timestamps and a list of [name, values].
		update(times, series, longRange) {
			series = series.slice(0, MAX_SERIES);
			names = series.map(([name]) => name);
			data = [times, ...series.map(([, values]) => values)];
			const has = series.some(([, values]) => latest(values) != null);
			empty.hidden = has;
			plot.hidden = legend.hidden = when.hidden = !has;
			if (!has) return;
			const next = JSON.stringify([names, longRange]);
			long = longRange;
			if (next !== signature || !u) {
				signature = next;
				legend.replaceChildren(...names.map((name, i) => {
					const key = h("i", { "aria-hidden": "true" });
					key.style.background = `var(--series-${i + 1})`;
					return h("li", {}, key, h("span", {}, name), h("b"));
				}));
				build();
			} else {
				u.setData(data);
			}
			read(u.cursor.idx);
		},
		destroy() {
			observer.disconnect();
			removeEventListener("resize", resize);
			theme.removeEventListener("change", repaint);
			u?.destroy();
		},
	};
}
