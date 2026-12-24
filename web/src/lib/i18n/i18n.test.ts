import { beforeEach, describe, expect, it } from 'vitest';
import { de } from './de';
import { en } from './en';
import {
	defineMessages,
	formatBytes,
	formatCountdown,
	formatDate,
	formatDay,
	formatMoney,
	formatRelative,
	i18n,
	parseDate,
	parseMoney,
	t,
	toDateString
} from './index.svelte';

const inDays = (n: number) => {
	const d = new Date();
	d.setDate(d.getDate() + n);
	return toDateString(d);
};
/** Intl uses narrow and non-breaking spaces; compare with plain ones. */
const plain = (s: string) => s.replace(/[\u00a0\u202f]/g, ' ');

beforeEach(() => i18n.set('en'));

describe('dictionaries', () => {
	it('have the same keys in both languages', () => {
		expect(Object.keys(de).sort()).toEqual(Object.keys(en).sort());
	});

	it('use the same placeholders in both languages', () => {
		const vars = (m: unknown) =>
			[...JSON.stringify(m).matchAll(/\{(\w+)\}/g)].map((x) => x[1]).sort();
		for (const key of Object.keys(en) as (keyof typeof en)[]) {
			expect(new Set(vars(de[key])), key).toEqual(new Set(vars(en[key])));
		}
	});
});

describe('t and defineMessages', () => {
	it('translates and follows the language switch', () => {
		expect(t('common.save')).toBe('Save');
		i18n.set('de');
		expect(t('common.save')).toBe('Speichern');
		expect(document.documentElement.lang).toBe('de');
		expect(localStorage.getItem('bee.locale')).toBe('de');
	});

	it('interpolates parameters and picks plural forms', () => {
		const tt = defineMessages({
			en: {
				hello: 'Hello {name}',
				tasks: { zero: 'no tasks', one: '{count} task', other: '{count} tasks' }
			},
			de: {
				hello: 'Hallo {name}',
				tasks: { zero: 'keine Aufgaben', one: '{count} Aufgabe', other: '{count} Aufgaben' }
			}
		});
		expect(tt('hello', { name: 'Maja' })).toBe('Hello Maja');
		expect(tt('tasks', { count: 0 })).toBe('no tasks');
		expect(tt('tasks', { count: 1 })).toBe('1 task');
		expect(tt('tasks', { count: 5 })).toBe('5 tasks');
		i18n.set('de');
		expect(tt('tasks', { count: 1 })).toBe('1 Aufgabe');
		expect(tt('hello')).toBe('Hallo {name}');
	});
});

describe('formatting', () => {
	it('formats money from cents in the UI language', () => {
		expect(plain(formatMoney(4598, 'EUR'))).toBe('€45.98');
		expect(formatMoney(null)).toBe('–');
		expect(plain(formatMoney(120000, 'EUR', { whole: true }))).toBe('€1,200');
		i18n.set('de');
		expect(plain(formatMoney(4598, 'EUR'))).toBe('45,98 €');
		expect(plain(formatMoney(185000, 'CHF'))).toBe('1.850,00 CHF');
	});

	it('parses typed prices into cents', () => {
		expect(parseMoney('12,50')).toBe(1250);
		expect(parseMoney('12.50')).toBe(1250);
		expect(parseMoney('€ 12')).toBe(1200);
		expect(parseMoney('1.234,56 €')).toBe(123456);
		expect(parseMoney('1,234.56')).toBe(123456);
		expect(parseMoney('1.234')).toBe(123400);
		expect(parseMoney('0,5')).toBe(50);
		expect(parseMoney('7,999')).toBe(799900);
		expect(parseMoney('')).toBeNull();
		expect(parseMoney('abc')).toBeNull();
	});

	it('keeps dates on their day', () => {
		expect(toDateString(parseDate('2027-01-31'))).toBe('2027-01-31');
		expect(formatDate('2027-02-03', 'medium')).toBe('3 Feb 2027');
		i18n.set('de');
		expect(formatDate('2027-02-03', 'medium')).toBe('3. Feb. 2027');
	});

	it('names the days around today', () => {
		expect(formatDay(inDays(0))).toBe('Today');
		expect(formatDay(inDays(1))).toBe('Tomorrow');
		expect(formatDay(inDays(-1))).toBe('Yesterday');
	});

	it('counts down to a target date', () => {
		expect(formatCountdown(inDays(34))).toBe('in 34 days');
		expect(formatCountdown(inDays(1))).toBe('in 1 day');
		expect(formatCountdown(inDays(0))).toBe('today');
		expect(formatCountdown(inDays(-3))).toBe('3 days ago');
		i18n.set('de');
		expect(formatCountdown(inDays(34))).toBe('in 34 Tagen');
		expect(formatCountdown(inDays(-3))).toBe('vor 3 Tagen');
		expect(formatCountdown(inDays(0))).toBe('heute');
	});

	it('formats relative times and sizes', () => {
		const now = new Date('2027-01-10T12:00:00Z');
		expect(formatRelative('2027-01-10T11:59:40Z', now)).toBe('just now');
		expect(formatRelative('2027-01-10T11:55:00Z', now)).toBe('5 minutes ago');
		expect(formatRelative('2027-01-09T12:00:00Z', now)).toBe('yesterday');
		expect(formatBytes(1_234_567)).toBe('1.2 MB');
	});
});
