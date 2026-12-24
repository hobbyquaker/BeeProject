/** Opens the "new task" dialog from anywhere (`C`, the palette): `newTask.open({ title })`. */
import { toast } from '$lib/components/ui';
import { newProject } from '$lib/features/projects/new-project.svelte';
import type { Project } from '$lib/api';
import { projects } from '$lib/stores/projects.svelte';
import { t } from './messages';
import { homeProjectKey } from './recent.svelte';

let isOpen = $state(false);
let title = $state('');
let projectId = $state<number | null>(null);

export const newTask = {
	get isOpen(): boolean {
		return isOpen;
	},
	set isOpen(v: boolean) {
		isOpen = v;
	},
	/** Survives closing the dialog by mistake; cleared once the task exists. */
	get title(): string {
		return title;
	},
	set title(v: string) {
		title = v;
	},
	get projectId(): number | null {
		return projectId;
	},
	set projectId(v: number | null) {
		projectId = v;
	},
	/** The projects one may add tasks to. */
	get projects(): Project[] {
		return projects.list.filter((p) => p.role !== 'viewer');
	},
	open(with_: { title?: string; projectKey?: string } = {}) {
		const usable = newTask.projects;
		if (usable.length === 0) {
			if (!projects.loaded) return;
			// Nothing to put a task into yet: the project comes first.
			if (projects.list.length === 0) newProject.open();
			else toast.info(t('new.noProject'));
			return;
		}
		const key = with_.projectKey ?? homeProjectKey();
		projectId = (usable.find((p) => p.key === key) ?? usable[0]).id;
		if (with_.title) title = with_.title;
		isOpen = true;
	}
};
