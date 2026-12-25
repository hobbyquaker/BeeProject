/** Opening a task from anywhere: in place when its project is open (or all are), else on its project's board. */
import { goto } from '$app/navigation';
import { page } from '$app/state';
import { isAllProjects, projectHref } from '$lib/components/shell/nav';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { taskPanel } from '$lib/stores/taskPanel.svelte';
import { parseTaskRef } from '$lib/utils/project';

function isHere(ref: string): boolean {
	const key = parseTaskRef(ref)?.key;
	if (!key) return false;
	if (isAllProjects(page.url.pathname)) return projects.byKey(key) !== undefined;
	return currentProject.project !== null && key === currentProject.key;
}

export function taskHref(ref: string): string {
	if (isHere(ref)) return taskPanel.href(ref);
	const key = parseTaskRef(ref)?.key;
	return key ? `${projectHref(key)}?task=${ref}` : `/t/${ref}`;
}

export function openTask(ref: string): Promise<void> {
	return isHere(ref) ? taskPanel.open(ref) : goto(taskHref(ref));
}
