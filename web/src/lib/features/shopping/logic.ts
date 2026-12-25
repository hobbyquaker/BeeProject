/**
 * Shopping lists without any UI: sums, grouping, filters, what a draft changes, and the list as
 * markdown. Pure functions over the API's types, shared by the task's list, the project overview
 * and the phone layout (task 23).
 */
import type {
	ShoppingGroup,
	ShoppingItem,
	ShoppingItemCreate,
	ShoppingItemUpdate,
	ShoppingState,
	TaskSummary
} from '$lib/api';

/* ── links and vendors ─────────────────────────────────────────────────────────────────── */

/** The complete http(s) address in a text, or `null`: only those are accepted and linked. */
export function webUrl(text: string | null | undefined): string | null {
	const s = (text ?? '').trim();
	if (!/^https?:\/\/\S+$/i.test(s)) return null;
	try {
		return new URL(s).hostname ? s : null;
	} catch {
		return null;
	}
}

/** What a person types as a link: adds the scheme to `www.obi.de/…` and `obi.de/x`. */
export function completeUrl(text: string): string {
	const s = text.trim();
	return /^[a-z0-9-]+(\.[a-z0-9-]+)*\.[a-z]{2,}(:\d+)?([/?#]\S*)?$/i.test(s) ? `https://${s}` : s;
}

/** The vendor the server derives from a link: its host without `www.`. */
export function vendorFromUrl(url: string | null | undefined): string | null {
	const ok = webUrl(url);
	if (!ok) return null;
	return (
		new URL(ok).hostname
			.toLowerCase()
			.replace(/\.$/, '')
			.replace(/^www\./, '') || null
	);
}

/**
 * A first guess of the article's name from the link ("…/Knauf-Flexfugengrau-5kg/dp/B07…" →
 * "Knauf Flexfugengrau 5kg"), or an empty string when the link says nothing readable.
 */
export function nameFromUrl(url: string): string {
	const ok = webUrl(url);
	if (!ok) return '';
	let best = '';
	for (const raw of new URL(ok).pathname.split('/')) {
		let part = raw;
		try {
			part = decodeURIComponent(raw);
		} catch {
			// a stray percent sign: take it as it is
		}
		const words = part
			.replace(/\.(html?|php|aspx?)$/i, '')
			.split(/[-_+\s]+/)
			.filter(Boolean);
		// Article numbers at the end say nothing.
		while (words.length && /^[a-z]{0,2}\d{5,}$/i.test(words[words.length - 1])) words.pop();
		const readable = words.filter((w) => /\p{L}{3,}/u.test(w)).length;
		const text = words.join(' ');
		if (readable >= 2 && text.length > best.length) best = text;
	}
	return best ? (best[0].toUpperCase() + best.slice(1)).slice(0, 120) : '';
}

/* ── sums ──────────────────────────────────────────────────────────────────────────────── */

export function lineTotal(quantity: number, unitCents: number | null): number | null {
	return unitCents === null ? null : quantity * unitCents;
}

export interface Sum {
	cents: number;
	count: number;
	/** How many of them have no price, so the sum is a lower bound. */
	unpriced: number;
}

export function sum(items: readonly ShoppingItem[], state?: ShoppingState): Sum {
	const out: Sum = { cents: 0, count: 0, unpriced: 0 };
	for (const i of items) {
		if (state && i.state !== state) continue;
		out.count++;
		if (i.total_cents === null) out.unpriced++;
		else out.cents += i.total_cents;
	}
	return out;
}

export interface Headline {
	/** Open items of tasks that can be worked on now. */
	next: Sum & { tasks: number };
	open: Sum;
	ordered: Sum;
	bought: Sum;
}

/**
 * The groups without what nobody has to buy any more: open items of a task that is not needed. For
 * sums and for the trip to the shops; the overview by task still lists them, under their own heading.
 */
export function wanted(groups: readonly ShoppingGroup[]): ShoppingGroup[] {
	return groups
		.map((g) =>
			g.task.not_needed ? { ...g, items: g.items.filter((i) => i.state !== 'open') } : g
		)
		.filter((g) => g.items.length > 0);
}

/** The headline figures; the same numbers as `totals` of the API, but they follow a tick at once. */
export function headline(groups: readonly ShoppingGroup[]): Headline {
	const all = wanted(groups).flatMap((g) => g.items);
	const nextGroups = groups.filter((g) => g.next && g.items.some((i) => i.state === 'open'));
	return {
		next: {
			...sum(
				nextGroups.flatMap((g) => g.items),
				'open'
			),
			tasks: nextGroups.length
		},
		open: sum(all, 'open'),
		ordered: sum(all, 'ordered'),
		bought: sum(all, 'bought')
	};
}

/* ── filters and grouping ──────────────────────────────────────────────────────────────── */

export type StateFilter = ShoppingState | 'unpriced' | 'all';
export const STATE_FILTERS: readonly StateFilter[] = [
	'open',
	'ordered',
	'bought',
	'all',
	'unpriced'
];

/** The vendor filter's value for items without a vendor (a vendor's name is never empty). */
export const NO_VENDOR = '';

export interface Filter {
	state: StateFilter;
	/** A vendor, `NO_VENDOR`, or `null` for every shop. */
	vendor: string | null;
	/** Items that stay visible although they left the filter: those just ticked off. */
	keep?: ReadonlySet<number>;
}

export function matches(item: ShoppingItem, f: Filter): boolean {
	if (f.vendor !== null && (item.vendor ?? NO_VENDOR) !== f.vendor) return false;
	if (f.keep?.has(item.id)) return true;
	if (f.state === 'all') return true;
	if (f.state === 'unpriced') return item.state === 'open' && item.unit_price_cents === null;
	return item.state === f.state;
}

/** The groups with only the matching items; groups left empty are dropped, the order stays. */
export function filterGroups(groups: readonly ShoppingGroup[], f: Filter): ShoppingGroup[] {
	return groups
		.map((g) => ({ ...g, items: g.items.filter((i) => matches(i, f)) }))
		.filter((g) => g.items.length > 0);
}

export type SectionId = 'next' | 'later' | 'notNeeded' | 'done';
export interface Section {
	id: SectionId;
	groups: ShoppingGroup[];
}

/** The groups in the API's order, cut into "next", "later" (blocked, backlog), not needed and done tasks. */
export function sections(groups: readonly ShoppingGroup[]): Section[] {
	const id = (g: ShoppingGroup): SectionId =>
		g.next
			? 'next'
			: g.task.status_category === 'done'
				? 'done'
				: g.task.not_needed
					? 'notNeeded'
					: 'later';
	return (['next', 'later', 'notNeeded', 'done'] as const)
		.map((s) => ({ id: s, groups: groups.filter((g) => id(g) === s) }))
		.filter((s) => s.groups.length > 0);
}

export interface VendorEntry {
	item: ShoppingItem;
	task: TaskSummary;
	next: boolean;
}
export interface VendorGroup {
	/** `null`: items without a shop. */
	vendor: string | null;
	entries: VendorEntry[];
	/** Sum of the open items. */
	open: Sum;
}

/**
 * The same items by shop, for the actual trip. Shops come in the order in which the todo order
 * needs them, items without a shop last; inside a shop the todo order stays.
 */
export function groupByVendor(groups: readonly ShoppingGroup[]): VendorGroup[] {
	const by = new Map<string | null, VendorEntry[]>();
	for (const g of wanted(groups))
		for (const item of g.items) {
			const list = by.get(item.vendor);
			const entry = { item, task: g.task, next: g.next };
			if (list) list.push(entry);
			else by.set(item.vendor, [entry]);
		}
	return [...by]
		.map(([vendor, entries]) => ({
			vendor,
			entries,
			open: sum(
				entries.map((e) => e.item),
				'open'
			)
		}))
		.sort((a, b) => Number(a.vendor === null) - Number(b.vendor === null));
}

/** The vendors of the items with how many each has, by name; `NO_VENDOR` last. */
export function vendorCounts(items: readonly ShoppingItem[]): { vendor: string; count: number }[] {
	const by = new Map<string, number>();
	for (const i of items) by.set(i.vendor ?? NO_VENDOR, (by.get(i.vendor ?? NO_VENDOR) ?? 0) + 1);
	return [...by]
		.map(([vendor, count]) => ({ vendor, count }))
		.sort(
			(a, b) =>
				Number(a.vendor === NO_VENDOR) - Number(b.vendor === NO_VENDOR) ||
				a.vendor.localeCompare(b.vendor)
		);
}

/** The links of the open items, each once: "open everything of this shop". */
export function openLinks(items: readonly ShoppingItem[]): string[] {
	return [
		...new Set(
			items
				.filter((i) => i.state === 'open')
				.map((i) => webUrl(i.url))
				.filter((u) => u !== null)
		)
	];
}

/* ── ordering ──────────────────────────────────────────────────────────────────────────── */

/** The list with the item at `from` moved to index `to`. */
export function moveTo<T>(list: readonly T[], from: number, to: number): T[] {
	const out = [...list];
	const [x] = out.splice(from, 1);
	out.splice(to, 0, x);
	return out;
}

/** What `move` needs: the id of the item that follows, `null` at the end. */
export function beforeId(list: readonly { id: number }[], id: number): number | null {
	const i = list.findIndex((x) => x.id === id);
	return list[i + 1]?.id ?? null;
}

/* ── the form ──────────────────────────────────────────────────────────────────────────── */

/** An item as the form holds it. An empty vendor means "the one of the link". */
export interface Draft {
	name: string;
	url: string;
	vendor: string;
	quantity: number;
	unit_price_cents: number | null;
	note: string;
}

export function emptyDraft(): Draft {
	return { name: '', url: '', vendor: '', quantity: 1, unit_price_cents: null, note: '' };
}

export function draftOf(item: ShoppingItem): Draft {
	return {
		name: item.name,
		url: item.url ?? '',
		vendor: item.vendor === vendorFromUrl(item.url) ? '' : (item.vendor ?? ''),
		quantity: item.quantity,
		unit_price_cents: item.unit_price_cents,
		note: item.note ?? ''
	};
}

export function createData(d: Draft): ShoppingItemCreate {
	const data: ShoppingItemCreate = { name: d.name.trim(), quantity: d.quantity };
	if (d.url.trim()) data.url = d.url.trim();
	if (d.vendor.trim()) data.vendor = d.vendor.trim();
	if (d.unit_price_cents !== null) data.unit_price_cents = d.unit_price_cents;
	if (d.note.trim()) data.note = d.note.trim();
	return data;
}

/** Only the fields that differ, so a change of someone else in another field survives. */
export function changes(item: ShoppingItem, d: Draft): ShoppingItemUpdate {
	const old = draftOf(item);
	const out: ShoppingItemUpdate = {};
	const text = (s: string) => s.trim() || null;
	if (d.name.trim() !== old.name) out.name = d.name.trim();
	if (text(d.url) !== text(old.url)) out.url = text(d.url);
	if (text(d.vendor) !== text(old.vendor)) out.vendor = text(d.vendor);
	if (text(d.note) !== text(old.note)) out.note = text(d.note);
	if (d.quantity !== old.quantity) out.quantity = d.quantity;
	if (d.unit_price_cents !== old.unit_price_cents) out.unit_price_cents = d.unit_price_cents;
	return out;
}

/** The item as it will look after a `PATCH` with these fields, shown until the server answers. */
export function applied(item: ShoppingItem, data: ShoppingItemUpdate): ShoppingItem {
	const next = { ...item, ...data } as ShoppingItem;
	const derived = item.vendor === vendorFromUrl(item.url);
	if (data.vendor === null || (data.vendor === undefined && derived))
		next.vendor = vendorFromUrl(next.url);
	next.total_cents = lineTotal(next.quantity, next.unit_price_cents);
	if (data.state && data.state !== item.state)
		next.bought_at = data.state === 'bought' ? new Date().toISOString() : null;
	return next;
}

/* ── ticks that wait for a connection ──────────────────────────────────────────────────── */

export interface PendingTick {
	id: number;
	projectId: number;
	name: string;
	/** What it was ticked to. */
	state: 'open' | 'bought';
	/** What the server had when it was ticked. */
	base: ShoppingState;
	/** When, by this device's clock. */
	at: number;
	/** It was sent at least once, so it may have arrived although no answer came back. */
	tried: boolean;
}

/** The list with the ticks that are not on the server yet. */
export function withTicks(
	groups: readonly ShoppingGroup[],
	pending: readonly PendingTick[]
): ShoppingGroup[] {
	if (pending.length === 0) return groups as ShoppingGroup[];
	const by = new Map(pending.map((p) => [p.id, p]));
	return groups.map((g) =>
		g.items.some((i) => by.has(i.id))
			? {
					...g,
					items: g.items.map((i) => {
						const tick = by.get(i.id);
						if (!tick || tick.state === i.state) return i;
						const next = applied(i, { state: tick.state });
						if (tick.state === 'bought') next.bought_at = new Date(tick.at).toISOString();
						return next;
					})
				}
			: g
	);
}

/**
 * What to do with a tick that has waited, now that the server says how the item is: the later change
 * counts. Of an item only the last change of any kind is known (`updated_at`), so where its state is
 * still the one the tick started from, the change was to something else (a price) and the tick is sent.
 * `ahead`: by how many milliseconds the server's clock is before this device's.
 */
export function settle(
	tick: PendingTick,
	item: ShoppingItem | undefined,
	ahead = 0
): 'send' | 'same' | 'gone' | 'later' {
	if (!item) return 'gone';
	if (item.state === tick.state) return 'same';
	const changed =
		item.state === 'bought' && item.bought_at
			? item.bought_at
			: item.state === tick.base
				? null
				: item.updated_at;
	return changed && Date.parse(changed) > tick.at + ahead ? 'later' : 'send';
}

/* ── the list as markdown ──────────────────────────────────────────────────────────────── */

export interface MarkdownList {
	title: string;
	items: readonly ShoppingItem[];
}

const escapeMd = (s: string) => s.replace(/([\\`*_[\]<>~|])/g, '\\$1').replace(/\s+/g, ' ');

/** A task list to paste into a chat or a note: `- [ ] 2 × [Tap](https://…) · obi.de · 178.00 €`. */
export function toMarkdown(
	title: string,
	lists: readonly MarkdownList[],
	opts: { money: (cents: number) => string; ordered: string; total: string }
): string {
	const out = [`# ${escapeMd(title)}`];
	for (const l of lists) {
		out.push('', `## ${escapeMd(l.title)}`, '');
		for (const i of l.items) {
			const url = webUrl(i.url);
			const name = url
				? `[${escapeMd(i.name)}](${url.replace(/\(/g, '%28').replace(/\)/g, '%29')})`
				: escapeMd(i.name);
			const parts = [i.quantity > 1 ? `${i.quantity} × ${name}` : name];
			if (i.vendor) parts.push(escapeMd(i.vendor));
			if (i.total_cents !== null) parts.push(opts.money(i.total_cents));
			if (i.state === 'ordered') parts.push(opts.ordered);
			out.push(`- [${i.state === 'bought' ? 'x' : ' '}] ${parts.join(' · ')}`);
		}
	}
	const open = sum(
		lists.flatMap((l) => [...l.items]),
		'open'
	);
	if (open.count > 0) out.push('', `**${opts.total}: ${opts.money(open.cents)}**`);
	return out.join('\n') + '\n';
}
