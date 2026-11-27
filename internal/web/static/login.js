import { api } from "./api.js";
import { form, h } from "./dom.js";

export function loginView(done) {
	const element = h("section", { class: "login" });
	let showing = null;

	function render(passwordSet) {
		if (passwordSet === showing) return; // keep what is being typed
		showing = passwordSet;
		if (!passwordSet) {
			element.replaceChildren(
				h("h1", {}, "Defina a senha do painel"),
				h("p", {}, "Execute este comando na máquina onde o painel está instalado:"),
				h("pre", {}, h("code", {}, "sudo -u ncc-panel /usr/local/bin/ncc-panel set-password")),
				h("p", {}, "Esta página continua sozinha depois disso."),
			);
			return;
		}
		const input = h("input", { type: "password", id: "password", autocomplete: "current-password", required: true });
		element.replaceChildren(
			h("h1", {}, "Entrar"),
			form(
				async () => {
					await api("POST", "/api/login", { password: input.value });
					done();
				},
				h("label", { for: "password" }, "Senha do administrador"),
				input,
				h("button", { type: "submit" }, "Entrar"),
			),
		);
		input.focus();
	}

	return {
		element,
		async refresh() {
			render((await api("GET", "/api/auth/status")).password_set);
		},
	};
}
