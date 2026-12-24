/**
 * The data of the two decision views, loaded and kept fresh by live events, without markup.
 *
 *   const list = new ProjectDecisions();       // the overview and the review
 *   $effect(() => list.open(projectId));
 *   $effect(() => list.connect());
 *   list.openOnes / list.decidedOnes / list.all
 *
 *   const list = new TaskDecisionList();       // the section in the task panel
 *   $effect(() => list.open(taskId));
 *   $effect(() => list.connect());
 */
import {
	api,
	isApiError,
	type Decision,
	type DecisionCreate,
	type DecisionOptionInput,
	type DecisionUpdate,
	type Id,
	type ProjectDecision
} from '$lib/api';
import { live } from '$lib/stores/live.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { isOpen, moveItem, sortDecisions } from './logic';

/** Live events come in pairs (detail changed, task updated): wait for the last one. */
const SETTLE_MS = 120;

/** Loading with "the latest call wins", the same for both lists. */
abstract class LiveList<T> {
	#data = $state.raw<readonly T[] | null>(null);
	#error = $state.raw<unknown>(null);
	#id: Id | null = null;
	#request = 0;
	#timer: ReturnType<typeof setTimeout> | undefined;

	protected abstract fetch(id: Id): Promise<T[]>;

	get id(): Id | null {
		return this.#id;
	}
	get all(): readonly T[] {
		return this.#data ?? [];
	}
	protected put(next: readonly T[]): void {
		// A request that is still running knows less than this.
		this.#request++;
		this.#data = next;
	}
	/** False until the first answer. */
	get loaded(): boolean {
		return this.#data !== null;
	}
	/** Set when there is nothing to show; a failed refresh of a shown list stays quiet. */
	get error(): unknown {
		return this.#error;
	}

	open(id: Id): void {
		if (id !== this.#id) this.#data = null;
		this.#id = id;
		void this.reload();
	}

	async reload(): Promise<void> {
		const id = this.#id;
		if (id === null) return;
		clearTimeout(this.#timer);
		const mine = ++this.#request;
		try {
			const data = await this.fetch(id);
			if (mine !== this.#request) return;
			this.#data = data;
			this.#error = null;
		} catch (e) {
			if (mine === this.#request && this.#data === null) this.#error = e;
		}
	}

	protected soon = () => {
		clearTimeout(this.#timer);
		this.#timer = setTimeout(() => void this.reload(), SETTLE_MS);
	};
	protected stop(off: (() => void)[]): () => void {
		return () => {
			clearTimeout(this.#timer);
			for (const f of off) f();
		};
	}
}

export class ProjectDecisions extends LiveList<ProjectDecision> {
	/** Tasks come fresh from the shared cache. */
	readonly #fresh = $derived(this.all.map((e) => ({ ...e, task: tasks.get(e.task.id) ?? e.task })));
	/** The most important task's decisions first (the API's order). */
	readonly openOnes: ProjectDecision[] = $derived(this.#fresh.filter(isOpen));
	/** The newest first. */
	readonly decidedOnes: ProjectDecision[] = $derived(this.#fresh.filter((e) => !isOpen(e)));

	protected async fetch(id: Id): Promise<ProjectDecision[]> {
		const list = await api.decisions.forProject(id, { state: 'all' });
		tasks.setMany(list.map((e) => e.task));
		// For "Parent: Subtask" where a decision names its task.
		void tasks.ensureParents(list.map((e) => e.task));
		return list;
	}

	connect(): () => void {
		return this.stop([
			live.on('task.detail_changed', (e) => {
				if (e.project_id === this.id) this.soon();
			}),
			// Any project: priorities reach across projects and change the order.
			live.on('task.updated', this.soon),
			live.on('task.deleted', this.soon),
			live.onReconnect(this.soon)
		]);
	}

	async reopen(id: Id): Promise<boolean> {
		try {
			await api.decisions.reopen(id);
			await this.reload();
			return true;
		} catch (e) {
			toast.error(e);
			return false;
		}
	}
}

export class TaskDecisionList extends LiveList<Decision> {
	protected fetch(id: Id): Promise<Decision[]> {
		return api.decisions.list(id);
	}

	connect(): () => void {
		return this.stop([
			live.on('task.detail_changed', (e) => {
				if (e.task_id === this.id) this.soon();
			}),
			live.onReconnect(this.soon)
		]);
	}

	/** Run a change and show its answer. Errors become a toast; the list is fetched again. */
	async #change(run: () => Promise<Decision>): Promise<Decision | null> {
		const id = this.id;
		try {
			const d = await run();
			if (d.task_id === this.id)
				this.put(sortDecisions([...this.all.filter((x) => x.id !== d.id), d]));
			return d;
		} catch (e) {
			toast.error(e);
			// Somebody else was faster, or an optimistic order has to go back.
			if (id === this.id) void this.reload();
			return null;
		}
	}

	create = (data: DecisionCreate) => this.#change(() => api.decisions.create(this.id!, data));
	update = (id: Id, data: DecisionUpdate) => this.#change(() => api.decisions.update(id, data));
	addOption = (id: Id, data: DecisionOptionInput) =>
		this.#change(() => api.decisions.addOption(id, data));
	updateOption = (optionId: Id, data: DecisionOptionInput) =>
		this.#change(() => api.decisions.updateOption(optionId, data));
	removeOption = (optionId: Id) => this.#change(() => api.decisions.removeOption(optionId));
	reopen = (id: Id) => this.#change(() => api.decisions.reopen(id));
	decide = (id: Id, optionId: Id, rationale: string | null) =>
		this.#change(() => api.decisions.decide(id, optionId, rationale));

	async remove(id: Id): Promise<boolean> {
		try {
			await api.decisions.remove(id);
		} catch (e) {
			if (!isApiError(e, 'not_found')) {
				toast.error(e);
				return false;
			}
		}
		this.put(this.all.filter((d) => d.id !== id));
		return true;
	}

	/** Show another order without saving it (while dragging). */
	arrange(decision: Decision, from: number, to: number): void {
		const options = moveItem(decision.options, from, to);
		this.put(this.all.map((d) => (d.id === decision.id ? { ...d, options } : d)));
	}
	/** Save the order as it is shown. */
	saveOrder(decisionId: Id): Promise<Decision | null> {
		const ids = this.all.find((d) => d.id === decisionId)?.options.map((o) => o.id) ?? [];
		return this.#change(() => api.decisions.reorderOptions(decisionId, ids));
	}
}
