import assert from "node:assert/strict";
import { test } from "node:test";
import { layout, sparkPath } from "../static/layout.js";

test("uma TV Full HD acomoda até 24 sem rolagem", () => {
	for (let n = 1; n <= 24; n++) {
		const r = layout(n, 1888, 960);
		const rows = Math.ceil(n / r.columns);
		assert.equal(r.scroll, false);
		assert.ok(rows * r.cardHeight + (rows - 1) * 16 <= 960, `n=${n}`);
		assert.ok(r.cardHeight <= 0.75 * ((1888 - (r.columns - 1) * 16) / r.columns));
	}
});
test("poucos servidores ficam grandes", () => {
	assert.equal(layout(2, 1888, 960).columns, 2);
	assert.equal(layout(4, 1888, 960).columns, 2);
	assert.ok(layout(2, 1888, 960).spark);
});
test("acima de 24 rola", () => assert.equal(layout(25, 1888, 960).scroll, true));
test("celular em uma coluna", () => assert.equal(layout(3, 343, 600).columns, 1));
test("cartão baixo perde o minigráfico", () => assert.equal(layout(24, 1334, 620).spark, false));
test("sem servidores", () => assert.equal(layout(0, 1888, 960).columns, 1));
test("janela baixa mantém um tamanho mínimo e rola", () => {
	const r = layout(24, 1000, 300);
	assert.equal(r.cardHeight, 110);
	assert.equal(r.scroll, true);
});
test("buraco interrompe a linha", () => {
	assert.equal(sparkPath([0, 100, null, 50, 50]).match(/M/g).length, 2);
	assert.equal(sparkPath([null, null]), "");
	assert.match(sparkPath([null, 50, null]), /^M/); // ponto isolado continua visível
});
