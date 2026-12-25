/**
 * The state of a todo list: fetching, live re-ranking and the quick actions, without any
 * markup, so the desktop view and the phone layout share it.
 *
 *   const list = new TodoList();
 *   $effect(() => list.open(projectId, filter));   // loads, and again when one of them changes; 'all': every project
 *   $effect(() => list.connect());                 // live updates while the component lives
 *   list.decisions / list.next / list.waiting / list.blocked                   // ranked entries, tasks fresh from the cache
 *   list.start(task) / list.finish(task) / list.take(task)
 */
import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import {
	api,
	isRestricted,
	type Id,
	type TaskLink,
	type TaskSummary,
	type TaskUpdate,
	type Todo,
	type TodoBlocked,
	type TodoDecision,
	type TodoNext,
	type TodoWaiting
} from '$lib/api';
import { t as core } from '$lib/i18n/index.svelte';
import { projectOf } from '$lib/stores/allProjects.svelte';
import { live } from '$lib/stores/live.svelte';
import { session } from '$lib/stores/session.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { afterStatus } from '$lib/features/contractors/taskdone';
import { titleOf } from '$lib/features/task/title';
import { assign } from '$lib/utils/assignees';
import { doneStatus, freedTasks, startStatus, type TodoFilter } from './logic';
import { t } from './messages';

export type TodoAction = 'start' | 'finish' | 'take' | 'undo';

/** Live events come in bursts (a task and everything it unblocks): wait for the last one. */
const SETTLE_MS = 150;
/** A ticked task stays visible this long, so one sees what was ticked before it leaves. */
const TICK_MS = 520;
/** How long a task that has just become possible stays marked. */
const FREED_MS = 4000;

const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));
const newest = (task: TaskSummary): TaskSummary => tasks.get(task.id) ?? task;
const newestLink = (link: TaskLink): TaskLink => (isRestricted(link) ? link : newest(link));

export class TodoList {
	#raw = $state.raw<Todo | null>(null);
	#error = $state.raw<unknown>(null);
	#loading = $state(false);
	#busy = new SvelteMap<Id, TodoAction>();
	#freed = new SvelteSet<Id>();
	#scope: Id | 'all' | null = null;
	#filter: TodoFilter = 'all';
	/** The list on screen still belongs to the previous filter. */
	#stale = false;
	#request = 0;
	#abort: AbortController | null = null;
	#timer: ReturnType<typeof setTimeout> | undefined;

	/** Open decisions that tasks of the list wait for. */
	readonly decisions: TodoDecision[] = $derived(
		(this.#raw?.decisions ?? []).map((e) => ({
			...e,
			task: newest(e.task),
			parent: e.parent && newest(e.parent)
		}))
	);
	/** Actionable tasks, the most important one first. */
	readonly next: TodoNext[] = $derived(
		(this.#raw?.next ?? []).map((e) => ({
			...e,
			task: newest(e.task),
			parent: e.parent && newest(e.parent),
			boosted_by: e.boosted_by && newestLink(e.boosted_by)
		}))
	);
	/** Tasks somebody booked has to do, the next appointment first. */
	readonly waiting: TodoWaiting[] = $derived(
		(this.#raw?.waiting_for_provider ?? []).map((e) => ({
			...e,
			task: newest(e.task),
			parent: e.parent && newest(e.parent)
		}))
	);
	/** Tasks that wait for others. */
	readonly blocked: TodoBlocked[] = $derived(
		(this.#raw?.blocked ?? []).map((e) => ({
			...e,
			task: newest(e.task),
			parent: e.parent && newest(e.parent),
			waiting_for: e.waiting_for.map(newestLink)
		}))
	);

	/** False until the first answer. While another filter loads, the old list stays. */
	get loaded(): boolean {
		return this.#raw !== null;
	}
	get loading(): boolean {
		return this.#loading;
	}
	/** Set when nothing could be loaded; a failed refresh of a shown list stays quiet. */
	get error(): unknown {
		return this.#error;
	}
	/** The action that is running for a task. */
	busy(id: Id): TodoAction | undefined {
		return this.#busy.get(id);
	}
	/** True for a moment after a task stopped waiting. */
	isFreed(id: Id): boolean {
		return this.#freed.has(id);
	}

	/** Show this project, or the ranking over all of them, with this filter. */
	open(scope: Id | 'all', filter: TodoFilter = 'all'): void {
		if (scope !== this.#scope) this.#raw = null;
		this.#scope = scope;
		this.#filter = filter;
		this.#stale = true;
		void this.reload();
	}

	/** Fetch the ranking again. The latest call wins. */
	async reload(): Promise<void> {
		const scope = this.#scope;
		const filter = this.#filter;
		if (scope === null) return;
		clearTimeout(this.#timer);
		this.#abort?.abort();
		const abort = (this.#abort = new AbortController());
		const mine = ++this.#request;
		this.#loading = true;
		try {
			const todo = await api.todo.get(scope, {
				assignee: filter === 'all' ? undefined : filter,
				signal: abort.signal
			});
			if (mine !== this.#request) return;
			this.#remember(todo);
			this.#raw = todo;
			this.#stale = false;
			this.#error = null;
		} catch (e) {
			if (mine !== this.#request || abort.signal.aborted) return;
			if (this.#stale) this.#raw = null;
			if (this.#raw === null) this.#error = e;
		} finally {
			if (mine === this.#request) this.#loading = false;
		}
	}

	/** Put what the server sent into the shared cache, except where a change is on its way. */
	#remember(todo: Todo): void {
		const put = (link: TaskLink | null) => {
			if (link && !isRestricted(link) && !this.#busy.has(link.id)) tasks.set(link);
		};
		for (const e of todo.decisions) [e.task, e.parent].forEach(put);
		for (const e of todo.next) [e.task, e.parent, e.boosted_by].forEach(put);
		for (const e of todo.waiting_for_provider) [e.task, e.parent].forEach(put);
		for (const e of todo.blocked) [e.task, e.parent, ...e.waiting_for].forEach(put);
	}

	/** Re-rank on live updates. Returns the function that stops it. */
	connect(): () => void {
		const soon = () => {
			clearTimeout(this.#timer);
			this.#timer = setTimeout(() => {
				// A running action reloads by itself when it is through.
				if (this.#busy.size === 0) void this.reload();
			}, SETTLE_MS);
		};
		// Any project: dependencies cross projects, so a change elsewhere can re-rank this list.
		const off = [
			live.on('task.created', soon),
			live.on('task.updated', soon),
			live.on('task.detail_changed', (e) => {
				if (this.#raw?.decisions.some((d) => d.task.id === e.task_id)) soon();
			}),
			live.on('task.deleted', soon),
			live.on('project.updated', soon),
			live.onReconnect(soon)
		];
		return () => {
			clearTimeout(this.#timer);
			for (const f of off) f();
		};
	}

	async #run(
		task: TaskSummary,
		action: TodoAction,
		data: TaskUpdate,
		optimistic: Partial<TaskSummary>
	): Promise<boolean> {
		if (this.#busy.has(task.id)) return false;
		this.#busy.set(task.id, action);
		let ok = true;
		try {
			await Promise.all([
				tasks.update(task.id, data, optimistic),
				action === 'finish' ? sleep(TICK_MS) : null
			]);
		} catch (e) {
			ok = false;
			toast.error(e);
		}
		this.#busy.delete(task.id);
		await this.reload();
		return ok;
	}

	/** Set the task to in progress. */
	async start(task: TaskSummary): Promise<void> {
		const status = startStatus(projectOf(task.project_id)?.statuses ?? []);
		if (!status) {
			toast.error(t('todo.toast.noStart'));
			return;
		}
		await this.#run(
			task,
			'start',
			{ status_id: status.id },
			{ status_id: status.id, status_category: status.category }
		);
	}

	/** Tick the task off; the toast can undo it and names what has become possible. */
	async finish(task: TaskSummary): Promise<void> {
		const status = doneStatus(projectOf(task.project_id)?.statuses ?? []);
		if (!status) {
			toast.error(t('todo.toast.noDone'));
			return;
		}
		const before = this.#raw;
		const { status_id, status_category } = task;
		const ok = await this.#run(
			task,
			'finish',
			{ status_id: status.id },
			{ status_id: status.id, status_category: status.category }
		);
		if (!ok) return;
		const freed = freedTasks(before, this.#raw);
		this.#mark(freed);
		// Somebody is booked for it: are they done too?
		const bookings = await afterStatus(task, newest(task));
		const names = freed.map((f) => titleOf(f)).join(', ');
		toast.success(t('todo.toast.done', { ref: task.ref }), {
			description:
				[bookings, names && t('todo.toast.freed', { list: names })].filter(Boolean).join(' · ') ||
				undefined,
			duration: 6000,
			action: {
				label: core('common.undo'),
				run: async () => {
					const done = newest(task);
					if (await this.#run(task, 'undo', { status_id }, { status_id, status_category }))
						await afterStatus(done, newest(task));
				}
			}
		});
	}

	/** Assign the task to the signed-in person. */
	async take(task: TaskSummary): Promise<void> {
		const me = session.user;
		if (me) await this.#run(task, 'take', ...assign([me]));
	}

	#mark(freed: readonly TaskSummary[]): void {
		for (const f of freed) {
			this.#freed.add(f.id);
			setTimeout(() => this.#freed.delete(f.id), FREED_MS);
		}
	}
}
