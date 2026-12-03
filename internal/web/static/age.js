// How long ago the data of a server arrived.
import { duration } from "./format.js";

// elapsed adds the time since the panel answered, at fetchedAt, to the age it
// reported, so the screen keeps counting between answers.
export function elapsed(seconds, fetchedAt, now) {
	return seconds == null ? null : seconds + Math.max(0, Math.floor((now - fetchedAt) / 1000));
}

export function ageText(status, seconds) {
	if (status === "waiting") return "ainda não enviou dados";
	if (seconds == null) return "";
	return `${status === "offline" ? "sem dados há" : "atualizado há"} ${duration(seconds)}`;
}

// aging keeps elements up to date every second. paint receives the function that
// turns a reported age into the age now; received marks a new answer.
export function aging(paint) {
	let fetchedAt = performance.now();
	const now = (seconds) => elapsed(seconds, fetchedAt, performance.now());
	const timer = setInterval(() => paint(now), 1000);
	return {
		received() {
			fetchedAt = performance.now();
			paint(now);
		},
		stop: () => clearInterval(timer),
	};
}
