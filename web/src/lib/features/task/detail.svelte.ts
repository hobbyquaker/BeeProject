/**
 * Everything the panel shows of one task, kept fresh.
 *
 * The fields of `TaskSummary` always come from the shared task cache, so an edit on the board or a
 * live event shows up here by itself; the rest (description, links, files, comments, history) is
 * fetched again when an event names this task. Changes go out one after another, and nothing that
 * was fetched before a change overwrites it.
 */
import {
	api,
	isApiError,
	isRestricted,
	type Activity,
	type Attachment,
	type Comment,
	type Id,
	type Task,
	type TaskLink,
	type TaskSummary,
	type TaskUpdate
} from '$lib/api';
import { isOver } from '$lib/features/decisions/need';
import { session } from '$lib/stores/session.svelte';
import { live } from '$lib/stores/live.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';

/** How many entries the sections of the other features hold (bought and decided ones too). */
export interface SectionCounts {
	shopping: number;
	decisions: number;
	/** Those of the subtasks too. */
	commissions: number;
}

const REFRESH_DELAY = 120;

export class TaskDetail {
	readonly ref: string;
	#task = $state.raw<Task | null>(null);
	#comments = $state.raw<Comment[] | null>(null);
	#activity = $state.raw<Activity[] | null>(null);
	#counts = $state.raw<SectionCounts>({ shopping: 0, decisions: 0, commissions: 0 });
	#error = $state.raw<unknown>(null);
	#deleted = $state(false);
	#pending = $state(0);

	#queue: Promise<unknown> = Promise.resolve();
	#changes = 0;
	#loads = 0;
	#timer: ReturnType<typeof setTimeout> | undefined;
	#closed = false;

	constructor(ref: string) {
		this.ref = ref.toUpperCase();
	}

	/** What is known before the first answer: the card that was clicked. */
	readonly summary = $derived.by((): TaskSummary | null => {
		if (this.#task) return tasks.get(this.#task.id) ?? this.#task;
		return tasks.byRef(this.ref) ?? null;
	});
	readonly task = $derived.by((): Task | null =>
		this.#task ? { ...this.#task, ...tasks.get(this.#task.id) } : null
	);
	/** Links in their latest state. */
	readonly blockedBy = $derived(fresh(this.#task?.blocked_by));
	readonly blocks = $derived(fresh(this.#task?.blocks));
	/** Options of decisions it is only needed for. */
	readonly options = $derived(this.#task?.depends_on_options ?? []);
	/** Decisions it waits for, whatever is chosen. */
	readonly decisions = $derived(this.#task?.depends_on_decisions ?? []);
	readonly openBlockers = $derived(this.blockedBy.filter((t) => isRestricted(t) || !isOver(t)));
	readonly subtasks = $derived(this.#task ? tasks.subtasksOf(this.#task.id) : []);

	get comments(): Comment[] | null {
		return this.#comments;
	}
	get activity(): Activity[] | null {
		return this.#activity;
	}
	get counts(): SectionCounts {
		return this.#counts;
	}
	get error(): unknown {
		return this.#error;
	}
	get deleted(): boolean {
		return this.#deleted;
	}
	get saving(): boolean {
		return this.#pending > 0;
	}

	/** Load and listen; returns the function that stops it. */
	connect(): () => void {
		this.#closed = false;
		void this.load();
		const mine = (id: Id | null | undefined) => id !== undefined && id === this.#task?.id;
		const linked = (id: Id) =>
			[...(this.#task?.blocked_by ?? []), ...(this.#task?.blocks ?? [])].some((t) => t.id === id);
		const off = [
			live.on('task.detail_changed', (e) => {
				if (mine(e.task_id) || mine(tasks.get(e.task_id)?.parent_id)) this.refresh();
			}),
			live.on('task.updated', (e) => {
				if (mine(e.task.id)) this.refresh();
			}),
			live.on('task.deleted', (e) => {
				if (mine(e.task_id)) this.#deleted = true;
				else if (mine(e.parent_id) || linked(e.task_id)) this.refresh();
			}),
			live.onReconnect(() => this.refresh())
		];
		return () => {
			this.#closed = true;
			clearTimeout(this.#timer);
			this.#loads++;
			for (const f of off) f();
		};
	}

	/** Fetch again soon; several events in a row become one request. */
	refresh() {
		if (this.#closed || this.#deleted) return;
		clearTimeout(this.#timer);
		this.#timer = setTimeout(() => void this.load(), REFRESH_DELAY);
	}

	async load(): Promise<void> {
		const mine = ++this.#loads;
		const changes = this.#changes;
		try {
			const known = this.#task?.id ?? tasks.byRef(this.ref)?.id;
			// With the id at hand everything is asked for at once.
			const first = known === undefined ? api.tasks.byRef(this.ref) : api.tasks.get(known);
			const id = known ?? (await first).id;
			const [task, comments, activity, counts] = await Promise.all([
				first,
				api.comments.list(id),
				api.activity.list(id),
				loadCounts(id)
			]);
			if (mine !== this.#loads || this.#closed) return;
			// Something was changed since: this answer may be older than what is on the screen.
			if (this.#pending > 0 || changes !== this.#changes) return this.refresh();
			this.#apply(task);
			this.#comments = comments;
			this.#activity = activity;
			this.#counts = counts;
			this.#error = null;
		} catch (e) {
			if (mine !== this.#loads || this.#closed) return;
			if (this.#task && isApiError(e, 'not_found')) this.#deleted = true;
			// A failed refresh keeps what is there; the next event or reconnect tries again.
			else if (!this.#task) this.#error = e;
		}
	}

	#apply(task: Task) {
		tasks.setDetail(task);
		for (const t of [...task.blocked_by, ...task.blocks]) if (!isRestricted(t)) tasks.set(t);
		this.#task = task;
	}

	/**
	 * Run a change after the ones before it. An answer with the task is taken over unless another
	 * change is waiting. A failure is told to the user and gives `undefined`, unless `onerror`
	 * returns true (handled in place).
	 */
	async change<T>(
		run: () => Promise<T>,
		opts: { undo?: () => void; onerror?: (e: unknown) => boolean } = {}
	): Promise<T | undefined> {
		this.#pending++;
		this.#changes++;
		const turn = this.#queue.then(run);
		this.#queue = turn.catch(() => undefined);
		try {
			const result = await turn;
			this.#pending--;
			if (this.#pending === 0 && isTask(result) && result.id === this.#task?.id)
				this.#apply(result);
			return result;
		} catch (e) {
			this.#pending--;
			opts.undo?.();
			if (!opts.onerror?.(e)) toast.error(e);
			return undefined;
		} finally {
			this.#changes++;
			// The live event does this too, but only while the connection is up.
			this.refresh();
		}
	}

	/** `PATCH` the task; `optimistic` are the summary fields to show at once. True when saved. */
	async update(data: TaskUpdate, optimistic: Partial<TaskSummary> = {}): Promise<boolean> {
		const id = this.#task?.id;
		if (id === undefined) return false;
		const undoCache = tasks.patch(id, optimistic);
		const before = this.#task!;
		if (data.description !== undefined) this.#task = { ...before, description: data.description };
		const saved = await this.change(() => api.tasks.update(id, data), {
			undo: () => {
				undoCache();
				if (data.description !== undefined && this.#task)
					this.#task = { ...this.#task, description: before.description };
			}
		});
		return saved !== undefined;
	}

	/** Watch the task, or stop it; shown at once. */
	async watch(on: boolean): Promise<void> {
		const before = this.#task;
		const me = session.user;
		if (!before || !me) return;
		const others = before.watchers.filter((u) => u.id !== me.id);
		this.#task = {
			...before,
			watching: on,
			watch_reason: on ? 'manual' : null,
			watchers: on ? [...others, me] : others
		};
		const { watching, watch_reason, watchers } = before;
		await this.change(() => (on ? api.tasks.watch(before.id) : api.tasks.unwatch(before.id)), {
			undo: () => {
				if (this.#task) this.#task = { ...this.#task, watching, watch_reason, watchers };
			}
		});
	}

	// ── files ──

	addAttachment(a: Attachment) {
		const task = this.#task;
		if (task && !task.attachments.some((x) => x.id === a.id))
			this.#task = { ...task, attachments: [...task.attachments, a] };
	}

	async removeAttachment(id: Id): Promise<void> {
		const before = this.#task;
		if (!before) return;
		this.#task = { ...before, attachments: before.attachments.filter((a) => a.id !== id) };
		await this.change(() => api.attachments.remove(id), {
			undo: () => {
				if (this.#task) this.#task = { ...this.#task, attachments: before.attachments };
			}
		});
	}

	// ── comments: shown at once, the history follows with the refresh ──

	async addComment(body: string): Promise<boolean> {
		const id = this.#task?.id;
		if (id === undefined) return false;
		const c = await this.change(() => api.comments.create(id, body));
		if (!c) return false;
		if (!this.#comments?.some((x) => x.id === c.id))
			this.#comments = [...(this.#comments ?? []), c];
		return true;
	}

	async editComment(id: Id, body: string): Promise<boolean> {
		const c = await this.change(() => api.comments.update(id, body));
		if (!c) return false;
		this.#comments = (this.#comments ?? []).map((x) => (x.id === id ? c : x));
		return true;
	}

	async removeComment(id: Id): Promise<boolean> {
		const before = this.#comments;
		this.#comments = (before ?? []).filter((x) => x.id !== id);
		const done = await this.change(() => api.comments.remove(id).then(() => true), {
			undo: () => (this.#comments = before)
		});
		return done === true;
	}
}

function isTask(v: unknown): v is Task {
	return typeof v === 'object' && v !== null && 'blocked_by' in v && 'description' in v;
}

function fresh(list: readonly TaskLink[] | undefined): TaskLink[] {
	return (list ?? []).map((t) => (isRestricted(t) ? t : (tasks.get(t.id) ?? t)));
}

/** The panel must open even when one of these lists does not answer. */
async function loadCounts(id: Id): Promise<SectionCounts> {
	const size = (p: Promise<unknown[]>) => p.then((l) => l.length).catch(() => 0);
	const [shopping, decisions, commissions] = await Promise.all([
		size(api.shopping.list(id)),
		size(api.decisions.list(id)),
		size(api.commissions.list(id, { includeSubtasks: true }))
	]);
	return { shopping, decisions, commissions };
}
