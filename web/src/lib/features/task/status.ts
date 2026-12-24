/** Ticking a task off and on again (the panel, its subtasks, the board's cards). */
import type { Id, Status, TaskSummary } from '$lib/api';

/** A task with subtasks takes its status from them (the server does that): nobody can set it. */
export const followsSubtasks = (task: Pick<TaskSummary, 'subtask_count'>): boolean =>
	task.subtask_count > 0;

/**
 * Where a new subtask of this task starts: in the task's own status, so that the task stays where it
 * is; under a done task it is ready. The server's default, for places that show it beforehand.
 */
export function newSubtaskStatus(parent: TaskSummary, statuses: readonly Status[]): Id | undefined {
	if (parent.status_category !== 'done') return parent.status_id;
	return (statuses.find((s) => s.category === 'ready') ?? statuses[0])?.id;
}

/** The status a task had before it was set to done in this tab. */
const before = new Map<Id, Id>();

/** Call it when a task gets another status, so that unticking leads back. */
export function rememberStatus(task: TaskSummary, next: Status): void {
	if (next.category === 'done' && task.status_category !== 'done')
		before.set(task.id, task.status_id);
}

/** Where a click on the tick of this task leads. */
export function tickTarget(task: TaskSummary, statuses: readonly Status[]): Status | undefined {
	return toggleTarget(task, statuses, before.get(task.id));
}

/**
 * The status a click on the tick leads to: the first "done" one, and back to where the task came
 * from. If that is not known: in progress if it was ever started, else ready, else the first one.
 */
export function toggleTarget(
	task: Pick<TaskSummary, 'status_category' | 'started_at' | 'completed_at'>,
	statuses: readonly Status[],
	previous?: Id
): Status | undefined {
	if (task.status_category !== 'done') return statuses.find((s) => s.category === 'done');
	const open = statuses.filter((s) => s.category !== 'done');
	// A task that went straight to done counts as started in that very moment.
	const wasStarted = !!task.started_at && task.started_at !== task.completed_at;
	return (
		open.find((s) => s.id === previous) ??
		(wasStarted ? open.find((s) => s.category === 'active') : undefined) ??
		open.find((s) => s.category === 'ready') ??
		open[0]
	);
}
