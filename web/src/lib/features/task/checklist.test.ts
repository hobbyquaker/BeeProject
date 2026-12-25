import { render } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { i18n } from '$lib/i18n/index.svelte';
import ChecklistProgress from './ChecklistProgress.svelte';
import { checklistText } from './checklist';

const task = (checklist_done_count: number, checklist_count: number) => ({
	checklist_count,
	checklist_done_count
});

describe('the progress of a checklist', () => {
	beforeEach(() => i18n.set('de'));
	afterEach(() => i18n.set('en'));

	it('is short on the card and a sentence for screen readers', () => {
		const { container } = render(ChecklistProgress, { task: task(3, 19) });
		expect(container.querySelector('[aria-hidden="true"]:not(svg)')).toHaveTextContent(
			'3/19 erledigt'
		);
		expect(container.querySelector('.sr-only')).toHaveTextContent(
			'3 von 19 Punkten der Checkliste erledigt'
		);
		expect(container.querySelector('.text-success-text')).toBeNull();
	});

	it('reads as done when every box is ticked', () => {
		const { container } = render(ChecklistProgress, { task: task(2, 2) });
		expect(container.querySelector('.text-success-text')).toHaveTextContent('2/2 erledigt');
	});

	it('is not there without boxes', () => {
		const { container } = render(ChecklistProgress, { task: task(0, 0) });
		expect(container).toHaveTextContent(/^$/);
		expect(checklistText(task(0, 0))).toBeNull();
	});
});
