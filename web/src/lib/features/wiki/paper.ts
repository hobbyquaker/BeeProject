/**
 * Tables on paper, which cannot scroll: a table that is too wide gets smaller type, down to what can
 * still be read. One that needs more than that gets a sheet in landscape, together with its heading.
 * Only a table too wide even for that is broken inside its words. The rules are in `wiki.css`.
 */

/** What a sheet of A4 leaves between the margins of `@page`, in CSS pixels (18 mm each). */
const MM = 96 / 25.4;
const PORTRAIT = (210 - 36) * MM - 2;
const LANDSCAPE = (297 - 36) * MM - 2;
/** What a list or a quotation takes of it. */
const INDENT = 48;
/** The smallest type: 7.4 pt where the text has 11 pt. */
const SMALLEST = 0.72;

export interface Fit {
	/** Factor for the type. */
	scale: number;
	landscape: boolean;
	/** Break inside words. */
	breaks: boolean;
}

/**
 * `needed`: how wide the table is at full size with no word broken. Only a block of the page can have
 * a sheet of its own; a table `inside` a list or a quotation has to do with what is left there.
 */
export function fit(needed: number, inside = false): Fit {
	const scale = (room: number) => Math.min(1, Math.floor((room / needed) * 100) / 100);
	const upright = scale(inside ? PORTRAIT - INDENT : PORTRAIT);
	if (upright >= SMALLEST) return { scale: upright, landscape: false, breaks: false };
	if (inside) return { scale: SMALLEST, landscape: false, breaks: true };
	if (scale(LANDSCAPE) >= SMALLEST)
		return { scale: scale(LANDSCAPE), landscape: true, breaks: false };
	return { scale: SMALLEST, landscape: true, breaks: true };
}

/**
 * Fits the tables in `root`, which has to have the paper's styles already. `note` stands above a table
 * that gets its own sheet, on the screen only.
 */
export function fitTables(root: ParentNode, note = '') {
	const tables = [...root.querySelectorAll<HTMLElement>('.md-table')];
	const widths = () => {
		for (const table of tables) table.classList.add('wiki-measure');
		const found = tables.map((table) => table.getBoundingClientRect().width);
		for (const table of tables) table.classList.remove('wiki-measure');
		return found;
	};
	const inside = (table: HTMLElement) => !table.parentElement?.classList.contains('md');
	const set = (i: number, scale: number) =>
		tables[i].style.setProperty('--fit', String(Math.floor(scale * 100) / 100));

	tables.forEach((_, i) => set(i, 1));
	const fits = widths().map((width, i) => fit(width, inside(tables[i])));
	fits.forEach(({ scale }, i) => set(i, scale));
	// Lines and rounded letters do not shrink with the type: what is still too wide gives a little more.
	widths().forEach((width, i) => {
		const { scale, landscape, breaks } = fits[i];
		const room = landscape ? LANDSCAPE : PORTRAIT - (inside(tables[i]) ? INDENT : 0);
		if (width > room && !breaks) set(i, scale * (room / width) - 0.01);
	});
	tables.forEach((table, i) => {
		const { landscape, breaks } = fits[i];
		table.classList.toggle('wiki-break', breaks);
		if (!landscape) return;
		table.classList.add('wiki-landscape');
		if (note) table.dataset.note = note;
		const above = table.previousElementSibling;
		if (above && /^H[1-6]$/.test(above.tagName)) above.classList.add('wiki-landscape');
	});
}

export function unfitTables(root: ParentNode) {
	for (const el of root.querySelectorAll<HTMLElement>('.md-table, .wiki-landscape')) {
		el.classList.remove('wiki-landscape', 'wiki-break');
		el.style.removeProperty('--fit');
	}
}
