import { api } from "./api.js";
import { contact } from "./contact.js";
import { closeDialogs } from "./dom.js";
import { detailView } from "./detail.js";
import { listView } from "./list.js";
import { loginView } from "./login.js";
import { loadMode, saveMode } from "./mode.js";
import { settingsView } from "./settings.js";
import { wallView } from "./wall.js";

const REFRESH = 10_000;
const IDLE_AFTER = 5_000; // in full screen, then the controls hide
const root = document.getElementById("view");
const banner = document.getElementById("banner");
const logout = document.getElementById("logout");
const session = document.getElementById("session"); // visible while signed in
const tools = document.getElementById("tools");
const fullscreen = document.getElementById("fullscreen");
const modeButton = document.getElementById("mode");
document.getElementById("settings").addEventListener("click", () => (location.hash = "#/configuracoes"));

let storage; // blocked storage throws on mere access
try {
	storage = localStorage;
} catch {
	storage = undefined;
}
let mode = loadMode(storage); // "desktop" or "tv"

function applyMode() {
	const tv = mode === "tv";
	document.documentElement.classList.toggle("tv", tv);
	modeButton.textContent = tv ? "Modo desktop" : "Modo TV";
	fullscreen.hidden = !tv || !document.fullscreenEnabled;
}
applyMode();

// Both must be called directly from a click.
const enterFullscreen = () => {
	if (document.fullscreenEnabled) document.documentElement.requestFullscreen().catch(console.error);
};
const leaveFullscreen = () => {
	if (document.fullscreenElement) document.exitFullscreen().catch(console.error);
};

function setBanner(show) {
	banner.hidden = !show;
	document.body.classList.toggle("unreachable", show);
}

const reach = contact();

let view = null; // { element, refresh(), destroy?(), tools? }
let timer = null;
let running = null; // the view being refreshed

function show(next) {
	view?.destroy?.();
	view = next;
	closeDialogs();
	tools.replaceChildren(...(next.tools ?? []));
	root.replaceChildren(next.element);
	tick();
}

function route() {
	session.hidden = false;
	const server = location.hash.match(/^#\/servidor\/(\d+)$/);
	const home = () => (mode === "tv" ? wallView() : listView());
	if (location.hash === "#/configuracoes") show(settingsView());
	else show(server ? detailView(Number(server[1])) : home());
}

function login() {
	session.hidden = true;
	setBanner(false);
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
		if (view === current) setBanner(reach.succeeded());
	} catch (error) {
		if (view === current && error.status !== 401) {
			setBanner(reach.failed());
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
	if (!session.hidden) login();
});
addEventListener("hashchange", () => {
	if (!session.hidden) route();
});
addEventListener("refresh-now", () => tick());
document.addEventListener("visibilitychange", () => tick());

logout.addEventListener("click", async () => {
	try {
		await api("POST", "/api/logout");
		login();
	} catch {
		setBanner(true);
	}
});

modeButton.addEventListener("click", () => {
	mode = mode === "tv" ? "desktop" : "tv";
	saveMode(storage, mode);
	applyMode();
	if (mode === "tv") enterFullscreen();
	else leaveFullscreen();
	wake();
	route(); // the same page, drawn for the new mode
});
fullscreen.addEventListener("click", () => (document.fullscreenElement ? leaveFullscreen() : enterFullscreen()));

let idleTimer = null;
function wake() {
	clearTimeout(idleTimer);
	document.body.classList.remove("idle");
	if (mode === "tv" && document.fullscreenElement) idleTimer = setTimeout(() => document.body.classList.add("idle"), IDLE_AFTER);
}
for (const type of ["mousemove", "mousedown", "keydown", "touchstart"]) addEventListener(type, wake, { passive: true });
document.addEventListener("fullscreenchange", () => {
	fullscreen.textContent = document.fullscreenElement ? "Sair da tela cheia" : "Tela cheia";
	wake();
});

async function start() {
	try {
		const state = await api("GET", "/api/auth/status");
		setBanner(false);
		if (state.logged_in) route();
		else login();
	} catch {
		setBanner(true);
		setTimeout(start, REFRESH);
	}
}
start();
