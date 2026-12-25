import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Id, Status, TaskMove, TaskSummary } from '$lib/api';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { goto, setUrl } from '../../../test/app-mocks';
import Board from './Board.svelte';
import {
	activeCount,
	matchesFilters,
	NO_FILTERS,
	parseFilters,
	toggle,
	writeFilters,
	type BoardFilters
} from './filters';
import {
	buildColumns,
	groupSubtasks,
	isSamePlace,
	pickRows,
	planMove,
	renderItems,
	waitingFor,
	withSubtasks
} from './model';
import { createMover } from './moves.svelte';
import { readView, saveView, type SubtaskView } from './view';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

function task(id: number, part: Partial<TaskSummary> = {}): TaskSummary {
	return {
		id,
		ref: `T-${id}`,
		project_id: 1,
		number: id,
		parent_id: null,
		title: `Task ${id}`,
		status_id: 10,
		status_category: 'ready',
		priority: 'medium',
		assignees: [],
		label_ids: [],
		inherited_label_ids: [],
		planned_start_date: null,
		due_date: null,
		repeat: null,
		repeat_next: null,
		started_at: null,
		position: id * 1024,
		subtask_count: 0,
		subtask_done_count: 0,
		subtask_not_needed_count: 0,
		waiting_decisions: [],
		not_needed: null,
		checklist_count: 0,
		checklist_done_count: 0,
		blocked: false,
		open_blocker_ids: [],
		blocked_by_count: 0,
		blocks_count: 0,
		comment_count: 0,
		attachment_count: 0,
		open_decision_count: 0,
		commission_open_count: 0,
		shopping_open_count: 0,
		shopping_open_cents: 0,
		commissioned: null,
		created_at: '2026-12-01T10:00:00Z',
		updated_at: '2026-12-01T10:00:00Z',
		completed_at: null,
		...part
	};
}
const known = (list: TaskSummary[]) => ({
	get: (id: Id) => list.find((t) => t.id === id),
	subtasksOf: (id: Id) => list.filter((t) => t.parent_id === id)
});
const status = (id: number, category: Status['category'], position: number): Status => ({
	id,
	project_id: 1,
	name: `S${id}`,
	category,
	position,
	color: '#888888'
});
const user = (id: number) => ({
	id,
	name: `U${id}`,
	email: `u${id}@example.org`,
	avatar_url: null
});
const ids = (list: readonly TaskSummary[] | undefined) => (list ?? []).map((t) => t.id);

describe('filters', () => {
	const f = (part: Partial<BoardFilters>): BoardFilters => ({ ...NO_FILTERS, ...part });

	it('reads and writes the URL and leaves other parameters alone', () => {
		const params = new URLSearchParams(
			'task=BAD-3&q=fliesen&assignee=2,none,2,x&label=7,8&prio=low,urgent,nope&blocked=1&mine=1'
		);
		const parsed = parseFilters(params);
		expect(parsed).toEqual({
			q: 'fliesen',
			assignees: [2, 'none'],
			labels: [7, 8],
			priorities: ['urgent', 'low'],
			blocked: true,
			mine: true
		});
		expect(activeCount(parsed)).toBe(6);
		const out = writeFilters(new URLSearchParams('task=BAD-3&q=old&mine=1'), f({ labels: [4] }));
		expect(out.toString()).toBe('task=BAD-3&label=4');
		expect(parseFilters(writeFilters(new URLSearchParams(), parsed))).toEqual(parsed);
		expect(parseFilters(new URLSearchParams())).toEqual(NO_FILTERS);
		expect(activeCount(f({ q: '   ' }))).toBe(0);
	});

	it('toggles a value in a list', () => {
		expect(toggle([1, 2], 2)).toEqual([1]);
		expect(toggle([1], 2)).toEqual([1, 2]);
	});

	it('matches text in title and ref, also of subtasks', () => {
		const t = task(1, { title: 'Duschwanne einbauen', ref: 'BAD-3' });
		const sub = task(2, { title: 'Silikonfugen ziehen', parent_id: 1 });
		expect(matchesFilters(t, f({ q: 'DUSCH' }), { known: known([]), meId: null })).toBe(true);
		expect(matchesFilters(t, f({ q: 'bad-3' }), { known: known([]), meId: null })).toBe(true);
		expect(matchesFilters(t, f({ q: 'silikon' }), { known: known([]), meId: null })).toBe(false);
		expect(
			matchesFilters(t, f({ q: 'silikon' }), { known: known([]), meId: null, subtasks: [sub] })
		).toBe(true);
	});

	it('widens within a kind and narrows across kinds', () => {
		const mine = task(1, { assignees: [user(1)], priority: 'high', label_ids: [5], blocked: true });
		const theirs = task(2, { assignees: [user(2)], priority: 'low' });
		const nobody = task(3);
		const ctx = { meId: 1, known: known([]) };
		expect(matchesFilters(mine, f({ mine: true }), ctx)).toBe(true);
		expect(matchesFilters(theirs, f({ mine: true }), ctx)).toBe(false);
		expect(matchesFilters(nobody, f({ mine: true }), ctx)).toBe(false);
		expect(matchesFilters(nobody, f({ mine: true }), { known: known([]), meId: null })).toBe(false);
		expect(matchesFilters(theirs, f({ mine: true, assignees: [2] }), ctx)).toBe(true);
		expect(matchesFilters(nobody, f({ assignees: ['none'] }), ctx)).toBe(true);
		expect(matchesFilters(mine, f({ assignees: ['none'] }), ctx)).toBe(false);
		const ours = task(4, { assignees: [user(2), user(1)] });
		expect(matchesFilters(ours, f({ mine: true }), ctx)).toBe(true);
		expect(matchesFilters(ours, f({ assignees: [2] }), ctx)).toBe(true);
		expect(matchesFilters(ours, f({ assignees: [3, 'none'] }), ctx)).toBe(false);
		expect(matchesFilters(mine, f({ priorities: ['urgent', 'high'] }), ctx)).toBe(true);
		expect(matchesFilters(theirs, f({ priorities: ['urgent', 'high'] }), ctx)).toBe(false);
		expect(matchesFilters(mine, f({ labels: [4, 5] }), ctx)).toBe(true);
		expect(matchesFilters(theirs, f({ labels: [4, 5] }), ctx)).toBe(false);
		expect(matchesFilters(mine, f({ blocked: true, mine: true, labels: [5] }), ctx)).toBe(true);
		expect(matchesFilters(theirs, f({ blocked: true }), ctx)).toBe(false);
		expect(matchesFilters(mine, f({ mine: true, priorities: ['low'] }), ctx)).toBe(false);
	});
});

describe('board model', () => {
	const statuses = [status(10, 'ready', 0), status(20, 'active', 1)];

	it('sorts top-level tasks into their columns by position', () => {
		const cols = buildColumns(statuses, [
			task(3, { position: 100 }),
			task(1),
			task(2, { status_id: 20 }),
			task(4, { parent_id: 1 }),
			task(5, { status_id: 99 })
		]);
		expect(ids(cols.get(10))).toEqual([3, 1, 5]);
		expect(ids(cols.get(20))).toEqual([2]);
	});

	it('shows an unconfirmed move on top of the cache', () => {
		const cols = buildColumns(
			statuses,
			[task(1), task(2), task(3, { status_id: 20 })],
			new Map([[1, { status_id: 20, position: 5000 }]])
		);
		expect(ids(cols.get(10))).toEqual([2]);
		expect(ids(cols.get(20))).toEqual([3, 1]);
		expect(cols.get(20)![1].status_category).toBe('active');
	});

	it('plans a drop between, before and after cards', () => {
		const col = [task(1), task(2), task(3)];
		expect(planMove(col, col, 0)).toEqual({ beforeId: 1, position: 0 });
		expect(planMove(col, col, 1)).toEqual({ beforeId: 2, position: 1536 });
		expect(planMove(col, col, 3)).toEqual({ beforeId: null, position: 4096 });
		expect(planMove(col, col, 99)).toEqual({ beforeId: null, position: 4096 });
		expect(planMove([], [], 0)).toEqual({ beforeId: null, position: 1024 });
	});

	it('keeps a card next to what the user sees when filters hide cards', () => {
		const col = [task(1), task(2), task(3), task(4), task(5)];
		const seen = [col[1], col[3]];
		// before the first visible card
		expect(planMove(col, seen, 0).beforeId).toBe(2);
		// between the visible ones: in front of the second, behind the hidden card 3
		expect(planMove(col, seen, 1).beforeId).toBe(4);
		// after the last visible one: right behind it, not at the very end
		expect(planMove(col, seen, 2)).toEqual({ beforeId: 5, position: 4.5 * 1024 });
		// nothing visible: at the end
		expect(planMove(col, [], 0).beforeId).toBeNull();
	});

	it('knows when a move changes nothing', () => {
		const col = [task(1), task(2), task(3)];
		expect(isSamePlace(col[1], 10, col, 3)).toBe(true);
		expect(isSamePlace(col[2], 10, col, null)).toBe(true);
		expect(isSamePlace(col[1], 10, col, 1)).toBe(false);
		expect(isSamePlace(col[1], 20, col, 3)).toBe(false);
	});

	it('renders a slot where the moved card would land and keeps the card collapsed', () => {
		const col = [task(1), task(2), task(3)];
		const kinds = (statusId: number, index: number, list = col) =>
			renderItems(list, { task: col[1], statusId, index }, 10).map((i) =>
				i.kind === 'slot' ? 'slot' : `${i.task.id}${i.source ? '*' : ''}`
			);
		expect(kinds(10, 0)).toEqual(['slot', '1', '2*', '3']);
		expect(kinds(10, 1)).toEqual(['1', '2*', 'slot', '3']);
		expect(kinds(10, 2)).toEqual(['1', '2*', '3', 'slot']);
		expect(kinds(10, 9)).toEqual(['1', '2*', '3', 'slot']);
		expect(kinds(20, 0)).toEqual(['1', '2*', '3']);
		expect(renderItems([], { task: col[1], statusId: 20, index: 0 }, 20)).toHaveLength(1);
		expect(renderItems(col, null, 10).every((i) => i.kind === 'card' && !i.source)).toBe(true);
	});
});

describe('subtasks on the board', () => {
	const statuses = [status(10, 'backlog', 0), status(20, 'active', 1), status(30, 'done', 2)];
	const sub = (id: number, parent_id: number, part: Partial<TaskSummary> = {}) =>
		task(id, { parent_id, ...part });

	it('groups them by task, with unconfirmed moves, and keeps lists that did not change', () => {
		const list = [task(1), sub(12, 1), sub(11, 1), sub(21, 2)];
		const first = groupSubtasks(statuses, list);
		expect(ids(first.get(1) as TaskSummary[])).toEqual([11, 12]);
		const next = groupSubtasks(
			statuses,
			list,
			new Map([[21, { status_id: 20, position: 21 * 1024 }]]),
			first
		);
		expect(next.get(1)).toBe(first.get(1));
		expect(next.get(2)![0]).toMatchObject({ status_id: 20, status_category: 'active' });
	});

	it('own cards: no card for their task; below the tasks, by the place of their task', () => {
		const list = [
			task(1, { position: 2000 }),
			task(2, { position: 1000 }),
			task(3, { status_id: 20 }),
			task(4, { position: 3000 }),
			sub(11, 1),
			sub(12, 1, { status_id: 20 }),
			sub(21, 2, { status_id: 20, position: 9999999 }),
			sub(22, 2),
			sub(31, 3, { status_id: 30 }),
			sub(91, 9),
			sub(92, 9, { status_id: 77 })
		];
		const columns = withSubtasks(buildColumns(statuses, list), groupSubtasks(statuses, list));
		expect(ids(columns.get(10))).toEqual([4, 22, 11, 91, 92]);
		expect(ids(columns.get(20))).toEqual([21, 12]);
		expect(ids(columns.get(30))).toEqual([31]);
	});

	it('own cards: a task lands among the tasks, never between subtasks', () => {
		const list = [task(1), task(2), task(3), sub(41, 4), sub(42, 4)];
		const kinds = (index: number) =>
			renderItems(list, { task: list[1], statusId: 10, index }, 10).map((i) =>
				i.kind === 'slot' ? 'slot' : `${i.task.id}${i.source ? '*' : ''}`
			);
		expect(kinds(0)).toEqual(['slot', '1', '2*', '3', '41', '42']);
		expect(kinds(1)).toEqual(['1', '2*', 'slot', '3', '41', '42']);
		expect(kinds(2)).toEqual(['1', '2*', '3', 'slot', '41', '42']);
	});

	it('own cards: a subtask waits with its task, and nothing that is done waits', () => {
		const waits = { blocked: true, open_blocker_ids: [5] };
		const parent = task(1, waits);
		const done = { status_category: 'done' } as const;
		const who = (t: TaskSummary, p?: TaskSummary) => waitingFor(t, p, known([]))?.task.id;
		expect(who(sub(11, 1), parent)).toBe(1);
		expect(who(sub(11, 1, waits), parent)).toBe(11);
		expect(who(sub(11, 1, done), parent)).toBeUndefined();
		expect(who(sub(11, 1), task(1, { ...waits, ...done }))).toBeUndefined();
		expect(who(sub(11, 1))).toBeUndefined();
	});

	it('own cards: a subtask does not wait for its siblings, nor for what waits for it', () => {
		const by = (...open_blocker_ids: Id[]) => ({
			blocked: open_blocker_ids.length > 0,
			open_blocker_ids
		});
		const blockers = (list: TaskSummary[], id: Id) => {
			const k = known(list);
			const t = k.get(id)!;
			return waitingFor(t, k.get(t.parent_id!), k)?.blockers;
		};
		// The task waits for its own subtask only, then for something else too.
		const [a, b] = [sub(11, 1), sub(12, 1)];
		expect(blockers([task(1, by(11)), a, b], 11)).toBeUndefined();
		expect(blockers([task(1, by(11)), a, b], 12)).toBeUndefined();
		expect(blockers([task(1, by(11, 5)), a, b, task(5)], 12)).toEqual([5]);
		// The blocker waits for one subtask: that one can go ahead, the other one waits.
		const direct = [task(1, by(5)), a, b, task(5, by(11))];
		expect(blockers(direct, 11)).toBeUndefined();
		expect(blockers(direct, 12)).toEqual([5]);
		// The same through another task, through a subtask of the blocker, and through the blocker's task.
		expect(blockers([task(1, by(5)), a, task(5, by(6)), task(6, by(11))], 11)).toBeUndefined();
		expect(blockers([task(1, by(5)), a, task(5), sub(51, 5, by(11))], 11)).toBeUndefined();
		expect(blockers([task(1, by(51)), a, task(5, by(11)), sub(51, 5)], 11)).toBeUndefined();
		// A blocker nobody here knows (a project one cannot see) holds up.
		expect(blockers([task(1, by(99)), a], 11)).toEqual([99]);
	});

	it('a card waits for the decision its task depends on, except where it is taken', () => {
		const decision = (task_id: Id) => ({
			id: 7,
			task_id,
			ref: `T-${task_id}`,
			question: 'A or B?'
		});
		const by = (task_id: Id) => ({ blocked: true, waiting_decisions: [decision(task_id)] });
		const [a, b] = [sub(11, 1), sub(12, 1)];
		const waits = (t: TaskSummary, parent: TaskSummary, ...more: TaskSummary[]) =>
			waitingFor(t, parent, known([parent, a, b, ...more]))?.decisions.map((d) => d.id);
		expect(waits(task(3, by(5)), task(1))).toEqual([7]);
		expect(waits(a, task(1, by(5)))).toEqual([7]);
		// On one of the subtasks, or on a task that waits for this one.
		expect(waits(a, task(1, by(12)))).toBeUndefined();
		const holder = task(5, { blocked: true, open_blocker_ids: [11] });
		expect(waits(a, task(1, by(5)), holder)).toBeUndefined();
		expect(waits(b, task(1, by(5)), holder)).toEqual([7]);
		// On the task itself: it holds up all its subtasks but the one the task waits for.
		expect(waits(a, task(1, by(1)))).toEqual([7]);
		const first = task(1, { ...by(1), open_blocker_ids: [11] });
		expect(waits(a, first)).toBeUndefined();
		expect(waits(b, first)).toEqual([7]);
	});

	it('own cards: a task whose subtasks are all not needed has its own card again', () => {
		const not_needed = { id: 7, task_id: 5, ref: 'T-5', question: 'A or B?', chosen: 'B' };
		const cards = (parent: Partial<TaskSummary>, ...subs: Partial<TaskSummary>[]) => {
			const list = [task(1, parent), ...subs.map((s, i) => sub(11 + i, 1, s))];
			const columns = withSubtasks(buildColumns(statuses, list), groupSubtasks(statuses, list));
			return ids(columns.get(10));
		};
		expect(cards({}, { not_needed }, {})).toEqual([11, 12]);
		expect(cards({}, { not_needed }, { not_needed })).toEqual([1, 11, 12]);
		expect(cards({ not_needed }, { not_needed })).toEqual([11]);
		expect(waitingFor(sub(11, 1, { not_needed }), task(1), known([]))).toBeNull();
	});

	it('own cards: what the task says counts for its subtasks in the filters', () => {
		const parent = task(1, {
			assignees: [user(1)],
			blocked: true,
			open_blocker_ids: [5]
		});
		const ctx = { meId: 1, parent, known: known([]) };
		const f = (part: Partial<BoardFilters>) => ({ ...NO_FILTERS, ...part });
		const labelled = sub(11, 1, { label_ids: [8], inherited_label_ids: [7] });
		expect(matchesFilters(labelled, f({ labels: [7] }), ctx)).toBe(true);
		expect(matchesFilters(labelled, f({ labels: [8] }), ctx)).toBe(true);
		expect(matchesFilters(labelled, f({ labels: [9] }), ctx)).toBe(false);
		expect(matchesFilters(sub(11, 1), f({ blocked: true }), ctx)).toBe(true);
		expect(matchesFilters(sub(11, 1), f({ mine: true }), ctx)).toBe(true);
		expect(matchesFilters(sub(11, 1), f({ assignees: ['none'] }), ctx)).toBe(false);
		// Somebody else has taken the subtask itself.
		expect(matchesFilters(sub(11, 1, { assignees: [user(2)] }), f({ mine: true }), ctx)).toBe(
			false
		);
	});

	it('own cards: no slot while a subtask is carried over another column', () => {
		const items = renderItems(
			[task(1)],
			{ task: sub(11, 1), statusId: 10, index: 1, slot: false },
			10
		);
		expect(items.map((i) => i.kind)).toEqual(['card']);
	});

	describe('the list on a card', () => {
		const o = {
			expanded: false,
			keep: new Set<number>(),
			matches: () => false,
			parentDone: false,
			onlyMatches: false
		};
		const done = { status_id: 30, status_category: 'done' } as const;
		const many = [1, 2, 3, 4, 5, 6, 7, 8].map((i) => sub(i, 99, i <= 2 ? done : {}));
		const rows = (all: TaskSummary[], part: Partial<Parameters<typeof pickRows>[1]> = {}) => {
			const p = pickRows(all, { ...o, ...part });
			return [ids(p.rows), p.hidden, p.hiddenOpen, p.canCollapse];
		};

		it('shows short lists as they are and of long ones the first open ones', () => {
			expect(rows(many.slice(0, 6))).toEqual([[1, 2, 3, 4, 5, 6], 0, 0, false]);
			expect(rows(many)).toEqual([[3, 4, 5, 6, 7], 3, 1, false]);
			expect(rows(many, { expanded: true })).toEqual([[1, 2, 3, 4, 5, 6, 7, 8], 0, 0, true]);
			// not enough open ones: filled up with done ones, in the order of the list
			const mostlyDone = many.map((t) => (t.id < 7 ? { ...t, ...done } : t));
			expect(rows(mostlyDone)).toEqual([[1, 2, 3, 7, 8], 3, 0, false]);
		});
		it('shows fewer on the phone, what is under way first', () => {
			const phone = { rows: 2, activeFirst: true };
			const started = many.map((t) =>
				t.id === 6 ? { ...t, status_category: 'active' as const } : t
			);
			expect(rows(started, phone)).toEqual([[3, 6], 6, 4, false]);
			expect(rows(many.slice(0, 3), phone)).toEqual([[1, 2, 3], 0, 0, false]);
		});
		it('keeps a row that was just ticked off', () => {
			const ticked = many.map((t) => (t.id === 4 ? { ...t, ...done } : t));
			expect(rows(ticked, { keep: new Set([4]) })[0]).toEqual([3, 4, 5, 6, 7, 8]);
		});
		it('only counts the done ones on the card of a done task', () => {
			expect(rows(many.slice(0, 3), { parentDone: true })).toEqual([[3], 2, 0, false]);
			expect(rows(many.slice(0, 2), { parentDone: true })).toEqual([[], 2, 0, false]);
		});
		it('shows what the text filter found, also when subtasks are off', () => {
			const matches = (t: TaskSummary) => t.id === 8;
			expect(rows(many, { matches })).toEqual([[8], 7, 5, false]);
			expect(rows(many, { matches, onlyMatches: true })).toEqual([[8], 0, 0, false]);
			expect(rows(many, { onlyMatches: true })).toEqual([[], 0, 0, false]);
		});
	});

	it('remembers the view per user and project', () => {
		localStorage.clear();
		expect(readView(1, 1)).toBe('own');
		saveView(1, 1, 'card');
		expect([readView(1, 1), readView(1, 2), readView(2, 1)]).toEqual(['card', 'own', 'own']);
	});
});

describe('mover', () => {
	function setup() {
		const calls: { id: number; data: TaskMove; settle: (ok: boolean) => void }[] = [];
		const applied: TaskSummary[] = [];
		const errors: unknown[] = [];
		const mover = createMover({
			send: (id, data) =>
				new Promise((resolve, reject) =>
					calls.push({
						id,
						data,
						settle: (ok) =>
							ok
								? resolve(task(id, { status_id: data.status_id!, title: `moved ${calls.length}` }))
								: reject(new Error('refused'))
					})
				),
			apply: (t) => applied.push(t),
			onError: (e) => errors.push(e)
		});
		return { mover, calls, applied, errors };
	}
	const flush = () => new Promise((r) => setTimeout(r, 0));

	it('shows the move at once and drops the override when the server confirms', async () => {
		const { mover, calls, applied, errors } = setup();
		const done = mover.move(1, 20, 7, 1500);
		expect(mover.overrides.get(1)).toEqual({ status_id: 20, position: 1500 });
		await flush();
		expect(calls[0]).toMatchObject({ id: 1, data: { status_id: 20, before_task_id: 7 } });
		calls[0].settle(true);
		await done;
		expect(mover.overrides.has(1)).toBe(false);
		expect(applied).toHaveLength(1);
		expect(errors).toHaveLength(0);
	});

	it('tells once how a card was before and after quick changes', async () => {
		const settled: [number, number][] = [];
		const states = [20, 30];
		const mover = createMover({
			send: () => Promise.reject(new Error('unused')),
			apply: () => {},
			current: (id) => task(id, { status_id: 10 }),
			settled: (a, b) => settled.push([a.status_id, b.status_id]),
			onError: () => {}
		});
		const go = (status_id: number) =>
			mover.push(1, { status_id, position: 1 }, async () => task(1, { status_id }));
		await Promise.all(states.map(go));
		expect(settled).toEqual([[10, 30]]);
	});

	it('takes a request of its own in place of the move', async () => {
		const { mover, calls, applied } = setup();
		const sent = mover.push(5, { status_id: 20, position: 700 }, () =>
			Promise.resolve(task(5, { status_id: 20 }))
		);
		expect(mover.overrides.get(5)).toEqual({ status_id: 20, position: 700 });
		await sent;
		expect(calls).toHaveLength(0);
		expect(applied).toHaveLength(1);
		expect(mover.overrides.has(5)).toBe(false);
	});

	it('rolls back when the server refuses', async () => {
		const { mover, calls, applied, errors } = setup();
		const done = mover.move(1, 20, null, 1500);
		await flush();
		calls[0].settle(false);
		await done;
		expect(mover.overrides.has(1)).toBe(false);
		expect(applied).toHaveLength(0);
		expect(errors).toHaveLength(1);
	});

	it('sends moves of one card in order and keeps showing the latest', async () => {
		const { mover, calls, errors } = setup();
		void mover.move(1, 20, null, 1500);
		const second = mover.move(1, 30, 4, 900);
		void mover.move(2, 20, null, 2500);
		await flush();
		// card 1's second move waits for the first; card 2 goes out on its own
		expect(calls.map((c) => c.id)).toEqual([1, 2]);
		calls[0].settle(false);
		await flush();
		// the first failed, but the second is what the user wants to see
		expect(mover.overrides.get(1)).toEqual({ status_id: 30, position: 900 });
		expect(errors).toHaveLength(1);
		expect(calls[2]).toMatchObject({ id: 1, data: { status_id: 30, before_task_id: 4 } });
		calls[2].settle(true);
		await second;
		expect(mover.overrides.has(1)).toBe(false);
		expect(mover.overrides.has(2)).toBe(true);
	});
});

describe('Board', () => {
	let mock: Mock;
	const column = (name: string) => screen.getByRole('region', { name });
	const cardsIn = (name: string) =>
		[...column(name).querySelectorAll('[data-card] > a')].map(
			(a) => a.getAttribute('aria-label')!.split(',')[0]
		);
	const rowsOf = (ref: string) =>
		[...link(ref).parentElement!.querySelectorAll('[data-row] a')].map(
			(a) => a.getAttribute('aria-label')!.split(',')[0]
		);
	const view = (name: string) => fireEvent.click(screen.getByRole('radio', { name }));
	const link = (ref: string) => screen.getByRole('link', { name: new RegExp(`^${ref},`) });

	/** Most of these are about the tasks' own cards: with the lists on them, unless `view` says else. */
	async function open(url = '/p/BAD/board', chosen: SubtaskView | null = 'card') {
		if (chosen) for (const p of mock.data.projects) saveView(session.user?.id, p.id, chosen);
		setUrl(url, { key: 'BAD' });
		await currentProject.load('BAD');
		const view = render(Board);
		await waitFor(() => expect(screen.getAllByRole('link').length).toBeGreaterThan(0));
		return view;
	}

	beforeEach(async () => {
		localStorage.clear();
		mock = createMock();
		vi.stubGlobal('fetch', mock.fetch);
		i18n.set('en');
		tasks.reset();
		projects.reset();
		currentProject.clear();
		toast.clear();
		goto.mockClear();
		await session.load(true);
	});

	it('shows the statuses as columns with their cards, subtasks listed on them', async () => {
		await open();
		expect(cardsIn('Ready')).toEqual(['BAD-2', 'BAD-7']);
		expect(cardsIn('In Progress')).toEqual(['BAD-1', 'BAD-3']);
		expect(cardsIn('Done')).toEqual(['BAD-4']);
		expect(rowsOf('BAD-3')).toEqual(['BAD-8', 'BAD-9']);
		const dusche = link('BAD-3');
		expect(dusche).toHaveAccessibleName(/1 of 2 subtasks done/);
		expect(dusche).toHaveAccessibleName(/Waits for 1 task/);
		expect(dusche).toHaveAttribute('href', '/p/BAD/board?task=BAD-3');
		expect(within(dusche).getByText('Waiting')).toBeInTheDocument();
		// the quiet counters only where there is something to count
		expect(link('BAD-5')).toHaveAccessibleName(/1 decision still open/);
		expect(link('BAD-6')).not.toHaveAccessibleName(/decision|buy|booking/);
	});

	it('opens the task panel on click', async () => {
		await open();
		await fireEvent.click(link('BAD-1'));
		expect(goto).toHaveBeenCalledWith('/p/BAD/board?task=BAD-1', expect.anything());
	});

	it('filters from the URL and writes changes back to it', async () => {
		await open('/p/BAD/board?prio=urgent&task=BAD-1');
		expect(cardsIn('Ready')).toEqual(['BAD-2']);
		expect(cardsIn('In Progress')).toEqual([]);
		expect(screen.getByText('1 of 7')).toBeInTheDocument();

		await fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
		expect(cardsIn('Ready')).toEqual(['BAD-2', 'BAD-7']);
		expect(goto).toHaveBeenLastCalledWith('/p/BAD/board?task=BAD-1', {
			replace: true,
			reset: false
		});

		await fireEvent.click(screen.getByRole('button', { name: 'Blocked' }));
		expect(cardsIn('In Progress')).toEqual(['BAD-3']);
		expect(goto).toHaveBeenLastCalledWith('/p/BAD/board?task=BAD-1&blocked=1', expect.anything());

		await fireEvent.click(screen.getByRole('button', { name: 'Blocked' }));
		await fireEvent.click(screen.getByRole('button', { name: 'Tasks of Willi Wachs' }));
		expect(cardsIn('Ready')).toEqual(['BAD-2', 'BAD-7']);
		await fireEvent.click(screen.getByRole('button', { name: 'Mine' }));
		expect(cardsIn('Ready')).toEqual(['BAD-2', 'BAD-7']);
		expect(cardsIn('In Progress')).toEqual(['BAD-1']);
	});

	it('filters by text at once, also by a subtask title', async () => {
		await open();
		const input = screen.getByRole('searchbox', { name: 'Filter tasks' });
		await fireEvent.input(input, { target: { value: 'silikon' } });
		expect(cardsIn('In Progress')).toEqual(['BAD-3']);
		await fireEvent.input(input, { target: { value: 'gibt es nicht' } });
		expect(screen.getByText('No task matches these filters.')).toBeInTheDocument();
	});

	it('creates a task from the quick-add and stays open for the next one', async () => {
		await open();
		await fireEvent.click(screen.getByRole('button', { name: 'Add a task to “Ready”' }));
		const input = screen.getByRole('textbox', { name: 'Add a task to “Ready”' });
		await fireEvent.input(input, { target: { value: '  Armaturen bestellen ' } });
		await fireEvent.keyDown(input, { key: 'Enter' });
		await waitFor(() => expect(cardsIn('Ready')).toEqual(['BAD-10', 'BAD-2', 'BAD-7']));
		expect(mock.data.tasks.at(-1)).toMatchObject({ title: 'Armaturen bestellen' });
		expect(input).toHaveValue('');
		// Two more, faster than the server: in the order typed, below the first one.
		for (const value of ['Zweite', 'Dritte']) {
			await fireEvent.input(input, { target: { value } });
			await fireEvent.keyDown(input, { key: 'Enter' });
		}
		await waitFor(() =>
			expect(cardsIn('Ready')).toEqual(['BAD-10', 'BAD-11', 'BAD-12', 'BAD-2', 'BAD-7'])
		);
		expect(tasks.byRef('BAD-12')?.title).toBe('Dritte');
		// Opened anew, it starts at the top again.
		await fireEvent.keyDown(input, { key: 'Escape' });
		await fireEvent.click(screen.getByRole('button', { name: 'Add a task to “Ready”' }));
		const again = screen.getByRole('textbox', { name: 'Add a task to “Ready”' });
		await fireEvent.input(again, { target: { value: 'Ganz oben' } });
		await fireEvent.keyDown(again, { key: 'Enter' });
		await waitFor(() => expect(cardsIn('Ready')[0]).toBe('BAD-13'));
	});

	it('keeps a new task visible although the filters would hide it', async () => {
		await open('/p/BAD/board?prio=urgent');
		await fireEvent.click(screen.getByRole('button', { name: 'Add a task to “Idea”' }));
		const input = screen.getByRole('textbox', { name: 'Add a task to “Idea”' });
		await fireEvent.input(input, { target: { value: 'Neue Idee' } });
		await fireEvent.keyDown(input, { key: 'Enter' });
		await waitFor(() => expect(cardsIn('Idea')).toEqual(['BAD-10']));
	});

	it('moves a card with the keyboard and tells the server where', async () => {
		await open();
		const moves: unknown[] = [];
		const real = mock.fetch;
		vi.stubGlobal('fetch', (input: RequestInfo | URL, init?: RequestInit) => {
			if (String(input).endsWith('/move')) moves.push(JSON.parse(String(init?.body)));
			return real(input, init);
		});
		const bad7 = link('BAD-7');
		bad7.focus();
		await fireEvent.keyDown(bad7, { key: ' ' });
		expect(screen.getByText(/BAD-7 picked up/)).toBeInTheDocument();
		await fireEvent.keyDown(bad7, { key: 'ArrowUp' });
		await fireEvent.keyDown(bad7, { key: 'ArrowUp' });
		await fireEvent.keyDown(bad7, { key: 'ArrowUp' });
		expect(screen.getByText('Ready, place 1 of 2')).toBeInTheDocument();
		await fireEvent.keyDown(bad7, { key: 'ArrowRight' });
		expect(screen.getByText('In Progress, place 1 of 3')).toBeInTheDocument();
		await fireEvent.keyDown(bad7, { key: ' ' });
		// at once, before the server has answered
		expect(cardsIn('In Progress')).toEqual(['BAD-7', 'BAD-1', 'BAD-3']);
		expect(cardsIn('Ready')).toEqual(['BAD-2']);
		const inProgress = currentProject.statuses.find((s) => s.name === 'In Progress')!;
		const bad1 = tasks.byRef('BAD-1')!;
		await waitFor(() =>
			expect(moves).toEqual([{ status_id: inProgress.id, before_task_id: bad1.id }])
		);
		await waitFor(() => expect(tasks.byRef('BAD-7')?.status_id).toBe(inProgress.id));
		expect(cardsIn('In Progress')).toEqual(['BAD-7', 'BAD-1', 'BAD-3']);
	});

	it('puts the card back and says so when the server refuses the move', async () => {
		await open();
		const real = mock.fetch;
		vi.stubGlobal('fetch', (input: RequestInfo | URL, init?: RequestInit) =>
			String(input).endsWith('/move')
				? Promise.resolve(
						new Response(JSON.stringify({ error: { code: 'forbidden', message: 'no' } }), {
							status: 403,
							headers: { 'Content-Type': 'application/json' }
						})
					)
				: real(input, init)
		);
		const bad1 = link('BAD-1');
		bad1.focus();
		await fireEvent.keyDown(bad1, { key: ' ' });
		await fireEvent.keyDown(bad1, { key: 'ArrowRight' });
		await fireEvent.keyDown(bad1, { key: 'Enter' });
		expect(cardsIn('Done')).toEqual(['BAD-1', 'BAD-4']);
		await waitFor(() => expect(cardsIn('In Progress')).toEqual(['BAD-1', 'BAD-3']));
		expect(cardsIn('Done')).toEqual(['BAD-4']);
		expect(toast.items.at(-1)).toMatchObject({
			kind: 'error',
			message: 'The card could not be moved'
		});
	});

	it('Escape puts a picked-up card back without asking the server', async () => {
		await open();
		const spy = vi.fn(mock.fetch);
		vi.stubGlobal('fetch', spy);
		const bad2 = link('BAD-2');
		bad2.focus();
		await fireEvent.keyDown(bad2, { key: ' ' });
		await fireEvent.keyDown(bad2, { key: 'ArrowRight' });
		await fireEvent.keyDown(bad2, { key: 'Escape' });
		expect(cardsIn('Ready')).toEqual(['BAD-2', 'BAD-7']);
		expect(spy).not.toHaveBeenCalled();
	});

	it('moves the focus between cards with the arrow keys; one tab stop for the board', async () => {
		await open();
		const tabStops = () =>
			screen
				.getAllByRole('link')
				.filter((a) => !a.closest('[data-row]'))
				.filter((a) => a.getAttribute('tabindex') === '0')
				.map((a) => a.getAttribute('aria-label')!.split(',')[0]);
		expect(tabStops()).toEqual(['BAD-6']);
		const bad2 = link('BAD-2');
		bad2.focus();
		await fireEvent.keyDown(bad2, { key: 'ArrowDown' });
		expect(document.activeElement).toBe(link('BAD-7'));
		await waitFor(() => expect(tabStops()).toEqual(['BAD-7']));
		await fireEvent.keyDown(link('BAD-7'), { key: 'ArrowRight' });
		expect(document.activeElement).toBe(link('BAD-3'));
		await fireEvent.keyDown(link('BAD-3'), { key: 'ArrowLeft' });
		expect(document.activeElement).toBe(link('BAD-7'));
		await fireEvent.keyDown(link('BAD-7'), { key: 'Home' });
		expect(document.activeElement).toBe(link('BAD-2'));
		await fireEvent.keyDown(link('BAD-2'), { key: 'End' });
		expect(document.activeElement).toBe(link('BAD-7'));
	});

	it('follows live updates: cards appear, move and disappear', async () => {
		await open();
		const done = currentProject.statuses.find((s) => s.category === 'done')!;
		const bad2 = tasks.byRef('BAD-2')!;
		tasks.set({
			...bad2,
			status_id: done.id,
			status_category: 'done',
			updated_at: new Date(Date.now() + 1000).toISOString()
		});
		await waitFor(() => expect(cardsIn('Done')).toEqual(['BAD-2', 'BAD-4']));
		tasks.remove(tasks.byRef('BAD-7')!.id);
		await waitFor(() => expect(cardsIn('Ready')).toEqual([]));
		tasks.set(task(999, { ref: 'BAD-99', project_id: bad2.project_id, status_id: bad2.status_id }));
		await waitFor(() => expect(cardsIn('Ready')).toEqual(['BAD-99']));
	});

	it('ticks a subtask off on the card and back, and changes its status from the menu', async () => {
		await open();
		const bad9 = tasks.byRef('BAD-9')!;
		const start = bad9.status_id;
		const wasDone = bad9.status_category === 'done';
		const sub = wasDone ? tasks.byRef('BAD-8')! : bad9;
		const tick = () => screen.getByRole('checkbox', { name: new RegExp(`^${sub.title}`) });
		await fireEvent.click(tick());
		expect(tick()).toBeChecked();
		await waitFor(() => expect(tasks.get(sub.id)?.status_category).toBe('done'));
		await fireEvent.click(tick());
		await waitFor(() => expect(tasks.get(sub.id)?.status_id).toBe(wasDone ? sub.status_id : start));
		// The task went along: done with its last subtask, and in progress again.
		await waitFor(() => expect(cardsIn('In Progress')).toContain('BAD-3'));
	});

	it('keeps the focus on the subtask when its task goes to another column', async () => {
		await open();
		const sub = [tasks.byRef('BAD-8')!, tasks.byRef('BAD-9')!].find(
			(x) => x.status_category !== 'done'
		)!;
		link(sub.ref).focus();
		await fireEvent.keyDown(link(sub.ref), { key: ' ' });
		await waitFor(() => expect(cardsIn('Done')).toContain('BAD-3'));
		await waitFor(() => expect(document.activeElement?.closest('[data-card-id]')).not.toBeNull());
		expect(link('BAD-3').parentElement).toContainElement(document.activeElement as HTMLElement);
	});

	it('leaves a task with subtasks in its column: menu, keys', async () => {
		await open();
		const bad3 = link('BAD-3');
		await fireEvent.keyDown(bad3, { key: 'm' });
		expect(await screen.findByText('The status follows from the subtasks')).toBeInTheDocument();
		expect(screen.queryByRole('menuitem', { name: /Ready/ })).toBeNull();
		await fireEvent.click(screen.getByRole('menuitem', { name: 'To the top of the column' }));
		await waitFor(() => expect(cardsIn('In Progress')).toEqual(['BAD-3', 'BAD-1']));
		link('BAD-3').focus();
		await fireEvent.keyDown(link('BAD-3'), { key: ' ' });
		await fireEvent.keyDown(link('BAD-3'), { key: 'ArrowRight' });
		expect(screen.getAllByText('The status follows from the subtasks').length).toBeGreaterThan(0);
		await fireEvent.keyDown(link('BAD-3'), { key: 'ArrowDown' });
		await fireEvent.keyDown(link('BAD-3'), { key: ' ' });
		await waitFor(() => expect(cardsIn('In Progress')).toEqual(['BAD-1', 'BAD-3']));
		expect(cardsIn('Done')).toEqual(['BAD-4']);
	});

	it('reaches the subtasks from the focused card: one stop, arrows, Space, S, Escape', async () => {
		await open();
		link('BAD-3').focus();
		const row = link('BAD-8');
		await waitFor(() => expect(row).toHaveAttribute('tabindex', '0'));
		expect(link('BAD-9')).toHaveAttribute('tabindex', '-1');
		row.focus();
		await fireEvent.keyDown(row, { key: 'ArrowDown' });
		expect(document.activeElement).toBe(link('BAD-9'));
		await fireEvent.keyDown(link('BAD-9'), { key: 's' });
		expect(await screen.findByRole('menu')).toBeInTheDocument();
		await fireEvent.keyDown(link('BAD-9'), { key: 'Escape' });
		expect(document.activeElement).toBe(link('BAD-3'));
	});

	it('shows subtasks as cards instead of their task by default, and remembers another choice', async () => {
		const first = await open('/p/BAD/board', null);
		expect(screen.getByRole('radio', { name: 'Own cards' })).toBeChecked();
		const bad8 = tasks.byRef('BAD-8')!;
		const column8 = currentProject.status(bad8.status_id)!.name;
		expect(cardsIn(column8)).toContain('BAD-8');
		expect(screen.queryByRole('link', { name: /^BAD-3,/ })).toBeNull();
		expect(cardsIn('Ready')).toEqual(expect.arrayContaining(['BAD-2', 'BAD-7']));
		expect(link('BAD-8')).toHaveAccessibleName(/Subtask of BAD-3/);
		expect(link('BAD-8')).toHaveTextContent(`${tasks.byRef('BAD-3')!.title}: ${bad8.title}`);
		const cards = document.querySelectorAll('[data-card]').length;
		expect(screen.getByText(`${cards} cards`)).toBeInTheDocument();
		await view('Off');
		expect(screen.queryByRole('link', { name: /^BAD-8,/ })).toBeNull();
		expect(link('BAD-3')).toHaveAccessibleName(/1 of 2 subtasks done/);
		first.unmount();
		await open('/p/BAD/board', null);
		expect(screen.queryByRole('link', { name: /^BAD-8,/ })).toBeNull();
		expect(cardsIn('In Progress')).toContain('BAD-3');
	});

	it('adds another subtask from the menu of a subtask card, and opens their task', async () => {
		await open('/p/BAD/board', null);
		const parent = tasks.byRef('BAD-3')!;
		const sub = tasks.byRef('BAD-8')!;
		await fireEvent.keyDown(link('BAD-8'), { key: 'm' });
		expect(await screen.findByText(`${parent.title} · 1 of 2 done`)).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('menuitem', { name: 'Add another subtask' }));
		const field = await screen.findByRole('textbox', {
			name: `New subtask of “${parent.title}”`
		});
		await fireEvent.input(field, { target: { value: 'One more step' } });
		await fireEvent.keyDown(field, { key: 'Enter' });
		const added = await waitFor(() => {
			const hit = tasks.inProject(sub.project_id).find((x) => x.title === 'One more step');
			expect(hit).toBeDefined();
			return hit!;
		});
		const [first] = currentProject.statuses;
		expect(added).toMatchObject({ parent_id: parent.id, status_id: first.id });
		await waitFor(() => expect(cardsIn(first.name)).toContain(added.ref));
		// The next opening writes tasks again.
		await fireEvent.keyDown(field, { key: 'Escape' });
		await fireEvent.keyDown(link('BAD-8'), { key: 'n' });
		expect(await screen.findByRole('textbox', { name: /^Add a task to/ })).toBeInTheDocument();
	});

	it('moves the card of a subtask by keyboard: only its status', async () => {
		await open('/p/BAD/board', 'own');
		const sent: [string, unknown][] = [];
		const real = mock.fetch;
		vi.stubGlobal('fetch', (input: RequestInfo | URL, init?: RequestInit) => {
			if (init?.method && init.method !== 'GET')
				sent.push([init.method, JSON.parse(String(init.body))]);
			return real(input, init);
		});
		const sub = [tasks.byRef('BAD-8')!, tasks.byRef('BAD-9')!].find(
			(x) => x.status_category !== 'done'
		)!;
		const card = link(sub.ref);
		card.focus();
		await fireEvent.keyDown(card, { key: ' ' });
		await fireEvent.keyDown(card, { key: 'ArrowUp' });
		await fireEvent.keyDown(card, { key: 'ArrowRight' });
		await fireEvent.keyDown(card, { key: ' ' });
		const list = currentProject.statuses;
		const next = list[list.findIndex((s) => s.id === sub.status_id) + 1];
		expect(cardsIn(next.name)).toContain(sub.ref);
		await waitFor(() => expect(sent).toEqual([['PATCH', { status_id: next.id }]]));
		await waitFor(() => expect(tasks.get(sub.id)?.status_id).toBe(next.id));
		expect(tasks.get(sub.id)?.position).toBe(sub.position);
	});

	it('is read-only for a viewer', async () => {
		mock.data.projects.find((p) => p.key === 'BAD')!.role = 'viewer';
		await open();
		expect(screen.queryByRole('button', { name: /Add a task/ })).toBeNull();
		expect(screen.queryByRole('button', { name: /^Move BAD-/ })).toBeNull();
		expect(rowsOf('BAD-3')).toEqual(['BAD-8', 'BAD-9']);
		expect(screen.queryByRole('checkbox')).toBeNull();
		const bad2 = link('BAD-2');
		bad2.focus();
		await fireEvent.keyDown(bad2, { key: ' ' });
		expect(screen.queryByText(/picked up/)).toBeNull();
	});

	it('welcomes on an empty board', async () => {
		mock.data.tasks.length = 0;
		setUrl('/p/BAD/board', { key: 'BAD' });
		await currentProject.load('BAD');
		render(Board);
		expect(await screen.findByText('A fresh board')).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('button', { name: 'Write down the first task' }));
		expect(screen.getByRole('textbox', { name: 'Add a task to “Idea”' })).toBeInTheDocument();
	});
});
