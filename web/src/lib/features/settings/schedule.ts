/** When the next summary comes, and time zones as people know them. */
import type { UserSettings } from '$lib/api';
import { i18n } from '$lib/i18n/index.svelte';
import { addDays } from '$lib/utils/dates';
import { t } from './messages';

/** The browser's IANA time zone, or null where it does not tell. */
export function browserTimezone(): string | null {
	try {
		return Intl.DateTimeFormat().resolvedOptions().timeZone || null;
	} catch {
		return null;
	}
}

/** Date and time of day in a time zone, as `YYYY-MM-DD` and `HH:MM`. */
export function clockIn(timezone: string | null, now: Date): { date: string; time: string } {
	const part = (options: Intl.DateTimeFormatOptions) => {
		try {
			return new Intl.DateTimeFormat('en-CA', { ...options, timeZone: timezone ?? undefined });
		} catch {
			return new Intl.DateTimeFormat('en-CA', options); // a zone this browser does not know
		}
	};
	const find = (parts: Intl.DateTimeFormatPart[], type: string) =>
		parts.find((p) => p.type === type)?.value ?? '';
	const parts = part({
		year: 'numeric',
		month: '2-digit',
		day: '2-digit',
		hour: '2-digit',
		minute: '2-digit',
		hourCycle: 'h23'
	}).formatToParts(now);
	return {
		date: `${find(parts, 'year')}-${find(parts, 'month')}-${find(parts, 'day')}`,
		time: `${find(parts, 'hour')}:${find(parts, 'minute')}`
	};
}

const utc = (date: string) => new Date(date + 'T00:00:00Z');
/** 1 = Monday … 7 = Sunday. */
const weekday = (date: string) => utc(date).getUTCDay() || 7;

type Schedule = Pick<UserSettings, 'digest' | 'digest_time' | 'digest_weekday' | 'timezone'>;

/** The day of the next summary and how far off it is, both in the person's time zone. */
export function nextDigest(s: Schedule, now: Date): { date: string; days: number } | null {
	if (s.digest === 'off') return null;
	const here = clockIn(s.timezone, now);
	const gone = here.time >= s.digest_time;
	const days =
		s.digest === 'daily'
			? Number(gone)
			: (s.digest_weekday - weekday(here.date) + 7) % 7 || (gone ? 7 : 0);
	return { date: addDays(here.date, days), days };
}

/** "7:00 Uhr" / "7:00". */
export function clock(time: string): string {
	return t('digest.clock', { time: time.replace(/^0(?=\d)/, '') });
}

export function weekdayName(day: number): string {
	// 5 January 2026 was a Monday.
	return new Intl.DateTimeFormat(i18n.tag, { weekday: 'long', timeZone: 'UTC' }).format(
		utc(`2026-01-${String(4 + day).padStart(2, '0')}`)
	);
}

/** "Jeden Montag um 7:00 Uhr, das nächste Mal am 28.12." */
export function digestSentence(s: Schedule, now = new Date()): string {
	const next = nextDigest(s, now);
	if (!next) return '';
	const date = new Intl.DateTimeFormat(i18n.tag, {
		day: 'numeric',
		month: i18n.locale === 'de' ? 'numeric' : 'long',
		timeZone: 'UTC'
	}).format(utc(next.date));
	const when =
		next.days === 0
			? t('digest.today')
			: next.days === 1
				? t('digest.tomorrow')
				: t('digest.on', { date });
	return t(s.digest === 'daily' ? 'digest.everyDay' : 'digest.everyWeek', {
		weekday: weekdayName(s.digest_weekday),
		time: clock(s.digest_time),
		when
	});
}

/** Every half hour, plus the one that is set. */
export function digestTimes(current: string): string[] {
	const all = Array.from(
		{ length: 48 },
		(_, i) => `${String(i >> 1).padStart(2, '0')}:${i % 2 ? '30' : '00'}`
	);
	return all.includes(current) ? all : [...all, current].sort();
}

// ── time zones ──

/** Cities whose German name is not the one in the IANA list. */
const GERMAN: Record<string, string> = {
	Athens: 'Athen',
	Belgrade: 'Belgrad',
	Brussels: 'Brüssel',
	Bucharest: 'Bukarest',
	Cairo: 'Kairo',
	Copenhagen: 'Kopenhagen',
	Lisbon: 'Lissabon',
	Luxembourg: 'Luxemburg',
	Moscow: 'Moskau',
	Prague: 'Prag',
	Rome: 'Rom',
	Singapore: 'Singapur',
	Tokyo: 'Tokio',
	Vienna: 'Wien',
	Warsaw: 'Warschau',
	Zurich: 'Zürich'
};

export function zoneCity(zone: string): string {
	const city = (zone.split('/').at(-1) ?? zone).replaceAll('_', ' ');
	return i18n.locale === 'de' ? (GERMAN[city] ?? city) : city;
}

export interface Zone {
	value: string;
	city: string;
	/** "Mitteleuropäische Zeit". */
	name: string;
	/** What the search looks in. */
	words: string;
}

export const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();

export function zoneName(zone: string): string {
	try {
		return (
			new Intl.DateTimeFormat(i18n.tag, { timeZone: zone, timeZoneName: 'longGeneric' })
				.formatToParts(new Date())
				.find((p) => p.type === 'timeZoneName')?.value ?? ''
		);
	} catch {
		return '';
	}
}

/** All zones of this browser by city. Takes a moment (some 400 names): call it when needed. */
export function allZones(current: string | null): Zone[] {
	let values: string[] = [];
	try {
		values = Intl.supportedValuesOf('timeZone');
	} catch {
		// an old browser: the current one only
	}
	const own = browserTimezone();
	return [...new Set([...values, 'UTC', ...[current, own].filter((z) => z !== null)])]
		.map((value) => {
			const city = zoneCity(value);
			const name = zoneName(value);
			return { value, city, name, words: fold(`${city} ${value.replaceAll('_', ' ')} ${name}`) };
		})
		.sort((a, b) => a.city.localeCompare(b.city, i18n.tag));
}

export function findZones(zones: readonly Zone[], query: string): Zone[] {
	const words = fold(query).split(/\s+/).filter(Boolean);
	const hits = zones.filter((z) => words.every((w) => z.words.includes(w)));
	const start = fold(query.trim());
	// "ber" means Berlin before it means Bermuda time.
	return hits.sort(
		(a, b) => Number(fold(b.city).startsWith(start)) - Number(fold(a.city).startsWith(start))
	);
}
