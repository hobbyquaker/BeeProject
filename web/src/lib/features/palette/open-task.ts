/** Opening a task from anywhere: in place when its project is open, else on its project's board. */
import { goto } from '$app/navigation';
import { projectHref } from '$lib/components/shell/nav';
import { currentProject } from '$lib/stores/projects.svelte';
import { taskPanel } from '$lib/stores/taskPanel.svelte';
import { parseTaskRef } from '$lib/utils/project';

const isHere = (ref: string) =>
	currentProject.project !== null && parseTaskRef(ref)?.key === currentProject.key;

export function taskHref(ref: string): string {
	if (isHere(ref)) return taskPanel.href(ref);
	const key = parseTaskRef(ref)?.key;
	return key ? `${projectHref(key)}?task=${ref}` : `/t/${ref}`;
}

export function openTask(ref: string): Promise<void> {
	return isHere(ref) ? taskPanel.open(ref) : goto(taskHref(ref));
}
