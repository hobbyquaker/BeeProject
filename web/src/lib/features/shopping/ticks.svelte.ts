/**
 * Ticking off in the shop, with or without a connection (item 102). Every tick is written down on the
 * device first and then sent, so none is lost when the line is bad or iOS closes the app. What
 * could not be sent goes out as soon as there is a connection again, in the order it was made.
 * iOS has no Background Sync: it is the open app that sends, not the service worker.
 *
 * If somebody else changed the thing meanwhile, the later change counts (`settle` in logic.ts). A
 * tick that did not count stays in `ticks.problems` until somebody has seen it.
 */
import { api, isApiError, isUnreachable, serverNow, type Id, type ShoppingItem } from '$lib/api';
import { kept } from '$lib/stores/kept';
import { toast } from '$lib/stores/toasts.svelte';
import { settle, type PendingTick } from './logic';
import { t } from './messages';

export interface TickProblem {
	id: Id;
	projectId: Id;
	name: string;
	/** `gone`: not on the list any more; `later`: changed by somebody after that. */
	reason: 'gone' | 'later' | 'forbidden' | 'failed';
}

/** A line that hangs counts as none. */
const TIMEOUT = 8000;
const RETRY = 15_000;

const PENDING = 'ticks';
const PROBLEMS = 'problems';
let pending = $state.raw<PendingTick[]>(kept.unsent(PENDING) ?? []);
let problems = $state.raw<TickProblem[]>(kept.unsent(PROBLEMS) ?? []);
/** Something could not be sent and waits for a better line. */
let waiting = $state(false);
kept.onChange(() => {
	pending = kept.unsent(PENDING) ?? [];
	problems = kept.unsent(PROBLEMS) ?? [];
});

const sending = new Map<Id, Promise<boolean>>();
const listeners = new Set<(item: ShoppingItem) => void>();
let lists = 0;
let flushing: Promise<void> | null = null;
let timer: ReturnType<typeof setTimeout> | undefined;

const get = (id: Id) => pending.find((p) => p.id === id);

/** `false`: this browser stores nothing (any more), and only this tab knows the ticks. */
let stored = true;
/** Starts from what is stored, which another tab may have changed. */
function store(change: (list: PendingTick[]) => PendingTick[]) {
	pending = change((stored && kept.unsent<PendingTick[]>(PENDING)) || pending);
	stored = kept.keepUnsent(PENDING, pending);
}
const put = (tick: PendingTick) => store((l) => [...l.filter((p) => p.id !== tick.id), tick]);
const drop = (id: Id) => store((l) => l.filter((p) => p.id !== id));

function fail(tick: PendingTick, reason: TickProblem['reason']) {
	drop(tick.id);
	const { id, projectId, name } = tick;
	problems = [...problems.filter((p) => p.id !== id), { id, projectId, name, reason }];
	kept.keepUnsent(PROBLEMS, problems);
	// The list shows it. Somewhere else this is the first one hears of it.
	if (lists === 0) toast.error(`${t('sync.problems')}: ${t(`sync.${reason}`, { name })}`);
}

const reasonOf = (e: unknown): TickProblem['reason'] =>
	isApiError(e, 'not_found') ? 'gone' : isApiError(e, 'forbidden') ? 'forbidden' : 'failed';

function saved(item: ShoppingItem) {
	for (const f of listeners) f(item);
}

/** Try again after a while: a hanging line gives no sign when it is better. */
function later() {
	waiting = true;
	clearTimeout(timer);
	timer = setTimeout(() => void ticks.flush(), RETRY);
}

/** `true` when it is saved, `false` when it has to wait. Throws when the server refuses. */
async function sendNow(id: Id): Promise<boolean> {
	for (let tick = get(id); tick; tick = get(id)) {
		// It may arrive although no answer comes back.
		if (!tick.tried && navigator.onLine) put((tick = { ...tick, tried: true }));
		let item: ShoppingItem;
		try {
			const signal = AbortSignal.timeout(TIMEOUT);
			item = await api.shopping.update(id, { state: tick.state }, { signal });
		} catch (e) {
			if (isUnreachable(e)) {
				later();
				return false;
			}
			// Signed out by the server: the tick waits for its owner to come back.
			if (!isApiError(e, 'unauthorized')) drop(id);
			throw e;
		}
		// Changed again meanwhile: once more, with that.
		if ((get(id)?.at ?? tick.at) !== tick.at) continue;
		saved(item);
		drop(id);
	}
	return true;
}

function send(id: Id): Promise<boolean> {
	let run = sending.get(id);
	if (!run) sending.set(id, (run = sendNow(id).finally(() => sending.delete(id))));
	return run;
}

async function flushNow(): Promise<void> {
	const now = new Map<Id, ShoppingItem[]>();
	for (const old of [...pending].sort((a, b) => a.at - b.at)) {
		const { id, projectId } = old;
		if (sending.has(id)) continue;
		try {
			if (!now.has(projectId)) {
				const signal = AbortSignal.timeout(TIMEOUT);
				const { groups } = await api.shopping.overview(projectId, { signal });
				now.set(
					projectId,
					groups.flatMap((g) => g.items)
				);
			}
			const tick = get(id);
			if (!tick || sending.has(id)) continue;
			const item = now.get(projectId)!.find((i) => i.id === id);
			const what = settle(tick, item, serverNow() - Date.now());
			if (what === 'send') {
				if (!(await send(id))) return;
			} else {
				if (item) saved(item);
				if (what === 'same') drop(id);
				else fail(tick, what);
			}
		} catch (e) {
			if (isUnreachable(e)) return later();
			if (isApiError(e, 'unauthorized')) return;
			// `send` has already dropped a refused one.
			fail(old, reasonOf(e));
		}
	}
	waiting = false;
}

/** One tab at a time, where the browser can say so; twice would do no harm. */
const alone = (run: () => Promise<void>): Promise<void> =>
	navigator.locks ? navigator.locks.request('bee-ticks', run) : run();

export const ticks = {
	get pending(): readonly PendingTick[] {
		return pending;
	},
	get problems(): readonly TickProblem[] {
		return problems;
	},
	/** Something waits although the line looks fine. */
	get waiting(): boolean {
		return waiting && pending.length > 0;
	},
	/** Tick off or take it back. Shown at once through `pending`; throws when the server refuses. */
	async set(item: ShoppingItem, projectId: Id, state: PendingTick['state']): Promise<void> {
		const old = get(item.id);
		// Taken back before it ever left the device: nothing has happened.
		if (old && !old.tried && old.base === state) return drop(item.id);
		put({
			id: item.id,
			projectId,
			name: item.name,
			state,
			base: old?.base ?? item.state,
			at: Math.max(Date.now(), (old?.at ?? 0) + 1),
			tried: old?.tried ?? false
		});
		await send(item.id);
	},
	/** The state was set in another way: a tick from before does not count any more. */
	forget(id: Id) {
		if (get(id)) drop(id);
	},
	/** Send what has waited. Called when there is a connection (again). */
	flush(): Promise<void> {
		clearTimeout(timer);
		if (pending.length === 0) return Promise.resolve();
		return (flushing ??= alone(flushNow).finally(() => (flushing = null)));
	},
	dismiss(projectId: Id) {
		problems = problems.filter((p) => p.projectId !== projectId);
		kept.keepUnsent(PROBLEMS, problems);
	},
	/** Follow what is saved, with the item as it is on the server; returns the unsubscribe function. */
	onSaved(run: (item: ShoppingItem) => void): () => void {
		listeners.add(run);
		return () => listeners.delete(run);
	},
	/** A list is on the screen and shows the problems; returns the cleanup. */
	shown(): () => void {
		lists++;
		return () => lists--;
	}
};

/** The views that work without a connection. */
export const worksOffline = (pathname: string): boolean =>
	/^\/[mp]\/[^/]+\/shopping\/?$/.test(pathname);
