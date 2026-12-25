import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
	ApiError,
	api,
	type Commission,
	type CommissionAction,
	type Task,
	type TaskSummary,
	type Todo,
	type TodoNext
} from '$lib/api';
import { createMock } from '$lib/dev/mock';
import { formatAppointment } from '$lib/features/contractors/format';
import {
	comingText,
	commissionedOf,
	providerShort,
	providerText,
	waitingText
} from '$lib/features/contractors/provider';
import { i18n, toDateString } from '$lib/i18n/index.svelte';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import {
	doneStatus,
	dueTone,
	filterParam,
	freedTasks,
	ownBits,
	parseFilter,
	reasonsFor
} from './logic';
import { reasonText } from './messages';
import { TodoList } from './todo.svelte';

const day = (offset: number) => {
	const d = new Date();
	d.setDate(d.getDate() + offset);
	return toDateString(d);
};
let base: TaskSummary;
const task = (id: number, part: Partial<TaskSummary> = {}): TaskSummary => ({
	...base,
	id,
	ref: `BAD-${id}`,
	title: `Task ${id}`,
	parent_id: null,
	due_date: null,
	...part
});
const entry = (part: Partial<TodoNext> = {}): TodoNext => ({
	task: task(1),
	effective_priority: 'medium',
	boosted_by: null,
	unblocks_count: 0,
	parent: null,
	commission_action: null,
	...part
});
const waiting = (t: TaskSummary, by: TaskSummary) => ({
	task: t,
	effective_priority: 'medium' as const,
	waiting_for: [by],
	waiting_decisions: [],
	parent: null
});

beforeEach(async () => {
	const mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	base = { ...mock.data.tasks[1], status_category: 'ready' };
	i18n.set('de');
	tasks.reset();
	toast.clear();
	projects.reset();
	await session.load(true);
	await currentProject.load('BAD');
});
afterEach(() => vi.useRealTimers());

const booking = (part: Partial<Commission> = {}): Commission =>
	({
		id: 5,
		task_id: 1,
		title: 'Streichen',
		contractor: { name: 'Maler Müller' },
		state: 'commissioned',
		state_since: new Date().toISOString(),
		quote_cents: null,
		final_cents: null,
		payments: [],
		paid_cents: 0,
		open_cents: null,
		appointment_start: null,
		appointment_end: null,
		appointment_start_time: null,
		appointment_end_time: null,
		...part
	}) as Commission;

describe('a task somebody else works on', () => {
	const coming = (
		start: number | null,
		end: number | null = null,
		part: Partial<Commission> = {}
	) =>
		comingText(
			commissionedOf(
				booking({
					appointment_start: start === null ? null : day(start),
					appointment_end: end === null ? null : day(end),
					...part
				})
			)
		);
	it('says who comes when, as good news', () => {
		expect(coming(null)).toBe('Maler Müller ist beauftragt, noch ohne Termin');
		expect(coming(5, 7)).toBe('Maler Müller kommt in 5 Tagen');
		expect(coming(1)).toBe('Maler Müller kommt morgen');
		expect(coming(0)).toBe('Maler Müller ist heute dran');
		expect(coming(-1, 2)).toMatch(/^Maler Müller ist dran, bis \d/);
		expect(coming(-1, 0)).toBe('Maler Müller ist dran, heute ist der letzte Tag');
		expect(coming(3, null, { contractor: null })).toBe('Jemand kommt in 3 Tagen');
	});
	it('says the time where there is one', () => {
		const at = (start: number, end: number | null, from: string, to: string | null = null) =>
			commissionedOf(
				booking({
					appointment_start: day(start),
					appointment_end: end === null ? null : day(end),
					appointment_start_time: from,
					appointment_end_time: to
				})
			);
		expect(comingText(at(0, null, '14:00'))).toBe('Maler Müller ist heute dran, 14:00 Uhr');
		expect(comingText(at(0, 0, '08:00', '12:00'))).toBe(
			'Maler Müller ist heute dran, 08:00–12:00 Uhr'
		);
		expect(comingText(at(-1, 2, '08:00', '16:00'))).toMatch(/ist dran, bis .*, 16:00 Uhr$/);
		expect(providerText(at(3, null, '14:00'))).toMatch(/, 14:00 Uhr$/);
		expect(providerShort(at(1, null, '14:00', '15:00'))).toBe('Maler Müller, Morgen, 14:00 Uhr');
		expect(providerShort(at(0, null, '14:00'))).toBe('Maler Müller, Heute, 14:00 Uhr');
		expect(formatAppointment(at(3, 5, '08:00'))).toMatch(/, ab 08:00 Uhr$/);
		expect(formatAppointment(at(3, 5, '08:00', '16:00'))).toMatch(/08:00 Uhr – .*16:00 Uhr$/);
	});
	it('lists what is still left for oneself', () => {
		const bits = (t: Partial<TaskSummary>, c: Partial<Commission>) =>
			ownBits({
				task: task(1, { open_decision_count: 0, shopping_open_count: 0, ...t }),
				effective_priority: 'medium',
				unblocks_count: 0,
				parent: null,
				commission: booking(c),
				requested_count: 0
			});
		expect(bits({}, { appointment_start: day(3) })).toEqual([]);
		expect(bits({ open_decision_count: 1, shopping_open_count: 2 }, { open_cents: 100 })).toEqual([
			'appointment',
			'decision',
			'shopping'
		]);
		expect(bits({}, { state: 'requested' })).toEqual([]);
	});
	it('says since when one waits for a quote, never as if somebody was at work', () => {
		const ago = (days: number, count = 1, part: Partial<Commission> = {}) => {
			const since = new Date();
			since.setDate(since.getDate() - days);
			return waitingText(
				booking({ state: 'requested', state_since: since.toISOString(), ...part }),
				count
			);
		};
		expect(ago(3)).toBe('Angebot angefragt bei Maler Müller vor 3 Tagen');
		expect(ago(0)).toBe('Angebot angefragt bei Maler Müller heute');
		expect(ago(1, 1, { contractor: null })).toBe('Angebot angefragt gestern');
		expect(ago(4, 2)).toBe('2 Angebote angefragt, zuerst bei Maler Müller vor 4 Tagen');
		expect(waitingText(booking({ appointment_start: day(5) }), 0)).toBe(
			'Maler Müller kommt in 5 Tagen'
		);
	});
	it('names what the user has to do about a booking', () => {
		const said = (action: CommissionAction, part: Partial<Commission>) =>
			reasonText(reasonsFor(entry({ commission_action: { action, commission: booking(part) } }))[0])
				.text;
		expect(said('confirm_done', { appointment_start: day(-3), appointment_end: day(-1) })).toMatch(
			/^Termin mit Maler Müller war .*: Ist alles erledigt\?$/
		);
		expect(said('decide', { state: 'quoted' })).toBe('Angebot von Maler Müller annehmen?');
		expect(said('wait_for_quote', { state: 'requested', quote_overdue: true })).toBe(
			'Bei Maler Müller nachhaken'
		);
		expect(said('find', { state: 'planned', contractor: null })).toBe('Jemanden finden');
		expect(said('pay', { state: 'done' })).toBe('Maler Müller bezahlen');
	});
});

describe('filter', () => {
	it('survives the way through the URL and ignores nonsense', () => {
		for (const f of ['all', 'me', 'unassigned', 7] as const)
			expect(parseFilter(filterParam(f))).toBe(f);
		for (const odd of ['', '0', '-3', '1e3', 'maja']) expect(parseFilter(odd)).toBe('all');
	});
});

describe('reasons', () => {
	const words = (e: TodoNext) => reasonsFor(e).map((r) => reasonText(r, 'Idee').text);

	it('names the task that lifts the priority', () => {
		const by = task(12);
		const e = entry({ effective_priority: 'urgent', boosted_by: by, unblocks_count: 1 });
		expect(words(e)).toEqual(['Dringend, weil {ref} darauf wartet']);
		expect(reasonText(reasonsFor(e)[0]).link).toBe(by);
		expect(words({ ...e, unblocks_count: 3 })).toEqual([
			'Dringend, weil {ref} darauf wartet',
			'macht den Weg frei für 3 Aufgaben'
		]);
	});
	it('tells a parent from a waiting task', () => {
		const parent = task(3);
		expect(
			words(entry({ effective_priority: 'high', boosted_by: parent, parent, unblocks_count: 1 }))
		).toEqual(['Wichtig, weil es zu {ref} gehört', 'macht den Weg frei für 1 Aufgabe']);
	});
	it('copes with a task of a project one cannot see', () => {
		const by = { id: 9, ref: 'GEH-4', restricted: true } as const;
		const [r] = reasonsFor(entry({ effective_priority: 'high', boosted_by: by }));
		expect(reasonText(r)).toEqual({ text: 'Wichtig, weil {ref} darauf wartet', link: by });
	});
	it('names due dates that press, and only those', () => {
		const due = (n: number) => words(entry({ task: task(1, { due_date: day(n) }) }));
		expect(due(-1)).toEqual(['seit 1 Tag überfällig']);
		expect(due(0)).toEqual(['heute fällig']);
		expect(due(1)).toEqual(['morgen fällig']);
		expect(due(7)).toEqual(['in 7 Tagen fällig']);
		expect(due(8)).toEqual([]);
		expect([-1, 0, 3, 4].map((n) => dueTone(day(n)))).toEqual(['late', 'soon', 'soon', 'later']);
	});
	it('explains a backlog task in the list', () => {
		expect(words(entry({ task: task(1, { status_category: 'backlog' }) }))).toEqual([
			'steht noch auf „Idee“, aber andere warten darauf'
		]);
	});
	it('says nothing for an ordinary task', () => {
		expect(reasonsFor(entry())).toEqual([]);
	});
});

describe('TodoList', () => {
	const [a, b] = [1, 2];
	const before = (): Todo => ({
		decisions: [],
		next: [entry({ task: task(a) })],
		waiting_for_provider: [],
		blocked: [waiting(task(b), task(a))]
	});
	const after = (): Todo => ({
		decisions: [],
		next: [entry({ task: task(b) })],
		waiting_for_provider: [],
		blocked: []
	});

	it('finds what has become possible', () => {
		expect(freedTasks(before(), after()).map((t) => t.id)).toEqual([b]);
		expect(freedTasks(after(), after())).toEqual([]);
		expect(freedTasks(null, after())).toEqual([]);
	});

	it('ticks off: optimistic at once, then the new ranking and what was freed', async () => {
		const get = vi.spyOn(api.todo, 'get').mockResolvedValueOnce(before());
		const update = vi.spyOn(api.tasks, 'update').mockResolvedValue({
			...task(a, { status_category: 'done' }),
			subtasks: []
		} as never as Task);
		const list = new TodoList();
		list.open(base.project_id);
		await vi.waitFor(() => expect(list.loaded).toBe(true));
		get.mockResolvedValueOnce(after());
		const running = list.finish(list.next[0].task);
		expect(list.busy(a)).toBe('finish');
		expect(list.next[0].task.status_category).toBe('done');
		await running;
		expect(update).toHaveBeenCalledWith(a, { status_id: doneStatus(currentProject.statuses)!.id });
		expect(list.next.map((n) => n.task.id)).toEqual([b]);
		expect(list.isFreed(b)).toBe(true);
		expect(toast.items[0].description).toBe('Jetzt möglich: Task 2');
		expect(toast.items[0].action?.label).toBe('Rückgängig');
	});

	it('puts the task back when the server refuses', async () => {
		vi.spyOn(api.todo, 'get').mockImplementation(async () => before());
		vi.spyOn(api.tasks, 'update').mockRejectedValue(new ApiError(403, 'forbidden', 'no'));
		const list = new TodoList();
		list.open(base.project_id);
		await vi.waitFor(() => expect(list.loaded).toBe(true));
		await list.start(list.next[0].task);
		expect(list.next[0].task.status_category).toBe('ready');
		expect(list.busy(a)).toBeUndefined();
		expect(toast.items.map((t) => t.kind)).toEqual(['error']);
	});

	it('does not leave the old list standing when another filter cannot be loaded', async () => {
		const get = vi.spyOn(api.todo, 'get').mockResolvedValueOnce(before());
		const list = new TodoList();
		list.open(base.project_id);
		await vi.waitFor(() => expect(list.loaded).toBe(true));
		get.mockRejectedValue(new ApiError(500, 'internal', 'boom'));
		await list.reload();
		expect(list.loaded).toBe(true);
		expect(list.error).toBeNull();
		list.open(base.project_id, 'me');
		await vi.waitFor(() => expect(list.error).not.toBeNull());
		expect(list.loaded).toBe(false);
		expect(get.mock.lastCall?.[1]).toMatchObject({ assignee: 'me' });
	});
});
