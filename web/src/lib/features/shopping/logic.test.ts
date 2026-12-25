import { describe, expect, it } from 'vitest';
import type { ShoppingGroup, ShoppingItem, TaskSummary } from '$lib/api';
import {
	applied,
	beforeId,
	changes,
	completeUrl,
	createData,
	draftOf,
	emptyDraft,
	filterGroups,
	groupByVendor,
	headline,
	moveTo,
	nameFromUrl,
	NO_VENDOR,
	openLinks,
	sections,
	sum,
	toMarkdown,
	vendorCounts,
	vendorFromUrl,
	webUrl
} from './logic';

let id = 0;
function item(data: Partial<ShoppingItem> = {}): ShoppingItem {
	const quantity = data.quantity ?? 1;
	const unit = data.unit_price_cents ?? null;
	return {
		id: ++id,
		task_id: 1,
		name: `Item ${id}`,
		url: null,
		vendor: null,
		quantity,
		unit_price_cents: unit,
		total_cents: unit === null ? null : quantity * unit,
		state: 'open',
		note: null,
		position: id,
		created_by: { id: 1, name: 'Maja', email: '', avatar_url: null },
		created_at: '',
		updated_at: '',
		bought_at: null,
		...data
	};
}
function group(items: ShoppingItem[], data: Partial<ShoppingGroup> = {}): ShoppingGroup {
	return {
		task: { id: ++id, ref: `BAD-${id}`, status_category: 'ready' } as TaskSummary,
		parent: null,
		effective_priority: 'medium',
		next: true,
		items,
		open_cents: 0,
		...data
	};
}
const done = { status_category: 'done' } as TaskSummary;

describe('links', () => {
	it('accepts only complete http and https addresses', () => {
		expect(webUrl(' https://www.obi.de/p/1 ')).toBe('https://www.obi.de/p/1');
		for (const bad of ['obi.de', 'javascript:alert(1)', 'https://', 'https://a b', '', null])
			expect(webUrl(bad)).toBeNull();
	});
	it('completes an address typed without a scheme', () => {
		expect(completeUrl('www.obi.de/p/1')).toBe('https://www.obi.de/p/1');
		expect(completeUrl('obi.de')).toBe('https://obi.de');
		expect(completeUrl('kein link')).toBe('kein link');
		expect(completeUrl('')).toBe('');
	});
	it('derives the vendor like the server', () => {
		expect(vendorFromUrl('https://WWW.Amazon.de:443/dp/1')).toBe('amazon.de');
		expect(vendorFromUrl('https://shop.example.org./x')).toBe('shop.example.org');
		expect(vendorFromUrl('nope')).toBeNull();
	});
	it('guesses a name from the readable part of the link', () => {
		expect(nameFromUrl('https://www.amazon.de/Knauf-Flexfugengrau-5kg/dp/B07XYZ1234?th=1')).toBe(
			'Knauf Flexfugengrau 5kg'
		);
		expect(nameFromUrl('https://x.de/p/wandfliese-metro-weiss-5877421.html')).toBe(
			'Wandfliese metro weiss'
		);
		expect(nameFromUrl('https://www.amazon.de/dp/B07XYZ1234')).toBe('');
		expect(nameFromUrl('https://x.de/100%-foo')).toBe('');
	});
});

describe('sums', () => {
	const tiles = item({ quantity: 9, unit_price_cents: 2495 });
	const groups = [
		group([tiles, item(), item({ state: 'bought', unit_price_cents: 549 })]),
		group([item({ state: 'ordered', unit_price_cents: 100 })]),
		group([item({ unit_price_cents: 700 })], { next: false })
	];
	it('counts what has no price apart', () => {
		expect(sum(groups[0].items, 'open')).toEqual({ cents: 22455, count: 2, unpriced: 1 });
	});
	it('gives the headline figures; "next" counts only tasks with something open', () => {
		const h = headline(groups);
		expect(h.next).toEqual({ cents: 22455, count: 2, unpriced: 1, tasks: 1 });
		expect(h.open).toEqual({ cents: 23155, count: 3, unpriced: 1 });
		expect(h.ordered.cents).toBe(100);
		expect(h.bought.cents).toBe(549);
	});
});

describe('filters and grouping', () => {
	const a = item({ vendor: 'obi.de', url: 'https://obi.de/1' });
	const b = item({ vendor: 'amazon.de', url: 'https://amazon.de/1', unit_price_cents: 5 });
	const c = item({ state: 'bought' });
	const d = item({ vendor: 'obi.de', url: 'https://obi.de/1' });
	const groups = [
		group([a, c]),
		group([b, d], { next: false }),
		group([item()], { task: done, next: false })
	];

	it('filters by state and vendor, keeps the order and drops empty groups', () => {
		const ids = (f: Parameters<typeof filterGroups>[1]) =>
			filterGroups(groups, f).map((g) => g.items.map((i) => i.id));
		expect(ids({ state: 'open', vendor: 'obi.de' })).toEqual([[a.id], [d.id]]);
		expect(ids({ state: 'bought', vendor: null })).toEqual([[c.id]]);
		expect(ids({ state: 'unpriced', vendor: 'amazon.de' })).toEqual([]);
		expect(ids({ state: 'all', vendor: NO_VENDOR })[0]).toEqual([c.id]);
	});
	it('keeps items that were just ticked off', () => {
		const kept = filterGroups(groups, { state: 'open', vendor: null, keep: new Set([c.id]) });
		expect(kept[0].items).toContain(c);
	});
	it('cuts the groups into next, later and done', () => {
		expect(sections(groups).map((s) => [s.id, s.groups.length])).toEqual([
			['next', 1],
			['later', 1],
			['done', 1]
		]);
	});
	it('keeps what is not needed apart, and out of the sums and the trip', () => {
		const not_needed = { id: 1, task_id: 1, ref: 'BAD-1', question: 'A or B?', chosen: 'B' };
		const task = { ...groups[1].task, not_needed };
		const paid = item({ state: 'bought', unit_price_cents: 300 });
		const off = group([item({ vendor: 'obi.de', unit_price_cents: 900 }), paid], {
			task,
			next: false
		});
		expect(sections([groups[0], off]).map((s) => s.id)).toEqual(['next', 'notNeeded']);
		expect(headline([off]).open).toEqual({ cents: 0, count: 0, unpriced: 0 });
		expect(headline([off]).bought.cents).toBe(300);
		expect(groupByVendor([off]).flatMap((v) => v.entries.map((e) => e.item))).toEqual([paid]);
	});
	it('groups by shop in the order of need, without a shop last', () => {
		const v = groupByVendor([groups[0], groups[1]]);
		expect(v.map((x) => x.vendor)).toEqual(['obi.de', 'amazon.de', null]);
		expect(v[0].entries.map((e) => [e.item.id, e.next])).toEqual([
			[a.id, true],
			[d.id, false]
		]);
	});
	it('lists the vendors with counts and each open link once', () => {
		expect(vendorCounts([a, b, c, d])).toEqual([
			{ vendor: 'amazon.de', count: 1 },
			{ vendor: 'obi.de', count: 2 },
			{ vendor: NO_VENDOR, count: 1 }
		]);
		expect(openLinks([a, d, { ...b, state: 'ordered' }, c])).toEqual(['https://obi.de/1']);
	});
});

describe('ordering', () => {
	it('moves and names the item that follows', () => {
		const list = [{ id: 1 }, { id: 2 }, { id: 3 }];
		const moved = moveTo(list, 0, 1);
		expect(moved.map((x) => x.id)).toEqual([2, 1, 3]);
		expect(beforeId(moved, 1)).toBe(3);
		expect(beforeId(moveTo(list, 0, 2), 1)).toBeNull();
	});
});

describe('the form', () => {
	const tap = item({ name: 'Tap', url: 'https://www.obi.de/1', vendor: 'obi.de', note: 'x' });
	it('sends only what changed', () => {
		expect(changes(tap, draftOf(tap))).toEqual({});
		expect(changes(tap, { ...draftOf(tap), name: ' Tap ', quantity: 3, note: ' ' })).toEqual({
			quantity: 3,
			note: null
		});
	});
	it('leaves a derived vendor empty and lets an emptied one follow the link again', () => {
		expect(draftOf(tap).vendor).toBe('');
		const own = { ...tap, vendor: 'Obi Köln' };
		expect(draftOf(own).vendor).toBe('Obi Köln');
		expect(changes(own, { ...draftOf(own), vendor: '' })).toEqual({ vendor: null });
	});
	it('creates with the filled fields only', () => {
		expect(createData({ ...emptyDraft(), name: ' Grout ' })).toEqual({
			name: 'Grout',
			quantity: 1
		});
	});
	it('shows a change like the server will', () => {
		const next = applied(tap, { url: 'https://www.amazon.de/1', quantity: 2, unit_price_cents: 5 });
		expect([next.vendor, next.total_cents]).toEqual(['amazon.de', 10]);
		expect(applied({ ...tap, vendor: 'Mine' }, { url: null }).vendor).toBe('Mine');
		expect(applied({ ...tap, vendor: 'Mine' }, { vendor: null }).vendor).toBe('obi.de');
		expect(applied(tap, { state: 'bought' }).bought_at).not.toBeNull();
	});
});

describe('toMarkdown', () => {
	it('writes a task list that survives special characters', () => {
		const text = toMarkdown(
			'Bath',
			[
				{
					title: 'BAD-1 *Tiles*',
					items: [
						item({
							name: 'Tile [white]',
							url: 'https://x.de/a_(b)',
							vendor: 'x.de',
							quantity: 2,
							unit_price_cents: 150
						}),
						item({ name: 'Glue', state: 'ordered' }),
						item({ name: 'Bags', state: 'bought', unit_price_cents: 10 })
					]
				}
			],
			{ money: (c) => `${c}c`, ordered: 'ordered', total: 'Total' }
		);
		expect(text).toBe(
			`# Bath

## BAD-1 \\*Tiles\\*

- [ ] 2 × [Tile \\[white\\]](https://x.de/a_%28b%29) · x.de · 300c
- [ ] Glue · ordered
- [x] Bags · 10c

**Total: 300c**
`
		);
	});
});
