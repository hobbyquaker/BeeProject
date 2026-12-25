/**
 * The caller's projects (active ones) and the project that is open.
 *
 *   projects.list / projects.byKey('BEE')
 *   currentProject.project / .statuses / .labels / .members / .canEdit / .isOwner
 *
 * Both are kept fresh by live events (see live.svelte.ts); after a change of your own, call
 * `projects.upsert(p)` or `currentProject.refresh()`.
 */
import { api, type Id, type Label, type Member, type Project, type ProjectDetail } from '$lib/api';
import type { Status, User } from '$lib/api';
import { isApiError, isUnreachable } from '$lib/api/http';
import { kept } from './kept';

let list = $state<Project[]>([]);
let loaded = $state(false);
let loading = $state(false);
let listError = $state<unknown>(null);
let pendingList: Promise<void> | null = null;
/** Lists are asked for often (`recount` in live.svelte.ts): an answer that was overtaken does not count. */
let asked = 0;
let answered = 0;

function sort(items: Project[]): Project[] {
	return items.sort((a, b) => a.name.localeCompare(b.name));
}

/**
 * Take over a fresh list. Only what is different changes, in place: a number of open tasks that moved
 * on does not run everything again that shows a project's name or members.
 */
function take(fresh: Project[]) {
	const next = sort(fresh).map((p) => {
		const old = list.find((x) => x.id === p.id);
		if (!old) return p;
		const is = old as unknown as Record<string, unknown>;
		for (const [field, value] of Object.entries(p))
			if (JSON.stringify(is[field]) !== JSON.stringify(value)) is[field] = value;
		return old;
	});
	if (next.length !== list.length || next.some((p, i) => p.id !== list[i].id)) list = next;
	// The open project has these numbers too, and shows them.
	const open = detail && list.find((p) => p.id === detail!.id);
	if (detail && open) {
		detail.open_task_count = open.open_task_count;
		detail.shared_task_count = open.shared_task_count;
	}
}

/** Without an answer: the projects as this device last saw them. */
function restoreList(): boolean {
	const known = loaded ? null : kept.projects();
	if (known) {
		list = sort(known);
		loaded = true;
	}
	return loaded;
}

export const projects = {
	/** Active projects, by name. */
	get list(): readonly Project[] {
		return list;
	},
	get loaded(): boolean {
		return loaded;
	},
	get loading(): boolean {
		return loading;
	},
	get error(): unknown {
		return listError;
	},
	byKey(key: string): Project | undefined {
		const k = key.toUpperCase();
		return list.find((p) => p.key === k);
	},
	byId(id: Id): Project | undefined {
		return list.find((p) => p.id === id);
	},
	load(force = false): Promise<void> {
		if (pendingList && !force) return pendingList;
		loading = true;
		const mine = ++asked;
		const ask = api.projects
			.list()
			.then((items) => {
				if (mine < answered) return;
				answered = mine;
				take(items.filter((x) => !x.archived));
				kept.keepProjects(list);
				loaded = true;
				listError = null;
			})
			.catch((e) => {
				if (!isUnreachable(e) || !restoreList()) listError = e;
				pendingList = null;
			})
			.finally(() => {
				loading = false;
			});
		return (pendingList = loaded ? ask : kept.meanwhile(ask, restoreList));
	},
	/** Insert or replace a project (after create or update). Archived ones leave the list. */
	upsert(p: Project) {
		const rest = list.filter((x) => x.id !== p.id);
		list = sort(p.archived ? rest : [...rest, p]);
		if (detail && detail.id === p.id) detail = { ...detail, ...p };
	},
	remove(id: Id) {
		list = list.filter((x) => x.id !== id);
	},
	reset() {
		list = [];
		loaded = false;
		pendingList = null;
	}
};

let detail = $state<ProjectDetail | null>(null);
let detailKey = $state<string | null>(null);
let detailLoading = $state(false);
let detailError = $state<unknown>(null);
let notFound = $state(false);
let seq = 0;

async function resolveId(key: string): Promise<Id | null> {
	await projects.load();
	const active = projects.byKey(key);
	if (active) return active.id;
	// Not among the active ones: it may be archived.
	const archived = await api.projects.list({ archived: true });
	return archived.find((p) => p.key === key.toUpperCase())?.id ?? null;
}

/** Without an answer: the project as this device last saw it. */
function restoreDetail(k: string): boolean {
	if (detailKey !== k) return false;
	const known = detail ? null : kept.project(k);
	if (known) {
		detail = known;
		detailLoading = false;
	}
	return detail !== null;
}

export const currentProject = {
	/** The open project with statuses, labels and members; `null` while loading or outside a project. */
	get project(): ProjectDetail | null {
		return detail;
	},
	/** The key in the URL, set before the project has loaded. */
	get key(): string | null {
		return detailKey;
	},
	get id(): Id | null {
		return detail?.id ?? null;
	},
	/** By position: the board's columns. */
	get statuses(): readonly Status[] {
		return detail?.statuses ?? [];
	},
	get labels(): readonly Label[] {
		return detail?.labels ?? [];
	},
	get members(): readonly Member[] {
		return detail?.members ?? [];
	},
	/** The members as plain users (assignee pickers, mentions). */
	get users(): User[] {
		return (detail?.members ?? []).map((m) => m.user);
	},
	get currency(): string {
		return detail?.currency ?? 'EUR';
	},
	get loading(): boolean {
		return detailLoading;
	},
	get error(): unknown {
		return detailError;
	},
	get notFound(): boolean {
		return notFound;
	},
	/** Owner or member: may change tasks. */
	get canEdit(): boolean {
		return detail !== null && detail.role !== 'viewer';
	},
	get isOwner(): boolean {
		return detail?.role === 'owner';
	},
	status(id: Id): Status | undefined {
		return detail?.statuses.find((s) => s.id === id);
	},
	label(id: Id): Label | undefined {
		return detail?.labels.find((l) => l.id === id);
	},
	member(userId: Id): Member | undefined {
		return detail?.members.find((m) => m.user.id === userId);
	},
	/** Open the project with this key (called by the project layout). */
	load(key: string): Promise<void> {
		const k = key.toUpperCase();
		const ask = currentProject.ask(k);
		return kept.meanwhile(ask, () => restoreDetail(k));
	},
	/** Part of `load`: the server's answer, or the copy when there is none. */
	async ask(k: string): Promise<void> {
		const mine = ++seq;
		if (detailKey !== k) detail = null;
		detailKey = k;
		detailLoading = true;
		detailError = null;
		notFound = false;
		try {
			const id = await resolveId(k);
			if (mine !== seq) return;
			if (id === null) {
				notFound = true;
				return;
			}
			const d = await api.projects.get(id);
			if (mine !== seq) return;
			d.statuses.sort((a, b) => a.position - b.position);
			detail = d;
			kept.keepProject(d);
		} catch (e) {
			if (mine !== seq || (isUnreachable(e) && restoreDetail(k))) return;
			if (isApiError(e, 'not_found')) notFound = true;
			else detailError = e;
		} finally {
			if (mine === seq) detailLoading = false;
		}
	},
	/** Fetch the open project again (after changing statuses, labels, members or settings). */
	async refresh(): Promise<void> {
		if (!detail) return;
		const id = detail.id;
		try {
			const d = await api.projects.get(id);
			if (detail?.id !== id) return;
			d.statuses.sort((a, b) => a.position - b.position);
			detail = d;
			kept.keepProject(d);
		} catch (e) {
			if (isApiError(e, 'not_found') && detail?.id === id) {
				detail = null;
				notFound = true;
			}
		}
	},
	/** Replace parts of the open project locally (optimistic updates in the settings). */
	patch(part: Partial<ProjectDetail>) {
		if (detail) detail = { ...detail, ...part };
	},
	/** Leave the project (called when navigating away from /p/…). */
	clear() {
		seq++;
		detail = null;
		detailKey = null;
		detailLoading = false;
		detailError = null;
		notFound = false;
	}
};
