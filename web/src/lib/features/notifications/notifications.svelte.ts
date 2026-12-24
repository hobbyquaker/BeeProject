/**
 * The person's notifications, live. The bell connects it; the phone layout can do the same:
 *
 *   $effect(() => notifications.connect());
 *   notifications.items / .unread / .days
 *   notifications.open(n);  notifications.markRead(n.id);  notifications.markAllRead();
 */
import { api, type Notification } from '$lib/api';
import { toast } from '$lib/components/ui';
import { openTask } from '$lib/features/palette/open-task';
import { describe, type Part } from '$lib/features/task/activity';
import { fullTitle } from '$lib/features/task/title';
import { formatDay } from '$lib/i18n/index.svelte';
import { live } from '$lib/stores/live.svelte';
import { projects } from '$lib/stores/projects.svelte';
import { taskPanel } from '$lib/stores/taskPanel.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { t } from './messages';

export const LIMIT = 50;

let items = $state.raw<Notification[]>([]);
let unread = $state(0);
let loaded = $state(false);
let error = $state<unknown>(null);
let listOpen = $state(false);

/** The newest request for the list; answers to older ones are dropped. */
let request = 0;
/** Counts what changed here. An answer that was under way meanwhile is out of date: ask again. */
let changes = 0;
/** What the server has not confirmed yet; the list is not asked for before. */
const saving = new Set<Promise<void>>();

async function save(call: Promise<void>): Promise<void> {
	saving.add(call);
	try {
		await call;
	} finally {
		saving.delete(call);
	}
}

/** What happened to a watched task, in the words of its history. */
export function changeParts(n: Notification): Part[] {
	if (!n.activity) return [{ text: sentence(n), strong: false }];
	return describe({ ...n.activity, actor: n.actor }, projects.byId(n.task.project_id)?.currency);
}

export function sentence(n: Pick<Notification, 'kind' | 'actor'>, count = 1): string {
	return t(n.kind, { name: n.actor?.name ?? t('someone'), count });
}

export interface Row {
	/** The newest of them: what the row shows and opens. */
	n: Notification;
	/** More than one for comments of one person on one task in a row, and for changes. */
	ids: number[];
	/** All of them, newest first. */
	all: Notification[];
}

export interface Day {
	label: string;
	rows: Row[];
}

const sameTalk = (a: Notification, b: Notification) =>
	a.kind === 'commented' &&
	b.kind === 'commented' &&
	a.task.id === b.task.id &&
	a.actor?.id === b.actor?.id &&
	a.read === b.read;

/** A day's changes to a watched task are one row, whatever happened in between. */
const sameWatch = (a: Notification, b: Notification) =>
	a.kind === 'changed' && b.kind === 'changed' && a.task.id === b.task.id && a.read === b.read;

export function byDay(list: readonly Notification[]): Day[] {
	const days: Day[] = [];
	for (const n of list) {
		const label = formatDay(new Date(n.created_at));
		let day = days.at(-1);
		if (day?.label !== label) days.push((day = { label, rows: [] }));
		const last = day.rows.at(-1);
		const row = last && sameTalk(last.n, n) ? last : day.rows.find((r) => sameWatch(r.n, n));
		if (row) {
			row.ids.push(n.id);
			row.all.push(n);
		} else day.rows.push({ n, ids: [n.id], all: [n] });
	}
	return days;
}

// ── toasts: one at a time ──
let toastId: number | null = null;
let toastCount = 0;

/**
 * A burst (or a busy person at the other end) does not stack toasts: while one is on the screen
 * it only counts up.
 */
function announce(n: Notification) {
	// A subtask is named with its parent ("Gästezimmer: Wände streichen"), which may have to
	// be fetched first.
	const parentId = n.task.parent_id;
	if (parentId && !tasks.get(parentId)) void tasks.ensureParents([n.task]).then(() => show(n));
	else show(n);
}

function show(n: Notification) {
	if (listOpen || document.visibilityState === 'hidden') return;
	const name = fullTitle(n.task, n.task.parent_id ? tasks.get(n.task.parent_id) : null);
	const count = toastCount + 1;
	if (
		toastId !== null &&
		toast.update(toastId, t('more', { count }), {
			description: name,
			duration: 6000,
			action: { label: t('showAll'), run: () => (notifications.listOpen = true) }
		})
	) {
		toastCount = count;
		return;
	}
	toastCount = 1;
	toastId = toast.info(sentence(n), {
		description: name,
		duration: 6000,
		action: { label: t('show'), run: () => void notifications.open(n) }
	});
}

function clearToast() {
	if (toastId !== null) toast.dismiss(toastId);
	toastId = null;
}

function setRead(match: (n: Notification) => boolean) {
	items = items.map((n) => (!n.read && match(n) ? { ...n, read: true } : n));
}

export const notifications = {
	/** Newest first. */
	get items(): readonly Notification[] {
		return items;
	},
	get days(): Day[] {
		return byDay(items);
	},
	/** All unread ones, also those too old for the list. */
	get unread(): number {
		return unread;
	},
	get loaded(): boolean {
		return loaded;
	},
	get error(): unknown {
		return error;
	},
	/** The popover of the bell. */
	get listOpen(): boolean {
		return listOpen;
	},
	set listOpen(v: boolean) {
		listOpen = v;
		if (!v) return;
		clearToast();
		// The list should be right even where an event got lost.
		void notifications.load();
	},
	async load(): Promise<void> {
		const mine = ++request;
		try {
			await Promise.allSettled(saving);
			const before = changes;
			const list = await api.notifications.list({ limit: LIMIT });
			if (mine !== request) return;
			if (before !== changes) return await notifications.load();
			items = list.items;
			unread = list.unread_count;
			loaded = true;
			error = null;
		} catch (e) {
			if (mine === request) error = e;
		}
	},
	/** A new one from the server. Replayed events change nothing. */
	receive(n: Notification) {
		if (items.some((x) => x.id === n.id)) return;
		changes++;
		items = [n, ...items].sort((a, b) => b.id - a.id).slice(0, LIMIT);
		// Looking at the very task: it is read, and a toast would only point at what is on screen.
		if (taskPanel.ref === n.task.ref && document.visibilityState !== 'hidden') {
			unread++;
			void notifications.markRead(n.id);
			return;
		}
		if (!n.read) {
			unread++;
			// Changes to watched tasks are quiet: the number on the bell is enough.
			if (n.kind !== 'changed') announce(n);
		}
	},
	/**
	 * Read in this tab, another one or on the phone. Replayed events and the echo of what was
	 * read here change nothing.
	 */
	applyRead(ids: readonly number[]) {
		const news = items.filter((n) => !n.read && ids.includes(n.id)).length;
		const unknown = ids.some((id) => !items.some((n) => n.id === id));
		if (!news && !unknown) return;
		changes++;
		setRead((n) => ids.includes(n.id));
		unread = Math.max(0, unread - news);
		// Too old for the list: only the server knows whether they are still in the number.
		if (unknown && unread > 0) void notifications.load();
		if (unread === 0) clearToast();
	},
	async markRead(id: number): Promise<void> {
		const n = items.find((x) => x.id === id);
		if (!n || n.read) return;
		changes++;
		setRead((x) => x.id === id);
		unread = Math.max(0, unread - 1);
		try {
			await save(api.notifications.markRead(id));
		} catch {
			// Not worth a message: the list says again what the server knows.
			void notifications.load();
		}
	},
	/** Seeing the task is reading what was said about it. */
	async markTaskRead(ref: string): Promise<void> {
		await Promise.all(
			items.filter((n) => !n.read && n.task.ref === ref).map((n) => notifications.markRead(n.id))
		);
	},
	async markAllRead(): Promise<void> {
		if (unread === 0) return;
		changes++;
		setRead(() => true);
		unread = 0;
		try {
			await save(api.notifications.markAllRead());
		} catch (e) {
			toast.error(e);
			void notifications.load();
		}
	},
	async open(n: Notification): Promise<void> {
		listOpen = false;
		clearToast();
		void notifications.markRead(n.id);
		await openTask(n.task.ref);
	},
	/** Load and follow live updates; returns the function that stops it. */
	connect(): () => void {
		items = [];
		unread = 0;
		loaded = false;
		void notifications.load();
		const gone = () => void notifications.load();
		const back = () => {
			if (document.visibilityState !== 'visible') return;
			void notifications.load().then(() => {
				if (taskPanel.ref) void notifications.markTaskRead(taskPanel.ref);
			});
		};
		const off = [
			live.on('notification.created', (e) => notifications.receive(e.notification)),
			live.on('notification.read', (e) => notifications.applyRead(e.ids)),
			live.on('task.deleted', (e) => {
				if (items.some((n) => n.task.id === e.task_id)) gone();
			}),
			live.on('project.deleted', gone),
			// What came while the line was down shows in the number, not as toasts.
			live.onReconnect(gone)
		];
		document.addEventListener('visibilitychange', back);
		return () => {
			request++;
			listOpen = false;
			clearToast();
			off.forEach((f) => f());
			document.removeEventListener('visibilitychange', back);
		};
	}
};
