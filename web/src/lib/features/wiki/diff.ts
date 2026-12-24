/**
 * Differences between two texts, made for prose: lines that changed only in part are shown once,
 * with the words that went and came. And the three-way comparison for a save that collided.
 */
import { diffArrays, diffWordsWithSpace } from 'diff';

export interface Part {
	kind: 'same' | 'add' | 'del';
	text: string;
}
export type Row =
	| { kind: 'same' | 'add' | 'del'; text: string }
	| { kind: 'change'; parts: Part[] }
	/** Unchanged lines that are folded away. */
	| { kind: 'gap'; lines: string[] };

const lines = (text: string) => (text ? text.split('\n') : []);

export function wordParts(before: string, after: string): Part[] {
	return diffWordsWithSpace(before, after).map((c) => ({
		kind: c.added ? 'add' : c.removed ? 'del' : 'same',
		text: c.value
	}));
}

/** How much of two lines is the same, 0 to 1. */
function likeness(a: string, b: string): number {
	if (!a.trim() || !b.trim()) return 0;
	const same = wordParts(a, b)
		.filter((p) => p.kind === 'same')
		.reduce((n, p) => n + p.text.replace(/[\s|]/g, '').length, 0);
	const sizes = [a, b].map((s) => s.replace(/[\s|]/g, '').length);
	const [short, long] = [Math.min(...sizes), Math.max(...sizes)];
	// A sentence that was continued is still that sentence.
	return Math.max(same / long, short >= 12 ? (0.6 * same) / short : 0);
}
const ALIKE = 0.45;

/** Pair the lines that were rewritten with what they became, in order. */
function pairUp(del: string[], add: string[]): Row[] {
	const n = del.length;
	const m = add.length;
	// A rewritten chapter: comparing everything with everything takes long and tells nothing.
	if (n * m > 2500)
		return [
			...del.map((text): Row => ({ kind: 'del', text })),
			...add.map((text): Row => ({ kind: 'add', text }))
		];
	const like = del.map((d) => add.map((a) => likeness(d, a)));
	const best = Array.from({ length: n + 1 }, () => new Array<number>(m + 1).fill(0));
	for (let i = n - 1; i >= 0; i--)
		for (let j = m - 1; j >= 0; j--)
			best[i][j] = Math.max(
				best[i + 1][j],
				best[i][j + 1],
				like[i][j] >= ALIKE ? like[i][j] + best[i + 1][j + 1] : 0
			);
	const rows: Row[] = [];
	let i = 0;
	let j = 0;
	while (i < n || j < m) {
		if (i < n && j < m && like[i][j] >= ALIKE && best[i][j] === like[i][j] + best[i + 1][j + 1]) {
			rows.push({ kind: 'change', parts: wordParts(del[i++], add[j++]) });
		} else if (i < n && (j >= m || best[i][j] === best[i + 1][j])) {
			rows.push({ kind: 'del', text: del[i++] });
		} else {
			rows.push({ kind: 'add', text: add[j++] });
		}
	}
	return rows;
}

/** The rows of a diff. Longer unchanged stretches are folded, `context` lines stay around a change. */
export function diffRows(before: string, after: string, context = 2): Row[] {
	const rows: Row[] = [];
	let del: string[] = [];
	let add: string[] = [];
	const flush = () => {
		rows.push(...pairUp(del, add));
		del = [];
		add = [];
	};
	const same: { from: number; to: number }[] = [];
	for (const change of diffArrays(lines(before), lines(after))) {
		if (change.removed) del.push(...change.value);
		else if (change.added) add.push(...change.value);
		else {
			flush();
			same.push({ from: rows.length, to: rows.length + change.value.length });
			rows.push(...change.value.map((text): Row => ({ kind: 'same', text })));
		}
	}
	flush();
	for (const { from, to } of same.reverse()) {
		const start = from === 0 ? 0 : from + context;
		const end = to === rows.length ? to : to - context;
		if (end - start < 4) continue;
		const hidden = rows.slice(start, end).map((r) => (r as { text: string }).text);
		rows.splice(start, end - start, { kind: 'gap', lines: hidden });
	}
	return rows;
}

// ---- Three ways -----------------------------------------------------------------------------

export type Segment =
	| { kind: 'agreed'; lines: string[] }
	| { kind: 'conflict'; base: string[]; mine: string[]; theirs: string[] };

interface Hunk {
	from: number;
	to: number;
	lines: string[];
}

function hunks(base: string[], next: string[]): Hunk[] {
	const out: Hunk[] = [];
	let at = 0;
	let open: Hunk | null = null;
	for (const change of diffArrays(base, next)) {
		if (!change.added && !change.removed) {
			at += change.value.length;
			open = null;
			continue;
		}
		if (!open) out.push((open = { from: at, to: at, lines: [] }));
		if (change.removed) open.to = at += change.value.length;
		else open.lines.push(...change.value);
	}
	return out;
}

/**
 * What two people made of the same text. Changes of only one of them are taken over; where both
 * changed the same or touching lines, somebody has to choose.
 */
export function compareThree(base: string, mine: string, theirs: string): Segment[] {
	const b = lines(base);
	const sides = [hunks(b, lines(mine)), hunks(b, lines(theirs))];
	const all = sides
		.flatMap((list, side) => list.map((h) => ({ ...h, side })))
		.sort((x, y) => x.from - y.from || x.to - y.to);
	const out: Segment[] = [];
	const agreed = (more: string[]) => {
		const last = out.at(-1);
		if (last?.kind === 'agreed') last.lines.push(...more);
		else if (more.length) out.push({ kind: 'agreed', lines: [...more] });
	};
	let at = 0;
	for (let i = 0; i < all.length;) {
		const from = all[i].from;
		let to = all[i].to;
		const group = [all[i++]];
		while (i < all.length && all[i].from <= to) {
			to = Math.max(to, all[i].to);
			group.push(all[i++]);
		}
		agreed(b.slice(at, from));
		const version = (side: number) => {
			const text: string[] = [];
			let pos = from;
			for (const h of group.filter((g) => g.side === side)) {
				text.push(...b.slice(pos, h.from), ...h.lines);
				pos = h.to;
			}
			return [...text, ...b.slice(pos, to)];
		};
		const [m, t] = [version(0), version(1)];
		const touched = (side: number) => group.some((g) => g.side === side);
		if (!touched(1) || m.join('\n') === t.join('\n')) agreed(m);
		else if (!touched(0)) agreed(t);
		else out.push({ kind: 'conflict', base: b.slice(from, to), mine: m, theirs: t });
		at = to;
	}
	agreed(b.slice(at));
	return out;
}

const LIST_OR_ROW = /^\s*(?:[-*+]|\d+[.)]|\|)/;

export type Choice = 'mine' | 'theirs' | 'both';

/** The text that comes out of the choices, one per conflict in order. No choice: both versions. */
export function resolve(segments: readonly Segment[], choices: readonly (Choice | undefined)[]) {
	let n = 0;
	return segments
		.flatMap((s) => {
			if (s.kind === 'agreed') return s.lines;
			const choice = choices[n++] ?? 'both';
			if (choice !== 'both') return s[choice];
			// Paragraphs need a blank line between them; the points of a list and the rows of a table stay
			// together.
			const joined = s.mine.length && s.theirs.length;
			const list = LIST_OR_ROW.test(s.mine.at(-1) ?? '') && LIST_OR_ROW.test(s.theirs[0] ?? '');
			const gap = joined && !list ? [''] : [];
			return [...s.mine, ...gap, ...s.theirs];
		})
		.join('\n');
}
