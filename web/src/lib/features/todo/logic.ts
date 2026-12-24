/**
 * The todo view's rules as pure functions: which filter is meant, why a task stands where it
 * stands, and which status "start" and "done" mean. The ranking itself is the server's
 * (docs/api.md, Todo view); nothing here sorts. Shared by the desktop view and the phone layout.
 */
import type {
	Commission,
	CommissionAction,
	Id,
	Priority,
	Status,
	TaskLink,
	TaskSummary,
	Todo,
	TodoNext,
	TodoWaiting
} from '$lib/api';
import { daysFromToday } from '$lib/i18n/index.svelte';

/** Everyone's tasks, mine, nobody's, or those of one person. */
export type TodoFilter = 'all' | 'me' | 'unassigned' | Id;

/** Read the filter from the `?who=` parameter; anything odd means "all". */
export function parseFilter(param: string | null): TodoFilter {
	if (param === 'me' || param === 'unassigned') return param;
	return param !== null && /^[1-9]\d*$/.test(param) ? Number(param) : 'all';
}

export function filterParam(filter: TodoFilter): string | null {
	return filter === 'all' ? null : String(filter);
}

/** One reason for a task's place in the list, in the order they should be read. */
export type Reason =
	/** Something about a booking is the user's to do: take an offer, ask whether the work is done. */
	| { kind: 'booking'; action: CommissionAction; commission: Commission }
	/** Another task with this priority waits for it, or its parent has this priority. */
	| { kind: 'boosted'; priority: Priority; by: TaskLink; via: 'waiting' | 'parent' }
	/** Its own priority lifts it. */
	| { kind: 'priority'; priority: 'urgent' | 'high' }
	/** Still in the backlog, but listed because work waits for it (rule 4). */
	| { kind: 'parked' }
	/** Due soon or overdue; `days` is negative when late. */
	| { kind: 'due'; days: number }
	/** This many tasks wait for it, directly or through others. */
	| { kind: 'unblocks'; count: number }
	| { kind: 'started' };

/** Up to this many days ahead a due date is a reason worth naming. */
export const DUE_SOON_DAYS = 7;

export function reasonsFor(entry: TodoNext): Reason[] {
	const { task, boosted_by: by, effective_priority: priority, parent } = entry;
	const out: Reason[] = [];
	if (entry.commission_action) out.push({ kind: 'booking', ...entry.commission_action });
	const viaParent = by !== null && parent !== null && by.id === parent.id;
	if (by) out.push({ kind: 'boosted', priority, by, via: viaParent ? 'parent' : 'waiting' });
	else if (priority === 'urgent' || priority === 'high') out.push({ kind: 'priority', priority });
	if (task.status_category === 'backlog') out.push({ kind: 'parked' });
	if (task.due_date) {
		const days = daysFromToday(task.due_date);
		if (days <= DUE_SOON_DAYS) out.push({ kind: 'due', days });
	}
	// "BAD-12 waits for it" already says that one task waits.
	const named = by && !viaParent ? 1 : 0;
	if (entry.unblocks_count > named) out.push({ kind: 'unblocks', count: entry.unblocks_count });
	if (task.status_category === 'active') out.push({ kind: 'started' });
	return out;
}

export type DueTone = 'late' | 'soon' | 'later';

export function dueTone(date: string): DueTone {
	const days = daysFromToday(date);
	if (days < 0) return 'late';
	return days <= 3 ? 'soon' : 'later';
}

/** The status "start" puts a task in: the first active column. */
export function startStatus(statuses: readonly Status[]): Status | undefined {
	return statuses.find((s) => s.category === 'active');
}

/** The status "done" puts a task in: the first done column. */
export function doneStatus(statuses: readonly Status[]): Status | undefined {
	return statuses.find((s) => s.category === 'done');
}

export type OwnBit = 'appointment' | 'decision' | 'shopping';

/**
 * What is left for oneself while a provider has the task, the most pressing first. It does not
 * move the task back to "next" (docs/api.md, rule 9), so the row has to say it. What is still to be paid is only a
 * fact on the row: usually it is due after the work, and nobody says which part is a deposit.
 */
export function ownBits({ task, commission }: TodoWaiting): OwnBit[] {
	const out: OwnBit[] = [];
	if (commission.state === 'commissioned' && !commission.appointment_start) out.push('appointment');
	if (task.open_decision_count > 0) out.push('decision');
	if (task.shopping_open_count > 0) out.push('shopping');
	return out;
}

/** The tasks that could not be worked on before and can be now. */
export function freedTasks(before: Todo | null, after: Todo | null): TaskSummary[] {
	if (!before || !after) return [];
	const waiting = new Set(before.blocked.map((b) => b.task.id));
	return after.next.filter((n) => waiting.has(n.task.id)).map((n) => n.task);
}
