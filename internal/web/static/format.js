export const HIGH = 90;

export const isHigh = (v) => v != null && Math.round(v) >= HIGH;

export const percent = (v) => (v == null ? "—" : `${Math.round(v)}%`);

export const share = (used, total) => (total > 0 ? (used / total) * 100 : null);

const UNITS = ["B", "KB", "MB", "GB", "TB", "PB"];

export function bytes(v) {
	if (v == null) return "—";
	let i = 0;
	while (v >= 1024 && i < UNITS.length - 1) {
		v /= 1024;
		i++;
	}
	const digits = i === 0 || v >= 100 ? 0 : 1;
	return `${v.toLocaleString("pt-BR", { maximumFractionDigits: digits })} ${UNITS[i]}`;
}

export const rate = (v) => (v == null ? "—" : `${bytes(v)}/s`);

export function duration(seconds) {
	if (seconds == null) return "—";
	if (seconds < 60) return `${Math.floor(seconds)} s`;
	if (seconds < 3600) return `${Math.floor(seconds / 60)} min`;
	if (seconds < 86400) return `${Math.floor(seconds / 3600)} h`;
	const days = Math.floor(seconds / 86400);
	return days === 1 ? "1 dia" : `${days} dias`;
}

export const STATUS = {
	online: { symbol: "●", label: "online" },
	offline: { symbol: "○", label: "offline" },
	waiting: { symbol: "◌", label: "aguardando" },
};
