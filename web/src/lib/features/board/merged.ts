/**
 * The board over all projects (D-41): the columns of the projects laid together, and which of its own
 * project's columns a card means when it is dropped on one of them. Pure.
 *
 * A column stands for all statuses with its name in its category. The rest of the board works with it as
 * with a status: its `id` is that of one of them.
 */
import {
	STATUS_CATEGORIES,
	type Id,
	type Status,
	type StatusCategory,
	type TaskSummary
} from '$lib/api';

export interface MergedColumn extends Status {
	/** The statuses it stands for. */
	ids: ReadonlySet<Id>;
}

/** What the server calls the columns of a new project, by language: the same column all the same. */
const SAME: Record<string, string> = {
	idee: 'idea',
	'zu klären': 'to be refined',
	bereit: 'ready',
	'in arbeit': 'in progress',
	erledigt: 'done'
};

function nameKey(status: Status): string {
	const name = status.name.trim().toLowerCase();
	return `${status.category}/${SAME[name] ?? name}`;
}

/**
 * The columns by category and, within one, by the place they have in their projects. A column that is
 * called differently in some projects ("Ready", "Bereit") has the name most of them use.
 */
export function mergeStatuses(
	projects: readonly { statuses: readonly Status[] }[]
): MergedColumn[] {
	interface Group {
		members: Status[];
		/** The places within the category, one for each project that has it. */
		places: number[];
	}
	const groups = new Map<string, Group>();
	for (const { statuses } of projects) {
		const before = new Map<StatusCategory, number>();
		for (const s of statuses) {
			const place = before.get(s.category) ?? 0;
			before.set(s.category, place + 1);
			const key = nameKey(s);
			const group = groups.get(key) ?? { members: [], places: [] };
			group.members.push(s);
			group.places.push(place);
			groups.set(key, group);
		}
	}
	const mean = (list: readonly number[]) => list.reduce((a, b) => a + b, 0) / list.length;
	return [...groups.values()]
		.sort(
			(a, b) =>
				STATUS_CATEGORIES.indexOf(a.members[0].category) -
					STATUS_CATEGORIES.indexOf(b.members[0].category) ||
				mean(a.places) - mean(b.places) ||
				b.members.length - a.members.length
		)
		.map(({ members }, position) => {
			const uses = (name: string) => members.filter((s) => s.name === name).length;
			const named = members.reduce((best, s) => (uses(s.name) > uses(best.name) ? s : best));
			return { ...named, position, ids: new Set(members.map((s) => s.id)) };
		});
}

export const columnOf = (
	columns: readonly MergedColumn[],
	statusId: Id
): MergedColumn | undefined => columns.find((c) => c.ids.has(statusId));

/**
 * The status a card gets in this column: its own project's of that name, else the first one of the
 * same category. `undefined`: the project has nothing of the kind.
 */
export function landing(
	statuses: readonly Status[],
	column: Pick<MergedColumn, 'ids' | 'category'>
): Status | undefined {
	return (
		statuses.find((s) => column.ids.has(s.id)) ??
		statuses.find((s) => s.category === column.category)
	);
}

/**
 * The cards of the merged columns: one project after the other, each in the order of its own board. What
 * is done stands by when that was, the latest first: there it no longer matters what comes next.
 */
export function mergeCards(
	columns: readonly MergedColumn[],
	byStatus: ReadonlyMap<Id, readonly TaskSummary[]>
): Map<Id, TaskSummary[]> {
	const out = new Map<Id, TaskSummary[]>(columns.map((c) => [c.id, []]));
	for (const [id, cards] of byStatus) {
		const column = columnOf(columns, id);
		if (column) out.get(column.id)!.push(...cards);
	}
	// One that was dropped there a moment ago has no date yet.
	const when = (t: TaskSummary) => t.completed_at ?? '9999';
	for (const c of columns)
		if (c.category === 'done')
			out.get(c.id)!.sort((a, b) => when(b).localeCompare(when(a)) || b.id - a.id);
	return out;
}

/** So many done cards are shown at first: all projects together finish a lot. */
export const DONE_SHOWN = 30;
