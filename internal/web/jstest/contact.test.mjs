import assert from "node:assert/strict";
import { test } from "node:test";
import { TIMEOUT } from "../static/api.js";
import { contact } from "../static/contact.js";

test("uma resposta lenta isolada não mostra o aviso", () => {
	const c = contact();
	assert.equal(c.failed(), false);
	assert.equal(c.succeeded(), false);
	assert.equal(c.failed(), false);
});
test("duas falhas seguidas mostram o aviso, e a volta some com ele", () => {
	const c = contact();
	c.failed();
	assert.equal(c.failed(), true);
	assert.equal(c.failed(), true);
	assert.equal(c.succeeded(), false);
	assert.equal(c.failed(), false);
});
test("espera pelo menos 15 s por uma resposta", () => assert.ok(TIMEOUT >= 15_000));
