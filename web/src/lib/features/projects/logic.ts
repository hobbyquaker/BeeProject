/** Pure helpers of the project overview, creation and settings (unit-tested in logic.test.ts). */
import type { Member, Project, Status, StatusCategory } from '$lib/api';
import { STATUS_CATEGORIES } from '$lib/api';
import { addMonths } from '$lib/utils/dates';
import { isValidProjectKey, suggestProjectKey } from '$lib/utils/project';

// ── Overview ──

/** The first line of a greeting depends on the hour. */
export function greeting(hour: number): 'greet.morning' | 'greet.day' | 'greet.evening' {
	if (hour >= 5 && hour < 11) return 'greet.morning';
	if (hour >= 18 || hour < 5) return 'greet.evening';
	return 'greet.day';
}

/** "Maja Honig" → "Maja". */
export function firstName(name: string): string {
	return name.trim().split(/\s+/)[0] ?? '';
}

/** Markdown as one line of plain text, for the teaser on a project card. */
export function excerpt(markdown: string): string {
	return markdown
		.replace(/```[\s\S]*?(```|$)/g, ' ')
		.replace(/!\[[^\]]*\]\([^)]*\)/g, ' ')
		.replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
		.replace(/<[^>\n]+>/g, ' ')
		.replace(/^\s*(?:#{1,6}\s+|>\s?|[-*+]\s+(?:\[[ xX]\]\s+)?|\d+[.)]\s+)/gm, '')
		.replace(/^\s*[-|: ]{3,}\s*$/gm, ' ')
		.replace(/(\*\*|__|~~|`)/g, '')
		.replace(/(^|\s)[*_](\S[^*_\n]*?)[*_](?=\s|[.,;:!?)]|$)/g, '$1$2')
		.replace(/\s*\|\s*/g, ' ')
		.replace(/\s+/g, ' ')
		.trim();
}

/** The project whose target date comes next (today counts), or `null`. `today` is `YYYY-MM-DD`. */
export function nextTarget<P extends Pick<Project, 'target_date'>>(
	projects: readonly P[],
	today: string
): (P & { target_date: string }) | null {
	let best: P | null = null;
	for (const p of projects)
		if (p.target_date && p.target_date >= today && (!best || p.target_date < best.target_date!))
			best = p;
	return best as (P & { target_date: string }) | null;
}

// ── New project ──

/** A key for the name that none of the known projects uses: BR, then BR2, BR3, … */
export function suggestFreeKey(name: string, taken: ReadonlySet<string>): string {
	const key = suggestProjectKey(name);
	if (!key || !taken.has(key)) return key;
	for (let n = 2; n < 100; n++) {
		const next = key.slice(0, 6 - String(n).length) + n;
		if (isValidProjectKey(next) && !taken.has(next)) return next;
	}
	return key;
}

// ── Duplicating a project ──

/** The same day in the next year that is still to come, and how many years that is away. */
export function nextYearOf(date: string, today: string): { date: string; years: number } {
	let years = 1;
	while (addMonths(date, 12 * years) < today) years++;
	return { date: addMonths(date, 12 * years), years };
}

const YEAR = /(?<!\d)20\d\d(?!\d)/;

/** "Birthday 2025" → "Birthday 2026"; `null` for a name without a year. */
export function withNextYear(name: string, years: number): string | null {
	return YEAR.test(name) ? name.replace(YEAR, (y) => String(Number(y) + years)) : null;
}

/** A free key for the copy that still looks like the source's: BDAY → BDAY26 for a name with that year, else BDAY2. */
export function suggestCopyKey(source: string, name: string, taken: ReadonlySet<string>): string {
	const base = source.replace(/\d+$/, '');
	const year = YEAR.exec(name)?.[0].slice(2);
	const numbers = Array.from({ length: 98 }, (_, i) => String(i + 2));
	for (const n of year ? [year, ...numbers] : numbers) {
		const key = base.slice(0, 6 - n.length) + n;
		if (isValidProjectKey(key) && !taken.has(key)) return key;
	}
	return source;
}

// ── General settings: a form that survives changes made by someone else ──

/**
 * New server values arrived while a form is open: fields the person has not touched follow,
 * edited ones keep the edit.
 */
export function rebaseForm<T extends object>(form: T, base: T, next: T): T {
	const out = { ...next };
	for (const k of Object.keys(next) as (keyof T)[]) if (form[k] !== base[k]) out[k] = form[k];
	return out;
}

/** The fields of a form that differ from what the server has. */
export function changedFields<T extends object>(form: T, base: T): Partial<T> {
	const out: Partial<T> = {};
	for (const k of Object.keys(form) as (keyof T)[]) if (form[k] !== base[k]) out[k] = form[k];
	return out;
}

/** Offered currencies; the one in use is added when it is not among them. */
export const CURRENCIES: readonly string[] = [
	'EUR',
	'CHF',
	'USD',
	'GBP',
	'DKK',
	'NOK',
	'SEK',
	'ISK',
	'PLN',
	'CZK',
	'HUF',
	'RON',
	'BGN',
	'TRY',
	'CAD',
	'AUD',
	'NZD'
];

export function currencyItems(current: string, locale: string): { value: string; label: string }[] {
	const codes = CURRENCIES.includes(current) ? CURRENCIES : [current, ...CURRENCIES];
	const names = new Intl.DisplayNames([locale], { type: 'currency' });
	return codes.map((code) => {
		let name = code;
		try {
			name = names.of(code) ?? code;
		} catch {
			// not a code Intl knows: show it as it is
		}
		return { value: code, label: name === code ? code : `${code} · ${name}` };
	});
}

// ── Columns ──

export function moveItem<T>(list: readonly T[], from: number, to: number): T[] {
	const out = [...list];
	const [item] = out.splice(from, 1);
	out.splice(to, 0, item);
	return out;
}

/** Where a new column belongs: behind the last one of its kind or an earlier kind. */
export function insertIndex(
	statuses: readonly Pick<Status, 'category'>[],
	category: StatusCategory
): number {
	const rank = STATUS_CATEGORIES.indexOf(category);
	for (let i = statuses.length - 1; i >= 0; i--)
		if (STATUS_CATEGORIES.indexOf(statuses[i].category) <= rank) return i + 1;
	return 0;
}

export interface RowBox {
	top: number;
	height: number;
}

/** Where a dragged row lands: it passes a neighbour once its leading edge crosses the middle. */
export function dropIndex(rows: readonly RowBox[], from: number, dy: number): number {
	const me = rows[from];
	const middle = (r: RowBox) => r.top + r.height / 2;
	let to = from;
	if (dy > 0) {
		for (let i = from + 1; i < rows.length; i++)
			if (me.top + me.height + dy > middle(rows[i])) to = i;
	} else {
		for (let i = from - 1; i >= 0; i--) if (me.top + dy < middle(rows[i])) to = i;
	}
	return to;
}

/** How far row `i` makes room while the row `from` hovers over the place `to`. */
export function rowShift(rows: readonly RowBox[], from: number, to: number, i: number): number {
	if (i > from && i <= to) return -rows[from].height;
	if (i < from && i >= to) return rows[from].height;
	return 0;
}

/** The final offset of the dragged row itself. */
export function settleOffset(rows: readonly RowBox[], from: number, to: number): number {
	const a = rows[from];
	const b = rows[to];
	return to > from ? b.top + b.height - (a.top + a.height) : b.top - a.top;
}

export function isLastDone(
	statuses: readonly Pick<Status, 'id' | 'category'>[],
	id: number
): boolean {
	const done = statuses.filter((s) => s.category === 'done');
	return done.length === 1 && done[0].id === id;
}

/**
 * The column offered for the tasks of a deleted one: the nearest of the same kind, else the
 * nearest that is not `done`, else any.
 */
export function defaultMoveTarget(
	statuses: readonly Pick<Status, 'id' | 'category'>[],
	id: number
): number | null {
	const at = statuses.findIndex((s) => s.id === id);
	if (at < 0) return null;
	const others = statuses
		.map((s, i) => ({ s, distance: Math.abs(i - at) }))
		.filter((x) => x.s.id !== id)
		.sort((a, b) => a.distance - b.distance)
		.map((x) => x.s);
	const pick =
		others.find((s) => s.category === statuses[at].category) ??
		others.find((s) => s.category !== 'done') ??
		others[0];
	return pick?.id ?? null;
}

export type CategoryEffect = 'finish' | 'reopen' | 'reset' | 'unstart' | 'start';

/**
 * What changing a column's kind does to the tasks in it (docs/api.md: `started_at` and
 * `completed_at` follow), or `null` when nothing recorded changes.
 */
export function categoryEffect(from: StatusCategory, to: StatusCategory): CategoryEffect | null {
	if (from === to) return null;
	if (to === 'done') return 'finish';
	if (from === 'done') return to === 'active' ? 'reopen' : 'reset';
	if (from === 'active') return 'unstart';
	return to === 'active' ? 'start' : null;
}

// ── Labels and people ──

/** Same name, ignoring case and surrounding space, on another label. */
export function labelNameTaken(
	labels: readonly { id: number; name: string }[],
	name: string,
	exceptId?: number
): boolean {
	const n = name.trim().toLowerCase();
	return labels.some((l) => l.id !== exceptId && l.name.trim().toLowerCase() === n);
}

/** The first colour not yet used, so new labels are easy to tell apart. */
export function freeColor(swatches: readonly string[], used: readonly string[]): string {
	const taken = new Set(used.map((c) => c.toLowerCase()));
	// The first swatch is grey: a last resort for a label.
	return (
		swatches.slice(1).find((c) => !taken.has(c.toLowerCase())) ??
		swatches[1 + (used.length % (swatches.length - 1))]
	);
}

export function isLastOwner(members: readonly Member[], userId: number): boolean {
	const owners = members.filter((m) => m.role === 'owner');
	return owners.length === 1 && owners[0].user.id === userId;
}
