import type { Id, TaskSummary } from '$lib/api';

type Labelled = Pick<TaskSummary, 'label_ids' | 'inherited_label_ids'>;

/** A task's own labels without those its task has too: what can be taken off it. */
export function ownLabelIds(task: Labelled): Id[] {
	return task.label_ids.filter((id) => !task.inherited_label_ids.includes(id));
}

/** All labels that count for a task, each once: its own, then those of the task it belongs to. */
export function allLabelIds(task: Labelled): Id[] {
	return [...ownLabelIds(task), ...task.inherited_label_ids];
}
