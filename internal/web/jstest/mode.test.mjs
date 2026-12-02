import assert from "node:assert/strict";
import { test } from "node:test";
import { loadMode, saveMode } from "../static/mode.js";

function memory(initial) {
	const data = new Map(initial);
	return { getItem: (k) => data.get(k) ?? null, setItem: (k, v) => data.set(k, v) };
}
const blocked = {
	getItem() { throw new Error("blocked"); },
	setItem() { throw new Error("blocked"); },
};

test("abre no desktop", () => assert.equal(loadMode(memory()), "desktop"));
test("lembra o modo TV", () => assert.equal(loadMode(memory([["ncc-mode", "tv"]])), "tv"));
test("valor desconhecido vira desktop", () => assert.equal(loadMode(memory([["ncc-mode", "x"]])), "desktop"));
test("guarda e recupera", () => {
	const s = memory();
	saveMode(s, "tv");
	assert.equal(loadMode(s), "tv");
	saveMode(s, "desktop");
	assert.equal(loadMode(s), "desktop");
});
test("armazenamento ausente ou bloqueado não quebra", () => {
	for (const s of [undefined, blocked]) {
		assert.equal(loadMode(s), "desktop");
		assert.doesNotThrow(() => saveMode(s, "tv"));
	}
});
