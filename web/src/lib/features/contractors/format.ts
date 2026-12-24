/** How this feature writes periods, amounts and names; reactive like `$lib/i18n`. */
import type { Commission } from '$lib/api';
import { daysFromToday, formatDate, formatMoney, i18n, parseDate } from '$lib/i18n/index.svelte';
import { titleOf as taskTitle } from '$lib/features/task/title';
import { tasks } from '$lib/stores/tasks.svelte';
import { t } from './messages';

/** "11–13 Jan", "30 Jan – 2 Feb", with the year if it is not this one; one day alone as a date. */
export function formatPeriod(start: string, end: string | null): string {
	if (!end || end === start) return formatDate(start);
	const [a, b] = [parseDate(start), parseDate(end)];
	const year = new Date().getFullYear();
	return new Intl.DateTimeFormat(i18n.tag, {
		day: 'numeric',
		month: 'short',
		year: a.getFullYear() === year && b.getFullYear() === year ? undefined : 'numeric'
	}).formatRange(a, b);
}

/**
 * The appointment of a booking, `''` without one. It stays when the work is done before that day,
 * as the plan it was; then it must not read as if somebody was still to come.
 */
export function appointmentText(c: Commission): string {
	if (!c.appointment_start) return '';
	const date = formatPeriod(c.appointment_start, c.appointment_end);
	const early =
		c.state === 'done' && daysFromToday(c.state_since) < daysFromToday(c.appointment_start);
	return early ? t('card.wasPlanned', { date }) : date;
}

/**
 * What it is about: its own title, else its task's. A booking that was made a subtask is named
 * as the subtask is, with its parent: "Gästezimmer: Vorhänge montieren" (roadmap item 47).
 */
export function titleOf(c: Commission): string {
	const task = tasks.get(c.task_id);
	return c.title || (task ? taskTitle(task) : '') || t('booking');
}

/** Whoever does it, or what it is about while nobody is found. For sentences. */
export function nameOf(c: Commission): string {
	return c.contractor?.name ?? titleOf(c);
}

/** The same next to its task, whose title need not be said again. */
export function headingOf(c: Commission): string {
	return c.contractor?.name ?? (c.title || t('nobody'));
}

export function names(list: readonly Commission[]): string {
	return new Intl.ListFormat(i18n.tag, { type: 'conjunction' }).format(list.map(nameOf));
}

/** Cents for an input field: "2480,00". */
export function moneyText(cents: number | null): string {
	return cents === null
		? ''
		: (cents / 100).toLocaleString(i18n.tag, {
				minimumFractionDigits: 2,
				maximumFractionDigits: 2,
				useGrouping: false
			});
}

export function currencySymbol(currency: string): string {
	return (
		new Intl.NumberFormat(i18n.tag, { style: 'currency', currency })
			.formatToParts(0)
			.find((p) => p.type === 'currency')?.value ?? currency
	);
}

/** Headline and quote figures: no cents when there are none. */
export const money = (cents: number | null, currency: string) =>
	formatMoney(cents, currency, { whole: true });

export const commonTrades = () => t('trades').split(',');
