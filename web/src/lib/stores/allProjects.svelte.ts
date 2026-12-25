/**
 * All of the caller's projects with their statuses and labels, for the views over all projects
 * (`/all/…`), and where a component that shows a task finds the project of that task:
 *
 *   await allProjects.load();                       // the layout of /all does it
 *   allProjects.list                                // active projects with details, by name
 *   projectOf(task.project_id)?.currency            // the open project, else one of these
 *   statusOf(task.status_id)?.name / labelOf(id) / canEditIn(task.project_id)
 *
 * `currentProject` stays the one project that is open: in a view over all, the open task's.
 */
import { api, type Id, type Label, type ProjectDetail, type Status, type User } from '$lib/api';
import { isApiError } from '$lib/api/http';
import { currentProject, projects } from './projects.svelte';

let details = $state.raw<ReadonlyMap<Id, ProjectDetail>>(new Map());
let loaded = $state(false);
let error = $state.raw<unknown>(null);
let seq = 0;

const inOrder = (p: ProjectDetail): ProjectDetail => ({
	...p,
	statuses: p.statuses.toSorted((a, b) => a.position - b.position)
});

/** Name, colour and role come from the list of projects, which is always fresh. */
const list = $derived(
	projects.list.flatMap((p) => {
		const d = details.get(p.id);
		return d ? [{ ...d, ...p }] : [];
	})
);
const statuses = $derived(new Map(list.flatMap((p) => p.statuses.map((s) => [s.id, s] as const))));
const labels = $derived(new Map(list.flatMap((p) => p.labels.map((l) => [l.id, l] as const))));
const byId = $derived(new Map(list.map((p) => [p.id, p] as const)));

export const allProjects = {
	/** Active projects with their statuses (in board order) and labels, by name. */
	get list(): readonly ProjectDetail[] {
		return list;
	},
	get loaded(): boolean {
		return loaded && projects.loaded;
	},
	/** Set when nothing could be loaded. */
	get error(): unknown {
		return loaded ? null : error;
	},
	byId(id: Id): ProjectDetail | undefined {
		return byId.get(id);
	},
	/** Everybody who is in one of these projects, each person once. */
	peopleOf(some: readonly ProjectDetail[]): User[] {
		const people = new Map(some.flatMap((p) => p.members.map((m) => [m.user.id, m.user] as const)));
		return [...people.values()].sort((a, b) => a.name.localeCompare(b.name));
	},
	async load(force = false): Promise<void> {
		if (loaded && !force) return;
		const mine = ++seq;
		error = null;
		try {
			const [all] = await Promise.all([api.projects.details(), projects.load()]);
			if (mine !== seq) return;
			details = new Map(all.map((p) => [p.id, inOrder(p)]));
			loaded = true;
		} catch (e) {
			if (mine === seq) error = e;
		}
	},
	/** One project changed (columns, labels, members). */
	async refresh(id: Id): Promise<void> {
		if (!loaded) return;
		try {
			const p = await api.projects.get(id);
			details = new Map(details).set(id, inOrder(p));
		} catch (e) {
			if (isApiError(e, 'not_found')) allProjects.remove(id);
		}
	},
	remove(id: Id) {
		if (!details.has(id)) return;
		const rest = new Map(details);
		rest.delete(id);
		details = rest;
	},
	reset() {
		seq++;
		details = new Map();
		loaded = false;
		error = null;
	}
};

export function projectOf(id: Id | null | undefined): ProjectDetail | undefined {
	if (id === null || id === undefined) return undefined;
	const open = currentProject.project;
	return open?.id === id ? open : byId.get(id);
}
export const statusOf = (id: Id): Status | undefined =>
	currentProject.status(id) ?? statuses.get(id);
export const labelOf = (id: Id): Label | undefined => currentProject.label(id) ?? labels.get(id);
/** Whether the caller may change tasks of this project. */
export function canEditIn(id: Id): boolean {
	const p = projectOf(id);
	return p !== undefined && p.role !== 'viewer';
}
