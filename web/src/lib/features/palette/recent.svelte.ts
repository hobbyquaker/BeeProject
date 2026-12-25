/**
 * What this person opened last, in this browser: the palette starts with it, and shortcuts outside
 * a project ("G B" on the overview) go to the project that was open before.
 */
import { page } from '$app/state';
import { ALL, isAllProjects, showsAll, type ProjectView } from '$lib/components/shell/nav';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';

export interface RecentEntry {
	/** "task", "project", or the kind of another source ("wiki"). */
	kind: string;
	/** The ref of a task, the key of a project, the path of a page. */
	id: string;
	label: string;
	/** The id behind it, to notice when it was deleted. */
	objectId?: number;
}

interface Stored {
	project: string | null;
	entries: RecentEntry[];
}

const MAX = 12;
const EMPTY: Stored = { project: null, entries: [] };

const storageKey = () => `bee.recent.${session.user?.id ?? 0}`;

function isEntry(e: unknown): e is RecentEntry {
	const x = e as RecentEntry | null;
	return !!x && [x.kind, x.id, x.label].every((v) => typeof v === 'string');
}

function read(key: string): Stored {
	try {
		const v = JSON.parse(localStorage.getItem(key) ?? 'null') as Partial<Stored> | null;
		if (!v) return EMPTY;
		return {
			project: typeof v.project === 'string' ? v.project : null,
			entries: Array.isArray(v.entries) ? v.entries.filter(isEntry) : []
		};
	} catch {
		return EMPTY;
	}
}

let cache = $state.raw<{ key: string; data: Stored } | null>(null);

function data(): Stored {
	const key = storageKey();
	return cache?.key === key ? cache.data : read(key);
}

function write(next: Stored) {
	const key = storageKey();
	cache = { key, data: next };
	try {
		localStorage.setItem(key, JSON.stringify(next));
	} catch {
		// only for this visit
	}
}

export const recent = {
	/** Newest first. */
	get entries(): readonly RecentEntry[] {
		return data().entries;
	},
	get projectKey(): string | null {
		return data().project;
	},
	add(entry: RecentEntry) {
		const now = data();
		const top = now.entries[0];
		if (top?.kind === entry.kind && top.id === entry.id && top.label === entry.label) return;
		const rest = now.entries.filter((e) => e.kind !== entry.kind || e.id !== entry.id);
		write({ ...now, entries: [entry, ...rest].slice(0, MAX) });
	},
	/** Forget what was deleted. */
	forget(kind: string, objectId: number) {
		const now = data();
		const entries = now.entries.filter((e) => e.kind !== kind || e.objectId !== objectId);
		if (entries.length !== now.entries.length) write({ ...now, entries });
	},
	setProject(key: string) {
		if (data().project !== key) write({ ...data(), project: key });
	}
};

/** The project that commands and shortcuts mean: the open one, else the last one, else the only one. */
export function homeProjectKey(): string | null {
	if (currentProject.key && !currentProject.notFound) return currentProject.key;
	const last = recent.projectKey;
	if (last && projects.byKey(last)) return last;
	return projects.list.length === 1 ? projects.list[0].key : null;
}

/** The same for going to a view: from the views over all projects one stays among them, where there is one. */
export function homeKeyFor(view: ProjectView): string | null {
	return isAllProjects(page.url.pathname) && showsAll(view) ? ALL : homeProjectKey();
}
