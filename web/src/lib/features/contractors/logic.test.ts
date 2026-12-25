import { describe, expect, it } from 'vitest';
import type { Commission, CommissionOverview, Contractor, Status, TaskSummary } from '$lib/api';
import { toDateString } from '$lib/i18n/index.svelte';
import {
	arrange,
	changes,
	checkContractor,
	checkDraft,
	compare,
	contractorData,
	contractorDraft,
	createData,
	draftOf,
	emptyDraft,
	filterGroups,
	fitsStill,
	lastPayments,
	lots,
	mailHref,
	matches,
	nextSteps,
	providersIn,
	rivals,
	sameJob,
	siteName,
	stepOf,
	subtaskFor,
	suggestionFor,
	suggestionKey,
	sums,
	telHref,
	tradeSuggestions
} from './logic';

const day = (offset: number) => {
	const d = new Date();
	d.setDate(d.getDate() + offset);
	return toDateString(d);
};
const who = (id: number, name: string, trade: string | null = null) =>
	({ ...contractorData(contractorDraft({ name })), trade, id }) as Contractor;

let nextId = 1;
function booking(data: Partial<Commission> = {}, ...payments: number[]): Commission {
	const id = data.id ?? nextId++;
	const paid_cents = payments.reduce((a, b) => a + b, 0);
	const price = data.final_cents ?? data.quote_cents ?? null;
	const booked = data.state === 'commissioned' || data.state === 'done';
	const paid = data.paid ?? (booked && payments.length > 0 && paid_cents >= (price ?? Infinity));
	return {
		id,
		task_id: 1,
		contractor: who(id, `Firma ${id}`),
		title: 'Verkabeln',
		state: 'planned',
		quote_cents: null,
		final_cents: null,
		state_since: new Date().toISOString(),
		quote_overdue: false,
		payments: payments.map((amount_cents, i) => ({
			id: id * 100 + i,
			amount_cents,
			date: day(-i),
			note: null,
			created_at: ''
		})),
		paid_cents,
		open_cents: !booked || paid ? 0 : price === null ? null : price - paid_cents,
		appointment_start: null,
		appointment_end: null,
		appointment_start_time: null,
		appointment_end_time: null,
		note: null,
		position: id,
		created_by: {} as never,
		created_at: new Date().toISOString(),
		updated_at: new Date().toISOString(),
		...data,
		paid
	};
}

const task = (data: Partial<TaskSummary> = {}) =>
	({
		id: 1,
		parent_id: null,
		status_category: 'active',
		subtask_count: 0,
		subtask_done_count: 0,
		checklist_count: 0,
		checklist_done_count: 0,
		planned_start_date: null,
		due_date: null,
		...data
	}) as TaskSummary;

describe('the booking and its task', () => {
	const statuses = (['backlog', 'ready', 'active', 'done'] as const).map(
		(category, i) => ({ id: i + 1, category }) as Status
	);
	const make = (parent: TaskSummary, ...job: Partial<Commission>[]) =>
		subtaskFor(
			'Streichen',
			job.map((c) => booking(c)),
			parent,
			statuses
		);

	it('makes a subtask that is as far as the work is', () => {
		expect(make(task(), { state: 'commissioned' })).toEqual({
			title: 'Streichen',
			parent_id: 1,
			status_id: 3
		});
		expect(
			make(
				task(),
				{ state: 'rejected' },
				{ state: 'commissioned', appointment_start: day(3), appointment_end: day(5) }
			)
		).toMatchObject({ status_id: 2, planned_start_date: day(3), due_date: day(5) });
		expect(make(task(), { state: 'commissioned', appointment_start: day(0) })).toMatchObject({
			status_id: 3,
			planned_start_date: day(0),
			due_date: day(0)
		});
		expect(make(task(), { state: 'done' })).toMatchObject({ status_id: 4 });
		// An offer's date is not certain.
		const offer = make(task(), { state: 'quoted', appointment_start: day(3) });
		expect(offer).not.toHaveProperty('status_id'); // the server knows where it starts
		expect(offer).not.toHaveProperty('due_date');
	});

	it('keeps the offers for one job together', () => {
		const plain = [booking({ title: '' }), booking(), booking({ title: '' })];
		expect(sameJob(plain[0], plain)).toEqual([plain[0], plain[2]]);
		const [a, b, c] = [booking(), booking({ title: ' VERKABELN' }), booking({ title: 'Lampe' })];
		expect(sameJob(a, [a, c, b])).toEqual([a, b]);
		expect(sameJob(a, [])).toEqual([a]);
	});

	it('asks whether the task is done only after the last work on it', () => {
		const before = booking({ state: 'commissioned' });
		const after = { ...before, state: 'done' as const };
		const ask = (others: Commission[], t = task(), was: Commission | null = before) =>
			suggestionFor(was, after, [...others, after], t)?.kind ?? null;
		expect(ask([])).toBe('finish');
		expect(ask([booking({ state: 'done' }), booking({ state: 'rejected' })])).toBe('finish');
		expect(ask([booking({ state: 'requested' })])).toBeNull();
		expect(ask([], task({ subtask_count: 2, subtask_done_count: 1 }))).toBeNull();
		expect(ask([], task({ subtask_count: 2, subtask_done_count: 2 }))).toBeNull();
		expect(ask([], task({ status_category: 'done' }))).toBeNull();
		expect(ask([], task(), after)).toBeNull(); // only its price changed
	});

	it('offers the appointment as the dates of the task', () => {
		const before = booking({ state: 'quoted', appointment_start: day(4), appointment_end: day(6) });
		const after = { ...before, state: 'commissioned' as const };
		const ask = (t = task(), others: Commission[] = [], was: Commission = before) =>
			suggestionFor(was, after, [after, ...others], t);
		const s = ask()!;
		expect(s).toEqual({ kind: 'dates', start: day(4), end: day(6) });
		expect(ask(task({ planned_start_date: day(4), due_date: day(6) }))).toBeNull();
		expect(ask(task({ subtask_count: 1 }))).toBeNull();
		expect(ask(task(), [booking({ state: 'commissioned', appointment_start: day(1) })])).toBeNull();
		expect(ask(task(), [], after)).toBeNull();
		expect(ask(task(), [], { ...after, appointment_end: null })).toEqual(s);

		// Another appointment is another question; one that was answered elsewhere is none.
		expect(fitsStill(s, after, task())).toBe(true);
		expect(fitsStill(s, { ...after, appointment_end: null }, task())).toBe(false);
		expect(fitsStill(s, { ...after, state: 'quoted' }, task())).toBe(false);
		expect(fitsStill(s, after, task({ planned_start_date: day(4), due_date: day(6) }))).toBe(false);
		expect(suggestionKey(s, after)).not.toBe(suggestionKey({ ...s, end: null } as never, after));
	});
});

describe('money', () => {
	it('counts the cheapest open quote until something is booked, like the API', () => {
		const a = booking({ state: 'quoted', quote_cents: 300 });
		const b = booking({ state: 'requested', quote_cents: 200 });
		const planned = booking({ quote_cents: 1 });
		const gone = booking({ state: 'rejected', quote_cents: 2 });
		expect(sums([a, b, planned, gone])).toEqual({ quoted: 200, booked: 0, unpaid: 0, paid: 0 });
		const done = booking({ state: 'done', quote_cents: 500, final_cents: 550 });
		const early = booking({ state: 'commissioned', quote_cents: 50 }, 50);
		const booked = booking({ state: 'commissioned', quote_cents: 70 });
		expect(sums([a, done, early, booked])).toEqual({
			quoted: null,
			booked: 70,
			unpaid: 550,
			paid: 50
		});
	});
	it('counts a wedding with deposits like the API (TestCostsWithDeposits)', () => {
		expect(
			sums([
				booking({ title: 'Barn', state: 'commissioned', quote_cents: 190000 }, 50000),
				booking(
					{ title: 'Photos', state: 'done', quote_cents: 120000, final_cents: 135000 },
					30000
				),
				booking({ title: 'Flowers', state: 'rejected', quote_cents: 40000 }, 5000),
				booking({ title: 'Buffet', state: 'quoted', quote_cents: 416000 }),
				booking({ title: 'buffet ', state: 'quoted', quote_cents: 389000 }),
				booking({ title: 'Music', state: 'requested', quote_cents: 80000 })
			])
		).toEqual({ quoted: 469000, booked: 140000, unpaid: 105000, paid: 85000 });
	});
	it('takes back the payment entered last, and leaves a deposit alone', () => {
		const ids = (c: Commission) => lastPayments(c).map((p) => p.id - c.id * 100);
		expect(ids(booking({ state: 'done', quote_cents: 100 }, 30, 70))).toEqual([1]);
		expect(ids(booking({ state: 'done', quote_cents: 100 }, 100))).toEqual([0]);
		expect(ids(booking({ state: 'done', quote_cents: 100 }, 100, 20))).toEqual([1, 0]);
		expect(ids(booking({ state: 'done', quote_cents: 100 }, 30))).toEqual([]);
		expect(ids(booking({ state: 'done' }, 30, 0))).toEqual([1]);
		expect(ids(booking({ state: 'done', quote_cents: 0 }, 0))).toEqual([0]);
	});
});

describe('alternatives', () => {
	const a = booking({ state: 'quoted', quote_cents: 248000 });
	const b = booking({ state: 'quoted', quote_cents: 219000, title: ' verkabeln ' });
	const c = booking({ state: 'requested' });
	const lamp = booking({ state: 'quoted', quote_cents: 9000, title: 'Lampe aufhängen' });

	it('are bookings with the same title', () => {
		expect(lots([a, lamp, b, c])).toEqual([[a, b, c], [lamp]]);
		expect(rivals(a, [a, lamp, b, c])).toEqual([b, c]);
	});
	it('are sorted by price, the cheapest of at least two is marked', () => {
		expect(compare([c, a, b]).map((o) => [o.commission.id, o.cheapest, o.more])).toEqual([
			[b.id, true, 0],
			[a.id, false, 29000],
			[c.id, false, null]
		]);
		expect(compare([a, c]).some((o) => o.cheapest)).toBe(false);
	});
	it('are compared until one of them is booked', () => {
		expect(arrange([a, b, c, lamp])).toEqual({
			comparisons: [[a, b, c]],
			single: [lamp],
			rejected: []
		});
		const taken = { ...a, state: 'commissioned' as const };
		const no = { ...c, state: 'rejected' as const };
		expect(arrange([taken, b, no])).toEqual({
			comparisons: [],
			single: [taken, b],
			rejected: [no]
		});
	});
});

describe('stepOf', () => {
	it('names the next step of every state', () => {
		expect(stepOf(booking({ contractor: null }))).toBe('find');
		expect(stepOf(booking())).toBe('ask');
		expect(stepOf(booking({ state: 'requested' }))).toBe('wait_quote');
		// The server says when it is time to ask again.
		expect(stepOf(booking({ state: 'requested', quote_overdue: true }))).toBe('chase');
		expect(stepOf(booking({ state: 'quoted' }))).toBe('decide');
		const booked = (start: string | null, end: string | null = null) =>
			stepOf(booking({ state: 'commissioned', appointment_start: start, appointment_end: end }));
		expect(booked(null)).toBe('make_appointment');
		expect(booked(day(3))).toBe('appointment');
		expect(booked(day(-1), day(1))).toBe('running');
		expect(booked(day(0))).toBe('running');
		expect(booked(day(-2), day(-1))).toBe('confirm_done');
		expect(stepOf(booking({ state: 'done' }))).toBe('pay');
		expect(stepOf(booking({ state: 'done', paid: true }))).toBeNull();
		expect(stepOf(booking({ state: 'rejected' }))).toBeNull();
	});
});

describe('nextSteps', () => {
	const task = (id: number) => ({ id, ref: `BAD-${id}`, priority: 'low' }) as TaskSummary;
	const steps = (...tasks: Commission[][]) =>
		nextSteps({
			groups: tasks.map((commissions, i) => ({ task: task(i), parent: null, commissions })),
			next_actions: []
		} satisfies Pick<CommissionOverview, 'groups' | 'next_actions'>);
	const kinds = (s: { kind: string }[]) => s.map((x) => x.kind);

	it('folds the offers for one job into one step', () => {
		const quoted = [booking({ state: 'quoted' }), booking({ state: 'quoted' })];
		const open = booking({ state: 'requested' });
		const { yours } = steps([...quoted, open]);
		expect(yours).toHaveLength(1);
		expect(yours[0]).toMatchObject({ kind: 'compare', waiting: 1 });
		expect(steps([open, quoted[0]]).yours[0]).toMatchObject({
			kind: 'decide',
			waiting: 1,
			commissions: [quoted[0], open]
		});
	});
	it('reminds of the others once somebody is booked', () => {
		const taken = booking({ state: 'done', paid: true });
		const other = booking({ state: 'quoted' });
		expect(steps([taken, other]).yours).toMatchObject([
			{ kind: 'turn_down', commissions: [other] }
		]);
	});
	it('has nobody accept or chase a quote for a task that is done', () => {
		const offers = [booking({ state: 'quoted' }), booking({ state: 'requested' })];
		const left = booking({ title: 'Something else', state: 'done' });
		const done = { ...task(1), status_category: 'done' } as TaskSummary;
		const s = nextSteps({
			groups: [{ task: done, parent: null, commissions: [...offers, left] }],
			next_actions: []
		});
		expect(s.yours).toMatchObject([{ kind: 'turn_down', commissions: offers }, { kind: 'pay' }]);
		expect(s.waiting).toEqual([]);
	});
	it('has nobody look for somebody for a task that is done', () => {
		const planned = [booking({ contractor: null }), booking({ title: 'Something else' })];
		const done = { ...task(1), status_category: 'done' } as TaskSummary;
		const s = nextSteps({
			groups: [{ task: done, parent: null, commissions: planned }],
			next_actions: []
		});
		expect(kinds(s.yours)).toEqual(['drop', 'drop']);
		expect(kinds(steps(planned).yours)).toEqual(['find', 'ask']);
	});
	it('keeps the order and sets apart what only takes patience; future dates are no step', () => {
		const s = steps(
			[booking({ state: 'requested' })],
			[booking({ state: 'done' })],
			[booking({ state: 'commissioned', appointment_start: day(4) })],
			[booking({ contractor: null })]
		);
		expect(kinds(s.yours)).toEqual(['pay', 'find']);
		expect(kinds(s.waiting)).toEqual(['wait_quote']);
	});
	it('takes the priority from the API, where a waiting task may have raised it', () => {
		const c = booking({ state: 'done' });
		const t = task(1);
		const { yours } = nextSteps({
			groups: [{ task: t, parent: null, commissions: [c] }],
			next_actions: [{ action: 'pay', commission: c, task: t, effective_priority: 'urgent' }]
		});
		expect(yours[0].priority).toBe('urgent');
	});
});

describe('filters', () => {
	it('narrows by stage and provider and drops empty groups', () => {
		const a = booking({ state: 'requested' });
		const b = booking({ state: 'commissioned' });
		const groups = [
			{ task: { id: 1 } as TaskSummary, parent: null, commissions: [a] },
			{ task: { id: 2 } as TaskSummary, parent: null, commissions: [b] }
		];
		expect(filterGroups(groups, 'all', null)).toEqual(groups);
		expect(filterGroups(groups, 'booked', null).map((g) => g.task.id)).toEqual([2]);
		expect(filterGroups(groups, 'all', a.contractor!.id).map((g) => g.task.id)).toEqual([1]);
		expect(providersIn(groups).map((c) => c.id)).toEqual([a.contractor!.id, b.contractor!.id]);
	});
});

describe('the booking form', () => {
	it('sends only what changed', () => {
		const c = booking({ state: 'quoted', quote_cents: 100, note: 'x' });
		expect(changes(c, draftOf(c))).toEqual({});
		expect(changes(c, { ...draftOf(c), state: 'commissioned', note: ' ' })).toEqual({
			state: 'commissioned',
			note: null
		});
	});
	it('never sends a payment for a state that has none, nor takes one back on the way', () => {
		const c = booking({ state: 'done', final_cents: 5 }, 5);
		expect(changes(c, { ...draftOf(c), state: 'quoted' })).toEqual({ state: 'quoted' });
		expect(createData({ ...emptyDraft(), title: 'x', paid: true })).toMatchObject({ paid: false });
	});
	it('wants a period that makes sense, and no title', () => {
		const d = { ...emptyDraft(), title: 'x' };
		expect(checkDraft(emptyDraft())).toEqual([]);
		expect(checkDraft({ ...d, appointment_end: day(1) })).toEqual(['appointment_start']);
		expect(checkDraft({ ...d, appointment_start: day(2), appointment_end: day(1) })).toEqual([
			'appointment_end'
		]);
		expect(checkDraft({ ...d, appointment_start: day(2), appointment_end: day(2) })).toEqual([]);
	});
	it('wants times that make sense, and sends none without its day', () => {
		const at = (from: string, to: string, end = '', start = day(2)) => ({
			...emptyDraft(),
			appointment_start: start,
			appointment_end: end,
			appointment_start_time: from,
			appointment_end_time: to
		});
		expect(checkDraft(at('14:00', ''))).toEqual([]);
		expect(checkDraft(at('08:00', '12:00'))).toEqual([]);
		expect(checkDraft(at('14:00', '14:00'))).toEqual(['appointment_end_time']);
		expect(checkDraft(at('14:00', '10:00', day(2)))).toEqual(['appointment_end_time']);
		expect(checkDraft(at('14:00', '10:00', day(3)))).toEqual([]);
		expect(checkDraft(at('', '12:00'))).toEqual(['appointment_start_time']);
		expect(checkDraft(at('14:00', '', '', ''))).toEqual(['appointment_start']);
		expect(createData(at('14:00', '', '', ''))).toMatchObject({ appointment_start_time: null });
		const c = booking({ state: 'commissioned', appointment_start: day(2) });
		expect(changes(c, { ...draftOf(c), appointment_start_time: '14:00' })).toEqual({
			appointment_start_time: '14:00'
		});
	});
});

describe('the address book', () => {
	it('completes the website and sends empty fields as null', () => {
		const d = {
			...contractorDraft({ name: ' Brandt ' }),
			website: 'www.brandt.example',
			phone: ' '
		};
		expect(contractorData(d)).toMatchObject({
			name: 'Brandt',
			website: 'https://www.brandt.example',
			phone: null
		});
		expect(checkContractor(d)).toEqual([]);
		expect(checkContractor({ ...d, name: ' ', website: 'not a site' })).toEqual([
			'name',
			'website'
		]);
		expect(checkContractor({ ...d, website: 'javascript:alert(1)' })).toEqual(['website']);
	});
	it('dials what people write', () => {
		expect(telHref('+49 (0)711 / 55 50-123')).toBe('tel:+497115550123');
		expect(telHref('0456 5550123')).toBe('tel:04565550123');
		expect(telHref('ruft an')).toBeNull();
		expect(mailHref(' a@b.de ')).toBe('mailto:a@b.de');
		expect(mailHref('a@b.de?bcc=x@y.z')).toBeNull();
		expect(siteName('https://www.brandt.example/')).toBe('brandt.example');
	});
	it('finds every word anywhere and suggests kinds in use first', () => {
		const c = { ...who(1, 'Elektro Brandt', 'Elektriker'), address: 'Beispielstadt' };
		expect(matches(c, 'beisp BRANDT')).toBe(true);
		expect(matches(c, 'brandt köln')).toBe(false);
		expect(tradeSuggestions([c, who(2, 'X', 'DJ')], ['Caterer', 'elektriker'])).toEqual([
			'DJ',
			'Elektriker',
			'Caterer'
		]);
	});
});
