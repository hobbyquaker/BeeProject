/** Fuzzy matching for the palette: every word of the query has to be found, umlauts do not matter. */

export interface Match {
	/** 0 to 1; 1 is the very same text. */
	score: number;
	/** What to highlight in the text: [from, to) pairs, sorted, without overlaps. */
	ranges: [number, number][];
}

/** Lower case without accents, one character for one character, so positions stay valid. */
export function fold(text: string): string {
	let out = '';
	for (const ch of text)
		out += ch.length > 1 ? ch : (ch.normalize('NFD')[0] ?? ch).toLowerCase()[0];
	return out;
}

export const words = (query: string): string[] => fold(query).split(/\s+/).filter(Boolean);

const isStart = (text: string, i: number) => i === 0 || !/[\p{L}\p{N}]/u.test(text[i - 1]);

/** One folded word in a folded text. */
function find(word: string, text: string): Match | null {
	let first = -1;
	for (let i = text.indexOf(word); i >= 0; i = text.indexOf(word, i + 1)) {
		if (isStart(text, i)) {
			const whole = word.length === text.length;
			return { score: whole ? 1 : i === 0 ? 0.9 : 0.8, ranges: [[i, i + word.length]] };
		}
		if (first < 0) first = i;
	}
	if (first >= 0) return { score: 0.6, ranges: [[first, first + word.length]] };
	return word.length < 3 ? null : scattered(word, text);
}

/** "nwpr" in "new project": in order, beginning at a word, not spread over the whole text. */
function scattered(word: string, text: string): Match | null {
	for (let start = text.indexOf(word[0]); start >= 0; start = text.indexOf(word[0], start + 1)) {
		if (!isStart(text, start)) continue;
		const ranges: [number, number][] = [];
		let at = start;
		for (const ch of word) {
			const i = text.indexOf(ch, at);
			if (i < 0 || i - start > word.length * 2 + 2) {
				ranges.length = 0;
				break;
			}
			ranges.push([i, i + 1]);
			at = i + 1;
		}
		if (ranges.length > 0) return { score: 0.3, ranges: merge(ranges) };
	}
	return null;
}

function merge(ranges: [number, number][]): [number, number][] {
	const out: [number, number][] = [];
	for (const [from, to] of [...ranges].sort((a, b) => a[0] - b[0])) {
		const last = out.at(-1);
		if (last && from <= last[1]) last[1] = Math.max(last[1], to);
		else out.push([from, to]);
	}
	return out;
}

/** The query against a label; words that are not in it may be in the `keywords` (worth less). */
export function match(query: string, label: string, keywords = ''): Match | null {
	const text = fold(label);
	const extra = fold(keywords);
	let sum = 0;
	const ranges: [number, number][] = [];
	const all = words(query);
	if (all.length === 0) return { score: 0, ranges: [] };
	for (const word of all) {
		const inLabel = find(word, text);
		// Keywords are for synonyms: a word of them has to be begun properly, nothing fuzzy.
		const inExtra = extra && new RegExp(`(^|[^\\p{L}\\p{N}])${escape(word)}`, 'u').test(extra);
		if (inLabel && !(inExtra && inLabel.score < 0.5)) {
			sum += inLabel.score;
			ranges.push(...inLabel.ranges);
		} else if (inExtra) sum += 0.7;
		else return null;
	}
	return { score: sum / all.length, ranges: merge(ranges) };
}

const escape = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/** Cut a text into plain and highlighted pieces. */
export function pieces(
	text: string,
	ranges: readonly [number, number][]
): { text: string; hit: boolean }[] {
	const out: { text: string; hit: boolean }[] = [];
	let at = 0;
	for (const [from, to] of ranges) {
		if (from > at) out.push({ text: text.slice(at, from), hit: false });
		out.push({ text: text.slice(from, to), hit: true });
		at = to;
	}
	if (at < text.length) out.push({ text: text.slice(at), hit: false });
	return out;
}

/** Where the words of a query stand in a text the server found (words it lacks are left out). */
export function highlight(query: string, text: string): [number, number][] {
	const folded = fold(text);
	const ranges: [number, number][] = [];
	for (const word of words(query)) {
		const i = folded.indexOf(word);
		if (i >= 0) ranges.push([i, i + word.length]);
	}
	return merge(ranges);
}
