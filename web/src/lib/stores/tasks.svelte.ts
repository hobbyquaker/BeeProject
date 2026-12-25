/**
 * The task cache: every `TaskSummary` the app has seen, by id. Views put what they fetch into
 * it and render from it, so a live event or an edit in one view shows up in all of them.
 *
 *   await tasks.loadProject(project.id);              // board, timeline: everything of a project
 *   const cards = $derived(tasks.inProject(project.id).filter((t) => t.parent_id === null));
 *   tasks.setMany(todo.next.map((n) => n.task));      // lists from other endpoints
 *   const undo = tasks.patch(id, { status_id });      // optimistic; call undo() on failure
 */
import { SvelteMap } from 'svelte/reactivity';
import { api, type Id, type Task, type TaskSummary, type TaskUpdate } from '$lib/api';

const byId = new SvelteMap<Id, TaskSummary>();
const loadedProjects = new SvelteMap<Id, boolean>();
const pending = new Map<Id, Promise<void>>();
/** Parents that were asked for one by one (once each), see `parentOf`. */
const askedParents = new Map<Id, Promise<void>>();

function fetchParent(id: Id): Promise<void> {
	let asked = askedParents.get(id);
	if (!asked) {
		asked = byId.has(id)
			? Promise.resolve()
			: api.tasks
					.get(id)
					.then((parent) => tasks.set(parent))
					.catch(() => {}); // gone or not visible: the subtask shows its own title
		askedParents.set(id, asked);
	}
	return asked;
}

/** Reduce a `Task` (detail) to the summary fields, so the cache holds one shape. */
function summary(t: TaskSummary): TaskSummary {
	const d = t as Partial<Task>;
	if (d.subtasks === undefined && d.description === undefined) return t;
	const {
		description: _d,
		created_by: _c,
		parent: _p,
		subtasks: _s,
		blocked_by: _b,
		blocks: _k,
		depends_on_options: _o,
		depends_on_decisions: _q,
		attachments: _a,
		watching: _w,
		watch_reason: _r,
		watchers: _u,
		...rest
	} = t as Task;
	return rest;
}

export const tasks = {
	get(id: Id): TaskSummary | undefined {
		return byId.get(id);
	},
	byRef(ref: string): TaskSummary | undefined {
		for (const t of byId.values()) if (t.ref === ref) return t;
		return undefined;
	},
	/** All cached tasks of a project (tasks and subtasks), by position. */
	inProject(projectId: Id): TaskSummary[] {
		const out: TaskSummary[] = [];
		for (const t of byId.values()) if (t.project_id === projectId) out.push(t);
		return out.sort((a, b) => a.position - b.position || a.id - b.id);
	},
	/** The cached subtasks of a task, by position. */
	subtasksOf(parentId: Id): TaskSummary[] {
		const out: TaskSummary[] = [];
		for (const t of byId.values()) if (t.parent_id === parentId) out.push(t);
		return out.sort((a, b) => a.position - b.position || a.id - b.id);
	},
	/**
	 * The parent of a subtask, for "Parent: Subtask" (roadmap item 47). Lists from other
	 * endpoints (search, notifications, dependencies across projects) carry a subtask without
	 * its parent: then it is fetched once and the caller's `$derived` runs again when it is here.
	 */
	parentOf(task: { parent_id?: Id | null }): TaskSummary | undefined {
		const id = task.parent_id;
		if (id === null || id === undefined) return undefined;
		const cached = byId.get(id);
		if (cached || askedParents.has(id)) return cached;
		// Later, not now: this is called while a view renders.
		queueMicrotask(() => void fetchParent(id));
		return undefined;
	},
	/** Have the parents of these tasks in the cache before a list of them is built. */
	async ensureParents(list: readonly { parent_id?: Id | null }[]): Promise<void> {
		const missing = new Set<Id>();
		for (const t of list) if (t.parent_id && !byId.has(t.parent_id)) missing.add(t.parent_id);
		await Promise.all([...missing].map(fetchParent));
	},
	/** True once `loadProject` has filled the cache for this project. */
	isLoaded(projectId: Id): boolean {
		return loadedProjects.get(projectId) === true;
	},
	/**
	 * Insert or replace. Idempotent: an older copy (by `updated_at`) never overwrites a newer
	 * one, so late responses and replayed events are harmless.
	 */
	set(task: TaskSummary) {
		const t = summary(task);
		const old = byId.get(t.id);
		if (old && old.updated_at > t.updated_at) return;
		byId.set(t.id, t);
	},
	setMany(list: readonly TaskSummary[]) {
		for (const t of list) tasks.set(t);
	},
	/** Put a detail response into the cache: the task, its parent and its subtasks. */
	setDetail(task: Task) {
		tasks.set(task);
		if (task.parent) tasks.set(task.parent);
		tasks.setMany(task.subtasks);
	},
	/** Change fields locally right away; returns a function that puts the old state back. */
	patch(id: Id, part: Partial<TaskSummary>): () => void {
		const old = byId.get(id);
		if (!old) return () => {};
		byId.set(id, { ...old, ...part });
		return () => {
			// Only roll back if nothing newer has arrived in the meantime.
			const now = byId.get(id);
			if (now && now.updated_at === old.updated_at) byId.set(id, old);
		};
	},
	/** `PATCH /tasks/{id}` with an optimistic local change of the same fields, rolled back on error. */
	async update(id: Id, data: TaskUpdate, optimistic: Partial<TaskSummary> = {}): Promise<Task> {
		const undo = tasks.patch(id, optimistic);
		try {
			const task = await api.tasks.update(id, data);
			tasks.setDetail(task);
			return task;
		} catch (e) {
			undo();
			throw e;
		}
	},
	/** Remove a task and its subtasks. */
	remove(id: Id) {
		byId.delete(id);
		for (const t of [...byId.values()]) if (t.parent_id === id) byId.delete(t.id);
	},
	/** Fetch all tasks and subtasks of a project and replace what the cache has for it. */
	loadProject(projectId: Id, opts: { force?: boolean } = {}): Promise<void> {
		const running = pending.get(projectId);
		if (running) return running;
		if (loadedProjects.get(projectId) && !opts.force) return Promise.resolve();
		const p = api.tasks
			.list(projectId, { includeSubtasks: true, includeDone: true })
			.then((list) => {
				const seen = new Set(list.map((t) => t.id));
				for (const t of [...byId.values()])
					if (t.project_id === projectId && !seen.has(t.id)) byId.delete(t.id);
				for (const t of list) byId.set(t.id, t);
				loadedProjects.set(projectId, true);
			})
			.finally(() => pending.delete(projectId));
		pending.set(projectId, p);
		return p;
	},
	/** The same for several projects: with one request as long as nothing is there yet. */
	async loadAll(projectIds: readonly Id[]): Promise<void> {
		const missing = projectIds.filter((id) => !loadedProjects.get(id));
		if (missing.length < 2 || missing.some((id) => pending.has(id))) {
			await Promise.all(missing.map((id) => tasks.loadProject(id)));
			return;
		}
		const p = api.tasks.listAll({ includeSubtasks: true, includeDone: true }).then((list) => {
			const asked = new Set(missing);
			const seen = new Set(list.map((t) => t.id));
			for (const t of [...byId.values()])
				if (asked.has(t.project_id) && !seen.has(t.id)) byId.delete(t.id);
			for (const t of list) if (asked.has(t.project_id)) byId.set(t.id, t);
			for (const id of missing) loadedProjects.set(id, true);
		});
		for (const id of missing) {
			const mine = p.finally(() => pending.delete(id));
			mine.catch(() => {}); // told below; here only for who asks for one of them meanwhile
			pending.set(id, mine);
		}
		await p;
	},
	/** Refetch every project that was loaded (after a reconnect: events may have been missed). */
	async reloadLoaded(): Promise<void> {
		await Promise.allSettled(
			[...loadedProjects.keys()].map((id) => tasks.loadProject(id, { force: true }))
		);
	},
	removeProject(projectId: Id) {
		for (const t of [...byId.values()]) if (t.project_id === projectId) byId.delete(t.id);
		loadedProjects.delete(projectId);
	},
	reset() {
		byId.clear();
		loadedProjects.clear();
		pending.clear();
		askedParents.clear();
	}
};
