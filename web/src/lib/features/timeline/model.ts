/**
 * The timeline's logic, free of the DOM: day arithmetic, what a task's bar looks like, which
 * rows are shown, what a drag changes and which dependencies the dates contradict.
 *
 * Days are whole numbers (days since 1970-01-01 of the local calendar date), so a bar is plain
 * integer arithmetic and never shifts with the time zone or daylight saving.
 */
import type {
	DependencyEdge,
	Id,
	Priority,
	Project,
	Status,
	TaskSummary,
	TaskUpdate,
	User
} from '$lib/api';
import { isAssigned } from '$lib/utils/assignees';
import { allLabelIds } from '$lib/utils/labels';

const MS_PER_DAY = 86_400_000;

// ── days ────────────────────────────────────────────────────────────────────

/** `YYYY-MM-DD` → day number. */
export function dayOf(date: string): number {
	const [y, m, d] = date.split('-').map(Number);
	return Math.round(Date.UTC(y, (m ?? 1) - 1, d ?? 1) / MS_PER_DAY);
}

/** A timestamp (RFC 3339) → the day number of its local calendar date. */
export function dayOfTimestamp(timestamp: string | Date): number {
	const d = timestamp instanceof Date ? timestamp : new Date(timestamp);
	return Math.round(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) / MS_PER_DAY);
}

/** Day number → `YYYY-MM-DD`. */
export function dateOfDay(day: number): string {
	return new Date(day * MS_PER_DAY).toISOString().slice(0, 10);
}

/** A `Date` at UTC midnight of that day: format it with `timeZone: 'UTC'`. */
export function utcDate(day: number): Date {
	return new Date(day * MS_PER_DAY);
}

/** 0 = Sunday … 6 = Saturday. */
export function weekday(day: number): number {
	return utcDate(day).getUTCDay();
}

export function isWeekend(day: number): boolean {
	const w = weekday(day);
	return w === 0 || w === 6;
}

function monthStart(day: number, offsetMonths = 0): number {
	const d = utcDate(day);
	return Math.round(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + offsetMonths, 1) / MS_PER_DAY);
}

// ── scale ───────────────────────────────────────────────────────────────────

export type Zoom = 'weeks' | 'months' | 'quarter';
export const ZOOMS: readonly Zoom[] = ['weeks', 'months', 'quarter'];

/** Pixels per day. */
export const DAY_WIDTH: Record<Zoom, number> = { weeks: 34, months: 12, quarter: 5 };

/** First and last day shown (both inclusive). */
export interface Range {
	start: number;
	end: number;
}

/** The most detailed zoom at which `days` fit into `width` pixels. */
export function fitZoom(days: number, width: number): Zoom {
	return ZOOMS.find((z) => days * DAY_WIDTH[z] <= width) ?? 'quarter';
}

/** The first and last day on which any bar shows something, or `null` without dates. */
export function extentOf(bars: Iterable<Bar>, target: number | null): Range | null {
	let start = Infinity;
	let end = -Infinity;
	for (const b of bars) {
		for (const d of [b.start, b.end, b.due, b.plannedMarker]) {
			if (d === null) continue;
			if (d < start) start = d;
			if (d > end) end = d;
		}
	}
	if (start === Infinity) return null;
	if (target !== null) end = Math.max(end, target);
	return { start, end };
}

/** How many days an open-ended planned bar (a planned start without a due date) is drawn long. */
export const OPEN_PLANNED_DAYS = 7;

// ── bars ────────────────────────────────────────────────────────────────────

/**
 * - `planned`: not started, has a planned start (dashed, lighter)
 * - `running`: started and not done (solid, from the actual start)
 * - `done`: solid, from the actual start to the day it was completed
 * - `due`: not started and only a due date (a marker on that day)
 * - `none`: no date at all (unscheduled)
 */
export type BarKind = 'planned' | 'running' | 'done' | 'due' | 'none';

export interface Bar {
	kind: BarKind;
	/** First and last day of the bar, both inclusive; `null` for `none`. */
	start: number | null;
	end: number | null;
	/** No due date: the bar has no real end and fades out. */
	openEnded: boolean;
	due: number | null;
	/** The planned start of a started task when it differs from the actual one (the faint marker). */
	plannedMarker: number | null;
	/** Not done and the due date has passed. */
	overdue: boolean;
	/** Overdue: the bar's overrun is drawn from the day after `end` up to this day (today). */
	overrunEnd: number | null;
	/** Done, but after the due date. */
	late: boolean;
	/** Ends after the project's target date. */
	afterTarget: boolean;
	/** What dragging may change. */
	canMove: boolean;
	canResizeStart: boolean;
	canResizeEnd: boolean;
}

const NO_BAR: Bar = {
	kind: 'none',
	start: null,
	end: null,
	openEnded: false,
	due: null,
	plannedMarker: null,
	overdue: false,
	overrunEnd: null,
	late: false,
	afterTarget: false,
	canMove: false,
	canResizeStart: false,
	canResizeEnd: false
};

type Dated = Pick<
	TaskSummary,
	'planned_start_date' | 'due_date' | 'started_at' | 'completed_at' | 'status_category'
> &
	Partial<Pick<TaskSummary, 'not_needed'>>;

/** The bar of a task as the contract describes it (docs/api.md, Timeline). */
export function barOf(task: Dated, today: number, target: number | null = null): Bar {
	const due = task.due_date ? dayOf(task.due_date) : null;
	const planned = task.planned_start_date ? dayOf(task.planned_start_date) : null;
	const started = task.started_at ? dayOfTimestamp(task.started_at) : null;

	if (task.status_category === 'done') {
		const completed = task.completed_at ? dayOfTimestamp(task.completed_at) : (due ?? today);
		const start = Math.min(started ?? completed, completed);
		return {
			...NO_BAR,
			kind: 'done',
			start,
			end: completed,
			due,
			plannedMarker: planned !== null && planned !== start ? planned : null,
			late: due !== null && completed > due,
			afterTarget: target !== null && completed > target
		};
	}

	// Nothing is late that nobody will do.
	const overdue = !task.not_needed && due !== null && due < today;
	const afterTarget = !task.not_needed && target !== null && due !== null && due > target;

	if (started !== null) {
		const end = due !== null ? Math.max(due, started) : Math.max(today, started);
		return {
			...NO_BAR,
			kind: 'running',
			start: started,
			end,
			openEnded: due === null,
			due,
			plannedMarker: planned !== null && planned !== started ? planned : null,
			overdue,
			overrunEnd: overdue && today > end ? today : null,
			afterTarget,
			canResizeEnd: true
		};
	}
	if (planned !== null) {
		const end = due !== null ? Math.max(due, planned) : planned + OPEN_PLANNED_DAYS - 1;
		return {
			...NO_BAR,
			kind: 'planned',
			start: planned,
			end,
			openEnded: due === null,
			due,
			overdue,
			overrunEnd: overdue && today > end ? today : null,
			afterTarget,
			canMove: true,
			canResizeStart: true,
			canResizeEnd: true
		};
	}
	if (due !== null) {
		return {
			...NO_BAR,
			kind: 'due',
			start: due,
			end: due,
			due,
			overdue,
			afterTarget,
			canMove: true
		};
	}
	return NO_BAR;
}

/** The range to show: everything that has a date, today and the target date, with air around. */
export function rangeOf(
	bars: Iterable<Bar>,
	today: number,
	target: number | null,
	zoom: Zoom
): Range {
	let min = today;
	let max = today;
	const see = (d: number | null) => {
		if (d === null) return;
		if (d < min) min = d;
		if (d > max) max = d;
	};
	see(target);
	for (const b of bars) {
		see(b.start);
		see(b.end);
		see(b.due);
		see(b.plannedMarker);
		see(b.overrunEnd);
	}
	// Air on both sides, and enough days to fill a wide screen at this zoom.
	const pad = zoom === 'weeks' ? [14, 28] : zoom === 'months' ? [31, 62] : [62, 124];
	const minSpan = zoom === 'weeks' ? 84 : zoom === 'months' ? 240 : 540;
	const start = min - pad[0];
	let end = max + pad[1];
	if (end - start + 1 < minSpan) end = start + minSpan - 1;
	return { start: monthStart(start), end: monthStart(end, 1) - 1 };
}

// ── axis ────────────────────────────────────────────────────────────────────

/** A piece of the axis: it starts on `start`, covers `days` and belongs to the unit that began on `unit`. */
export interface Segment {
	start: number;
	days: number;
	unit: number;
}

function segments(range: Range, next: (day: number) => number, first: number): Segment[] {
	const out: Segment[] = [];
	let unit = first;
	while (unit <= range.end) {
		const following = next(unit);
		const start = Math.max(unit, range.start);
		const end = Math.min(following - 1, range.end);
		if (end >= start) out.push({ start, days: end - start + 1, unit });
		unit = following;
	}
	return out;
}

export function monthSegments(range: Range): Segment[] {
	return segments(range, (d) => monthStart(d, 1), monthStart(range.start));
}

export function quarterSegments(range: Range): Segment[] {
	const d = utcDate(range.start);
	const first = Math.round(
		Date.UTC(d.getUTCFullYear(), Math.floor(d.getUTCMonth() / 3) * 3, 1) / MS_PER_DAY
	);
	return segments(range, (day) => monthStart(day, 3), first);
}

/** Weeks from Monday to Sunday. */
export function weekSegments(range: Range): Segment[] {
	const monday = range.start - ((weekday(range.start) + 6) % 7);
	return segments(range, (d) => d + 7, monday);
}

export function daySegments(range: Range): Segment[] {
	return segments(range, (d) => d + 1, range.start);
}

/** 1 … 4 */
export function quarterOf(day: number): number {
	return Math.floor(utcDate(day).getUTCMonth() / 3) + 1;
}

// ── editing ─────────────────────────────────────────────────────────────────

export interface Dates {
	planned_start_date: string | null;
	due_date: string | null;
}

/** `move` the whole bar (or the due marker), drag its `start` or its `end`. */
export type DragMode = 'move' | 'start' | 'end';

/**
 * The dates after dragging by `delta` days. Never produces a planned start after the due date
 * (the server rejects that), and never touches what the task's state does not allow.
 */
export function applyDrag(task: Dated, mode: DragMode, delta: number, today: number): Dates {
	const before: Dates = { planned_start_date: task.planned_start_date, due_date: task.due_date };
	const bar = barOf(task, today);
	if (delta === 0 || bar.start === null || bar.end === null) return before;
	const planned = task.planned_start_date ? dayOf(task.planned_start_date) : null;
	const due = task.due_date ? dayOf(task.due_date) : null;

	if (mode === 'move') {
		if (!bar.canMove) return before;
		return {
			planned_start_date: planned === null ? null : dateOfDay(planned + delta),
			due_date: due === null ? null : dateOfDay(due + delta)
		};
	}
	if (mode === 'start') {
		if (!bar.canResizeStart || planned === null) return before;
		const next = due === null ? planned + delta : Math.min(planned + delta, due);
		return { ...before, planned_start_date: dateOfDay(next) };
	}
	if (!bar.canResizeEnd) return before;
	// An open-ended bar gets its first due date by dragging its end.
	const next = Math.max(bar.end + delta, bar.start);
	return { ...before, due_date: dateOfDay(next) };
}

/** Drawing on the row of a task without dates: one day is a due date, a stretch a planned bar. */
export function drawDates(from: number, to: number): Dates {
	if (from === to) return { planned_start_date: null, due_date: dateOfDay(from) };
	return {
		planned_start_date: dateOfDay(Math.min(from, to)),
		due_date: dateOfDay(Math.max(from, to))
	};
}

/**
 * The `PATCH` for new dates: only what changed, and both dates in one request when both
 * changed, so the server never sees a planned start after the due date in between.
 */
export function patchFor(
	task: Pick<TaskSummary, 'planned_start_date' | 'due_date'>,
	dates: Dates
): TaskUpdate | null {
	const patch: TaskUpdate = {};
	if (dates.planned_start_date !== task.planned_start_date)
		patch.planned_start_date = dates.planned_start_date;
	if (dates.due_date !== task.due_date) patch.due_date = dates.due_date;
	return Object.keys(patch).length > 0 ? patch : null;
}

/** Days from the first to the last day of the dates, counting both; `null` without both. */
export function durationOf(dates: Dates): number | null {
	if (!dates.planned_start_date || !dates.due_date) return null;
	return dayOf(dates.due_date) - dayOf(dates.planned_start_date) + 1;
}

// ── dependencies ────────────────────────────────────────────────────────────

/**
 * How the dates contradict "blocker first":
 * - `started`: the waiting task was started although the blocker is still open
 * - `due`: the waiting task is due before its blocker is due
 * - `planned`: the waiting task is planned to start before its blocker is due
 */
export type Violation = 'started' | 'due' | 'planned';

export function violationOf(blocker: Dated, blocked: Dated): Violation | null {
	if (blocker.status_category === 'done' || blocker.not_needed || blocked.not_needed) return null;
	if (blocked.started_at) return 'started';
	if (blocker.due_date && blocked.due_date && blocked.due_date < blocker.due_date) return 'due';
	if (
		blocker.due_date &&
		blocked.planned_start_date &&
		blocked.planned_start_date < blocker.due_date
	)
		return 'planned';
	return null;
}

/**
 * An arrow from the end of the blocker's bar (x1, y1) to the start of the waiting bar (x2, y2)
 * as an SVG path with right angles and rounded corners. When the target starts left of the
 * source's end, the line goes around between the rows.
 */
export function linkPath(
	x1: number,
	y1: number,
	x2: number,
	y2: number,
	rowHeight: number
): string {
	const out = 10;
	const r = 5;
	const dir = y2 >= y1 ? 1 : -1;
	if (y1 === y2) return `M${x1},${y1} H${x2}`;
	if (x2 - out >= x1 + out) {
		// forward: right, down, right
		const mx = x1 + out;
		return (
			`M${x1},${y1} H${mx - r} Q${mx},${y1} ${mx},${y1 + dir * r} ` +
			`V${y2 - dir * r} Q${mx},${y2} ${mx + r},${y2} H${x2}`
		);
	}
	// backward: right, down to the gap between the rows, left, down, right
	const ax = x1 + out;
	const bx = x2 - out;
	const my = y1 + (dir * rowHeight) / 2;
	return (
		`M${x1},${y1} H${ax - r} Q${ax},${y1} ${ax},${y1 + dir * r} ` +
		`V${my - dir * r} Q${ax},${my} ${ax - r},${my} ` +
		`H${bx + r} Q${bx},${my} ${bx},${my + dir * r} ` +
		`V${y2 - dir * r} Q${bx},${y2} ${bx + r},${y2} H${x2}`
	);
}

// ── view state (kept in the URL) ────────────────────────────────────────────

export type GroupBy = 'none' | 'project' | 'assignee' | 'status';
/** `project` only where all projects are shown at once: there it is how the view starts. */
export const GROUPS: readonly GroupBy[] = ['none', 'assignee', 'status'];
export const GROUPS_OF_ALL: readonly GroupBy[] = ['project', 'none', 'assignee', 'status'];
/** Rows by when they happen (the usual waterfall), or as the board orders them. */
export type SortBy = 'date' | 'board';
export const SORTS: readonly SortBy[] = ['date', 'board'];
export const PRIORITIES: readonly Priority[] = ['urgent', 'high', 'medium', 'low'];

export interface ViewState {
	/** `auto`: the view picks the zoom at which the whole schedule fits (see `fitZoom`). */
	zoom: Zoom | 'auto';
	group: GroupBy;
	sort: SortBy;
	/** Text in the title or the ref. */
	q: string;
	/** User ids, or `'none'` for tasks nobody is assigned to. */
	assignees: (Id | 'none')[];
	labels: Id[];
	priorities: Priority[];
	blocked: boolean;
	mine: boolean;
	showDone: boolean;
}

export const DEFAULT_VIEW: ViewState = {
	zoom: 'auto',
	group: 'none',
	sort: 'date',
	q: '',
	assignees: [],
	labels: [],
	priorities: [],
	blocked: false,
	mine: false,
	showDone: true
};

const VIEW_KEYS = [
	'zoom',
	'group',
	'sort',
	'q',
	'assignee',
	'label',
	'prio',
	'blocked',
	'mine',
	'done'
];

function ids(value: string | null): number[] {
	return (value ?? '')
		.split(',')
		.map((s) => Number(s))
		.filter((n) => Number.isInteger(n) && n > 0);
}

export function parseView(
	params: Pick<URLSearchParams, 'get'>,
	groups: readonly GroupBy[] = GROUPS
): ViewState {
	const zoom = params.get('zoom') as Zoom;
	const group = params.get('group') as GroupBy;
	const sort = params.get('sort') as SortBy;
	const assignee = params.get('assignee') ?? '';
	return {
		zoom: ZOOMS.includes(zoom) ? zoom : DEFAULT_VIEW.zoom,
		group: groups.includes(group) ? group : groups[0],
		sort: SORTS.includes(sort) ? sort : DEFAULT_VIEW.sort,
		q: params.get('q') ?? '',
		assignees: [
			...(assignee.split(',').includes('none') ? (['none'] as const) : []),
			...ids(assignee)
		],
		labels: ids(params.get('label')),
		priorities: (params.get('prio') ?? '')
			.split(',')
			.filter((p): p is Priority => PRIORITIES.includes(p as Priority)),
		blocked: params.get('blocked') === '1',
		mine: params.get('mine') === '1',
		showDone: params.get('done') !== '0'
	};
}

/** Write the view into the query, leaving other parameters (`?task=`) alone. Defaults are left out. */
export function writeView(
	params: { toString(): string },
	view: ViewState,
	groups: readonly GroupBy[] = GROUPS
): URLSearchParams {
	const out = new URLSearchParams(params.toString());
	for (const k of VIEW_KEYS) out.delete(k);
	if (view.zoom !== DEFAULT_VIEW.zoom) out.set('zoom', view.zoom);
	if (view.group !== groups[0]) out.set('group', view.group);
	if (view.sort !== DEFAULT_VIEW.sort) out.set('sort', view.sort);
	if (view.q.trim()) out.set('q', view.q.trim());
	if (view.assignees.length) out.set('assignee', view.assignees.join(','));
	if (view.labels.length) out.set('label', view.labels.join(','));
	if (view.priorities.length) out.set('prio', view.priorities.join(','));
	if (view.blocked) out.set('blocked', '1');
	if (view.mine) out.set('mine', '1');
	if (!view.showDone) out.set('done', '0');
	return out;
}

/** How many filters narrow the list (the text and "hide done" not counted). */
export function filterCount(view: ViewState): number {
	return (
		view.assignees.length +
		view.labels.length +
		view.priorities.length +
		(view.blocked ? 1 : 0) +
		(view.mine ? 1 : 0)
	);
}

export function isFiltered(view: ViewState): boolean {
	return filterCount(view) > 0 || view.q.trim() !== '';
}

export function matches(task: TaskSummary, view: ViewState, meId: Id | null): boolean {
	const q = view.q.trim().toLowerCase();
	if (q && !task.title.toLowerCase().includes(q) && !task.ref.toLowerCase().includes(q))
		return false;
	if (view.mine && !isAssigned(task, meId)) return false;
	if (view.blocked && !task.blocked) return false;
	if (
		view.assignees.length &&
		!(task.assignees.length
			? task.assignees.some((u) => view.assignees.includes(u.id))
			: view.assignees.includes('none'))
	)
		return false;
	if (view.labels.length && !view.labels.some((l) => allLabelIds(task).includes(l))) return false;
	if (view.priorities.length && !view.priorities.includes(task.priority)) return false;
	return true;
}

// ── rows ────────────────────────────────────────────────────────────────────

/** What the timeline needs to know about a project that is a group. */
export type GroupProject = Pick<Project, 'id' | 'key' | 'name' | 'color' | 'target_date'>;

export interface GroupRow {
	type: 'group';
	/** Also the key for collapsing: `g:<…>`. */
	key: string;
	kind: 'project' | 'assignee' | 'status' | 'unscheduled';
	project?: GroupProject;
	/** Whose tasks these are: one person's, or several people's together; empty for nobody's. */
	users?: User[];
	status?: Status;
	/** Top-level tasks in the group. */
	count: number;
	collapsed: boolean;
}

export interface TaskRow {
	type: 'task';
	key: string;
	task: TaskSummary;
	/** 0 = task, 1 = subtask. */
	depth: 0 | 1;
	/** Subtasks that would show when expanded. */
	children: number;
	collapsed: boolean;
	/** In the "unscheduled" group. */
	unscheduled: boolean;
}

export type Row = GroupRow | TaskRow;

export interface RowOptions {
	/** A column of all projects at once stands for several statuses (`ids`, see board/merged.ts). */
	statuses: readonly (Status & { ids?: ReadonlySet<Id> })[];
	/** For `group: 'project'`, in their order. */
	projects?: readonly GroupProject[];
	view: ViewState;
	meId: Id | null;
	/** Keys of collapsed rows: `g:<group>` and `t:<task id>`. */
	collapsed: ReadonlySet<string>;
	/**
	 * For `sort: 'date'`: the day a task begins (see `firstDay`), `null` without a date. The view
	 * passes the saved dates here, so a row does not change its place while its bar is dragged.
	 */
	startOf?: (task: TaskSummary) => number | null;
}

/** The first day a task shows something on the axis: its start, else its due date. */
export function firstDay(task: Dated): number | null {
	if (task.started_at) return dayOfTimestamp(task.started_at);
	if (task.planned_start_date) return dayOf(task.planned_start_date);
	if (task.due_date) return dayOf(task.due_date);
	if (task.completed_at) return dayOfTimestamp(task.completed_at);
	return null;
}

const hasDate = (t: TaskSummary) =>
	t.planned_start_date !== null ||
	t.due_date !== null ||
	t.started_at !== null ||
	t.completed_at !== null ||
	t.status_category === 'done';

/**
 * The rows from top to bottom: tasks in board order (status, then position) with their
 * subtasks below them, optionally grouped, and the tasks without any date in a last group.
 * Done tasks can be hidden; a done task with open subtasks stays (as the API does it).
 * With a filter, a task shows when it or one of its subtasks matches.
 */
export function buildRows(all: readonly TaskSummary[], opts: RowOptions): Row[] {
	const { view, statuses, meId, collapsed } = opts;
	const statusPos = new Map(
		statuses.flatMap((s, i) => [...(s.ids ?? [s.id])].map((id) => [id, i] as const))
	);
	const pos = (t: TaskSummary) => statusPos.get(t.status_id) ?? statuses.length;
	const byPosition = (a: TaskSummary, b: TaskSummary) => a.position - b.position || a.id - b.id;

	const children = new Map<Id, TaskSummary[]>();
	const tops: TaskSummary[] = [];
	for (const t of all) {
		if (t.parent_id === null) tops.push(t);
		else {
			const list = children.get(t.parent_id);
			if (list) list.push(t);
			else children.set(t.parent_id, [t]);
		}
	}
	tops.sort((a, b) => pos(a) - pos(b) || byPosition(a, b));
	if (view.sort === 'date') {
		const startOf = opts.startOf ?? firstDay;
		const key = new Map<Id, number>();
		for (const t of tops) {
			// A task without dates of its own stands where its first subtask begins.
			let day = startOf(t);
			if (day === null)
				for (const s of children.get(t.id) ?? []) {
					const d = startOf(s);
					if (d !== null && (day === null || d < day)) day = d;
				}
			key.set(t.id, day ?? Infinity);
		}
		// The sort is stable: equal days keep the board order.
		tops.sort((a, b) => key.get(a.id)! - key.get(b.id)!);
	}

	const filtered = isFiltered(view);
	const visible = (t: TaskSummary) => view.showDone || t.status_category !== 'done';

	interface Entry {
		task: TaskSummary;
		subs: TaskSummary[];
		unscheduled: boolean;
	}
	const entries: Entry[] = [];
	for (const task of tops) {
		const allSubs = (children.get(task.id) ?? []).sort(byPosition);
		let subs = allSubs.filter(visible);
		// A done parent stays while it has open subtasks.
		if (!visible(task) && subs.length === 0) continue;
		if (filtered) {
			subs = subs.filter((s) => matches(s, view, meId));
			if (subs.length === 0 && !matches(task, view, meId)) continue;
		}
		entries.push({ task, subs, unscheduled: !hasDate(task) && !subs.some(hasDate) });
	}

	const rows: Row[] = [];
	const push = (list: Entry[]) => {
		for (const e of list) {
			const key = `t:${e.task.id}`;
			const isCollapsed = collapsed.has(key);
			rows.push({
				type: 'task',
				key,
				task: e.task,
				depth: 0,
				children: e.subs.length,
				collapsed: isCollapsed,
				unscheduled: e.unscheduled
			});
			if (isCollapsed) continue;
			for (const s of e.subs)
				rows.push({
					type: 'task',
					key: `t:${s.id}`,
					task: s,
					depth: 1,
					children: 0,
					collapsed: false,
					unscheduled: e.unscheduled
				});
		}
	};
	const group = (g: Omit<GroupRow, 'type' | 'collapsed' | 'count'>, list: Entry[]) => {
		if (list.length === 0) return;
		const isCollapsed = collapsed.has(g.key);
		rows.push({ type: 'group', ...g, count: list.length, collapsed: isCollapsed });
		if (!isCollapsed) push(list);
	};

	const scheduled = entries.filter((e) => !e.unscheduled);
	if (view.group === 'project') {
		for (const project of opts.projects ?? [])
			group(
				{ key: `g:project:${project.id}`, kind: 'project', project },
				scheduled.filter((e) => e.task.project_id === project.id)
			);
	} else if (view.group === 'status') {
		statuses.forEach((s, i) =>
			group(
				{ key: `g:status:${s.id}`, kind: 'status', status: s },
				scheduled.filter((e) => statusPos.get(e.task.status_id) === i)
			)
		);
	} else if (view.group === 'assignee') {
		// A task is one row, so what several people do together is a group of its own, after the
		// groups of one person each.
		const key = (e: Entry) =>
			e.task.assignees
				.map((u) => u.id)
				.sort((x, y) => x - y)
				.join('+');
		const teams = new Map<string, User[]>();
		for (const e of scheduled)
			teams.set(
				key(e),
				[...e.task.assignees].sort((x, y) => x.name.localeCompare(y.name))
			);
		const label = (users: User[]) => users.map((u) => u.name).join(', ');
		const sorted = [...teams]
			.filter(([, users]) => users.length)
			.sort(([, x], [, y]) => x.length - y.length || label(x).localeCompare(label(y)));
		for (const [k, users] of [...sorted, ['', []] as [string, User[]]])
			group(
				{ key: `g:assignee:${k || 'none'}`, kind: 'assignee', users },
				scheduled.filter((e) => key(e) === k)
			);
	} else {
		push(scheduled);
	}
	group(
		{ key: 'g:unscheduled', kind: 'unscheduled' },
		entries.filter((e) => e.unscheduled)
	);
	return rows;
}

/** The rows that belong to a project's group, its heading included; `to` is the first one after them. */
export interface Span {
	project: GroupProject;
	from: number;
	to: number;
}
export function projectSpans(rows: readonly Row[]): Span[] {
	const out: Span[] = [];
	rows.forEach((r, i) => {
		if (r.type !== 'group') return;
		if (out.length && out.at(-1)!.to === rows.length) out.at(-1)!.to = i;
		if (r.kind === 'project' && r.project)
			out.push({ project: r.project, from: i, to: rows.length });
	});
	return out;
}

/**
 * Where each task is drawn: the index of its row, or of its parent's row while that is
 * collapsed (so arrows of hidden subtasks end at the parent).
 */
export function rowIndex(rows: readonly Row[], all: readonly TaskSummary[]): Map<Id, number> {
	const index = new Map<Id, number>();
	rows.forEach((r, i) => {
		if (r.type === 'task') index.set(r.task.id, i);
	});
	for (const t of all) {
		if (index.has(t.id) || t.parent_id === null) continue;
		const parent = index.get(t.parent_id);
		const row = parent === undefined ? undefined : rows[parent];
		if (parent !== undefined && row?.type === 'task' && row.collapsed) index.set(t.id, parent);
	}
	return index;
}

export interface Link extends DependencyEdge {
	violation: Violation | null;
}

/** The dependencies with what the dates say about them. Edges to tasks that are not loaded are dropped. */
export function linksOf(
	edges: readonly DependencyEdge[],
	byId: (id: Id) => Dated | undefined
): Link[] {
	const out: Link[] = [];
	for (const e of edges) {
		const blocker = byId(e.from);
		const blocked = byId(e.to);
		if (!blocker || !blocked) continue;
		out.push({ ...e, violation: violationOf(blocker, blocked) });
	}
	return out;
}
