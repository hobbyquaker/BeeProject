import { describe, expect, it } from 'vitest';
import { renderMarkdown } from './render';
import { layoutTables, longTokens, planTable, textWidth } from './tables';

const render = (source: string) => {
	const el = document.createElement('div');
	el.append(renderMarkdown(source));
	return el;
};
const row = (cells: string[]) => `| ${cells.join(' | ')} |`;
const table = (...rows: string[][]) =>
	[row(rows[0]), row(rows[0].map(() => '---')), ...rows.slice(1).map(row)].join('\n');

describe('planTable', () => {
	it('keeps short texts on one line and gives long ones room for a few words', () => {
		const { widths } = planTable([
			['Nr.', 'Bemerkung', 'Kurz'],
			['1', 'Wort '.repeat(8), 'an'],
			['2', 'Wort '.repeat(60), 'aus']
		]);
		expect(widths[0]).toBeLessThan(5);
		expect(widths[1]).toBe(36);
		expect(widths[2]).toBeLessThan(6);
	});

	it('counts the longest line of a cell, not the whole cell', () => {
		expect(planTable([['eins\nzwei\ndrei']])).toEqual(planTable([['zwei']]));
	});

	it('pins a narrow first column only, and none of two', () => {
		const pin = (first: string, columns: number) =>
			planTable([[first, ...Array<string>(columns - 1).fill('x')]]).pin;
		expect(pin('Drucker', 5)).toBe('always');
		expect(pin('Zutrittskontrollsystem', 5)).toBe('wide');
		expect(pin('Ein langer Satz, '.repeat(5), 5)).toBeNull();
		expect(pin('Drucker', 2)).toBeNull();
	});

	it('lives with rows of different length and with nothing', () => {
		expect(planTable([['a'], ['a', 'b']]).widths).toHaveLength(2);
		expect(planTable([]).widths).toEqual([]);
	});

	it('takes narrow letters for narrower than capitals', () => {
		expect(textWidth('ill')).toBeLessThan(textWidth('aaa'));
		expect(textWidth('aaa')).toBeLessThan(textWidth('WWW'));
	});
});

describe('longTokens', () => {
	const found = (text: string) => longTokens(text).map(({ from, to }) => text.slice(from, to));

	it('finds addresses, paths and serial numbers', () => {
		expect(found('siehe https://example.org/a/b/c-1 und /srv/sicherung/alles.tar')).toEqual([
			'https://example.org/a/b/c-1',
			'/srv/sicherung/alles.tar'
		]);
		expect(found('Nr. NW9K2204417700318845200917AABX')).toEqual(['NW9K2204417700318845200917AABX']);
	});

	it('leaves words whole, however German, and short numbers', () => {
		expect(
			found('Wärmepumpenaußeneinheit, (Kondensatwannenheizung) Vor-Ort-Besichtigungstermin')
		).toEqual([]);
		expect(found('00:1A:2B:3C:4D:5E 12.03.2025')).toEqual([]);
	});

	it('breaks what no word can be', () => {
		expect(found('a'.repeat(41))).toHaveLength(1);
	});
});

describe('tables on the page', () => {
	it('carry their widths in the first rows and scroll in a box of their own', () => {
		const el = render(table(['Gerät', 'Notiz', 'Ort'], ['a', 'b', 'c'], ['d', 'e', 'f']));
		expect(el.querySelector('.md-table > .md-scroll > table')).not.toBeNull();
		const widths = [...el.querySelectorAll('tr')].map(
			(tr) => (tr.firstElementChild as HTMLElement).style.getPropertyValue('--w') !== ''
		);
		expect(widths).toEqual([true, true, false]);
	});

	it('mark a long address inside its link without changing the text', () => {
		const url = 'https://example.org/handbuch/kapitel-1/anhang';
		const el = render(table(['Gerät', 'Adresse'], ['x', url]));
		expect(el.querySelector('a > .md-long')).toHaveTextContent(url);
		expect(el.querySelectorAll('td')[1].textContent).toBe(url);
	});

	it('do nothing where there is no table', () => {
		const el = document.createElement('div');
		el.innerHTML = '<p>Text</p>';
		layoutTables(el);
		expect(el.innerHTML).toBe('<p>Text</p>');
	});
});
