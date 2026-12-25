import { describe, expect, it } from 'vitest';
import type { Member } from '$lib/api';
import {
	categoryEffect,
	changedFields,
	currencyItems,
	defaultMoveTarget,
	dropIndex,
	excerpt,
	firstName,
	freeColor,
	greeting,
	insertIndex,
	isLastDone,
	isLastOwner,
	labelNameTaken,
	moveItem,
	nextTarget,
	nextYearOf,
	rebaseForm,
	rowShift,
	settleOffset,
	suggestCopyKey,
	suggestFreeKey,
	withNextYear
} from './logic';

describe('overview', () => {
	it('greets by the hour and by the first name', () => {
		expect([4, 5, 10, 11, 17, 18, 23].map(greeting)).toEqual([
			'greet.evening',
			'greet.morning',
			'greet.morning',
			'greet.day',
			'greet.day',
			'greet.evening',
			'greet.evening'
		]);
		expect(firstName('  Maja Honig ')).toBe('Maja');
		expect(firstName('')).toBe('');
	});

	it('turns markdown into a plain teaser', () => {
		expect(
			excerpt('# Bad\n\nDas **alte** Bad, _komplett_.\n\n- [x] [Ideen](https://x.org)\n- `Budget`')
		).toBe('Bad Das alte Bad, komplett. Ideen Budget');
		expect(excerpt('![Plan](/api/v1/attachments/1/raw)\n```\ncode\n```\nText')).toBe('Text');
		expect(excerpt('| a | b |\n|---|---|\n| 1 | 2 |')).toBe('a b 1 2');
		expect(excerpt('3 * 4 * 5, snake_case_name')).toBe('3 * 4 * 5, snake_case_name');
	});

	it('finds the next target date and skips past ones', () => {
		const p = (target_date: string | null) => ({ target_date });
		const list = [p(null), p('2027-06-12'), p('2026-12-22'), p('2026-01-01')];
		expect(nextTarget(list, '2026-12-22')).toBe(list[2]);
		expect(nextTarget(list, '2026-12-23')).toBe(list[1]);
		expect(nextTarget(list, '2028-01-01')).toBeNull();
	});
});

describe('suggestFreeKey', () => {
	it('numbers the key when it is taken, within six characters', () => {
		expect(suggestFreeKey('Garten', new Set())).toBe('GAR');
		expect(suggestFreeKey('Garten', new Set(['GAR']))).toBe('GAR2');
		expect(suggestFreeKey('Garten', new Set(['GAR', 'GAR2']))).toBe('GAR3');
		expect(suggestFreeKey('', new Set(['GAR']))).toBe('');
	});
});

describe('general form', () => {
	it('follows the server in untouched fields and keeps edits', () => {
		const base = { name: 'A', text: 'x' };
		const next = { name: 'B', text: 'y' };
		expect(rebaseForm({ name: 'A', text: 'mine' }, base, next)).toEqual({
			name: 'B',
			text: 'mine'
		});
		expect(changedFields({ name: 'B', text: 'mine' }, next)).toEqual({ text: 'mine' });
		expect(changedFields(next, next)).toEqual({});
	});

	it('offers the currency in use even if it is an unusual one', () => {
		expect(currencyItems('EUR', 'en')[0]).toEqual({ value: 'EUR', label: 'EUR · Euro' });
		expect(currencyItems('XYZ', 'en')[0].value).toBe('XYZ');
		expect(currencyItems('??', 'en')[0]).toEqual({ value: '??', label: '??' });
	});
});

describe('columns', () => {
	const s = (id: number, category: 'backlog' | 'ready' | 'active' | 'done') => ({ id, category });
	const board = [s(1, 'backlog'), s(2, 'backlog'), s(3, 'ready'), s(4, 'active'), s(5, 'done')];

	it('moves an item', () => {
		expect(moveItem([1, 2, 3, 4], 0, 2)).toEqual([2, 3, 1, 4]);
		expect(moveItem([1, 2, 3, 4], 3, 0)).toEqual([4, 1, 2, 3]);
	});

	it('puts a new column behind its kind', () => {
		expect(insertIndex(board, 'backlog')).toBe(2);
		expect(insertIndex(board, 'ready')).toBe(3);
		expect(insertIndex(board, 'done')).toBe(5);
		expect(insertIndex([s(5, 'done')], 'ready')).toBe(0);
	});

	it('finds the place of a dragged row, also with different heights', () => {
		const rows = [
			{ top: 0, height: 50 },
			{ top: 50, height: 100 },
			{ top: 150, height: 50 }
		];
		expect(dropIndex(rows, 0, 0)).toBe(0);
		expect(dropIndex(rows, 0, 49)).toBe(0);
		expect(dropIndex(rows, 0, 51)).toBe(1);
		expect(dropIndex(rows, 0, 200)).toBe(2);
		expect(dropIndex(rows, 2, -51)).toBe(1);
		expect(dropIndex(rows, 2, -150)).toBe(0);
		expect([0, 1, 2].map((i) => rowShift(rows, 0, 1, i))).toEqual([0, -50, 0]);
		expect([0, 1, 2].map((i) => rowShift(rows, 2, 0, i))).toEqual([50, 50, 0]);
		expect(settleOffset(rows, 0, 1)).toBe(100);
		expect(settleOffset(rows, 2, 0)).toBe(-150);
	});

	it('guards the last done column and picks where tasks go', () => {
		expect(isLastDone(board, 5)).toBe(true);
		expect(isLastDone(board, 4)).toBe(false);
		expect(isLastDone([...board, s(6, 'done')], 5)).toBe(false);
		expect(defaultMoveTarget(board, 1)).toBe(2);
		expect(defaultMoveTarget(board, 4)).toBe(3);
		expect(defaultMoveTarget([s(1, 'ready'), s(2, 'done')], 1)).toBe(2);
		expect(defaultMoveTarget([s(1, 'done')], 1)).toBeNull();
	});

	it('knows what a change of kind does to the tasks', () => {
		expect(categoryEffect('backlog', 'ready')).toBeNull();
		expect(categoryEffect('ready', 'ready')).toBeNull();
		expect(categoryEffect('ready', 'active')).toBe('start');
		expect(categoryEffect('active', 'done')).toBe('finish');
		expect(categoryEffect('done', 'active')).toBe('reopen');
		expect(categoryEffect('done', 'backlog')).toBe('reset');
		expect(categoryEffect('active', 'ready')).toBe('unstart');
	});
});

describe('labels and people', () => {
	it('compares label names without case', () => {
		const labels = [{ id: 1, name: 'Bad' }];
		expect(labelNameTaken(labels, ' bad ')).toBe(true);
		expect(labelNameTaken(labels, 'bad', 1)).toBe(false);
	});

	it('offers an unused colour', () => {
		expect(freeColor(['#0', '#1', '#2'], ['#1'])).toBe('#2');
		expect(freeColor(['#0', '#1', '#2'], ['#1', '#2'])).toBe('#1');
	});

	it('spots the last owner', () => {
		const m = (id: number, role: Member['role']) => ({ user: { id }, role }) as Member;
		expect(isLastOwner([m(1, 'owner'), m(2, 'member')], 1)).toBe(true);
		expect(isLastOwner([m(1, 'owner'), m(2, 'member')], 2)).toBe(false);
		expect(isLastOwner([m(1, 'owner'), m(2, 'owner')], 1)).toBe(false);
	});
});

describe('duplicating a project', () => {
	it('offers the same day in the next year to come', () => {
		expect(nextYearOf('2025-06-14', '2026-02-01')).toEqual({ date: '2026-06-14', years: 1 });
		expect(nextYearOf('2023-06-14', '2026-07-01')).toEqual({ date: '2027-06-14', years: 4 });
		expect(nextYearOf('2026-08-01', '2026-07-01')).toEqual({ date: '2027-08-01', years: 1 });
		expect(nextYearOf('2024-02-29', '2024-12-01').date).toBe('2025-02-28');
	});

	it('moves a year in the name on', () => {
		expect(withNextYear('Birthday 2025', 1)).toBe('Birthday 2026');
		expect(withNextYear('Garden', 1)).toBeNull();
		expect(withNextYear('Part no. 120255', 1)).toBeNull();
	});

	it('suggests a key that looks like the old one', () => {
		expect(suggestCopyKey('BDAY', 'Birthday 2026', new Set(['BDAY']))).toBe('BDAY26');
		expect(suggestCopyKey('BDAY25', 'Birthday 2026', new Set())).toBe('BDAY26');
		expect(suggestCopyKey('GARDEN', 'Garden (copy)', new Set(['GARDEN', 'GARDE2']))).toBe('GARDE3');
		expect(suggestCopyKey('BDAY', 'Birthday 2026', new Set(['BDAY26']))).toBe('BDAY2');
	});
});
