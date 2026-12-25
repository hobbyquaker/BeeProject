/**
 * Locale-aware formatting of dates, numbers and money. All functions follow the UI language
 * (reactive when called from a template) and take the contract's wire formats.
 */
import { i18n, t } from './index.svelte';

const cache = new Map<string, Intl.DateTimeFormat | Intl.NumberFormat | Intl.RelativeTimeFormat>();

function memo<F>(key: string, make: () => F): F {
	const k = i18n.tag + '|' + key;
	let f = cache.get(k) as F | undefined;
	if (!f) cache.set(k, (f = make()) as never);
	return f;
}

/** Parse `YYYY-MM-DD` as a local date (not UTC, so the day never shifts). */
export function parseDate(date: string): Date {
	const [y, m, d] = date.split('-').map(Number);
	return new Date(y, (m ?? 1) - 1, d ?? 1);
}

/** A `Date` as `YYYY-MM-DD` in local time. */
export function toDateString(date: Date): string {
	const p = (n: number) => String(n).padStart(2, '0');
	return `${date.getFullYear()}-${p(date.getMonth() + 1)}-${p(date.getDate())}`;
}

export function today(): string {
	return toDateString(new Date());
}

function toDate(value: string | Date): Date {
	if (value instanceof Date) return value;
	return /^\d{4}-\d{2}-\d{2}$/.test(value) ? parseDate(value) : new Date(value);
}

/** Whole days from today to the date (negative: in the past). */
export function daysFromToday(value: string | Date): number {
	const d = toDate(value);
	const a = new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
	const n = new Date();
	const b = new Date(n.getFullYear(), n.getMonth(), n.getDate()).getTime();
	return Math.round((a - b) / 86_400_000);
}

export type DateStyle = 'short' | 'medium' | 'long';

/**
 * A date for reading: `short` = "3 Feb" (with the year if it is not this year),
 * `medium` = "3 Feb 2027", `long` = "Wednesday, 3 February 2027".
 */
export function formatDate(value: string | Date, style: DateStyle = 'short'): string {
	const d = toDate(value);
	if (style === 'short') {
		const sameYear = d.getFullYear() === new Date().getFullYear();
		return memo(
			'd-short-' + sameYear,
			() =>
				new Intl.DateTimeFormat(i18n.tag, {
					day: 'numeric',
					month: 'short',
					year: sameYear ? undefined : 'numeric'
				})
		).format(d);
	}
	return memo(
		'd-' + style,
		() =>
			new Intl.DateTimeFormat(
				i18n.tag,
				style === 'medium'
					? { day: 'numeric', month: 'short', year: 'numeric' }
					: { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }
			)
	).format(d);
}

/** Like `formatDate(…, 'short')`, but "Today", "Tomorrow", "Yesterday" where it fits. */
export function formatDay(value: string | Date): string {
	const diff = daysFromToday(value);
	if (diff === 0) return t('date.today');
	if (diff === 1) return t('date.tomorrow');
	if (diff === -1) return t('date.yesterday');
	return formatDate(value, 'short');
}

/**
 * The distance of a day from today in words: "in 34 days", "today", "3 days ago"
 * (a project's target date, an appointment).
 */
export function formatCountdown(value: string | Date): string {
	const diff = daysFromToday(value);
	if (diff === 0) return t('date.countdown.today');
	return diff > 0
		? t('date.countdown.future', { count: diff })
		: t('date.countdown.past', { count: -diff });
}

export function formatTime(value: string | Date): string {
	return memo(
		'time',
		() => new Intl.DateTimeFormat(i18n.tag, { hour: '2-digit', minute: '2-digit' })
	).format(toDate(value));
}

/** A time of day of the contract (`HH:MM`, no time zone): "14:00" / "14:00 Uhr", or "08:00–12:00". */
export function formatClock(time: string, until?: string | null): string {
	return t('time.clock', { time: until ? `${time}–${until}` : time });
}

export function formatDateTime(value: string | Date): string {
	return memo(
		'datetime',
		() =>
			new Intl.DateTimeFormat(i18n.tag, {
				day: 'numeric',
				month: 'short',
				year: 'numeric',
				hour: '2-digit',
				minute: '2-digit'
			})
	).format(toDate(value));
}

/** "5 minutes ago", "in 3 days"; older than a month falls back to the date. */
export function formatRelative(value: string | Date, now: Date = new Date()): string {
	const d = toDate(value);
	const seconds = Math.round((d.getTime() - now.getTime()) / 1000);
	const abs = Math.abs(seconds);
	if (abs < 45) return t('date.justNow');
	const rtf = memo('rtf', () => new Intl.RelativeTimeFormat(i18n.tag, { numeric: 'auto' }));
	if (abs < 3600) return rtf.format(Math.round(seconds / 60), 'minute');
	if (abs < 86_400) return rtf.format(Math.round(seconds / 3600), 'hour');
	if (abs < 30 * 86_400) return rtf.format(Math.round(seconds / 86_400), 'day');
	return formatDate(d, 'short');
}

export function formatNumber(value: number, options?: Intl.NumberFormatOptions): string {
	return memo(
		'n-' + JSON.stringify(options ?? {}),
		() => new Intl.NumberFormat(i18n.tag, options)
	).format(value);
}

/**
 * Money from integer cents in a currency (ISO 4217), in the UI language:
 * `formatMoney(4598, 'EUR')` → "€45.98" / "45,98 €". `null` gives an en dash.
 * `whole: true` drops the cents when they are zero (for headline figures).
 */
export function formatMoney(
	cents: number | null | undefined,
	currency = 'EUR',
	opts: { whole?: boolean } = {}
): string {
	if (cents === null || cents === undefined) return '–';
	const whole = opts.whole === true && cents % 100 === 0;
	let fmt: Intl.NumberFormat;
	try {
		fmt = memo(
			`m-${currency}-${whole}`,
			() =>
				new Intl.NumberFormat(i18n.tag, {
					style: 'currency',
					currency,
					minimumFractionDigits: whole ? 0 : 2,
					maximumFractionDigits: whole ? 0 : 2
				})
		);
	} catch {
		// an unknown currency code: show the number with the code
		return `${formatNumber(cents / 100, { minimumFractionDigits: 2, maximumFractionDigits: 2 })} ${currency}`;
	}
	return fmt.format(cents / 100);
}

/**
 * Parse what a person types as a price into integer cents: "12,50", "12.50", "1.234,56",
 * "1,234.56", "€ 12", "12 €". Returns `null` for an empty or unreadable input.
 */
export function parseMoney(input: string): number | null {
	let s = input.replace(/[^\d.,-]/g, '');
	if (!s || !/\d/.test(s)) return null;
	const negative = s.startsWith('-');
	s = s.replace(/-/g, '');
	const lastComma = s.lastIndexOf(',');
	const lastDot = s.lastIndexOf('.');
	const last = Math.max(lastComma, lastDot);
	let whole = s;
	let frac = '';
	if (last >= 0) {
		const digitsAfter = s.length - last - 1;
		const separators = (s.match(/[.,]/g) ?? []).length;
		// A single separator followed by exactly three digits is a thousands separator ("1.234").
		const isDecimal = digitsAfter !== 3 || (separators > 1 && lastComma >= 0 && lastDot >= 0);
		if (isDecimal && digitsAfter <= 3) {
			whole = s.slice(0, last);
			frac = s.slice(last + 1);
		}
	}
	whole = whole.replace(/[.,]/g, '') || '0';
	const value = Number(`${whole}.${frac || '0'}`);
	if (!Number.isFinite(value)) return null;
	const cents = Math.round(value * 100);
	return negative ? -cents : cents;
}

/** A file size for reading: "1.2 MB". */
export function formatBytes(bytes: number): string {
	const units = ['B', 'kB', 'MB', 'GB'];
	let v = bytes;
	let i = 0;
	while (v >= 1000 && i < units.length - 1) {
		v /= 1000;
		i++;
	}
	return `${formatNumber(v, { maximumFractionDigits: v < 10 && i > 0 ? 1 : 0 })} ${units[i]}`;
}
