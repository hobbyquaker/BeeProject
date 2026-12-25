/**
 * The board's filters. They live in the URL (`?q=fliesen&assignee=2,none&label=7&prio=high&blocked=1&mine=1`),
 * so a filtered board can be bookmarked and survives a reload.
 */
import type { Id, Label, Priority, TaskSummary } from '$lib/api';
import { waitingFor, type KnownTasks } from './model';

export const PRIORITIES: readonly Priority[] = ['urgent', 'high', 'medium', 'low'];

export interface BoardFilters {
	/** Text in the title or the ref, also of a subtask. */
	q: string;
	/** User ids, or `'none'` for tasks nobody has. */
	assignees: (Id | 'none')[];
	labels: Id[];
	priorities: Priority[];
	blocked: boolean;
	/** The tasks of whoever looks at the board. */
	mine: boolean;
}

export const NO_FILTERS: BoardFilters = {
	q: '',
	assignees: [],
	labels: [],
	priorities: [],
	blocked: false,
	mine: false
};

const FILTER_KEYS = ['q', 'assignee', 'label', 'prio', 'blocked', 'mine'] as const;

function ids(value: string | null): Id[] {
	if (!value) return [];
	const out: Id[] = [];
	for (const part of value.split(',')) {
		const n = Number(part);
		if (part !== '' && Number.isInteger(n) && n > 0 && !out.includes(n)) out.push(n);
	}
	return out;
}

export function parseFilters(params: Pick<URLSearchParams, 'get'>): BoardFilters {
	const assignees: (Id | 'none')[] = ids(params.get('assignee'));
	if ((params.get('assignee') ?? '').split(',').includes('none')) assignees.push('none');
	const prio = (params.get('prio') ?? '').split(',');
	return {
		q: params.get('q') ?? '',
		assignees,
		labels: ids(params.get('label')),
		priorities: PRIORITIES.filter((p) => prio.includes(p)),
		blocked: params.get('blocked') === '1',
		mine: params.get('mine') === '1'
	};
}

/** Write the filters into `params`, leaving every other parameter (like `task`) alone. */
export function writeFilters(params: URLSearchParams, f: BoardFilters): URLSearchParams {
	for (const k of FILTER_KEYS) params.delete(k);
	const q = f.q.trim();
	if (q) params.set('q', q);
	if (f.assignees.length) params.set('assignee', f.assignees.join(','));
	if (f.labels.length) params.set('label', f.labels.join(','));
	if (f.priorities.length)
		params.set('prio', PRIORITIES.filter((p) => f.priorities.includes(p)).join(','));
	if (f.blocked) params.set('blocked', '1');
	if (f.mine) params.set('mine', '1');
	return params;
}

/** How many kinds of filter are set (the number on the "clear" button). */
export function activeCount(f: BoardFilters): number {
	return (
		(f.q.trim() ? 1 : 0) +
		(f.assignees.length ? 1 : 0) +
		(f.labels.length ? 1 : 0) +
		(f.priorities.length ? 1 : 0) +
		(f.blocked ? 1 : 0) +
		(f.mine ? 1 : 0)
	);
}

export function toggle<T>(list: readonly T[], value: T): T[] {
	return list.includes(value) ? list.filter((v) => v !== value) : [...list, value];
}

/** Labels of the same name are one filter: all projects at once have several of them. */
export function groupLabels(labels: readonly Label[]): { label: Label; ids: Id[] }[] {
	const out = new Map<string, { label: Label; ids: Id[] }>();
	for (const label of labels) {
		const name = label.name.trim().toLowerCase();
		const group = out.get(name);
		if (group) group.ids.push(label.id);
		else out.set(name, { label, ids: [label.id] });
	}
	return [...out.values()].sort((a, b) => a.label.name.localeCompare(b.label.name));
}

export function hasText(t: Pick<TaskSummary, 'title' | 'ref'>, needle: string): boolean {
	return t.title.toLowerCase().includes(needle) || t.ref.toLowerCase().includes(needle);
}

/** Who has it: its own people, or those of its task as long as nobody has taken the subtask itself. */
export function assigneesOf(task: TaskSummary, parent?: TaskSummary): TaskSummary['assignees'] {
	return task.assignees.length ? task.assignees : (parent?.assignees ?? []);
}

/**
 * Does a card pass? Different kinds of filter narrow each other down; several values of one
 * kind widen it ("Maja or Willi", "urgent or high"). "Mine" counts as one more person.
 */
export function matchesFilters(
	task: TaskSummary,
	f: BoardFilters,
	ctx: {
		meId: Id | null;
		/** Listed on the card: a text in one of them counts too. */
		subtasks?: readonly TaskSummary[];
		/**
		 * The task of a subtask, which has no card of its own then. What it says holds for the subtask
		 * too: its name (it is on the card), its labels, that it waits, and who has it as long as
		 * nobody has taken the subtask itself (as in the todo view).
		 */
		parent?: TaskSummary;
		known: KnownTasks;
	}
): boolean {
	const q = f.q.trim().toLowerCase();
	if (
		q &&
		!hasText(task, q) &&
		!(ctx.parent && hasText(ctx.parent, q)) &&
		!(ctx.subtasks ?? []).some((s) => hasText(s, q))
	)
		return false;
	if (f.assignees.length || f.mine) {
		const who = assigneesOf(task, ctx.parent);
		const byList = who.length
			? who.some((u) => f.assignees.includes(u.id))
			: f.assignees.includes('none');
		const byMine = f.mine && who.some((u) => u.id === ctx.meId);
		if (!byList && !byMine) return false;
	}
	if (
		f.labels.length &&
		!f.labels.some((id) => task.label_ids.includes(id) || ctx.parent?.label_ids.includes(id))
	)
		return false;
	if (f.priorities.length && !f.priorities.includes(task.priority)) return false;
	if (f.blocked && !task.blocked && !waitingFor(task, ctx.parent, ctx.known)) return false;
	return true;
}
