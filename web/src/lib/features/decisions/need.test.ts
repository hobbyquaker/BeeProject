import { beforeEach, describe, expect, it } from 'vitest';
import type { NotNeeded, OptionDependency, TaskSummary } from '$lib/api';
import { i18n } from '$lib/i18n/index.svelte';
import { groupOptions, isOver, notNeededText, waitText } from './need';

const ref = { id: 1, task_id: 2, ref: 'BAD-2', question: 'Fliesen oder Vinyl?' };
const option = (option_id: number, decision_id: number, state: OptionDependency['state']) =>
	({ option_id, decision_id, state }) as OptionDependency;

describe('tasks that depend on a decision', () => {
	beforeEach(() => i18n.set('de'));

	it('says what a task waits for', () => {
		expect(waitText(ref)).toBe('Wartet auf Entscheidung: Fliesen oder Vinyl?');
		expect(waitText({ ...ref, question: null })).toBe('Wartet auf eine Entscheidung in BAD-2');
	});
	it('says why one is not needed', () => {
		expect(notNeededText({ ...ref, chosen: 'Vinyl' })).toBe(
			'Entfällt: Bei „Fliesen oder Vinyl?“ fiel die Wahl auf „Vinyl“'
		);
		expect(notNeededText({ ...ref, question: null, chosen: null })).toBe(
			'Entfällt wegen einer Entscheidung in BAD-2'
		);
	});
	it('strikes out what is done or not needed', () => {
		const task = (category: TaskSummary['status_category'], not_needed: NotNeeded | null) =>
			isOver({ status_category: category, not_needed });
		expect(task('ready', null)).toBe(false);
		expect(task('done', null)).toBe(true);
		expect(task('ready', { ...ref, chosen: 'Vinyl' })).toBe(true);
	});
	it('takes options of one decision as "one of these"', () => {
		const groups = groupOptions([
			option(1, 1, 'not_chosen'),
			option(2, 1, 'chosen'),
			option(3, 2, 'not_chosen'),
			option(4, 3, 'open')
		]);
		expect(groups.map((g) => [g.options.length, g.state])).toEqual([
			[2, 'chosen'],
			[1, 'not_chosen'],
			[1, 'open']
		]);
	});
});
