/**
 * What an empty conversation offers, by where one is. A click puts it into the input and sends
 * nothing; one that ends in a space is to be finished.
 */
import type { WriteAccess } from '$lib/api';
import type { Where } from './context';
import { t } from './messages';

type Chip = Parameters<typeof t>[0];

const CHIPS: Record<Where, { read: Chip[]; write: Chip[] }> = {
	task: { read: ['chip.explain', 'chip.whyBlocked'], write: ['chip.subtasks', 'chip.comment'] },
	wiki: { read: ['chip.wikiSum', 'chip.wikiAsk'], write: ['chip.wikiWrite'] },
	todo: { read: ['chip.next', 'chip.week', 'chip.waiting'], write: [] },
	shopping: { read: ['chip.shopping', 'chip.costs'], write: [] },
	empty: { read: ['chip.howto'], write: ['chip.plan'] },
	project: {
		read: ['chip.week', 'chip.missing', 'chip.decide', 'chip.bookings', 'chip.costs'],
		write: []
	},
	other: { read: ['chip.week', 'chip.shopping', 'chip.howto'], write: [] }
};

export function suggestions(where: Where, access: WriteAccess): string[] {
	const { read, write } = CHIPS[where];
	return [...(access === 'off' ? [] : write), ...read].map((key) => t(key));
}
