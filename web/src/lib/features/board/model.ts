/**
 * The board as data: which card stands in which column, and what a move means for the server
 * (`POST /tasks/{id}/move` with the card it goes in front of).
 */
import type { DecisionRef, Id, Status, TaskSummary } from '$lib/api';
import { colorForId } from '$lib/utils/color';

/** Where a card is shown while its move is still on the way to the server. */
export interface Placement {
	status_id: Id;
	position: number;
}

function byPosition(a: TaskSummary, b: TaskSummary): number {
	return a.position - b.position || a.id - b.id;
}

/**
 * The subtasks per task, in the order of the task's list, with moves that are not confirmed yet.
 * A list that did not change is the same array as in `last`, so its card has nothing to redo.
 */
export function groupSubtasks(
	statuses: readonly Status[],
	tasks: Iterable<TaskSummary>,
	overrides?: ReadonlyMap<Id, Placement>,
	last?: ReadonlyMap<Id, readonly TaskSummary[]>
): Map<Id, readonly TaskSummary[]> {
	const groups = new Map<Id, TaskSummary[]>();
	for (let t of tasks) {
		if (t.parent_id === null) continue;
		const o = overrides?.get(t.id);
		const status = o && statuses.find((s) => s.id === o.status_id);
		if (status) t = { ...t, status_id: status.id, status_category: status.category };
		const list = groups.get(t.parent_id!);
		if (list) list.push(t);
		else groups.set(t.parent_id!, [t]);
	}
	const out = new Map<Id, readonly TaskSummary[]>();
	for (const [id, list] of groups) {
		list.sort(byPosition);
		const old = last?.get(id);
		out.set(id, old?.length === list.length && old.every((t, i) => t === list[i]) ? old : list);
	}
	return out;
}

/**
 * The top-level tasks per status, in board order. `overrides` are moves that are not confirmed
 * yet; they win over what the cache says. A task whose status is unknown (deleted a moment
 * ago, the project not refreshed yet) stays visible in the first column.
 */
export function buildColumns(
	statuses: readonly Status[],
	tasks: Iterable<TaskSummary>,
	overrides?: ReadonlyMap<Id, Placement>
): Map<Id, TaskSummary[]> {
	const columns = new Map<Id, TaskSummary[]>();
	const category = new Map<Id, Status['category']>();
	for (const s of statuses) {
		columns.set(s.id, []);
		category.set(s.id, s.category);
	}
	const first = statuses[0]?.id;
	for (let t of tasks) {
		if (t.parent_id !== null) continue;
		const o = overrides?.get(t.id);
		if (o && columns.has(o.status_id))
			t = {
				...t,
				status_id: o.status_id,
				position: o.position,
				status_category: category.get(o.status_id)!
			};
		const list = columns.get(t.status_id) ?? (first !== undefined ? columns.get(first) : undefined);
		list?.push(t);
	}
	for (const list of columns.values()) list.sort(byPosition);
	return columns;
}

export interface MovePlan {
	/** The card the moved one goes in front of; `null` puts it at the end. */
	beforeId: Id | null;
	/** A position that sorts the card there until the server answers. */
	position: number;
}

/**
 * Plan dropping a card at `index` of what the user sees in the target column.
 *
 * `column` is the whole column in order and `visible` the part of it that passes the filters;
 * neither contains the moved card. With filters on, the card stays right behind the visible
 * card it was dropped after instead of jumping past hidden ones.
 */
export function planMove(
	column: readonly TaskSummary[],
	visible: readonly TaskSummary[],
	index: number
): MovePlan {
	let at: number;
	if (index < visible.length) {
		at = column.findIndex((t) => t.id === visible[Math.max(0, index)].id);
	} else if (visible.length > 0) {
		at = column.findIndex((t) => t.id === visible[visible.length - 1].id) + 1;
	} else {
		at = column.length;
	}
	if (at < 0) at = column.length;
	const prev = column[at - 1];
	const next = column[at];
	let position: number;
	if (prev && next) position = (prev.position + next.position) / 2;
	else if (next) position = next.position - 1024;
	else position = (prev?.position ?? 0) + 1024;
	return { beforeId: next?.id ?? null, position };
}

/** Would this move leave the card exactly where it is? `column` is the target column including the card. */
export function isSamePlace(
	task: TaskSummary,
	statusId: Id,
	columnWithTask: readonly TaskSummary[],
	beforeId: Id | null
): boolean {
	if (task.status_id !== statusId) return false;
	const i = columnWithTask.findIndex((t) => t.id === task.id);
	if (i < 0) return false;
	return (columnWithTask[i + 1]?.id ?? null) === beforeId;
}

/**
 * Subtasks as cards of their own (D-43): each one goes into the column of its own status, and the
 * task they belong to has no card. In a column the tasks come first, in board order; the
 * subtasks stand below them, those of one task together: by the place of their task on the board,
 * then in the order of its list. A subtask has a place among its siblings, not in the column.
 */
export function withSubtasks(
	columns: ReadonlyMap<Id, TaskSummary[]>,
	subtasksOf: ReadonlyMap<Id, readonly TaskSummary[]>
): Map<Id, TaskSummary[]> {
	const out = new Map<Id, TaskSummary[]>();
	for (const [id, tops] of columns)
		out.set(
			id,
			// With none left that is needed, the task stands for itself again.
			tops.filter((t) => {
				const subtasks = subtasksOf.get(t.id);
				return !subtasks || (!t.not_needed && subtasks.every((s) => s.not_needed));
			})
		);
	const first = out.values().next().value;
	const known = new Set<Id>();
	const spread = (id: Id) => {
		known.add(id);
		for (const s of subtasksOf.get(id) ?? []) (out.get(s.status_id) ?? first)?.push(s);
	};
	for (const tops of columns.values()) for (const t of tops) spread(t.id);
	// Subtasks whose task has not arrived yet.
	for (const id of subtasksOf.keys()) if (!known.has(id)) spread(id);
	return out;
}

/** Where the board looks up tasks: the task cache. What it does not know is taken for unrelated. */
export interface KnownTasks {
	get(id: Id): TaskSummary | undefined;
	subtasksOf(id: Id): readonly TaskSummary[];
}

/** What holds a card up. */
export interface Waiting {
	/** The task that waits: the one on the card, or the one it belongs to. */
	task: TaskSummary;
	/** What it waits for, as far as it holds up this card. */
	blockers: readonly Id[];
	/** The open decisions it waits for, the same way. */
	decisions: readonly DecisionRef[];
}

/**
 * Why a card waits: for its own blockers, or for those of the task it belongs to, which hold up its
 * subtasks too. Not for a blocker that is a subtask of the same task or itself waits for this
 * one: that would be waiting forever (rule 2 of the todo view, docs/api.md). The same goes for the
 * decisions a task depends on, by the task they are on; its own decision holds up all of its subtasks
 * but those it waits for itself. Nothing that is done or not needed waits.
 */
export function waitingFor(
	task: TaskSummary,
	parent: TaskSummary | undefined,
	known: KnownTasks
): Waiting | null {
	if (task.status_category === 'done' || task.not_needed) return null;
	if (task.blocked)
		return { task, blockers: task.open_blocker_ids, decisions: task.waiting_decisions };
	if (!parent?.blocked || parent.status_category === 'done') return null;
	const holdsUp = (id: Id) =>
		known.get(id)?.parent_id !== parent.id && !waitsFor(id, task.id, known);
	const blockers = parent.open_blocker_ids.filter(holdsUp);
	const first = () => parent.open_blocker_ids.some((id) => waitsFor(id, task.id, known));
	const decisions = parent.waiting_decisions.filter((d) =>
		d.task_id === parent.id ? !first() : holdsUp(d.task_id)
	);
	return blockers.length + decisions.length ? { task: parent, blockers, decisions } : null;
}

/** Does `from` wait for `target`, itself or one of its subtasks, directly or through other tasks? */
function waitsFor(from: Id, target: Id, known: KnownTasks): boolean {
	const seen = new Set<Id>([from]);
	for (const id of seen) {
		if (id === target) return true;
		const t = known.get(id);
		if (!t || t.status_category === 'done') continue;
		for (const b of t.open_blocker_ids) seen.add(b);
		for (const s of known.subtasksOf(id)) seen.add(s.id);
		// Its task's blockers hold it up as well, except its siblings.
		const above = t.parent_id === null ? undefined : known.get(t.parent_id);
		for (const b of above?.open_blocker_ids ?? [])
			if (known.get(b)?.parent_id !== t.parent_id) seen.add(b);
	}
	return false;
}

/**
 * The colour each task shares with the cards of its subtasks. Neighbours get colours that differ
 * clearly, and a task keeps its colour.
 */
export function familyColors(subtasksOf: ReadonlyMap<Id, unknown>): Map<Id, string> {
	const out = new Map<Id, string>();
	for (const id of [...subtasksOf.keys()].sort((a, b) => a - b))
		out.set(id, colorForId(out.size * 4));
	return out;
}

/** A card shows this many subtasks; one more than that is shown too rather than hidden. */
export const ROWS = 5;

export interface PickedRows {
	rows: readonly TaskSummary[];
	/** How many are not shown, and how many of those are still open. */
	hidden: number;
	hiddenOpen: number;
	/** Everything is shown because the user asked for it. */
	canCollapse: boolean;
}

/**
 * Which subtasks a card lists: a short list as it is, of a long one the first open ones (filled
 * up with done ones). On the card of a done task the done ones are only counted. While a text is
 * searched for, the ones that match. `keep`: the ones ticked off here just now; a row must not
 * vanish under the pointer.
 */
export function pickRows(
	all: readonly TaskSummary[],
	o: {
		expanded: boolean;
		keep: ReadonlySet<Id>;
		matches: (t: TaskSummary) => boolean;
		parentDone: boolean;
		/** Subtasks are hidden: only say why a card matches the text. */
		onlyMatches: boolean;
		/** How many a long list shows, `ROWS` if not given. */
		rows?: number;
		/** What is under way comes before what is merely next. */
		activeFirst?: boolean;
	}
): PickedRows {
	const limit = o.rows ?? ROWS;
	const isOpen = (t: TaskSummary) => t.status_category !== 'done';
	const cut = (chosen: ReadonlySet<Id>): PickedRows => {
		if (o.expanded && chosen.size < all.length)
			return { rows: all, hidden: 0, hiddenOpen: 0, canCollapse: true };
		const rest = all.filter((t) => !chosen.has(t.id));
		return {
			rows: rest.length ? all.filter((t) => chosen.has(t.id)) : all,
			hidden: rest.length,
			hiddenOpen: rest.filter(isOpen).length,
			canCollapse: false
		};
	};
	const hits = all.filter(o.matches);
	if (o.onlyMatches) return { rows: hits, hidden: 0, hiddenOpen: 0, canCollapse: false };
	if (hits.length) return cut(new Set(hits.map((t) => t.id)));
	if (all.length <= limit + 1 && !o.parentDone) return cut(new Set(all.map((t) => t.id)));
	const open = all.filter(isOpen);
	if (o.activeFirst)
		open.sort((a, b) => +(b.status_category === 'active') - +(a.status_category === 'active'));
	const chosen = new Set(open.slice(0, limit).map((t) => t.id));
	if (!o.parentDone) for (const t of all) if (chosen.size < limit) chosen.add(t.id);
	for (const t of all) if (o.keep.has(t.id)) chosen.add(t.id);
	return cut(chosen);
}

export type RenderItem =
	| { kind: 'card'; key: string; task: TaskSummary; source: boolean }
	| { kind: 'slot'; key: string; task: TaskSummary };

/** The card being moved, for `renderItems`. */
export interface MovingCard {
	task: TaskSummary;
	statusId: Id;
	/** A task: among the tasks of the column. A subtask: among all its cards. Without itself. */
	index: number;
	/** A task, too, has its place among all cards (the board over all projects). */
	amongAll?: boolean;
	/** False: the column as a whole is the target, no place in it. */
	slot?: boolean;
}

/**
 * What a column renders while a card is being moved: the card itself stays in the list
 * (collapsed, so the pointer keeps its target), and a slot of its height stands where it
 * would land. A task lands among the tasks, never between the subtasks below them.
 */
export function renderItems(
	visible: readonly TaskSummary[],
	moving: MovingCard | null,
	statusId: Id
): RenderItem[] {
	const out: RenderItem[] = [];
	let open = moving !== null && moving.statusId === statusId && moving.slot !== false;
	let n = 0;
	const slot = () => {
		out.push({ kind: 'slot', key: 'slot', task: moving!.task });
		open = false;
	};
	for (const task of visible) {
		const source = moving?.task.id === task.id;
		if (moving && !source) {
			const counts = moving.amongAll || moving.task.parent_id !== null || task.parent_id === null;
			if (open && n === moving.index) slot();
			if (counts) n++;
		}
		out.push({ kind: 'card', key: `c${task.id}`, task, source });
	}
	if (open) slot();
	return out;
}
