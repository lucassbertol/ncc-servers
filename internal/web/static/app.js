import { api } from "./api.js";
import { closeDialogs } from "./dom.js";
import { detailView } from "./detail.js";
import { listView } from "./list.js";
import { loginView } from "./login.js";

const REFRESH = 10_000;
const root = document.getElementById("view");
const banner = document.getElementById("banner");
const logout = document.getElementById("logout");

let view = null; // { element, refresh() , destroy?() }
let timer = null;
let running = null; // the view being refreshed

function show(next) {
	view?.destroy?.();
	view = next;
	closeDialogs();
	root.replaceChildren(next.element);
	tick();
}

function route() {
	logout.hidden = false;
	const server = location.hash.match(/^#\/servidor\/(\d+)$/);
	show(server ? detailView(Number(server[1])) : listView());
}

function login() {
	logout.hidden = true;
	banner.hidden = true;
	show(loginView(route));
}

// tick refreshes the current view and schedules the next time, so requests
// never overlap. Nothing runs while the tab is hidden.
async function tick() {
	clearTimeout(timer);
	const current = view;
	if (!current || document.hidden || running === current) return;
	running = current;
	try {
		await current.refresh();
		if (view === current) banner.hidden = true;
	} catch (error) {
		if (view === current && error.status !== 401) {
			banner.hidden = false;
			if (error.status !== 0 && error.status < 500) console.error(error);
		}
	} finally {
		if (running === current) running = null;
		if (view === current) {
			clearTimeout(timer);
			timer = setTimeout(tick, REFRESH);
		}
	}
}

addEventListener("session-ended", () => {
	if (!logout.hidden) login();
});
addEventListener("hashchange", () => {
	if (!logout.hidden) route();
});
addEventListener("refresh-now", () => tick());
document.addEventListener("visibilitychange", () => tick());

logout.addEventListener("click", async () => {
	try {
		await api("POST", "/api/logout");
		login();
	} catch {
		banner.hidden = false;
	}
});

async function start() {
	try {
		const state = await api("GET", "/api/auth/status");
		banner.hidden = true;
		if (state.logged_in) route();
		else login();
	} catch {
		banner.hidden = false;
		setTimeout(start, REFRESH);
	}
}
start();
