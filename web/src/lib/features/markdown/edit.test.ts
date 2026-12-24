import { describe, expect, it } from 'vitest';
import {
	applyEdit,
	continueList,
	indentList,
	insertBlocks,
	insertLink,
	mapPosition,
	toggleCode,
	toggleLines,
	toggleWrap,
	type Edit,
	type TextState
} from './edit';
import { matchPeople, mentionQuery } from './mentions';

/** "a [b] c": the brackets « » are the selection, | is the caret. */
function parse(s: string): TextState {
	if (s.includes('|')) {
		const start = s.indexOf('|');
		return { value: s.replace('|', ''), start, end: start };
	}
	const start = s.indexOf('«');
	const end = s.indexOf('»') - 1;
	return { value: s.replace(/[«»]/g, ''), start, end };
}
function show({ value, start, end }: TextState): string {
	if (start === end) return value.slice(0, start) + '|' + value.slice(start);
	return value.slice(0, start) + '«' + value.slice(start, end) + '»' + value.slice(end);
}
function run(s: string, fn: (t: TextState) => Edit | null): string | null {
	const state = parse(s);
	const edit = fn(state);
	return edit && show(applyEdit(state.value, edit));
}

describe('toggleWrap', () => {
	const bold = (s: string) => run(s, (t) => toggleWrap(t, '**'));
	it.each([
		['a «b» c', 'a **«b»** c'],
		['a **«b»** c', 'a «b» c'],
		['a «**b**» c', 'a «b» c'],
		['a «b »c', 'a **«b»** c'],
		['a |', 'a **|**'],
		['**|**', '|'],
		['Flie|sen', '**Flie|sen**'],
		['**Flie|sen**', 'Flie|sen'],
		['Fliesen|', 'Fliesen**|**']
	])('%s → %s', (a, b) => expect(bold(a)).toBe(b));
	it('makes a block of several lines of code', () => {
		expect(run('x «a\nb»', toggleCode)).toBe('x \n```\n«a\nb»\n```');
		expect(run('«a»', toggleCode)).toBe('`«a»`');
	});
});

describe('insertLink', () => {
	it.each([
		['«Fliesen»', '[Fliesen](«https://»)'],
		['|', '[|](https://)'],
		['«https://a.de»', '[|](https://a.de)']
	])('%s → %s', (a, b) => expect(run(a, (t) => insertLink(t))).toBe(b));
	it('takes a pasted address', () =>
		expect(run('«Fliesen» x', (t) => insertLink(t, 'https://a.de'))).toBe(
			'[Fliesen](https://a.de)| x'
		));
});

describe('toggleLines', () => {
	it.each([
		['bullet', 'a|', '- a|'],
		['bullet', '- a|', 'a|'],
		['bullet', '- [ ] a|', '- a|'],
		['task', '- a|', '- [ ] a|'],
		['task', '- [x] a|', 'a|'],
		['ordered', '«a\n\nb»', '«1. a\n\n2. b»'],
		['ordered', '«- a\n- b»\nc', '«1. a\n2. b»\nc'],
		['quote', '«- a\nb»', '«> - a\n> b»'],
		['heading', 'a|', '## a|'],
		['heading', '## a|', '### a|'],
		['heading', '### a|', 'a|'],
		['bullet', '|', '- |']
	] as const)('%s: %j → %j', (kind, a, b) => {
		expect(run(a, (t) => toggleLines(t, kind))).toBe(b);
	});
});

describe('continueList', () => {
	it.each([
		['- a|', '- a\n- |'],
		['- a|b', '- a\n- |b'],
		['  * a|', '  * a\n  * |'],
		['9. a|', '9. a\n10. |'],
		['- [x] a|', '- [x] a\n- [ ] |'],
		['> a|', '> a\n> |'],
		['> - a|', '> - a\n> - |'],
		['- a\n- |', '- a\n|'],
		['- [ ] |', '|'],
		['> |', '|'],
		['> a\n> |', '> a\n\n|'],
		['> a\n>|', '> a\n\n|'],
		['> a\n> |\n> b', '> a\n\n|\n> b'],
		['> a\n\n> |', '> a\n\n|'],
		['> - a\n> - |', '> - a\n> |'],
		['> - a\n> |', '> - a\n\n|'],
		['1. a\n   - |', '1. a\n2. |'.replace('2.', '-')],
		['a|', null],
		['|- a', null],
		['```\n- a|', null]
	])('%j → %j', (a, b) => expect(run(a, continueList)).toBe(b));
});

describe('indentList', () => {
	const tab = (s: string) => run(s, (t) => indentList(t, 1));
	const back = (s: string) => run(s, (t) => indentList(t, -1));
	it('goes one level below the item above and no further', () => {
		expect(tab('- a\n- b|')).toBe('- a\n  - b|');
		expect(tab('- a\n  - b|')).toBeNull();
		expect(tab('1. a\n2. b|')).toBe('1. a\n   1. b|');
		expect(tab('- a|')).toBeNull();
		expect(tab('text|')).toBeNull();
	});
	it('and back', () => {
		expect(back('- a\n  - b|')).toBe('- a\n- b|');
		expect(back('1. a\n   1. b|')).toBe('1. a\n2. b|');
		expect(back('- a|')).toBeNull();
	});
	it('moves all selected lines', () => {
		expect(tab('- a\n«- b\n  - c»')).toBe('- a\n«  - b\n    - c»');
	});
});

describe('insertBlocks', () => {
	const put = (s: string, ...b: string[]) => run(s, (t) => insertBlocks(t, b));
	it.each([
		['|', '![a]()\n|'],
		['Text|', 'Text\n\n![a]()\n|'],
		['Text\n|', 'Text\n\n![a]()\n|'],
		['Te|xt', 'Te\n\n![a]()\n\n|xt'],
		['![x](/1)\n|', '![x](/1)\n![a]()\n|'],
		['- a|', '- a\n  ![a]()\n|'],
		['|\nText', '![a]()|\nText']
	])('%j → %j', (a, b) => expect(put(a, '![a]()')).toBe(b));
	it('puts several below each other', () => expect(put('|', 'A', 'B')).toBe('A\nB\n|'));
});

it('mapPosition', () => {
	expect([2, 5, 7, 10].map((p) => mapPosition(p, 4, 8, 1))).toEqual([2, 5, 5, 7]);
});

describe('mention completion', () => {
	const at = (s: string) => {
		const { value, start } = parse(s);
		return mentionQuery(value, start);
	};
	it('finds what is being typed', () => {
		expect(at('Hallo @Ma|')).toEqual({ from: 6, query: 'Ma' });
		expect(at('@|')).toEqual({ from: 0, query: '' });
		expect(at('@Maja Ho|')).toEqual({ from: 0, query: 'Maja Ho' });
		expect(at('mail@ex|')).toBeNull();
		expect(at('@Maja\nHo|')).toBeNull();
		expect(at('@ x|')).toBeNull();
	});
	it('matches any part of the name, the beginning first', () => {
		const people = ['Anna Maier', 'Maja Honig', 'Willi Wachs'].map((name, id) => ({ id, name }));
		expect(matchPeople(people, 'ma').map((p) => p.name)).toEqual(['Maja Honig', 'Anna Maier']);
		expect(matchPeople(people, 'maja h')).toHaveLength(1);
		expect(matchPeople(people, 'maja honig ')).toHaveLength(0);
	});
});
