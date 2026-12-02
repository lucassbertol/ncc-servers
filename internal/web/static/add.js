import { api } from "./api.js";
import { commandBox, dialog, form, h } from "./dom.js";

export function addServer() {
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
