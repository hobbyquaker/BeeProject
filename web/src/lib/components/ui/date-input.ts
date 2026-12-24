/**
 * What a person types into a date field, read as a day (`YYYY-MM-DD`), and how the field writes one.
 *
 * Rules:
 * - `24.12.` is day first in every language. With `/` or `-` the interface's language decides: German day
 *   first, English month first; English also takes `24/12`, which has only one meaning.
 * - Two-digit years are the ones near today. Without a year it is the next such day, or the one that passed
 *   in the last month (in a field for the past the other way round).
 * - Words: today, tomorrow, "in 3 days", "+3", weekdays (always the next one, never today), months. German and
 *   English words work in both languages; none of them means something else in the other.
 * - Anything else is refused. It never guesses.
 */
import { addDays, addMonths, daysBetween } from '$lib/utils/dates';
import { parseDate, toDateString } from '$lib/i18n/format';
import type { Locale } from '$lib/i18n/index.svelte';

export type DateProblem =
	/** Not understood. */
	| 'unknown'
	/** Understood, but there is no such day (31.4., 29.2.2027). */
	| 'missing'
	| 'min'
	| 'max';

export type DateReading =
	| { date: string; problem?: undefined }
	/** Nothing entered: no date. */
	| { date: ''; problem?: undefined }
	| { date?: undefined; problem: DateProblem };

export interface DateRules {
	locale: Locale;
	/** Today as `YYYY-MM-DD`. */
	today: string;
	min?: string | null;
	max?: string | null;
	/** Which year is meant when none is given. Default `future`. */
	prefer?: 'future' | 'past';
}

const WORDS: Record<string, number> = {
	heute: 0,
	today: 0,
	morgen: 1,
	tomorrow: 1,
	übermorgen: 2,
	uebermorgen: 2,
	'day after tomorrow': 2,
	'the day after tomorrow': 2,
	gestern: -1,
	yesterday: -1,
	vorgestern: -2,
	'day before yesterday': -2,
	'the day before yesterday': -2
};

/** By `Date.getDay()`. */
const WEEKDAYS = [
	['sonntag', 'so', 'sunday', 'sun'],
	['montag', 'mo', 'monday', 'mon'],
	['dienstag', 'di', 'tuesday', 'tue', 'tues'],
	['mittwoch', 'mi', 'wednesday', 'wed'],
	['donnerstag', 'do', 'thursday', 'thu', 'thur', 'thurs'],
	['freitag', 'fr', 'friday', 'fri'],
	['samstag', 'sonnabend', 'sa', 'saturday', 'sat']
];
const MONTHS = [
	['januar', 'jänner', 'jan', 'january'],
	['februar', 'feb', 'febr', 'february'],
	['märz', 'maerz', 'mär', 'mrz', 'march', 'mar'],
	['april', 'apr'],
	['mai', 'may'],
	['juni', 'jun', 'june'],
	['juli', 'jul', 'july'],
	['august', 'aug'],
	['september', 'sep', 'sept'],
	['oktober', 'okt', 'october', 'oct'],
	['november', 'nov'],
	['dezember', 'dez', 'december', 'dec']
];
const COUNTS: Record<string, number> = {
	a: 1,
	an: 1,
	ein: 1,
	eine: 1,
	einem: 1,
	einer: 1,
	one: 1,
	zwei: 2,
	two: 2,
	drei: 3,
	three: 3,
	vier: 4,
	four: 4
};

const indexIn = (lists: string[][], word: string) => lists.findIndex((l) => l.includes(word));

/** The day, or `null` when the calendar has no such one. */
function make(year: number, month: number, day: number): string | null {
	const d = new Date(year, month - 1, day);
	return d.getFullYear() === year && d.getMonth() === month - 1 && d.getDate() === day
		? toDateString(d)
		: null;
}

/** A year as typed, `null` for one that nobody means ("202", "0024"). */
function readYear(text: string, today: string): number | null {
	const n = Number(text);
	if (text.length === 4) return n >= 1900 && n <= 2199 ? n : null;
	if (text.length !== 2) return null;
	const now = Number(today.slice(0, 4));
	const year = Math.floor(now / 100) * 100 + n;
	return year > now + 50 ? year - 100 : year <= now - 50 ? year + 100 : year;
}

function dayAndMonth(
	day: number,
	month: number,
	year: string | undefined,
	r: DateRules
): DateReading {
	if (month < 1 || month > 12 || day < 1 || day > 31) return { problem: 'missing' };
	if (year !== undefined) {
		const y = readYear(year, r.today);
		if (y === null) return { problem: 'unknown' };
		const date = make(y, month, day);
		return date ? { date } : { problem: 'missing' };
	}
	// Eight years are enough to meet a 29 February, also around 2100.
	const now = Number(r.today.slice(0, 4));
	const days: string[] = [];
	for (let y = now - 8; y <= now + 8; y++) {
		const date = make(y, month, day);
		if (date) days.push(date);
	}
	if (days.length === 0) return { problem: 'missing' };
	const past = r.prefer === 'past';
	const limit = addDays(r.today, past ? 30 : -30);
	const date = past ? days.findLast((d) => d <= limit)! : days.find((d) => d >= limit)!;
	// Outside the limits it may be the same day of another year, if that is close to them: "3.1." after a
	// start on 28 December. Else the limit is what the person has to hear about.
	const fits = (d: string | undefined, bound: string) =>
		d !== undefined && Math.abs(daysBetween(bound, d)) <= 183;
	if (r.min && date < r.min) {
		const later = days.find((d) => d >= r.min!);
		if (fits(later, r.min)) return { date: later! };
	}
	if (r.max && date > r.max) {
		const earlier = days.findLast((d) => d <= r.max!);
		if (fits(earlier, r.max)) return { date: earlier! };
	}
	return { date };
}

function understand(text: string, r: DateRules): DateReading {
	const unknown: DateReading = { problem: 'unknown' };
	if (Object.hasOwn(WORDS, text)) return { date: addDays(r.today, WORDS[text]) };

	// 2026-12-24
	let m = /^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})$/.exec(text);
	if (m) return dayAndMonth(Number(m[3]), Number(m[2]), m[1], r);

	// 24.12. · 24.12.26 · 24/12/2026 · 12/24 · 24-12-2026
	m = /^(\d{1,2}) ?([./-]) ?(\d{1,2})(?: ?(\2) ?(\d+)?)?$/.exec(text);
	if (m) {
		const [a, b, year] = [Number(m[1]), Number(m[3]), m[5]];
		// A second separator without a year belongs to dots only ("24.12.").
		if (m[4] && year === undefined && m[2] !== '.') return unknown;
		if (m[2] === '.' || r.locale === 'de') {
			// "12/24" in German could be December 2024 as well: better to ask than to guess.
			return b > 12 ? unknown : dayAndMonth(a, b, year, r);
		}
		if (a > 12 && b > 12) return unknown;
		return a > 12 ? dayAndMonth(a, b, year, r) : dayAndMonth(b, a, year, r);
	}
	// 24122026, quick on a number pad
	m = /^(\d\d)(\d\d)(\d{4})$/.exec(text);
	if (m) {
		const [a, b] = [Number(m[1]), Number(m[2])];
		if (r.locale === 'de') return b > 12 ? unknown : dayAndMonth(a, b, m[3], r);
		return a > 12 ? dayAndMonth(a, b, m[3], r) : dayAndMonth(b, a, m[3], r);
	}

	// +3 · -2 · +2 weeks · in 3 Tagen · in einer Woche · vor 3 Tagen · 3 days ago
	m = /^(?:(\+|-|in |vor ) ?)?(\d{1,4}|\p{L}+)(?: ?(\p{L}+?))?( ago)?$/u.exec(text);
	if (m) {
		const [, before, amount, unit, ago] = m;
		const count = /^\d/.test(amount)
			? Number(amount)
			: Object.hasOwn(COUNTS, amount)
				? COUNTS[amount]
				: undefined;
		const step = !unit
			? before === '+' || before === '-'
				? 'day'
				: null
			: /^(d|t|tage?n?|days?)$/.test(unit)
				? 'day'
				: /^(w|wochen?|weeks?)$/.test(unit)
					? 'week'
					: /^(m|monat(en?)?|months?)$/.test(unit)
						? 'month'
						: null;
		if (count !== undefined && step && !!before !== !!ago) {
			const n = before === '-' || before === 'vor ' || ago ? -count : count;
			return {
				date:
					step === 'month' ? addMonths(r.today, n) : addDays(r.today, step === 'week' ? n * 7 : n)
			};
		}
	}

	// freitag · nächsten freitag · on friday
	m =
		/^(?:(?:am|on|next|this|nächste[rn]?|naechste[rn]?|kommende[rn]?|diese[rn]?) )?(\p{L}+)\.?$/u.exec(
			text
		);
	const weekday = m ? indexIn(WEEKDAYS, m[1]) : -1;
	if (weekday >= 0) {
		const ahead = (weekday - parseDate(r.today).getDay() + 7) % 7 || 7;
		return { date: addDays(r.today, ahead) };
	}

	// 24. Dezember 2026 · 24 dec · 24th of December · December 24, 2026
	const dayFirst = /^(\d{1,2})(?:\.|st|nd|rd|th)? ?(?:of )?(\p{L}+)\.?,?(?: ?(\d+))?$/u.exec(text);
	const monthFirst = /^(\p{L}+)\.? ?(\d{1,2})(?:\.|st|nd|rd|th)?(?:,? (\d+))?$/u.exec(text);
	const month = indexIn(MONTHS, dayFirst?.[2] ?? monthFirst?.[1] ?? '');
	if (month >= 0)
		return dayAndMonth(
			Number(dayFirst?.[1] ?? monthFirst?.[2]),
			month + 1,
			dayFirst ? dayFirst[3] : monthFirst?.[3],
			r
		);

	// Thursday, 24 December 2026: the rest is the date, and the weekday has to fit.
	m = /^(\p{L}+)(?:\.,?|,)? (.*\d.*)$/u.exec(text);
	const named = m ? indexIn(WEEKDAYS, m[1]) : -1;
	if (m && named >= 0) {
		const rest = understand(m[2], r);
		return rest.date && parseDate(rest.date).getDay() !== named ? unknown : rest;
	}
	return unknown;
}

/** Read what was typed. An empty text is `{ date: '' }`: no date. */
export function readDate(input: string, rules: DateRules): DateReading {
	const text = input
		.normalize('NFC')
		.toLowerCase()
		.replace(/\s+/g, ' ')
		.replace(/−/g, '-')
		.trim()
		.replace(/^(am|den|on) (?=.*\d)/, '');
	if (!text) return { date: '' };
	const read = understand(text, rules);
	if (!read.date) return read;
	const year = Number(read.date.slice(0, 4));
	if (!(year >= 1900 && year <= 2199)) return { problem: 'unknown' };
	if (rules.min && read.date < rules.min) return { problem: 'min' };
	if (rules.max && read.date > rules.max) return { problem: 'max' };
	return read;
}

/** The day as the field shows it: "24.12.2026", in English "24 Dec 2026", which reads the same everywhere. */
export function writeDate(date: string | null | undefined, locale: Locale): string {
	if (!date) return '';
	const d = parseDate(date);
	const p = (n: number) => String(n).padStart(2, '0');
	if (locale === 'de') return `${p(d.getDate())}.${p(d.getMonth() + 1)}.${d.getFullYear()}`;
	const month = MONTHS[d.getMonth()].at(-1)!.slice(0, 3);
	return `${d.getDate()} ${month[0].toUpperCase()}${month.slice(1)} ${d.getFullYear()}`;
}
