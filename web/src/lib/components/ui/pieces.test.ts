import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { createRawSnippet } from 'svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '$lib/api';
import { i18n } from '$lib/i18n/index.svelte';
import CountBadge from './CountBadge.svelte';
import EmptyState from './EmptyState.svelte';
import ErrorState from './ErrorState.svelte';
import FilterChip from './FilterChip.svelte';
import FormActions from './FormActions.svelte';
import PageHeader from './PageHeader.svelte';
import Toolbar from './Toolbar.svelte';
import DialogFixture from './DialogFixture.test.svelte';

const text = (s: string) => createRawSnippet(() => ({ render: () => `<span>${s}</span>` }));

beforeEach(() => i18n.set('en'));

describe('CountBadge', () => {
	it('shows nothing for zero and caps large numbers', async () => {
		const { container, rerender } = render(CountBadge, { count: 0 });
		expect(container).toHaveTextContent(/^$/);
		await rerender({ count: 51 });
		expect(container).toHaveTextContent('51');
		await rerender({ count: 120 });
		expect(container).toHaveTextContent('99+');
	});
});

describe('EmptyState and ErrorState', () => {
	it('shows the bee when there is nothing', () => {
		const { container } = render(EmptyState, { title: 'No tasks yet' });
		expect(container.querySelector('img')).toHaveAttribute('src', '/brand/logo.svg');
	});
	it('says the same sentence for every error, the reason, and offers another try', async () => {
		const onretry = vi.fn();
		render(ErrorState, { error: new ApiError(0, 'network', 'offline'), onretry });
		expect(screen.getByRole('alert')).toHaveTextContent('Something went wrong');
		await fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
		expect(onretry).toHaveBeenCalledOnce();
	});
});

describe('PageHeader, Toolbar, FilterChip', () => {
	it('names the view and says how much there is', () => {
		render(PageHeader, { title: 'Board', count: '10 tasks' });
		expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(/^Board$/);
		expect(screen.getByText('10 tasks')).toBeInTheDocument();
	});
	it('is a search landmark when it has a name', () => {
		render(Toolbar, { label: 'Filter tasks', children: text('x') });
		expect(screen.getByRole('search', { name: 'Filter tasks' })).toBeInTheDocument();
	});
	it('announces a toggle, not a menu', async () => {
		const { rerender } = render(FilterChip, { active: true, children: text('Mine') });
		expect(screen.getByRole('button')).toHaveAttribute('aria-pressed', 'true');
		await rerender({ toggle: false, count: 2 });
		expect(screen.getByRole('button')).not.toHaveAttribute('aria-pressed');
		expect(screen.getByRole('button')).toHaveTextContent('2');
	});
});

describe('FormActions', () => {
	it('puts "Cancel" before the action, which submits the form', () => {
		render(FormActions, { submit: 'Save', oncancel: () => {} });
		const [cancel, save] = screen.getAllByRole('button');
		expect(cancel).toHaveTextContent('Cancel');
		expect(save).toHaveAttribute('type', 'submit');
	});
	it('blocks both while it is busy', () => {
		render(FormActions, { submit: 'Save', oncancel: () => {}, busy: true });
		for (const b of screen.getAllByRole('button')) expect(b).toBeDisabled();
	});
});

describe('Dialog', () => {
	it('keeps Tab inside when the focus is on something that is no Tab stop', async () => {
		// jsdom has no layout; the dialog looks for what is on screen.
		vi.spyOn(Element.prototype, 'getClientRects').mockReturnValue([{}] as unknown as DOMRectList);
		render(DialogFixture, { onsubmit: () => {} });
		const last = await screen.findByTestId('end');
		last.focus();
		await userEvent.keyboard('{Tab}');
		expect(screen.getByRole('button', { name: 'Close' })).toHaveFocus();
	});

	it('sends with Enter and cancels with Escape', async () => {
		const onsubmit = vi.fn();
		render(DialogFixture, { onsubmit });
		await userEvent.type(await screen.findByLabelText('Name'), 'Bad{Enter}');
		expect(onsubmit).toHaveBeenCalledOnce();
		await userEvent.keyboard('{Escape}');
		await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
	});
});
