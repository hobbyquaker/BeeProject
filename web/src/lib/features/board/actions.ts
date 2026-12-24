/** What both boards (desktop and phone) ask of the server beyond moving a card. */
import { api, type Id, type Task, type TaskCreate, type TaskSummary } from '$lib/api';
import { isApiError } from '$lib/api/http';
import { currentProject } from '$lib/stores/projects.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { rememberStatus } from '../task/status';
import type { Mover } from './moves.svelte';

/** Create a task in front of another one of its column; `null` puts it at the end. */
export async function createBefore(
	projectId: Id,
	data: TaskCreate,
	beforeId: Id | null
): Promise<Task> {
	try {
		return await api.tasks.create(projectId, { ...data, before_task_id: beforeId });
	} catch (e) {
		// The next card left the column a moment ago: better at the end than not at all.
		if (beforeId !== null && isApiError(e, 'validation') && e.fields?.before_task_id)
			return api.tasks.create(projectId, data);
		throw e;
	}
}

/**
 * Give a subtask another status. It keeps its place among its siblings; `move` would put it at
 * their end.
 */
export function changeStatus(mover: Mover, task: TaskSummary, statusId: Id): void {
	const status = currentProject.status(statusId);
	if (!status || status.id === task.status_id) return;
	rememberStatus(task, status);
	void mover.push(task.id, { status_id: status.id, position: task.position }, async () => {
		const saved = await api.tasks.update(task.id, { status_id: status.id });
		tasks.setDetail(saved); // with its parent, whose progress moved
		return saved;
	});
}
