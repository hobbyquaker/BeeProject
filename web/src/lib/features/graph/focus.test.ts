import { describe, expect, it } from 'vitest';
import type { TaskSummary } from '$lib/api';
import {
	cardAt,
	FOCUS_H,
	FOCUS_W,
	focusFor,
	focusOn,
	focusTask,
	layoutFocus,
	step,
	verdict,
	type FocusLayout
} from './focus';
import { chainOf } from './layout';

const e = (from: number, to: number) => ({ from, to });
// Room 1 has 11…17: 11 → 12 → 13 → 14, 15 → 12, the others loose. Room 2 has 21 and 22.
const own = [11, 12, 13, 14, 15, 16, 17];
const inner = [e(11, 12), e(12, 13), e(13, 14), e(15, 12)];
const elsewhere = e(21, 22);

const overlaps = (l: FocusLayout) =>
	l.nodes.some((a, i) =>
		l.nodes.some((b, j) => i < j && Math.abs(a.x - b.x) < FOCUS_W && Math.abs(a.y - b.y) < FOCUS_H)
	);
const within = (l: FocusLayout) =>
	l.nodes.every(
		(n) =>
			n.x >= -0.1 &&
			n.y >= -0.1 &&
			n.x + FOCUS_W <= l.width + 0.1 &&
			n.y + FOCUS_H <= l.height + 0.1
	);
const place = (l: FocusLayout, key: string) => l.nodes.find((n) => n.key === key)!;

describe('what is in the graph of one task', () => {
	it('has all subtasks, the loose ones apart, and nothing of the other rooms', () => {
		const f = focusOn(1, own, own, [...inner, elsewhere]);
		expect(f).toMatchObject({
			linked: [11, 12, 13, 14, 15],
			loose: [16, 17],
			before: [],
			after: []
		});
		expect(f.edges).toEqual(inner);
	});
	it('shows what leads out one step far', () => {
		const f = focusOn(1, own, own, [...inner, elsewhere, e(22, 16), e(14, 21)]);
		expect(f).toMatchObject({ before: [22], after: [21], loose: [17] });
		expect(f.edges).not.toContainEqual(elsewhere);
	});
	it('shows a task outside on both sides when it is waited for and waits', () => {
		const f = focusOn(1, own, own, [e(11, 21), e(21, 12)]);
		expect(f).toMatchObject({ before: [21], after: [21] });
		const l = layoutFocus(f);
		expect(place(l, '21<').x).toBeLessThan(place(l, '12').x);
		expect(place(l, '21>').x).toBeGreaterThan(place(l, '11').x);
	});
	it('takes the parent as a card only for its own subtasks, else as the frame', () => {
		expect(focusOn(1, own, own, [e(1, 11)])).toMatchObject({ before: [1], linked: [11] });
		const f = focusOn(1, own, own, [e(21, 1), e(1, 22)]);
		expect(f).toMatchObject({ before: [21], after: [22], linked: [] });
	});
	it('lets the blockers of the task block each subtask', () => {
		const f = focusOn(1, own, own, [...inner, e(21, 1)]);
		expect(chainOf(11, f.reach).before).toEqual(new Set([21]));
		expect(chainOf(21, f.reach).after).toEqual(new Set(own));
	});
	it('does not take a hidden, finished subtask for one from elsewhere', () => {
		const f = focusOn(1, own.slice(1), own, inner);
		expect(f.before).toEqual([]);
		expect(f.edges).toEqual(inner.slice(1));
	});
});

describe('its layout', () => {
	const cases = {
		'an order': inner,
		'nothing yet': [],
		'both sides': [...inner, e(21, 14), e(22, 16), e(12, 23), e(1, 24), e(25, 1)],
		'only the task waits': [e(21, 1), e(1, 22)],
		'a subtask waits for the task': [e(1, 11), e(12, 1)]
	};
	for (const [name, edges] of Object.entries(cases))
		for (const vertical of [false, true])
			it(`${name}, ${vertical ? 'downwards' : 'to the right'}`, () => {
				const l = layoutFocus(focusOn(1, own, own, edges), vertical);
				expect(overlaps(l)).toBe(false);
				expect(within(l)).toBe(true);
				expect(l.nodes.filter((n) => !n.outside)).toHaveLength(own.length);
				expect(l.edges).toHaveLength(edges.length);
				const main = (id: number) => {
					const n = place(l, `${id}`);
					return vertical ? n.y : n.x;
				};
				for (const { from, to } of edges)
					if (own.includes(from) && own.includes(to)) expect(main(from)).toBeLessThan(main(to));
				for (const n of l.nodes.filter((x) => x.outside && l.frame)) {
					const at = vertical ? n.y : n.x;
					const [a, size] = vertical ? [l.frame!.y, l.frame!.height] : [l.frame!.x, l.frame!.width];
					if (n.key!.endsWith('<')) expect(at + (vertical ? FOCUS_H : FOCUS_W)).toBeLessThan(a);
					else expect(at).toBeGreaterThan(a + size);
				}
			});
	it('needs no frame when nothing leads out', () => {
		expect(layoutFocus(focusOn(1, own, own, inner)).frame).toBeNull();
	});
});

describe('moving and drawing', () => {
	const l = layoutFocus(focusOn(1, own, own, inner));
	it('goes along the arrows, and to the loose cards below', () => {
		expect(step(l, 12, 'right')).toBe(13);
		expect(step(l, 13, 'left')).toBe(12);
		expect([16, 17]).toContain(step(l, 13, 'down'));
		expect(step(l, 16, 'right')).toBe(17);
		expect(step(l, 14, 'right')).toBeNull();
	});
	it('goes down along the arrows on a phone', () => {
		const v = layoutFocus(focusOn(1, own, own, inner), true);
		expect(step(v, 12, 'down')).toBe(13);
		expect(step(v, 13, 'up')).toBe(12);
	});
	it('finds the card under the pointer', () => {
		const n = place(l, '13');
		expect(cardAt(l, { x: n.x + 5, y: n.y + 5 })?.id).toBe(13);
		expect(cardAt(l, { x: n.x - 8, y: n.y + 5 })).toBeNull();
		expect(cardAt(l, { x: n.x - 8, y: n.y + 5 }, 12)?.id).toBe(13);
	});
	it('knows what an arrow would mean', () => {
		expect(verdict(13, 16, 1, inner)).toBe('ok');
		expect(verdict(11, 12, 1, inner)).toBe('linked');
		expect(verdict(14, 11, 1, inner)).toBe('cycle');
		expect(verdict(11, 11, 1, inner)).toBe('none');
		expect(verdict(11, 1, 1, inner)).toBe('none');
	});
});

describe('which task is meant', () => {
	const task = (id: number, parent_id: number | null, subtask_count = 0) =>
		({ id, ref: `EG2-${id}`, parent_id, subtask_count }) as TaskSummary;
	const all = [task(1, null, 7), task(11, 1), task(3, null)];
	const get = (id: number) => all.find((t) => t.id === id);
	const byRef = (ref: string) => all.find((t) => t.ref === ref);
	it('from the address: a subtask stands for its parent', () => {
		expect(focusTask('eg2-1', byRef, get)?.id).toBe(1);
		expect(focusTask('EG2-11', byRef, get)?.id).toBe(1);
		expect(focusTask('EG2-99', byRef, get)).toBeUndefined();
	});
	it('from a card', () => {
		const parentOf = (t: TaskSummary) => get(t.parent_id!);
		expect(focusFor(all[1], parentOf)?.id).toBe(1);
		expect(focusFor(all[0], parentOf)?.id).toBe(1);
		expect(focusFor(all[2], parentOf)).toBeNull();
		expect(focusFor({ id: 9, ref: 'X-9', restricted: true }, parentOf)).toBeNull();
	});
});
