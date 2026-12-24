import { describe, expect, it } from 'vitest';
import type { Locale } from '$lib/i18n/index.svelte';
import { readDate, writeDate, type DateRules } from './date-input';

/** A Tuesday. */
const TODAY = '2026-12-22';
const read = (text: string, locale: Locale, rules: Partial<DateRules> = {}) => {
	const r = readDate(text, { locale, today: TODAY, ...rules });
	return r.problem ?? r.date;
};
const cases = (locale: Locale, list: [string, string][], rules: Partial<DateRules> = {}) =>
	it.each(list)(`${locale}: "%s" is %s`, (text, expected) =>
		expect(read(text, locale, rules)).toBe(expected)
	);

describe('dates in numbers', () => {
	cases('de', [
		['24.12.', '2026-12-24'],
		['24.12', '2026-12-24'],
		['24.12.2026', '2026-12-24'],
		['24.12.26', '2026-12-24'],
		['24. 12. 2026', '2026-12-24'],
		[' 1.2.27 ', '2027-02-01'],
		['01.02.2027', '2027-02-01'],
		['3/4/2027', '2027-04-03'],
		['24/12', '2026-12-24'],
		['24-12-2026', '2026-12-24'],
		['2026-12-24', '2026-12-24'],
		['24122026', '2026-12-24'],
		['am 24.12.', '2026-12-24'],
		// December 2024, or 24 December? It asks.
		['12/24', 'unknown'],
		['12.24.2026', 'unknown']
	]);
	cases('en', [
		['12/24', '2026-12-24'],
		['12/24/2026', '2026-12-24'],
		['12/24/26', '2026-12-24'],
		['3/4/2027', '2027-03-04'],
		['24/12', '2026-12-24'],
		['24/12/2026', '2026-12-24'],
		['12-24-2026', '2026-12-24'],
		['2026-12-24', '2026-12-24'],
		['24.12.', '2026-12-24'],
		['3.4.2027', '2027-04-03'],
		['12242026', '2026-12-24'],
		['12.24.2026', 'unknown'],
		['24/24', 'unknown']
	]);
});

describe('the year', () => {
	cases('de', [
		// Without one: the next such day, also across the end of the year …
		['22.12.', '2026-12-22'],
		['31.12.', '2026-12-31'],
		['1.1.', '2027-01-01'],
		['1.7.', '2027-07-01'],
		// … or the one that has just been.
		['20.12.', '2026-12-20'],
		['22.11.', '2026-11-22'],
		['21.11.', '2027-11-21'],
		// Two digits are near today.
		['1.1.00', '2000-01-01'],
		['1.1.76', '2076-01-01'],
		['1.1.77', '1977-01-01'],
		['1.1.99', '1999-01-01'],
		['1.1.202', 'unknown'],
		['1.1.0026', 'unknown'],
		['1.1.20266', 'unknown'],
		['1.1.2', 'unknown']
	]);
	it('looks back in a field for the past', () => {
		expect(read('1.7.', 'de', { prefer: 'past' })).toBe('2026-07-01');
		expect(read('31.12.', 'de', { prefer: 'past' })).toBe('2026-12-31');
		expect(read('15.2.', 'de', { prefer: 'past' })).toBe('2026-02-15');
		expect(readDate('28.12.', { locale: 'de', today: '2027-01-03' }).date).toBe('2026-12-28');
	});
	it('counts days across the year', () => {
		const rules = { locale: 'de' as const, today: '2026-12-31' };
		expect(readDate('morgen', rules).date).toBe('2027-01-01');
		expect(readDate('+60', rules).date).toBe('2027-03-01');
		expect(readDate('in 2 monaten', rules).date).toBe('2027-02-28');
	});
});

describe('days that do not exist', () => {
	cases('de', [
		['29.2.2028', '2028-02-29'],
		['29.2.2027', 'missing'],
		['29.2.27', 'missing'],
		['29.2.', '2028-02-29'],
		['30.2.', 'missing'],
		['31.4.', 'missing'],
		['31.4.2027', 'missing'],
		['32.1.', 'missing'],
		['0.1.', 'missing'],
		['29. Februar 2027', 'missing']
	]);
	cases('en', [
		['2/29/2028', '2028-02-29'],
		['2/29/2027', 'missing'],
		['2/29', '2028-02-29'],
		['2/30', 'missing'],
		['Feb 29, 2027', 'missing'],
		['2027-02-29', 'missing']
	]);
	it('keeps to leap years around 2100', () => {
		expect(readDate('29.2.', { locale: 'de', today: '2097-01-01' }).date).toBe('2104-02-29');
		expect(read('29.2.2100', 'de')).toBe('missing');
	});
});

describe('words', () => {
	cases('de', [
		['heute', '2026-12-22'],
		['Morgen', '2026-12-23'],
		['übermorgen', '2026-12-24'],
		['u\u0308bermorgen', '2026-12-24'],
		['uebermorgen', '2026-12-24'],
		['gestern', '2026-12-21'],
		['+3', '2026-12-25'],
		['+ 3', '2026-12-25'],
		['+3 Tage', '2026-12-25'],
		['+2w', '2027-01-05'],
		['-1', '2026-12-21'],
		['in 3 Tagen', '2026-12-25'],
		['in einem Tag', '2026-12-23'],
		['in 2 Wochen', '2027-01-05'],
		['in einer Woche', '2026-12-29'],
		['in 1 Monat', '2027-01-22'],
		['vor 3 Tagen', '2026-12-19'],
		['Freitag', '2026-12-25'],
		['fr', '2026-12-25'],
		['Mo.', '2026-12-28'],
		// Today is a Tuesday: the next one.
		['dienstag', '2026-12-29'],
		['am Sonntag', '2026-12-27'],
		['nächsten Freitag', '2026-12-25'],
		['24. Dezember', '2026-12-24'],
		['24. Dez. 2026', '2026-12-24'],
		['3 märz', '2027-03-03'],
		['3. Mrz 28', '2028-03-03'],
		['Donnerstag, 24. Dezember 2026', '2026-12-24'],
		['Do, 24.12.', '2026-12-24'],
		['do 24.12.2026', '2026-12-24'],
		// The 24th is a Thursday.
		['Fr, 24.12.2026', 'unknown'],
		['tomorrow', '2026-12-23']
	]);
	cases('en', [
		['today', '2026-12-22'],
		['Tomorrow', '2026-12-23'],
		['day after tomorrow', '2026-12-24'],
		['yesterday', '2026-12-21'],
		['+3', '2026-12-25'],
		['in 3 days', '2026-12-25'],
		['in a week', '2026-12-29'],
		['in two weeks', '2027-01-05'],
		['in 1 month', '2027-01-22'],
		['3 days ago', '2026-12-19'],
		['friday', '2026-12-25'],
		['next Friday', '2026-12-25'],
		['Tue', '2026-12-29'],
		['24 Dec', '2026-12-24'],
		['24 Dec 2026', '2026-12-24'],
		['24th of December', '2026-12-24'],
		['December 24', '2026-12-24'],
		['Dec 24, 2026', '2026-12-24'],
		['May 1', '2027-05-01'],
		['Thursday, 24 December 2026', '2026-12-24'],
		['Thu 12/24', '2026-12-24'],
		['Friday, 24 December 2026', 'unknown'],
		['morgen', '2026-12-23']
	]);
});

describe('what it does not understand', () => {
	for (const locale of ['de', 'en'] as const)
		cases(
			locale,
			[
				'x',
				'24',
				'3',
				'2026',
				'12.2026',
				'bald',
				'soon',
				'in tagen',
				'3 tage',
				'in 3',
				'in 3 days ago',
				'+3 birnen',
				'24.12.2026 abends',
				'24.12.-26.12.',
				'dezember',
				'constructor',
				'in constructor tagen',
				'+9999 monate',
				'24..12',
				'24/12.2026'
			].map((text) => [text, 'unknown'])
		);
	it('reads an empty field as no date', () => {
		expect(read('', 'de')).toBe('');
		expect(read('   ', 'en', { min: TODAY })).toBe('');
	});
});

describe('limits', () => {
	it('says which one was crossed', () => {
		expect(read('20.12.2026', 'de', { min: TODAY })).toBe('min');
		expect(read('morgen', 'de', { max: TODAY })).toBe('max');
		expect(read('22.12.', 'de', { min: TODAY, max: TODAY })).toBe(TODAY);
	});
	it('takes the year that fits, but only one nearby', () => {
		expect(read('3.1.', 'de', { min: '2027-12-28' })).toBe('2028-01-03');
		expect(read('25.12.', 'de', { min: '2026-12-28' })).toBe('min');
		expect(read('30.12.', 'de', { max: '2026-01-10' })).toBe('2025-12-30');
	});
});

describe('how a day is written', () => {
	it('follows the language', () => {
		expect(writeDate('2026-12-04', 'de')).toBe('04.12.2026');
		expect(writeDate('2026-12-04', 'en')).toBe('4 Dec 2026');
		expect(writeDate('', 'de')).toBe('');
		expect(writeDate(null, 'en')).toBe('');
	});
	it('is understood again, every day of a year', () => {
		for (const locale of ['de', 'en'] as const)
			for (let i = 0; i < 366; i++) {
				const d = new Date(2028, 0, 1 + i);
				const date = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
				expect(read(writeDate(date, locale), locale)).toBe(date);
			}
	});
});
