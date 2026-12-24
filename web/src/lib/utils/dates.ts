/** Arithmetic on days written `YYYY-MM-DD`. */
import { parseDate, toDateString } from '$lib/i18n/format';

export function addDays(date: string, days: number): string {
	const d = parseDate(date);
	d.setDate(d.getDate() + days);
	return toDateString(d);
}

/** The same day some months on, or the last of that month (31 January + 1 = 28 February). */
export function addMonths(date: string, months: number): string {
	const d = parseDate(date);
	const day = d.getDate();
	d.setDate(1);
	d.setMonth(d.getMonth() + months);
	d.setDate(Math.min(day, new Date(d.getFullYear(), d.getMonth() + 1, 0).getDate()));
	return toDateString(d);
}

export function daysBetween(a: string, b: string): number {
	return Math.round((parseDate(b).getTime() - parseDate(a).getTime()) / 86_400_000);
}

/** The next Saturday after today (on a Saturday: the one in a week). */
export function nextSaturday(from: string): string {
	return addDays(from, (6 - parseDate(from).getDay() + 7) % 7 || 7);
}
