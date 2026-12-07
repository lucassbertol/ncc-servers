// Settings: for now, the Telegram bot that will send the alerts.
import { api } from "./api.js";
import { dialog, form, h } from "./dom.js";

export function settingsView() {
	let state = null;
	const situation = h("p", { class: "situation", role: "status" });
	const notice = h("p", { class: "notice", role: "status" });
	const token = h("input", { id: "tg-token", type: "password", autocomplete: "off", spellcheck: "false" });
	const chatId = h("input", { id: "tg-chat", inputmode: "numeric", autocomplete: "off", spellcheck: "false" });
	const chats = h("div", { class: "chat-list", hidden: true });
	const say = (text) => (notice.textContent = text);

	const detect = h("button", {
		type: "button", class: "quiet",
		onclick: async () => {
			say("Procurando conversas do bot…");
			chats.hidden = true;
			try {
				const found = await api("POST", "/api/telegram/chats", { token: token.value.trim() });
				if (found.length === 0) {
					say("Nenhuma conversa encontrada. Mande uma mensagem ao bot (ou adicione-o ao grupo) e tente de novo.");
					return;
				}
				say("Escolha o chat que vai receber os avisos:");
				chats.replaceChildren(...found.map((c) => h("button", {
					type: "button", class: "quiet",
					onclick: () => {
						chatId.value = c.id;
						chats.hidden = true;
						say(`Chat escolhido: ${c.title || c.id}. Agora clique em Salvar.`);
					},
				}, `${c.title || "sem nome"} (${c.id})`)));
				chats.hidden = false;
			} catch (e) {
				say(e.message);
			}
		},
	}, "Detectar chat");

	const test = h("button", {
		type: "button", class: "quiet",
		onclick: async () => {
			say("Enviando…");
			try {
				await api("POST", "/api/telegram/test");
				say("Mensagem de teste enviada. Confira no Telegram.");
			} catch (e) {
				say(e.message);
			}
		},
	}, "Enviar mensagem de teste");

	const remove = h("button", {
		type: "button", class: "quiet danger-text",
		onclick: () => dialog("Remover configuração do Telegram", (close) => [
			h("p", {}, "O painel deixa de ter o token e o chat. Para voltar, será preciso configurar de novo."),
			form(async () => {
				await api("DELETE", "/api/telegram");
				close();
				token.value = chatId.value = "";
				say("Configuração removida.");
				await view.refresh();
			}, h("div", { class: "actions" },
				h("button", { type: "submit", class: "danger" }, "Remover"),
				h("button", { type: "button", class: "quiet", onclick: close }, "Cancelar"))),
		]),
	}, "Remover configuração");

	const save = form(
		async () => {
			say("");
			state = await api("PUT", "/api/telegram", { token: token.value.trim(), chat_id: chatId.value.trim() });
			token.value = "";
			say("Salvo. Use \"Enviar mensagem de teste\" para conferir.");
			render();
		},
		h("label", { for: "tg-token" }, "Token do bot"),
		token,
		h("label", { for: "tg-chat" }, "ID do chat"),
		h("div", { class: "inline" }, chatId, detect),
		chats,
		h("div", { class: "actions" }, h("button", { type: "submit" }, "Salvar"), test, remove),
	);

	const unavailable = h("p", { class: "caution", hidden: true },
		"Falta o arquivo de chave que protege esta configuração. Rode de novo o instalador do painel na máquina dele.");
	const broken = h("p", { class: "caution", hidden: true },
		"Há uma configuração salva que não pode ser aberta com a chave atual (a chave foi trocada ou perdida). Configure de novo.");

	const help = h("details", { class: "help" },
		h("summary", {}, "Como criar o bot"),
		h("ol", {},
			h("li", {}, "No Telegram, converse com @BotFather, envie /newbot e siga as instruções."),
			h("li", {}, "Copie o token que ele mostrar e cole acima."),
			h("li", {}, "Mande uma mensagem ao seu bot, ou adicione-o ao grupo que vai receber os avisos."),
			h("li", {}, "Clique em \"Detectar chat\", escolha o chat e salve."),
			h("li", {}, "A máquina do painel precisa acessar a internet (api.telegram.org, porta 443).")));

	function render() {
		if (!state) return;
		const ok = state.configured;
		situation.textContent = ok
			? `Configurado: bot @${state.bot}, chat "${state.chat_title || state.chat_id}".`
			: "Não configurado.";
		unavailable.hidden = state.available;
		broken.hidden = !state.broken;
		save.hidden = !state.available;
		token.placeholder = ok ? "deixe vazio para manter o atual" : "123456789:AA…";
		if (ok && !chatId.value) chatId.value = state.chat_id;
		test.hidden = remove.hidden = !ok;
	}

	const element = h("section", { class: "settings" },
		h("p", {}, h("a", { class: "back", href: "#/" }, "‹ Todos os servidores")),
		h("h1", {}, "Configurações"),
		h("section", { class: "panel" },
			h("h2", {}, "Avisos pelo Telegram"),
			situation, unavailable, broken, save, notice, help));

	const view = {
		element,
		async refresh() {
			state = await api("GET", "/api/telegram");
			render();
		},
	};
	return view;
}
