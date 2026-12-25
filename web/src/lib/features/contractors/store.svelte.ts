/**
 * The data behind the booking views: loading, changes and live updates, without any markup, so
 * the desktop components and the phone layout (task 23) share it.
 *
 *   const store = new TaskCommissions(taskId);   // or new ProjectCommissions(projectId)
 *   $effect(() => store.connect());              // loads, follows live updates, cleans up
 *   await store.update(c, { state: 'done' });    // resolves when the view shows it; throws ApiError
 *
 * `attempt` turns an error into a toast.
 */
import {
	api,
	type Commission,
	type CommissionCreate,
	type CommissionOverview,
	type CommissionUpdate,
	type Contractor,
	type ContractorCreate,
	type ContractorUpdate,
	type Id,
	isApiError,
	type Payment,
	type PaymentCreate,
	type PaymentUpdate,
	type ProjectCosts
} from '$lib/api';
import { live } from '$lib/stores/live.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { onAddressBookChanged } from './changed';
import { suggestions } from './suggestions.svelte';

/** A burst of events (each change sends two) becomes one request. */
const DEBOUNCE = 150;

abstract class LiveData {
	loaded = $state(false);
	/** Why the first load failed; later failures keep what is shown. */
	error = $state<unknown>(null);
	#timer: ReturnType<typeof setTimeout> | undefined;
	#request: AbortController | undefined;

	/** Fetch, and return the function that takes the answer over. */
	protected abstract fetch(signal: AbortSignal): Promise<() => void>;
	protected abstract listen(): (() => void)[];

	/** Load and follow live updates; returns the cleanup, made for `$effect`. */
	connect(): () => void {
		const off = [...this.listen(), live.onReconnect(() => this.refresh())];
		void this.load();
		return () => {
			for (const f of off) f();
			clearTimeout(this.#timer);
			this.#request?.abort();
		};
	}

	/** Load now. A request that is still running is dropped: its answer may be older. */
	async load(): Promise<void> {
		clearTimeout(this.#timer);
		this.#request?.abort();
		const request = (this.#request = new AbortController());
		try {
			const take = await this.fetch(request.signal);
			if (request.signal.aborted) return;
			take();
			this.loaded = true;
			this.error = null;
		} catch (e) {
			if (!request.signal.aborted && !this.loaded) this.error = e;
		}
	}

	refresh(): void {
		clearTimeout(this.#timer);
		this.#timer = setTimeout(() => void this.load(), DEBOUNCE);
	}

	protected async change<R>(run: () => Promise<R>): Promise<R> {
		try {
			return await run();
		} finally {
			// Also after an error: a part of it may have worked.
			await this.load();
		}
	}
}

async function removePayment(id: Id): Promise<void> {
	try {
		await api.commissions.removePayment(id);
	} catch (e) {
		if (!isApiError(e, 'not_found')) throw e;
	}
}

/** The changes the task's section and the overview have in common. */
export abstract class CommissionData extends LiveData {
	/** All bookings of a task, for "the other offers". */
	abstract ofTask(taskId: Id): readonly Commission[];

	/** `quiet`: nothing suggests itself, as the task was made for it or it is an undo. */
	async add(
		taskId: Id,
		data: CommissionCreate,
		{ quiet = false }: { quiet?: boolean } = {}
	): Promise<Commission> {
		const c = await this.change(() => api.commissions.create(taskId, data));
		if (!quiet) suggestions.consider(null, c, this.ofTask(taskId), tasks.get(taskId));
		return c;
	}

	async update(c: Commission, data: CommissionUpdate): Promise<Commission> {
		if (Object.keys(data).length === 0) return c;
		const now = await this.change(() => api.commissions.update(c.id, data));
		suggestions.consider(c, now, this.ofTask(c.task_id), tasks.get(c.task_id));
		return now;
	}
	/** Put bookings to another task of the project, in this order, with another title if given. */
	move(
		list: readonly Commission[],
		taskId: Id,
		titleFor?: (c: Commission) => string
	): Promise<void> {
		return this.change(async () => {
			for (const c of list) {
				const title = titleFor ? { title: titleFor(c) } : {};
				await api.commissions.update(c.id, { task_id: taskId, ...title });
			}
		});
	}

	pay(c: Commission, list: readonly PaymentCreate[]): Promise<Payment[]> {
		return this.change(async () => {
			const out: Payment[] = [];
			for (const { amount_cents, date, note } of list)
				out.push(await api.commissions.pay(c.id, { amount_cents, date, note }));
			return out;
		});
	}
	updatePayment(p: Payment, data: PaymentUpdate): Promise<Payment> {
		return this.change(() => api.commissions.updatePayment(p.id, data));
	}
	/** Remove payments; one that somebody else has removed meanwhile is fine. */
	unpay(ids: readonly Id[]): Promise<void> {
		return this.change(async () => {
			for (const id of ids) await removePayment(id);
		});
	}

	reject(list: readonly Commission[]): Promise<void> {
		return this.change(async () => {
			for (const c of list) await api.commissions.update(c.id, { state: 'rejected' });
		});
	}

	/**
	 * Put these back to how they were (undo), without the payment that the change added. Other
	 * payments are left alone: somebody may have entered one meanwhile.
	 */
	restore(list: readonly Commission[], added?: Id): Promise<void> {
		return this.change(async () => {
			if (added !== undefined) await removePayment(added);
			for (const { id, state, final_cents, quote_cents } of list)
				await api.commissions.update(id, { state, final_cents, quote_cents });
		});
	}

	/** Delete; the returned function creates it again (as a new entry at the end). */
	async remove(c: Commission): Promise<() => Promise<unknown>> {
		await this.change(() => api.commissions.remove(c.id));
		const { title, state, quote_cents, final_cents, note } = c;
		const { appointment_start, appointment_end } = c;
		const { appointment_start_time, appointment_end_time } = c;
		return async () => {
			const data = {
				title,
				contractor_id: c.contractor?.id ?? null,
				state,
				quote_cents,
				final_cents,
				appointment_start,
				appointment_end,
				appointment_start_time,
				appointment_end_time,
				note
			};
			const again = await this.add(c.task_id, data, { quiet: true });
			if (c.payments.length > 0) await this.pay(again, c.payments);
		};
	}
}

/** The bookings of one task, and those of its subtasks to look at. */
export class TaskCommissionData extends CommissionData {
	list = $state.raw<Commission[]>([]);
	below = $state.raw<Commission[]>([]);

	constructor(readonly taskId: Id) {
		super();
	}
	protected async fetch(signal: AbortSignal) {
		const all = await api.commissions.list(this.taskId, { includeSubtasks: true, signal });
		return () => {
			this.list = all.filter((c) => c.task_id === this.taskId);
			this.below = all.filter((c) => c.task_id !== this.taskId);
		};
	}
	protected listen() {
		return [
			live.on('task.detail_changed', (e) => {
				if (e.task_id === this.taskId || this.#isBelow(e.task_id)) this.refresh();
			}),
			live.on('task.deleted', (e) => {
				if (e.parent_id === this.taskId) this.refresh();
			})
		];
	}
	#isBelow(id: Id): boolean {
		return tasks.get(id)?.parent_id === this.taskId || this.below.some((c) => c.task_id === id);
	}
	ofTask() {
		return this.list;
	}
}

/** The project's bookings and its costs. */
export class ProjectCommissionData extends CommissionData {
	overview = $state.raw<CommissionOverview | null>(null);
	costs = $state.raw<ProjectCosts | null>(null);

	constructor(readonly projectId: Id) {
		super();
	}
	protected async fetch(signal: AbortSignal) {
		const [overview, costs] = await Promise.all([
			api.commissions.overview(this.projectId, { signal }),
			api.projects.costs(this.projectId, { signal })
		]);
		return () => {
			this.overview = overview;
			this.costs = costs;
			tasks.setMany(overview.groups.map((g) => g.task));
			tasks.setMany(overview.groups.flatMap((g) => (g.parent ? [g.parent] : [])));
		};
	}
	protected listen() {
		// Any task change may move something: a priority, a status, the shopping list's sums.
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
	ofTask(taskId: Id) {
		return this.overview?.groups.find((g) => g.task.id === taskId)?.commissions ?? [];
	}
}

/** The address book of the whole instance. */
export class AddressBook extends LiveData {
	list = $state.raw<Contractor[]>([]);

	protected async fetch(signal: AbortSignal) {
		const list = await api.contractors.list({ signal });
		return () => (this.list = list);
	}
	protected listen() {
		// A changed entry announces itself only through the tasks that use it.
		const again = () => this.refresh();
		return [live.on('task.detail_changed', again), onAddressBookChanged(again)];
	}
	add(data: ContractorCreate): Promise<Contractor> {
		return this.change(() => api.contractors.create(data));
	}
	async update(id: Id, data: ContractorUpdate): Promise<void> {
		await this.change(() => api.contractors.update(id, data));
	}
	async remove(id: Id): Promise<void> {
		await this.change(() => api.contractors.remove(id));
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
