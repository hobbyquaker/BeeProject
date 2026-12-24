/**
 * The data of the dependency graph: fetched per project, refetched on live updates, tasks
 * fresh from the shared cache. The layout only changes when tasks or arrows come and go.
 *
 *   const graph = new DependencyGraph();
 *   $effect(() => graph.open(projectId, includeDone));
 *   $effect(() => graph.connect());
 */
import { api, isRestricted, type Graph, type Id, type TaskLink } from '$lib/api';
import { live } from '$lib/stores/live.svelte';
import { tasks } from '$lib/stores/tasks.svelte';

const SETTLE_MS = 200;

export class DependencyGraph {
	#raw = $state.raw<Graph | null>(null);
	#error = $state.raw<unknown>(null);
	#onlyDone = $state(false);
	#projectId: Id | null = null;
	#includeDone = false;
	#request = 0;
	#timer: ReturnType<typeof setTimeout> | undefined;

	readonly nodes: Map<Id, TaskLink> = $derived(
		new Map(
			(this.#raw?.nodes ?? []).map((n) => [n.id, isRestricted(n) ? n : (tasks.get(n.id) ?? n)])
		)
	);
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

	open(projectId: Id, includeDone: boolean): void {
		if (projectId !== this.#projectId) this.#raw = null;
		this.#projectId = projectId;
		this.#includeDone = includeDone;
		void this.reload();
	}

	async reload(): Promise<void> {
		const projectId = this.#projectId;
		if (projectId === null) return;
		clearTimeout(this.#timer);
		const mine = ++this.#request;
		try {
			// The task cache has the subtasks without any dependency, and every parent.
			const [graph] = await Promise.all([
				api.graph.get(projectId, { includeDone: this.#includeDone }),
				tasks.loadProject(projectId)
			]);
			let onlyDone = false;
			if (graph.nodes.length === 0 && !this.#includeDone)
				onlyDone = (await api.graph.get(projectId, { includeDone: true })).nodes.length > 0;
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
			live.onReconnect(soon)
		];
		return () => {
			clearTimeout(this.#timer);
			for (const f of off) f();
		};
	}
}

const shape = (g: Graph): string =>
	g.nodes.map((n) => (isRestricted(n) ? `${n.id}r` : n.id)).join() +
	'|' +
	g.edges.map((e) => `${e.from}>${e.to}`).join();
