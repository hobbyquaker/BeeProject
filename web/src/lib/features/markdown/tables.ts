/**
 * How wide the columns of a table want to be, for the page and for the editor alike.
 *
 * Left alone, a browser squeezes the columns of a table that does not fit to their longest word.
 * From the length of the texts each column gets a width it should not go below: short texts stay on
 * one line, long ones get room for a few words per line. It is counted, not measured, so it is
 * there before the table is painted and nothing moves afterwards. `markdown.css` weighs it against
 * the room there is.
 */

export interface TablePlan {
	/** Per column, in `ch`. */
	widths: number[];
	/** What a column may insist on when there is no room, in `ch`. */
	cap: number;
	/** The first column is narrow enough to stay while the others scroll: always, or on wide screens. */
	pin: 'always' | 'wide' | null;
}

const ONE_LINE = 19;
/** A number or an address that is not much longer is not broken either. */
const ONE_TOKEN = 25;

/** Roughly how wide a text is in `ch` (the width of a zero): most small letters are narrower. */
export function textWidth(text: string): number {
	let width = 0;
	for (const c of text)
		width += /[\s.,:;'’|!()[\]/ijlftrI-]/.test(c)
			? 0.6
			: /[mwMWÄÖÜ@%\p{Lu}]/u.test(c)
				? 1.2
				: /\p{Ll}/u.test(c)
					? 0.92
					: 1;
	return width;
}

/** What a text of this width asks for: up to a line it is all, beyond that 40 are two lines, 200 six. */
const wish = (width: number, token: boolean) =>
	width <= (token ? ONE_TOKEN : ONE_LINE)
		? width + 0.3
		: Math.min(36, ONE_LINE + 1 + (width - ONE_LINE) * 0.1);

/** `rows`: the texts of the cells, with a line end for every line break in them. */
export function planTable(rows: readonly (readonly string[])[]): TablePlan {
	const columns = Math.max(0, ...rows.map((row) => row.length));
	const widths = Array.from({ length: columns }, (_, i) => {
		let longest = 0;
		for (const row of rows)
			for (const line of (row[i] ?? '').split('\n'))
				longest = Math.max(longest, wish(textWidth(line.trim()), !/\s/.test(line.trim())));
		return Math.ceil(longest);
	});
	return {
		widths,
		// A few columns can share a phone; in a table that scrolls anyway they get more.
		cap: columns < 3 ? 9 : columns === 3 ? 13 : columns === 4 ? 17 : 24,
		pin: columns < 3 ? null : widths[0] <= 13 ? 'always' : widths[0] <= 22 ? 'wide' : null
	};
}

/**
 * The plan of one column, as custom properties for `markdown.css`. Of two columns one may well be wider
 * than half (a name and what there is to say about it), so each insists on a third only.
 */
export const columnStyle = (plan: TablePlan, column: number) =>
	`--w: ${plan.widths[column] ?? 1}; --cap: ${plan.cap}; --cols: ${Math.max(3, plan.widths.length)}`;

export const pinClass = (plan: TablePlan) => (plan.pin ? `md-pin-${plan.pin}` : '');

/** Of a column, only these rows carry its width: the head, and the first row where there is no head. */
export const WIDTH_ROWS = 2;

/**
 * Addresses, paths, serial numbers: what may break at any place. Words never do, not even a
 * "Wärmepumpenaußeneinheit"; only what no word can be (over 40 letters).
 */
export function longTokens(text: string): { from: number; to: number }[] {
	return [...text.matchAll(/[^\s\ufffc]{18,}/gu)]
		.filter(
			([token]) =>
				token.length > 40 || !/^[\p{L}\p{M}\p{Pd}\p{Ps}\p{Pe}\p{Pi}\p{Pf}'"’.,;:!?]+$/u.test(token)
		)
		.map((m) => ({ from: m.index, to: m.index + m[0].length }));
}

const cellText = (cell: Element): string => {
	let text = '';
	for (const node of cell.childNodes)
		text +=
			node.nodeName === 'BR'
				? '\n'
				: node instanceof Element
					? cellText(node)
					: (node.nodeValue ?? '');
	return text;
};

/** Give the tables of rendered markdown their plan. */
export function layoutTables(content: ParentNode) {
	for (const table of content.querySelectorAll<HTMLElement>('.md-table')) {
		const rows = [...table.querySelectorAll('tr')].map((tr) => [...tr.children] as HTMLElement[]);
		const plan = planTable(rows.map((row) => row.map(cellText)));
		if (plan.pin) table.classList.add(pinClass(plan));
		for (const row of rows.slice(0, WIDTH_ROWS))
			row.forEach((cell, i) => (cell.style.cssText = columnStyle(plan, i)));
		for (const cell of rows.flat()) wrapLong(cell);
	}
}

function wrapLong(cell: Element) {
	const walk = document.createTreeWalker(cell, NodeFilter.SHOW_TEXT);
	const texts: Text[] = [];
	while (walk.nextNode()) texts.push(walk.currentNode as Text);
	for (const text of texts) {
		for (const { from, to } of longTokens(text.data).reverse()) {
			const token = text.splitText(from);
			token.splitText(to - from);
			const span = document.createElement('span');
			span.className = 'md-long';
			token.replaceWith(span);
			span.append(token);
		}
	}
}

/**
 * Keep an eye on the frame of a table (`.md-table`): `data-more` says on which sides there is more
 * to see (its edge is shaded then). With a `label`, a table that scrolls can be reached and
 * scrolled with the keyboard, under this name. Returns the end of it.
 */
export function watchTable(frame: HTMLElement, label?: string): () => void {
	const box = frame.querySelector<HTMLElement>('.md-scroll');
	if (!box || typeof ResizeObserver === 'undefined') return () => {};
	const look = () => {
		const room = box.scrollWidth - box.clientWidth;
		const more = [box.scrollLeft > 1 && 'start', box.scrollLeft < room - 1 && 'end']
			.filter(Boolean)
			.join(' ');
		if (frame.dataset.more !== more) frame.dataset.more = more;
		if (label === undefined) return;
		if (room > 1) {
			box.tabIndex = 0;
			box.setAttribute('role', 'region');
			box.setAttribute('aria-label', label);
		} else for (const name of ['tabindex', 'role', 'aria-label']) box.removeAttribute(name);
	};
	const sizes = new ResizeObserver(look);
	sizes.observe(box);
	if (box.firstElementChild) sizes.observe(box.firstElementChild);
	box.addEventListener('scroll', look, { passive: true });
	return () => {
		sizes.disconnect();
		box.removeEventListener('scroll', look);
	};
}
