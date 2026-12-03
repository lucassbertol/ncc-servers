import { STATUS, isHigh, percent } from "./format.js";

// h builds an element. Text children are always inserted as text.
export function h(tag, props = {}, ...children) {
	const el = document.createElement(tag);
	for (const [key, value] of Object.entries(props)) {
		if (value == null || value === false) continue;
		if (key.startsWith("on")) el.addEventListener(key.slice(2), value);
		else if (key === "class") el.className = value;
		else el.setAttribute(key, value === true ? "" : value);
	}
	el.append(...children.filter((c) => c != null && c !== false));
	return el;
}

export function status(name) {
	const s = STATUS[name] ?? STATUS.waiting;
	return h("span", { class: `status ${name}` }, h("span", { "aria-hidden": "true" }, s.symbol), ` ${s.label}`);
}

// meter shows a percentage as a number and a bar. High values also get a
// warning sign, so they do not depend on color.
export function meter(value) {
	if (value == null) return h("span", { class: "meter empty" }, "—");
	const high = isHigh(value);
	const fill = h("i");
	fill.style.width = `${Math.min(100, Math.max(0, value))}%`;
	return h(
		"span",
		{ class: high ? "meter high" : "meter" },
		h("b", {}, percent(value)),
		high && h("span", { class: "warn", role: "img", "aria-label": "alto", title: "90% ou mais" }, "⚠"),
		h("span", { class: "bar", "aria-hidden": "true" }, fill),
	);
}

// dialog opens a modal window. build receives the close function.
export function dialog(title, build) {
	const box = h("dialog", { "aria-label": title });
	const close = () => box.close();
	box.append(h("h2", {}, title), ...build(close));
	box.addEventListener("close", () => box.remove());
	document.body.append(box);
	box.showModal();
	return box;
}

// form runs submit once at a time and shows its error inside the form.
export function form(submit, ...children) {
	const error = h("p", { class: "error", role: "alert" });
	let busy = false;
	return h(
		"form",
		{
			onsubmit: async (event) => {
				event.preventDefault();
				if (busy) return;
				busy = true;
				error.textContent = "";
				try {
					await submit(event.target);
				} catch (e) {
					error.textContent = e.message;
				} finally {
					busy = false;
				}
			},
		},
		...children,
		error,
	);
}

export const closeDialogs = () => document.querySelectorAll("dialog").forEach((d) => d.close());

// commandBox shows a command to run on a server. secret says it carries a code
// that cannot be shown again. Copying selects the text, which also works where
// the clipboard API is unavailable.
export function commandBox(command, close, secret = true) {
	const text = h("textarea", { readonly: true, rows: 4, spellcheck: "false", "aria-label": "Comando de instalação" });
	text.value = command;
	const note = h("span", { role: "status" });
	const copy = () => {
		text.focus();
		text.select();
		note.textContent = document.execCommand("copy") ? "Comando copiado." : "Copie o texto selecionado com Ctrl+C.";
	};
	return [
		h("p", {}, "Cole este comando no terminal do servidor:"),
		text,
		secret && h("p", { class: "caution" }, "O código não será mostrado de novo. Copie antes de fechar."),
		h("div", { class: "actions" }, h("button", { type: "button", onclick: copy }, "Copiar comando"),
			h("button", { type: "button", class: "quiet", onclick: close }, "Fechar"), note),
	].filter(Boolean);
}
