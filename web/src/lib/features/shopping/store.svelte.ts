/**
 * The data behind the shopping views: loading, optimistic changes and live updates, without any
 * markup, so the desktop components and the phone layout (task 23) share it.
 *
 *   const shop = new ProjectShopping(project.id);   // or new TaskShopping(task.id)
 *   $effect(() => shop.connect());                  // loads, follows live updates, cleans up
 *   shop.groups, shop.headline, shop.loaded, shop.error
 *   await shop.setState(item, 'bought');            // shows at once, rolled back on error
 *
 * The project's list also works without a connection: it shows what was last seen (`stores/kept`), and
 * its ticks wait on the device (`ticks.svelte.ts`).
 *
 * The changing methods throw the `ApiError` after rolling back; `attempt` turns it into a toast.
 */
import {
	api,
	type Id,
	type ShoppingGroup,
	type ShoppingItem,
	type ShoppingItemCreate,
	type ShoppingItemUpdate,
	type ShoppingState,
	isUnreachable
} from '$lib/api';
import { kept } from '$lib/stores/kept';
import { live } from '$lib/stores/live.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { applied, beforeId, headline, sum, withTicks } from './logic';
import { ticks } from './ticks.svelte';

/** A burst of events (each change sends two) becomes one request. */
const DEBOUNCE = 150;

abstract class ShoppingData {
	loaded = $state(false);
	/** Why the first load failed; later failures keep what is shown. */
	error = $state<unknown>(null);

	/** Counts local changes: an answer requested before one of them is stale. */
	#revision = 0;
	#running = 0;
	#timer: ReturnType<typeof setTimeout> | undefined;
	#request: AbortController | undefined;

	/** Fetch, and return the function that takes the answer over. */
	protected abstract fetch(signal: AbortSignal): Promise<() => void>;
	protected abstract listen(): (() => void)[];
	abstract find(id: Id): ShoppingItem | undefined;
	protected abstract replace(item: ShoppingItem): void;
	protected abstract drop(id: Id): void;
	protected abstract insert(item: ShoppingItem): void;
	/** Show what this device has kept; `false` when there is nothing. */
	protected restore(): boolean {
		return false;
	}

	/** Load and follow live updates; returns the cleanup, made for `$effect`. */
	connect(): () => void {
		const off = [
			...this.listen(),
			live.onReconnect(() => this.refresh()),
			ticks.onSaved((i) => this.#arrived(i))
		];
		void this.load();
		return () => {
			for (const f of off) f();
			clearTimeout(this.#timer);
			this.#request?.abort();
		};
	}

	/** A tick has reached the server: an answer on its way may not know it yet. */
	#arrived(item: ShoppingItem) {
		if (!this.find(item.id)) return;
		this.#revision++;
		this.replace(item);
		this.refresh();
	}

	load(): Promise<void> {
		const ask = this.#ask();
		return this.loaded ? ask : kept.meanwhile(ask, () => this.#restored());
	}
	#restored(): boolean {
		if (!this.loaded && this.restore()) {
			this.loaded = true;
			this.error = null;
		}
		return this.loaded;
	}
	async #ask(): Promise<void> {
		clearTimeout(this.#timer);
		this.#request?.abort();
		const request = (this.#request = new AbortController());
		const revision = this.#revision;
		try {
			const take = await this.fetch(request.signal);
			if (request.signal.aborted) return;
			// Changed here in the meantime: this answer may not know it yet, so ask again.
			if (revision !== this.#revision || this.#running > 0) return this.refresh();
			take();
			this.loaded = true;
			this.error = null;
		} catch (e) {
			if (request.signal.aborted || this.loaded) return;
			if (!isUnreachable(e) || !this.#restored()) this.error = e;
		}
	}

	/** Load again soon. While a change is on its way it waits for the answer. */
	refresh(): void {
		clearTimeout(this.#timer);
		if (this.#running > 0) return;
		this.#timer = setTimeout(() => void this.load(), DEBOUNCE);
	}

	protected async change<R>(run: () => Promise<R>): Promise<R> {
		this.#revision++;
		this.#running++;
		try {
			return await run();
		} finally {
			this.#revision++;
			this.#running--;
			// Totals, order and what others did meanwhile come from the server.
			this.refresh();
		}
	}

	async update(item: ShoppingItem, data: ShoppingItemUpdate): Promise<void> {
		if (Object.keys(data).length === 0) return;
		const old = this.find(item.id) ?? item;
		this.replace(applied(old, data));
		await this.change(async () => {
			try {
				const saved = await api.shopping.update(item.id, data);
				if (data.state) ticks.forget(item.id);
				this.replace(saved);
			} catch (e) {
				this.replace(old);
				throw e;
			}
		});
	}

	setState(item: ShoppingItem, state: ShoppingState): Promise<void> {
		return this.update(item, { state });
	}

	async add(taskId: Id, data: ShoppingItemCreate): Promise<ShoppingItem> {
		return this.change(async () => {
			const item = await api.shopping.create(taskId, data);
			this.insert(item);
			return item;
		});
	}

	/** Remove an item; the returned function brings it back at its old place (as a new item). */
	async remove(item: ShoppingItem): Promise<() => Promise<void>> {
		const next = this.after(item);
		this.drop(item.id);
		await this.change(async () => {
			try {
				await api.shopping.remove(item.id);
			} catch (e) {
				this.insert(item);
				throw e;
			}
		});
		return () =>
			this.change(async () => {
				const { name, url, vendor, quantity, unit_price_cents, note, state } = item;
				const back = await api.shopping.create(item.task_id, {
					name,
					url,
					vendor,
					quantity,
					unit_price_cents,
					note,
					state
				});
				if (next !== null) await api.shopping.move(back.id, next).catch(() => {});
			});
	}

	/** The id of the item after this one in its task's list. */
	protected abstract after(item: ShoppingItem): Id | null;
}

const byPosition = (a: ShoppingItem, b: ShoppingItem) => a.position - b.position || a.id - b.id;

/** The shopping list of one task. */
export class TaskShopping extends ShoppingData {
	items = $state.raw<ShoppingItem[]>([]);
	open = $derived(sum(this.items, 'open'));
	ordered = $derived(sum(this.items, 'ordered'));
	bought = $derived(sum(this.items, 'bought'));

	constructor(readonly taskId: Id) {
		super();
	}

	protected async fetch(signal: AbortSignal) {
		const list = await api.shopping.list(this.taskId, { signal });
		return () => (this.items = list);
	}
	protected listen() {
		return [
			live.on('task.detail_changed', (e) => {
				if (e.task_id === this.taskId) this.refresh();
			})
		];
	}
	find(id: Id) {
		return this.items.find((i) => i.id === id);
	}
	protected replace(item: ShoppingItem) {
		this.items = this.items.map((i) => (i.id === item.id ? item : i));
	}
	protected drop(id: Id) {
		this.items = this.items.filter((i) => i.id !== id);
	}
	protected insert(item: ShoppingItem) {
		this.items = [...this.items.filter((i) => i.id !== item.id), item].sort(byPosition);
	}
	protected after(item: ShoppingItem) {
		return beforeId(this.items, item.id);
	}

	/** Put the list into this order after the item with `id` was moved. */
	async reorder(items: ShoppingItem[], id: Id): Promise<void> {
		const old = this.items;
		if (items.every((x, i) => x.id === old[i]?.id)) return;
		this.items = items;
		await this.change(async () => {
			try {
				const moved = await api.shopping.move(id, beforeId(items, id));
				this.replace(moved);
			} catch (e) {
				this.items = old;
				throw e;
			}
		});
	}
}

/** Everything to buy in a project, by task in the todo order. Filter it with `filterGroups`. */
export class ProjectShopping extends ShoppingData {
	/** As the server has it; `groups` with what still has to be sent. */
	#saved = $state.raw<ShoppingGroup[]>([]);
	groups = $derived(withTicks(this.#saved, ticks.pending));
	items = $derived(this.groups.flatMap((g) => g.items));
	headline = $derived(headline(this.groups));

	constructor(readonly projectId: Id) {
		super();
	}

	protected async fetch(signal: AbortSignal) {
		const o = await api.shopping.overview(this.projectId, { signal });
		return () => {
			this.#take(o.groups);
			kept.keepShopping(this.projectId, o.groups);
		};
	}
	#take(groups: ShoppingGroup[]) {
		this.#saved = groups;
		tasks.setMany(groups.map((g) => g.task));
		// For "Parent: Subtask" wherever a task of the list is named.
		tasks.setMany(groups.flatMap((g) => (g.parent ? [g.parent] : [])));
	}
	protected override restore() {
		const groups = kept.shopping(this.projectId);
		if (groups) this.#take(groups);
		return groups !== null;
	}
	override connect() {
		const off = [ticks.shown(), super.connect()];
		return () => {
			for (const f of off) f();
		};
	}
	/** Ticking also works without a connection, ordering does not. */
	override setState(item: ShoppingItem, state: ShoppingState): Promise<void> {
		if (state === 'ordered') return super.setState(item, state);
		return this.change(() => ticks.set(this.find(item.id) ?? item, this.projectId, state));
	}
	protected listen() {
		// Any task change may move a group: a priority, a blocker that is done, a status.
		const mine = (e: { project_id: Id }) => {
			if (e.project_id === this.projectId) this.refresh();
		};
		return [
			live.on('task.created', mine),
			live.on('task.updated', mine),
			live.on('task.deleted', mine),
			live.on('task.detail_changed', mine),
			live.on('project.updated', mine)
		];
	}
	find(id: Id) {
		return this.items.find((i) => i.id === id);
	}
	#patch(taskId: Id, change: (items: ShoppingItem[]) => ShoppingItem[]) {
		this.#saved = this.#saved.map((g) =>
			g.task.id === taskId ? { ...g, items: change(g.items) } : g
		);
	}
	protected replace(item: ShoppingItem) {
		this.#patch(item.task_id, (list) => list.map((i) => (i.id === item.id ? item : i)));
	}
	protected drop(id: Id) {
		const item = this.find(id);
		if (item) this.#patch(item.task_id, (list) => list.filter((i) => i.id !== id));
	}
	/** A task without a group so far gets one with the reload that follows every change. */
	protected insert(item: ShoppingItem) {
		this.#patch(item.task_id, (list) =>
			[...list.filter((i) => i.id !== item.id), item].sort(byPosition)
		);
	}
	protected after(item: ShoppingItem) {
		const g = this.groups.find((x) => x.task.id === item.task_id);
		return g ? beforeId(g.items, item.id) : null;
	}
}

/** Run a change and show its error as a toast; `true` when it worked. */
export async function attempt(change: Promise<unknown>): Promise<boolean> {
	try {
		await change;
		return true;
	} catch (e) {
		toast.error(e);
		return false;
	}
}
