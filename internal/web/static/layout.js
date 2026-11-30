// Pure geometry of the wall, without access to the page.

export const MAX_FIT = 24; // servers that fit a Full HD screen without scrolling
const NARROW = 700; // below this width: one column
const NARROW_CARD = 220;
const MIN_CARD = 110;
const SPARK_FROM = 190; // lower cards leave the small chart out

// layout chooses the columns and the card height for the space available.
export function layout(count, width, height, gap = 16) {
	const total = Math.max(count, 1);
	if (width < NARROW) {
		const scroll = total * NARROW_CARD + (total - 1) * gap > height;
		return { columns: 1, cardHeight: NARROW_CARD, spark: true, scroll };
	}
	const shown = Math.min(total, MAX_FIT);
	let best;
	for (let columns = 1; columns <= shown; columns++) {
		const rows = Math.ceil(shown / columns);
		const w = (width - (columns - 1) * gap) / columns;
		const h = (height - (rows - 1) * gap) / rows;
		const score = Math.min(w / 16, h / 10); // the largest 16:10 card
		if (!best || score > best.score) best = { score, columns, h: Math.min(h, 0.75 * w) };
	}
	const cardHeight = Math.max(MIN_CARD, Math.floor(best.h));
	return {
		columns: best.columns,
		cardHeight,
		spark: cardHeight >= SPARK_FROM,
		scroll: count > MAX_FIT || best.h < MIN_CARD,
	};
}

// sparkPath draws percentages in a 100×100 box. A missing value breaks the
// line; a value on its own becomes a dot.
export function sparkPath(values) {
	const step = values.length > 1 ? 100 / (values.length - 1) : 0;
	const point = (i) => `${+(i * step).toFixed(2)} ${+(100 - values[i]).toFixed(2)}`;
	let path = "";
	for (let i = 0; i < values.length; i++) {
		if (values[i] == null) continue;
		if (values[i - 1] != null) path += `L${point(i)}`;
		else path += values[i + 1] != null ? `M${point(i)}` : `M${point(i)}h0.01`;
	}
	return path;
}
