/**
 * What a blocked card waits for. The board only knows *that* a task is blocked; the names come
 * from the task's detail, fetched when someone points at the marker and remembered while the
 * task does not change.
 */
import { api, isRestricted, type Id, type TaskLink, type TaskSummary } from '$lib/api';
import { isOver } from '$lib/features/decisions/need';

const cache = new Map<Id, { stamp: string; promise: Promise<TaskLink[]> }>();

/** The blockers of a task that are not done yet (tasks the user may not see come as `restricted`). */
export function openBlockers(task: TaskSummary): Promise<TaskLink[]> {
	if (!task.open_blocker_ids.length) return Promise.resolve([]);
	const stamp = `${task.updated_at}/${task.open_blocker_ids.join()}`;
	const hit = cache.get(task.id);
	if (hit && hit.stamp === stamp) return hit.promise;
	const promise = api.tasks
		.get(task.id)
		.then((d) => d.blocked_by.filter((b) => isRestricted(b) || !isOver(b)));
	cache.set(task.id, { stamp, promise });
	promise.catch(() => cache.delete(task.id));
	if (cache.size > 200) cache.delete(cache.keys().next().value as Id);
	return promise;
}

/** Forget what is known about a task (its dependencies changed). */
export function forgetBlockers(id?: Id) {
	if (id === undefined) cache.clear();
	else cache.delete(id);
}
