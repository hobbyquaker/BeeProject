/** Why a task is up now, in a few words for a row on the phone. */
import { isRestricted, type TodoNext } from '$lib/api';
import { titleOf } from '$lib/features/task/title';
import { reasonsFor } from '$lib/features/todo/logic';
import { reasonText, t } from '$lib/features/todo/messages';

/**
 * The first two reasons. Other tasks are named by their title: a number like BAD-12 says nothing
 * to the one who is standing in the shop. Status and due date have a place of their own in the row.
 */
export function shortReason(entry: TodoNext, statusName = ''): string {
	const parts = reasonsFor(entry)
		.filter((r) => r.kind !== 'started' && r.kind !== 'due')
		.slice(0, 2)
		.map((r) => {
			const { text, link } = reasonText(r, statusName);
			if (!link) return text;
			const name = isRestricted(link)
				? link.ref
				: t('reason.title', { title: titleOf(link) }).trim();
			return text.replace('{ref}', () => name);
		});
	const line = parts.join(' · ');
	return line.charAt(0).toUpperCase() + line.slice(1);
}
