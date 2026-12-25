/**
 * The data of the dependency graph: fetched per project (or for all of them), refetched on live updates, tasks
 * fresh from the shared cache. The layout only changes when tasks or arrows come and go.
 *
 *   const graph = new DependencyGraph();
 *   $effect(() => graph.open(projectId, includeDone));
 *   $effect(() => graph.connect());
 */
import {
	api,
	isRestricted,
	type Graph,
	type GraphDecision,
	type Id,
	type TaskLink
} from '$lib/api';
import { allProjects } from '$lib/stores/allProjects.svelte';
import { live } from '$lib/stores/live.svelte';
import { tasks } from '$lib/stores/tasks.svelte';

const SETTLE_MS = 200;

export class DependencyGraph {
	#raw = $state.raw<Graph | null>(null);
	#error = $state.raw<unknown>(null);
	#onlyDone = $state(false);
	#scope: Id | 'all' | null = null;
	#includeDone = false;
	#request = 0;
	#timer: ReturnType<typeof setTimeout> | undefined;

	readonly nodes: Map<Id, TaskLink> = $derived(
		new Map(
			(this.#raw?.nodes ?? []).map((n) => [n.id, isRestricted(n) ? n : (tasks.get(n.id) ?? n)])
		)
	);
	get decisions(): readonly GraphDecision[] {
		return this.#raw?.decisions ?? [];
	}
	get edges() {
		return this.#raw?.edges ?? [];
	}
	get loaded(): boolean {
		return this.#raw !== null;
	}
	/** Nothing to show, but only because finished tasks are left out. */
	get onlyDone(): boolean {
		return this.#onlyDone;
	}
	get error(): unknown {
		return this.#error;
	}

	open(scope: Id | 'all', includeDone: boolean): void {
		if (scope !== this.#scope) this.#raw = null;
		this.#scope = scope;
		this.#includeDone = includeDone;
		void this.reload();
	}

	async reload(): Promise<void> {
		const scope = this.#scope;
		if (scope === null) return;
		clearTimeout(this.#timer);
		const mine = ++this.#request;
		try {
			// The task cache has the subtasks without any dependency, and every parent.
			const [graph] = await Promise.all([
				api.graph.get(scope, { includeDone: this.#includeDone }),
				tasks.loadAll(scope === 'all' ? allProjects.list.map((p) => p.id) : [scope])
			]);
			let onlyDone = false;
			if (graph.nodes.length === 0 && !this.#includeDone)
				onlyDone = (await api.graph.get(scope, { includeDone: true })).nodes.length > 0;
			if (mine !== this.#request) return;
			this.#onlyDone = onlyDone;
			for (const n of graph.nodes) if (!isRestricted(n)) tasks.set(n);
			// Live updates mostly change a task, not the shape: keep the picture still then.
			if (!this.#raw || shape(this.#raw) !== shape(graph)) this.#raw = graph;
			this.#error = null;
		} catch (e) {
			if (mine === this.#request && this.#raw === null) this.#error = e;
		}
	}

	connect(): () => void {
		const soon = () => {
			clearTimeout(this.#timer);
			this.#timer = setTimeout(() => void this.reload(), SETTLE_MS);
		};
		// Any project: a dependency may lead into another one.
		const off = [
			live.on('task.created', soon),
			live.on('task.updated', soon),
			live.on('task.deleted', soon),
			live.on('task.detail_changed', soon),
			live.on('project.updated', soon),
			live.on('project.deleted', soon),
			live.onReconnect(soon)
		];
		return () => {
			clearTimeout(this.#timer);
			for (const f of off) f();
		};
	}
}

/** Also what was decided: the branches change with it, though not their places. */
const shape = (g: Graph): string =>
	g.nodes.map((n) => (isRestricted(n) ? `${n.id}r` : n.id)).join() +
	'|' +
	g.edges.map((e) => `${e.from}>${e.to}`).join() +
	'|' +
	JSON.stringify(
		g.decisions.map((d) => [
			d.id,
			d.question,
			d.state,
			d.options,
			d.task_ids,
			d.task.id,
			!isRestricted(d.task) && d.task.not_needed !== null
		])
	);
