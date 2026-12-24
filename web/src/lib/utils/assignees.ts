/** Who does a task: one or several people, in the order they were assigned (D-39). */
import type { Id, TaskSummary, TaskUpdate, User } from '$lib/api';
import { i18n } from '$lib/i18n/index.svelte';

type Assigned = Pick<TaskSummary, 'assignees'>;

export const isAssigned = (task: Assigned, userId: Id | null | undefined): boolean =>
	userId != null && task.assignees.some((u) => u.id === userId);

/** The same people, in whatever order. */
export const sameAssignees = (a: Assigned, b: Assigned): boolean =>
	a.assignees.length === b.assignees.length && a.assignees.every((u) => isAssigned(b, u.id));

/** With `user` on it too; in a project with one person per task, instead of who was. */
export const withAssignee = (task: Assigned, user: User, multiple: boolean): User[] =>
	multiple ? [...task.assignees.filter((u) => u.id !== user.id), user] : [user];

/** What to send, and what to show until the answer is there. */
export const assign = (
	users: readonly User[]
): [data: TaskUpdate, shown: Pick<TaskSummary, 'assignees'>] => [
	{ assignee_ids: users.map((u) => u.id) },
	{ assignees: [...users] }
];

/** "Maja, Willi und Flip". */
export const nameList = (names: readonly string[]): string =>
	new Intl.ListFormat(i18n.tag, { type: 'conjunction' }).format(names);

/**
 * People in a line of text: one by the full name, several by their first names ("Maja und Willi"),
 * where a first name that two of them share stays complete.
 */
export function peopleText(users: readonly Pick<User, 'name'>[]): string {
	if (users.length < 2) return nameList(users.map((u) => u.name));
	const first = (name: string) => name.trim().split(/\s+/)[0];
	return nameList(
		users.map((u) =>
			users.filter((x) => first(x.name) === first(u.name)).length > 1 ? u.name : first(u.name)
		)
	);
}
