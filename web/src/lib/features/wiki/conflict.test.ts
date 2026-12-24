import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import type { WikiPage } from '$lib/api';
import { i18n } from '$lib/i18n/index.svelte';
import Conflict from './Conflict.svelte';

const text = (a: string, b: string) => `${a}\n\nMitte\n\n${b}`;
const theirs = {
	path: 'haus',
	title: 'Haus',
	body: text('ihr Anfang', 'ihr Ende'),
	revision: 'r2',
	updated_at: '2026-12-22T12:00:00Z',
	updated_by: { id: 2, name: 'Willi', email: '', avatar_url: null },
	breadcrumbs: [],
	backlinks: []
} satisfies WikiPage;

function open() {
	i18n.set('en');
	const onsave = vi.fn(async () => {});
	const onedit = vi.fn();
	render(Conflict, {
		base: { title: 'Haus', body: text('Anfang', 'Ende') },
		mine: { title: 'Mein Haus', body: text('mein Anfang', 'mein Ende') },
		theirs,
		onsave,
		onedit,
		oncancel: () => {}
	});
	return { onsave, onedit, user: userEvent.setup() };
}

it('saves what was chosen at each place, and only when all are decided', async () => {
	const { onsave, user } = open();
	const save = screen.getByRole('button', { name: 'Save' });
	expect(save).toBeDisabled();
	await user.click(screen.getAllByRole('button', { name: 'Take mine' })[0]);
	expect(save).toBeDisabled();
	await user.click(screen.getAllByRole('button', { name: 'Take the other one' })[1]);
	await user.click(save);
	// Only one of the two changed the title: that is no question.
	expect(onsave).toHaveBeenCalledWith({
		title: 'Mein Haus',
		body: text('mein Anfang', 'ihr Ende')
	});
});

it('hands both versions to the editor', async () => {
	const { onedit, user } = open();
	await user.click(screen.getByRole('button', { name: 'Edit by hand' }));
	const { body } = onedit.mock.calls[0][0];
	for (const part of ['mein Anfang', 'ihr Anfang', 'mein Ende', 'ihr Ende'])
		expect(body).toContain(part);
});
