import { describe, expect, it } from 'vitest';
import type { Status, TaskSummary } from '$lib/api';
import {
	applyDrag,
	barOf,
	buildRows,
	dateOfDay,
	dayOf,
	dayOfTimestamp,
	daySegments,
	DEFAULT_VIEW,
	drawDates,
	durationOf,
	extentOf,
	filterCount,
	fitZoom,
	GROUPS_OF_ALL,
	isWeekend,
	linkPath,
	linksOf,
	monthSegments,
	parseView,
	patchFor,
	projectSpans,
	quarterSegments,
	rangeOf,
	rowIndex,
	violationOf,
	weekSegments,
	writeView,
	type Row,
	type ViewState
} from './model';

const statuses: Status[] = [
	{ id: 1, project_id: 1, name: 'Idea', category: 'backlog', position: 0, color: '#999' },
	{ id: 2, project_id: 1, name: 'Ready', category: 'ready', position: 1, color: '#36f' },
	{ id: 3, project_id: 1, name: 'In Progress', category: 'active', position: 2, color: '#f80' },
	{ id: 4, project_id: 1, name: 'Done', category: 'done', position: 3, color: '#2a6' }
];
const category = { 1: 'backlog', 2: 'ready', 3: 'active', 4: 'done' } as const;
const maja = { id: 1, name: 'Maja Honig', email: 'maja@example.org', avatar_url: null };
const jonas = { id: 2, name: 'Jonas Honig', email: 'jonas@example.org', avatar_url: null };

let nextId = 1;
function task(part: Partial<TaskSummary> & { status_id?: 1 | 2 | 3 | 4 } = {}): TaskSummary {
	const id = part.id ?? nextId++;
	const status_id = part.status_id ?? 2;
	return {
		id,
		ref: `BAD-${id}`,
		project_id: 1,
		number: id,
		parent_id: null,
		title: `Task ${id}`,
		status_category: category[status_id],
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
		created_at: '2026-12-01T08:00:00Z',
		updated_at: '2026-12-01T08:00:00Z',
		completed_at: null,
		...part,
		status_id
	};
}
/** Noon local time, so the local date is the given one in any time zone the tests run in. */
const at = (date: string) => new Date(`${date}T12:00:00`).toISOString();
const today = dayOf('2026-12-22');
const view = (part: Partial<ViewState> = {}): ViewState => ({ ...DEFAULT_VIEW, ...part });
const rowsOf = (all: TaskSummary[], part: Partial<ViewState> = {}, collapsed: string[] = []) =>
	buildRows(all, { statuses, view: view(part), meId: 1, collapsed: new Set(collapsed) });
const names = (rows: Row[]) =>
	rows.map((r) => (r.type === 'group' ? `[${r.key}]` : `${'  '.repeat(r.depth)}${r.task.id}`));

describe('days', () => {
	it('converts dates to day numbers and back', () => {
		expect(dateOfDay(dayOf('2027-01-10'))).toBe('2027-01-10');
		expect(dayOf('2027-03-01') - dayOf('2027-02-01')).toBe(28);
		expect(dayOf('2027-03-29') - dayOf('2027-03-27')).toBe(2); // across the DST change
		expect(dayOfTimestamp(at('2026-12-12'))).toBe(dayOf('2026-12-12'));
		expect(isWeekend(dayOf('2026-12-26'))).toBe(true);
		expect(isWeekend(dayOf('2026-12-28'))).toBe(false);
	});
});

describe('barOf', () => {
	it('draws a planned bar for a task that is not started', () => {
		const bar = barOf(task({ planned_start_date: '2027-01-04', due_date: '2027-01-15' }), today);
		expect(bar).toMatchObject({
			kind: 'planned',
			start: dayOf('2027-01-04'),
			end: dayOf('2027-01-15'),
			openEnded: false,
			canMove: true,
			canResizeStart: true,
			canResizeEnd: true
		});
	});

	it('starts a running bar at the actual start and keeps the planned start as a marker', () => {
		const bar = barOf(
			task({
				status_id: 3,
				planned_start_date: '2026-12-10',
				started_at: at('2026-12-12'),
				due_date: '2026-12-24'
			}),
			today
		);
		expect(bar).toMatchObject({
			kind: 'running',
			start: dayOf('2026-12-12'),
			end: dayOf('2026-12-24'),
			plannedMarker: dayOf('2026-12-10'),
			overdue: false,
			canMove: false,
			canResizeStart: false,
			canResizeEnd: true
		});
	});

	it('shows no marker when the task started on the planned day', () => {
		const bar = barOf(
			task({ status_id: 3, planned_start_date: '2026-12-12', started_at: at('2026-12-12') }),
			today
		);
		expect(bar.plannedMarker).toBeNull();
	});

	it('leaves a started task without a due date open-ended up to today', () => {
		const bar = barOf(task({ status_id: 3, started_at: at('2026-12-15') }), today);
		expect(bar).toMatchObject({ kind: 'running', end: today, openEnded: true, overdue: false });
	});

	it('marks an overdue running task and its overrun up to today', () => {
		const bar = barOf(
			task({ status_id: 3, started_at: at('2026-12-14'), due_date: '2026-12-18' }),
			today
		);
		expect(bar).toMatchObject({ overdue: true, end: dayOf('2026-12-18'), overrunEnd: today });
	});

	it('ends a done bar on the day of completion, late or not', () => {
		const bar = barOf(
			task({
				status_id: 4,
				started_at: at('2026-11-24'),
				completed_at: at('2026-12-02'),
				due_date: '2026-12-01'
			}),
			today
		);
		expect(bar).toMatchObject({
			kind: 'done',
			start: dayOf('2026-11-24'),
			end: dayOf('2026-12-02'),
			late: true,
			overdue: false,
			canMove: false,
			canResizeEnd: false
		});
	});

	it('shows a marker for a due date alone and an open bar for a planned start alone', () => {
		expect(barOf(task({ due_date: '2027-01-22' }), today)).toMatchObject({
			kind: 'due',
			start: dayOf('2027-01-22'),
			end: dayOf('2027-01-22'),
			canMove: true,
			canResizeEnd: false
		});
		expect(barOf(task({ planned_start_date: '2027-01-27' }), today)).toMatchObject({
			kind: 'planned',
			openEnded: true,
			end: dayOf('2027-01-27') + 6
		});
		expect(barOf(task(), today).kind).toBe('none');
	});

	it('highlights what is due after the target date', () => {
		const target = dayOf('2027-01-29');
		expect(barOf(task({ due_date: '2027-02-02' }), today, target).afterTarget).toBe(true);
		expect(barOf(task({ due_date: '2027-01-29' }), today, target).afterTarget).toBe(false);
		expect(barOf(task({ due_date: '2027-02-02' }), today).afterTarget).toBe(false);
	});
});

describe('range and axis', () => {
	const bars = [barOf(task({ planned_start_date: '2027-01-04', due_date: '2027-01-15' }), today)];

	it('covers all dates, today and the target with whole months', () => {
		const r = rangeOf(bars, today, dayOf('2027-06-12'), 'months');
		expect(dateOfDay(r.start)).toBe('2026-11-01');
		expect(dateOfDay(r.end)).toBe('2027-08-31');
	});

	it('is never shorter than a screen', () => {
		const r = rangeOf([], today, null, 'weeks');
		expect(r.end - r.start).toBeGreaterThanOrEqual(84);
	});

	it('cuts the axis into months, quarters, weeks and days', () => {
		const r = { start: dayOf('2026-12-01'), end: dayOf('2027-02-28') };
		expect(monthSegments(r).map((s) => s.days)).toEqual([31, 31, 28]);
		expect(quarterSegments(r).map((s) => [dateOfDay(s.unit), s.days])).toEqual([
			['2026-10-01', 31],
			['2027-01-01', 59]
		]);
		const weeks = weekSegments(r);
		expect(weeks[0]).toMatchObject({ start: r.start, days: 6 }); // 1 Dec 2026 is a Tuesday
		expect(dateOfDay(weeks[1].start)).toBe('2026-12-07');
		expect(weeks.reduce((n, s) => n + s.days, 0)).toBe(90);
		expect(daySegments(r)).toHaveLength(90);
	});

	it('picks the most detailed zoom that fits', () => {
		expect(fitZoom(20, 900)).toBe('weeks');
		expect(fitZoom(60, 900)).toBe('months');
		expect(fitZoom(400, 900)).toBe('quarter');
		expect(extentOf(bars, dayOf('2027-01-29'))).toEqual({
			start: dayOf('2027-01-04'),
			end: dayOf('2027-01-29')
		});
		expect(extentOf([barOf(task(), today)], null)).toBeNull();
	});
});

describe('dragging', () => {
	const planned = task({ planned_start_date: '2027-01-04', due_date: '2027-01-15' });

	it('moves a planned bar and keeps its duration', () => {
		const dates = applyDrag(planned, 'move', 3, today);
		expect(dates).toEqual({ planned_start_date: '2027-01-07', due_date: '2027-01-18' });
		expect(durationOf(dates)).toBe(12);
		// Both dates go into one PATCH.
		expect(patchFor(planned, dates)).toEqual(dates);
	});

	it('resizes the end, but not before the start', () => {
		expect(applyDrag(planned, 'end', -2, today)).toEqual({
			planned_start_date: '2027-01-04',
			due_date: '2027-01-13'
		});
		expect(applyDrag(planned, 'end', -30, today).due_date).toBe('2027-01-04');
		expect(patchFor(planned, applyDrag(planned, 'end', -2, today))).toEqual({
			due_date: '2027-01-13'
		});
	});

	it('resizes the planned start, but not past the due date', () => {
		expect(applyDrag(planned, 'start', 2, today).planned_start_date).toBe('2027-01-06');
		expect(applyDrag(planned, 'start', 40, today)).toEqual({
			planned_start_date: '2027-01-15',
			due_date: '2027-01-15'
		});
	});

	it('moves a due marker', () => {
		const due = task({ due_date: '2027-01-22' });
		expect(applyDrag(due, 'move', -1, today)).toEqual({
			planned_start_date: null,
			due_date: '2027-01-21'
		});
	});

	it('changes only the due date of a started task and never its planned start', () => {
		const running = task({
			status_id: 3,
			planned_start_date: '2026-12-10',
			started_at: at('2026-12-12'),
			due_date: '2026-12-24'
		});
		expect(applyDrag(running, 'move', 5, today)).toEqual({
			planned_start_date: '2026-12-10',
			due_date: '2026-12-24'
		});
		expect(applyDrag(running, 'start', 5, today).planned_start_date).toBe('2026-12-10');
		expect(applyDrag(running, 'end', 3, today).due_date).toBe('2026-12-27');
		expect(applyDrag(running, 'end', -30, today).due_date).toBe('2026-12-12');
	});

	it('gives an open-ended bar its due date by dragging the end', () => {
		const open = task({ planned_start_date: '2027-01-27' });
		expect(applyDrag(open, 'end', 2, today).due_date).toBe('2027-02-04');
		expect(applyDrag(open, 'move', 1, today)).toEqual({
			planned_start_date: '2027-01-28',
			due_date: null
		});
	});

	it('does not touch a done task', () => {
		const done = task({
			status_id: 4,
			started_at: at('2026-12-01'),
			completed_at: at('2026-12-05')
		});
		expect(patchFor(done, applyDrag(done, 'end', 3, today))).toBeNull();
		expect(patchFor(done, applyDrag(done, 'move', 3, today))).toBeNull();
	});

	it('draws a due date with a click and a planned bar with a stretch, in either direction', () => {
		const a = dayOf('2027-02-01');
		expect(drawDates(a, a)).toEqual({ planned_start_date: null, due_date: '2027-02-01' });
		expect(drawDates(a + 4, a)).toEqual({
			planned_start_date: '2027-02-01',
			due_date: '2027-02-05'
		});
	});

	it('sends nothing when nothing changed', () => {
		expect(patchFor(planned, applyDrag(planned, 'move', 0, today))).toBeNull();
	});
});

describe('dependencies', () => {
	const blocker = task({ planned_start_date: '2026-12-28', due_date: '2027-01-05' });

	it('finds dates that contradict a dependency', () => {
		expect(violationOf(blocker, task({ due_date: '2027-01-03' }))).toBe('due');
		expect(
			violationOf(blocker, task({ planned_start_date: '2027-01-04', due_date: '2027-01-15' }))
		).toBe('planned');
		expect(violationOf(blocker, task({ status_id: 3, started_at: at('2026-12-20') }))).toBe(
			'started'
		);
		expect(
			violationOf(blocker, task({ planned_start_date: '2027-01-05', due_date: '2027-01-15' }))
		).toBeNull();
		expect(violationOf(blocker, task())).toBeNull();
	});

	it('is content once the blocker is done', () => {
		const done = task({ status_id: 4, due_date: '2027-01-05', completed_at: at('2026-12-20') });
		expect(violationOf(done, task({ status_id: 3, started_at: at('2026-12-21') }))).toBeNull();
	});

	it('drops edges to tasks it does not know', () => {
		const a = task({ due_date: '2027-01-05' });
		const b = task({ due_date: '2027-01-03' });
		const known = new Map([a, b].map((t) => [t.id, t]));
		const links = linksOf(
			[
				{ from: a.id, to: b.id },
				{ from: 9999, to: b.id }
			],
			(id) => known.get(id)
		);
		expect(links).toEqual([{ from: a.id, to: b.id, violation: 'due' }]);
	});

	it('routes arrows forward and around', () => {
		expect(linkPath(10, 19, 80, 19, 38)).toBe('M10,19 H80');
		const forward = linkPath(10, 19, 80, 57, 38);
		expect(forward.startsWith('M10,19')).toBe(true);
		expect(forward.endsWith('H80')).toBe(true);
		// The target begins left of the source's end: the line passes between the rows.
		expect(linkPath(100, 19, 60, 57, 38)).toContain('38');
		expect(linkPath(100, 57, 60, 19, 38)).toContain('38');
	});
});

describe('view state in the URL', () => {
	it('reads and writes filters, leaving other parameters alone', () => {
		const params = new URLSearchParams(
			'task=BAD-3&zoom=months&group=status&sort=board&q=flie&assignee=none,2&label=4&prio=high,nope&blocked=1&done=0'
		);
		const v = parseView(params);
		expect(v).toEqual({
			zoom: 'months',
			group: 'status',
			sort: 'board',
			q: 'flie',
			assignees: ['none', 2],
			labels: [4],
			priorities: ['high'],
			blocked: true,
			mine: false,
			showDone: false
		});
		expect(filterCount(v)).toBe(5);
		const out = writeView(params, { ...v, q: '', blocked: false, mine: true });
		expect(out.get('task')).toBe('BAD-3');
		expect(out.has('q')).toBe(false);
		expect(out.has('blocked')).toBe(false);
		expect(out.get('mine')).toBe('1');
		expect(parseView(out)).toEqual({ ...v, q: '', blocked: false, mine: true });
	});

	it('keeps the URL clean for the defaults', () => {
		expect(parseView(new URLSearchParams('zoom=years'))).toEqual(DEFAULT_VIEW);
		expect(writeView(new URLSearchParams(), DEFAULT_VIEW).toString()).toBe('');
	});
});

describe('buildRows', () => {
	it('orders by date with subtasks under their parent and undated tasks in a last group', () => {
		const late = task({ id: 1, planned_start_date: '2027-01-10', due_date: '2027-01-12' });
		const early = task({ id: 2, status_id: 3, started_at: at('2026-12-01') });
		const sub = task({ id: 3, parent_id: 2, due_date: '2027-03-01' });
		const undated = task({ id: 4 });
		const viaSub = task({ id: 5 });
		const itsSub = task({ id: 6, parent_id: 5, due_date: '2026-12-24' });
		const all = [late, early, sub, undated, viaSub, itsSub];
		expect(names(rowsOf(all))).toEqual(['2', '  3', '5', '  6', '1', '[g:unscheduled]', '4']);
		// Board order: status first, then position.
		expect(names(rowsOf(all, { sort: 'board' }))).toEqual([
			'1',
			'5',
			'  6',
			'2',
			'  3',
			'[g:unscheduled]',
			'4'
		]);
	});

	it('collapses tasks and groups', () => {
		const parent = task({ id: 1, due_date: '2027-01-01' });
		const sub = task({ id: 2, parent_id: 1 });
		const undated = task({ id: 3 });
		const rows = rowsOf([parent, sub, undated], {}, ['t:1', 'g:unscheduled']);
		expect(names(rows)).toEqual(['1', '[g:unscheduled]']);
		expect(rows[0]).toMatchObject({ children: 1, collapsed: true });
		// A hidden subtask is drawn at its parent's row.
		expect(rowIndex(rows, [parent, sub, undated]).get(2)).toBe(0);
		expect(rowIndex(rows, [parent, sub, undated]).has(3)).toBe(false);
	});

	it('hides done tasks but keeps a done parent with open subtasks', () => {
		const done = task({ id: 1, status_id: 4, completed_at: at('2026-12-02') });
		const doneParent = task({ id: 2, status_id: 4, completed_at: at('2026-12-03') });
		const openSub = task({ id: 3, parent_id: 2, due_date: '2026-12-30' });
		const doneSub = task({ id: 4, parent_id: 2, status_id: 4, completed_at: at('2026-12-01') });
		const all = [done, doneParent, openSub, doneSub];
		expect(names(rowsOf(all))).toEqual(['1', '2', '  3', '  4']);
		expect(names(rowsOf(all, { showDone: false }))).toEqual(['2', '  3']);
	});

	it('filters, showing a parent for a matching subtask', () => {
		const a = task({ id: 1, title: 'Fliesen legen', due_date: '2027-01-15', assignees: [maja] });
		const b = task({ id: 2, title: 'Estrich', due_date: '2027-01-05', assignees: [jonas] });
		const sub = task({ id: 3, parent_id: 2, title: 'Fliesenkleber kaufen', priority: 'high' });
		const c = task({
			id: 4,
			title: 'Decke',
			due_date: '2027-01-20',
			blocked: true,
			label_ids: [7]
		});
		const all = [a, b, sub, c];
		expect(names(rowsOf(all, { q: 'flies' }))).toEqual(['2', '  3', '1']);
		expect(names(rowsOf(all, { q: 'bad-4' }))).toEqual(['4']);
		expect(names(rowsOf(all, { mine: true }))).toEqual(['1']);
		expect(names(rowsOf(all, { assignees: ['none'] }))).toEqual(['2', '  3', '4']);
		expect(names(rowsOf(all, { assignees: [2] }))).toEqual(['2']);
		expect(names(rowsOf(all, { priorities: ['high'] }))).toEqual(['2', '  3']);
		expect(names(rowsOf(all, { blocked: true }))).toEqual(['4']);
		expect(names(rowsOf(all, { labels: [7] }))).toEqual(['4']);
		expect(rowsOf(all, { labels: [8] })).toEqual([]);
		// A subtask has the labels of its task as well.
		const labelled = [{ ...b, label_ids: [8] }, { ...sub, inherited_label_ids: [8] }, c];
		expect(names(rowsOf(labelled, { labels: [8] }))).toEqual(['2', '  3']);
	});

	it('has a group for what several people do together', () => {
		const all = [
			task({ id: 1, due_date: '2027-01-15', assignees: [maja, jonas] }),
			task({ id: 2, due_date: '2027-01-16', assignees: [jonas, maja] }),
			task({ id: 3, due_date: '2027-01-17', assignees: [maja] })
		];
		expect(names(rowsOf(all, { group: 'assignee' }))).toEqual([
			'[g:assignee:1]',
			'3',
			'[g:assignee:1+2]',
			'1',
			'2'
		]);
		expect(names(rowsOf(all, { assignees: [2] }))).toEqual(['1', '2']);
		expect(names(rowsOf(all, { mine: true }))).toHaveLength(3);
	});

	it('groups by person and by status', () => {
		const a = task({ id: 1, due_date: '2027-01-15', assignees: [maja] });
		const b = task({ id: 2, status_id: 3, started_at: at('2026-12-10'), assignees: [jonas] });
		const c = task({ id: 3, due_date: '2027-01-20' });
		const d = task({ id: 4 });
		const all = [a, b, c, d];
		expect(names(rowsOf(all, { group: 'assignee' }))).toEqual([
			'[g:assignee:2]',
			'2',
			'[g:assignee:1]',
			'1',
			'[g:assignee:none]',
			'3',
			'[g:unscheduled]',
			'4'
		]);
		expect(names(rowsOf(all, { group: 'status' }))).toEqual([
			'[g:status:2]',
			'1',
			'3',
			'[g:status:3]',
			'2',
			'[g:unscheduled]',
			'4'
		]);
		expect(rowsOf(all, { group: 'status' })[0]).toMatchObject({ count: 2, collapsed: false });
	});

	it('keeps a row in place while its bar is dragged', () => {
		const a = task({ id: 1, planned_start_date: '2027-01-04', due_date: '2027-01-08' });
		const b = task({ id: 2, planned_start_date: '2027-01-10', due_date: '2027-01-12' });
		const dragged = { ...a, planned_start_date: '2027-02-01', due_date: '2027-02-05' };
		const saved = new Map([a, b].map((t) => [t.id, t]));
		const rows = buildRows([dragged, b], {
			statuses,
			view: view(),
			meId: 1,
			collapsed: new Set(),
			startOf: (t) => dayOf(saved.get(t.id)!.planned_start_date!)
		});
		expect(names(rows)).toEqual(['1', '2']);
		expect(names(rowsOf([dragged, b]))).toEqual(['2', '1']);
	});
});

describe('all projects at once', () => {
	const project = (id: number, name: string) => ({
		id,
		key: name.toUpperCase(),
		name,
		color: null,
		target_date: null
	});
	const projects = [project(1, 'Attic'), project(2, 'Boat'), project(3, 'Empty')];
	const all = [
		task({ id: 901, due_date: '2027-01-10' }),
		task({ id: 902, project_id: 2, due_date: '2027-01-05' }),
		task({ id: 903, project_id: 2, due_date: '2027-01-04' }),
		task({ id: 904, project_id: 2 })
	];
	const rowsOf = (group: ViewState['group'], collapsed: string[] = []) =>
		buildRows(all, {
			statuses,
			projects,
			view: { ...DEFAULT_VIEW, group },
			meId: 1,
			collapsed: new Set(collapsed)
		});

	it('are a group each, without empty ones, and what has no date comes last', () => {
		const keys = rowsOf('project').map((r) => r.key);
		expect(keys).toEqual([
			'g:project:1',
			't:901',
			'g:project:2',
			't:903',
			't:902',
			'g:unscheduled',
			't:904'
		]);
	});

	it('say which rows belong to a project, for the line of its target date', () => {
		const spans = (collapsed: string[] = []) =>
			projectSpans(rowsOf('project', collapsed)).map((s) => [s.project.id, s.from, s.to]);
		expect(spans()).toEqual([
			[1, 0, 2],
			[2, 2, 5]
		]);
		expect(spans(['g:project:2'])).toEqual([
			[1, 0, 2],
			[2, 2, 3]
		]);
		expect(projectSpans(rowsOf('status'))).toEqual([]);
	});

	it('start grouped by project, and keep another choice in the URL', () => {
		const parse = (q: string) => parseView(new URLSearchParams(q), GROUPS_OF_ALL).group;
		expect(parse('')).toBe('project');
		expect(parse('group=none')).toBe('none');
		expect(parseView(new URLSearchParams('group=project')).group).toBe('none');
		const write = (group: ViewState['group']) =>
			writeView('', { ...DEFAULT_VIEW, group }, GROUPS_OF_ALL).toString();
		expect(write('none')).toBe('group=none');
		expect(write('project')).toBe('');
	});
});
