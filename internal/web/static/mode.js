// The way the page is shown, remembered by each browser.
const KEY = "ncc-mode";

// loadMode answers "desktop" or "tv". The storage may be missing or blocked.
export function loadMode(storage) {
	try {
		return storage?.getItem(KEY) === "tv" ? "tv" : "desktop";
	} catch {
		return "desktop";
	}
}

export function saveMode(storage, mode) {
	try {
		storage?.setItem(KEY, mode);
	} catch {
		// Without storage the choice lasts until the page is reloaded.
	}
}
