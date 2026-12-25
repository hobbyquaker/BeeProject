/**
 * The decisions to choose from in a picker: those of the open project first, then those of the
 * person's others. Loaded once per opening.
 */
import { untrack } from 'svelte';
import { api, type Decision, type Id, type TaskSummary } from '$lib/api';
import { projects } from '$lib/stores/projects.svelte';
import { tasks } from '$lib/stores/tasks.svelte';

export interface DecisionEntry {
	decision: Decision;
	task: TaskSummary;
}

export class DecisionChoices {
	/** `null` until those of the open project are there. */
	entries = $state.raw<DecisionEntry[] | null>(null);
	failed = $state.raw<unknown>(null);

	/** Returns the function that stops it. */
	load(projectId: Id, state: 'open' | 'all'): () => void {
		const ctl = new AbortController();
		const get = (id: Id) => api.decisions.forProject(id, { state, signal: ctl.signal });
		this.entries = null;
		this.failed = null;
		const add = (lists: DecisionEntry[][]) => {
			if (ctl.signal.aborted) return;
			const more = lists.flat();
			tasks.setMany(more.map((e) => e.task));
			this.entries = [...(untrack(() => this.entries) ?? []), ...more];
		};
		// Once per opening: the list of projects is loaded again whenever something changes in one.
		const others = untrack(() => projects.list.map((p) => p.id).filter((id) => id !== projectId));
		// Those of the open project are what is mostly meant: they do not wait for the others.
		get(projectId)
			.then((own) => add([own]))
			.then(() => Promise.all(others.map(get)))
			.then(add)
			.catch((e) => {
				if (!ctl.signal.aborted) this.failed = e;
			});
		return () => ctl.abort();
	}
}

/** Whether every word of the query is in the text. */
export function hasWords(query: string, ...texts: (string | null | undefined)[]): boolean {
	const text = texts.filter(Boolean).join(' ').toLowerCase();
	return query
		.toLowerCase()
		.split(/\s+/)
		.every((w) => text.includes(w));
}
