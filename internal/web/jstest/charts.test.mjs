import assert from "node:assert/strict";
import { test } from "node:test";

// The smallest page the chart needs.
function element() {
	return {
		children: [], style: {}, hidden: false, textContent: "", clientWidth: 400,
		append(...c) { this.children.push(...c); },
		replaceChildren(...c) { this.children = c; },
		get lastChild() { return this.children.at(-1); },
		setAttribute() {}, addEventListener() {},
	};
}
let themeChanged;
let built = 0;
Object.assign(globalThis, {
	document: { createElement: element, documentElement: { classList: { contains: () => false } } },
	getComputedStyle: () => ({ getPropertyValue: () => "", fontSize: "14px" }),
	matchMedia: () => ({ addEventListener: (_, f) => (themeChanged = f), removeEventListener() {} }),
	ResizeObserver: class { observe() {} disconnect() {} },
	addEventListener() {}, removeEventListener() {}, innerHeight: 800,
	uPlot: class {
		constructor(options) { built++; this.cursor = {}; options.hooks.setCursor[0](this); }
		setData() {} setSize() {} destroy() {}
	},
});
const { chart } = await import("../static/charts.js");

test("mudar o tema com um gráfico sem dados não quebra", () => {
	const c = chart("CPU", { format: String, max: 100 });
	c.update([1, 2], [["CPU", [null, null]]], false);
	assert.doesNotThrow(themeChanged);
	c.update([1, 2], [["CPU", [1, 2]]], false);
	assert.equal(built, 1);
});
test("o tema redesenha um gráfico visível, e um escondido quando voltar", () => {
	built = 0;
	const c = chart("CPU", { format: String, max: 100 });
	c.update([1, 2], [["CPU", [1, 2]]], false);
	themeChanged();
	assert.equal(built, 2);
	c.update([1, 2], [["CPU", [null, null]]], false);
	themeChanged();
	assert.equal(built, 2);
	c.update([1, 2], [["CPU", [1, 2]]], false);
	assert.equal(built, 3);
});
