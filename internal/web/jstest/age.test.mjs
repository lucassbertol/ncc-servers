import assert from "node:assert/strict";
import { test } from "node:test";
import { ageText, elapsed } from "../static/age.js";

test("o tempo continua contando desde a resposta do painel", () => {
	assert.equal(elapsed(4, 1000, 1000), 4);
	assert.equal(elapsed(4, 1000, 7999), 10);
	assert.equal(elapsed(0, 1000, 500), 0); // never goes back
});
test("sem dado não há tempo", () => {
	assert.equal(elapsed(null, 1000, 9000), null);
	assert.equal(elapsed(undefined, 1000, 9000), null);
});
test("texto conforme o status", () => {
	assert.equal(ageText("online", 7), "atualizado há 7 s");
	assert.equal(ageText("offline", 125), "sem dados há 2 min");
	assert.equal(ageText("waiting", null), "ainda não enviou dados");
	assert.equal(ageText("online", null), "");
});
