/** Where the bar of the views stands: the arithmetic behind `ViewBar.svelte`. */

export interface BarWord {
	/** What stands in an item, its number included. */
	width: number;
	/** The word alone. */
	word: number;
}
export interface BarItem extends BarWord {
	left: number;
	/** The space on both sides of what stands in it. */
	pad: number;
}

/** So much of a word has to be there, and so much missing, that one sees: it goes on. */
const [PEEK, MISSING] = [20, 10];
/** The usual space beside a word first, then a little less or more. */
const PADS = [12, 11, 13, 10, 14, 9, 15, 8, 16, 17, 18, 19, 20];

/** The items side by side. */
export function place(words: readonly BarWord[], start: number, pad: number): BarItem[] {
	let left = start;
	return words.map((w) => {
		const item = { ...w, left, pad };
		left += end(item) - left;
		return item;
	});
}
const end = (i: BarItem) => i.left + i.width + 2 * i.pad;

/** Whether the right edge of the screen cuts one of the words. */
const cuts = (items: readonly BarItem[], edge: number) =>
	items.some((i) => {
		const from = i.left + i.pad;
		return edge >= from + PEEK && edge <= from + i.word - MISSING;
	});

/**
 * The space beside the words with which one of them is cut at the edge while the bar stands at its
 * beginning. An edge that falls between two words would look like the end of the bar.
 */
export function barPad(words: readonly BarWord[], start: number, room: number): number {
	const good = (pad: number) => {
		const items = place(words, start, pad);
		const last = items.at(-1);
		return !last || end(last) <= room || cuts(items, room);
	};
	return PADS.find(good) ?? PADS[0];
}

/** How far to scroll so that the item is in the middle and a word is cut at the right edge. */
export function barScroll(items: readonly BarItem[], index: number, room: number): number {
	const item = items[index];
	const last = items.at(-1);
	if (!item || !last) return 0;
	const most = Math.max(0, end(last) + items[0].left - room);
	const clamp = (x: number) => Math.min(most, Math.max(0, Math.round(x)));
	const middle = clamp((item.left + end(item) - room) / 2);
	const whole = (x: number) => x <= item.left && x + room >= end(item);
	for (let step = 0; step <= 64; step += 2)
		for (const x of [clamp(middle + step), clamp(middle - step)])
			if (whole(x) && (x >= most || cuts(items, x + room))) return x;
	return middle;
}
