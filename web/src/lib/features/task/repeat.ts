/** Tasks that repeat: the intervals in words, and what follows a done one. */
import { REPEATS, type Repeat, type TaskSummary } from '$lib/api';
import { formatDate } from '$lib/i18n/index.svelte';
import { t } from './messages';

/** "every month"; also for a value this version does not know. */
export function repeatText(value: string | null): string {
	if (value === null) return t('repeat.never');
	const known = REPEATS.find((r) => r === value);
	return known ? t(`repeat.${known}` as `repeat.${Repeat}`) : value;
}

/** "Repeats every month", for the mark and what a screen reader hears. */
export const repeatMark = (value: string): string =>
	t('repeat.mark', { interval: repeatText(value) });

/** The day the task after a done one is planned for. */
export function nextDay(task: Pick<TaskSummary, 'repeat_next'>): string | null {
	const next = task.repeat_next;
	const date = next && (next.due_date ?? next.planned_start_date);
	return date ? formatDate(date) : null;
}

/** "The next one is planned for 8 Jan", if ticking the task off has made one. */
export function nextNote(task: TaskSummary): string | null {
	const date = nextDay(task);
	return date && t('repeat.planned', { date });
}
