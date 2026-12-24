/** The palette's built-in source: tasks of all projects, found by the server. */
import { api, type TaskSummary } from '$lib/api';
import { projects } from '$lib/stores/projects.svelte';
import { fullTitle } from '$lib/features/task/title';
import { tasks } from '$lib/stores/tasks.svelte';
import { parseTaskRef } from '$lib/utils/project';
import { fold, highlight, words } from './match';
import { t } from './messages';
import { openTask, taskHref } from './open-task';
import type { PaletteItem, PaletteSource } from './sources.svelte';

export function taskItem(task: TaskSummary, query = ''): PaletteItem {
	// A subtask shows as "Parent: Subtask" (PaletteRow), and the server finds it by both.
	const parent = task.parent_id ? tasks.get(task.parent_id) : undefined;
	const visible = fold(`${task.ref} ${fullTitle(task, parent)}`);
	const elsewhere = words(query).some((w) => !visible.includes(w));
	return {
		id: `task:${task.ref}`,
		label: task.title,
		hint: elsewhere ? t('inDescription') : projects.byId(task.project_id)?.name,
		task,
		ranges: highlight(query, task.title),
		query,
		href: taskHref(task.ref),
		run: () => openTask(task.ref)
	};
}

export const taskSource: PaletteSource = {
	id: 'task',
	label: () => t('group.tasks'),
	async search(query, { signal }) {
		const found = await api.tasks.search(query, { limit: 12, signal });
		await tasks.ensureParents(found);
		// What is done is rarely what one looks for, unless it was named exactly.
		const exact = query.toUpperCase();
		const weight = (x: TaskSummary) => (x.ref === exact ? 0 : x.status_category === 'done' ? 2 : 1);
		return found.sort((a, b) => weight(a) - weight(b)).map((task) => taskItem(task, query));
	},
	recall(entry) {
		const cached = tasks.byRef(entry.id);
		if (cached) return taskItem(cached);
		const project = projects.byKey(parseTaskRef(entry.id)?.key ?? '');
		if (!project) return null; // left or archived since then
		return {
			id: `task:${entry.id}`,
			label: entry.label,
			hint: project.name,
			project,
			taskRef: entry.id,
			href: taskHref(entry.id),
			run: () => openTask(entry.id)
		};
	}
};
