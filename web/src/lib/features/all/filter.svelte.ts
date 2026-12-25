/**
 * Which projects the views over all projects show: one choice for all of them, kept in this browser
 * for each person. What is switched off is remembered, so a new project shows up by itself.
 */
import type { Id, ProjectDetail } from '$lib/api';
import { allProjects } from '$lib/stores/allProjects.svelte';
import { session } from '$lib/stores/session.svelte';

const storageKey = () => `bee.all.hidden.${session.user?.id ?? 0}`;

function read(key: string): Id[] {
	try {
		const v: unknown = JSON.parse(localStorage.getItem(key) ?? '[]');
		return Array.isArray(v) ? v.filter((id): id is Id => Number.isInteger(id)) : [];
	} catch {
		return [];
	}
}

let cache = $state.raw<{ key: string; ids: Id[] } | null>(null);
function hidden(): readonly Id[] {
	const key = storageKey();
	return cache?.key === key ? cache.ids : read(key);
}
function write(ids: Id[]) {
	const key = storageKey();
	cache = { key, ids };
	try {
		localStorage.setItem(key, JSON.stringify(ids));
	} catch {
		// only for this visit
	}
}

const shown = $derived.by(() => {
	const off = hidden();
	return allProjects.list.filter((p) => !off.includes(p.id));
});
const ids = $derived(new Set(shown.map((p) => p.id)));

export const projectFilter = {
	/** The projects that are switched on, by name. */
	get shown(): readonly ProjectDetail[] {
		return shown;
	},
	/** Some of the projects there are now are switched off. */
	get active(): boolean {
		return shown.length < allProjects.list.length;
	},
	has: (projectId: Id): boolean => ids.has(projectId),
	toggle(projectId: Id) {
		const off = hidden();
		write(off.includes(projectId) ? off.filter((x) => x !== projectId) : [...off, projectId]);
	},
	showAll: () => write([])
};

/** The project a new task goes to in these views until another one is chosen: the last one chosen. */
let last = $state.raw<Id | null>(null);
export const newTaskProject = {
	/** Where one may add tasks, those on screen first. */
	get options(): readonly ProjectDetail[] {
		const mine = allProjects.list.filter((p) => p.role !== 'viewer');
		const on = mine.filter((p) => ids.has(p.id));
		return on.length > 0 ? on : mine;
	},
	get value(): ProjectDetail | undefined {
		const { options } = newTaskProject;
		return options.find((p) => p.id === last) ?? options[0];
	},
	choose(projectId: Id) {
		last = projectId;
	}
};
