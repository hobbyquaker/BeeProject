import { fireEvent, render, screen } from '@testing-library/svelte';
import { Plus } from '@lucide/svelte';
import { createRawSnippet } from 'svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { i18n } from '$lib/i18n/index.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import Avatar from './Avatar.svelte';
import Assignees from './Assignees.svelte';
import AvatarStack from './AvatarStack.svelte';
import Button from './Button.svelte';
import ConfirmHost from './ConfirmHost.svelte';
import Countdown from './Countdown.svelte';
import IconButton from './IconButton.svelte';
import Input from './Input.svelte';
import PriorityIcon from './PriorityIcon.svelte';
import ProgressBar from './ProgressBar.svelte';
import StatusDot from './StatusDot.svelte';
import Toaster from './Toaster.svelte';
import Tooltip from './Tooltip.svelte';
import { confirm } from './confirm.svelte';

const text = (s: string) => createRawSnippet(() => ({ render: () => `<span>${s}</span>` }));

beforeEach(() => {
	i18n.set('en');
	toast.clear();
});

describe('Button', () => {
	it('is a button with its label and reacts to clicks', async () => {
		const onclick = vi.fn();
		render(Button, { children: text('Save'), onclick, variant: 'primary', icon: Plus });
		const btn = screen.getByRole('button', { name: 'Save' });
		expect(btn).toHaveAttribute('type', 'button');
		await fireEvent.click(btn);
		expect(onclick).toHaveBeenCalledTimes(1);
	});

	it('is disabled and busy while loading', () => {
		render(Button, { children: text('Save'), loading: true });
		const btn = screen.getByRole('button', { name: 'Save' });
		expect(btn).toBeDisabled();
		expect(btn).toHaveAttribute('aria-busy', 'true');
	});

	it('renders a link when given an href', () => {
		render(Button, { children: text('Board'), href: '/p/BEE/board' });
		expect(screen.getByRole('link', { name: 'Board' })).toHaveAttribute('href', '/p/BEE/board');
	});
});

describe('IconButton', () => {
	it('takes its accessible name from the label', () => {
		render(IconButton, { icon: Plus, label: 'New task' });
		expect(screen.getByRole('button', { name: 'New task' })).toBeInTheDocument();
	});
});

describe('Input', () => {
	it('ties label, error and field together', () => {
		render(Input, { label: 'Short key', value: 'B', error: 'Too short' });
		const input = screen.getByLabelText('Short key');
		expect(input).toHaveValue('B');
		expect(input).toHaveAttribute('aria-invalid', 'true');
		expect(screen.getByRole('alert')).toHaveTextContent('Too short');
		expect(input.getAttribute('aria-describedby')).toBe(screen.getByRole('alert').id);
	});
});

describe('Avatar', () => {
	const maja = { id: 1, name: 'Maja Honig', avatar_url: null };

	it('falls back to coloured initials', () => {
		render(Avatar, { user: maja });
		const el = screen.getByRole('img', { name: 'Maja Honig' });
		expect(el).toHaveTextContent('MH');
		expect(el.getAttribute('style')).toContain('background-color');
	});

	it('shows the picture and falls back when it fails to load', async () => {
		render(Avatar, { user: { ...maja, avatar_url: 'https://example.org/a.png' } });
		const img = screen.getByRole('img', { name: 'Maja Honig' });
		expect(img.tagName).toBe('IMG');
		await fireEvent.error(img);
		expect(screen.getByRole('img', { name: 'Maja Honig' })).toHaveTextContent('MH');
	});

	it('has a placeholder for nobody', () => {
		render(Avatar, { user: null });
		expect(screen.getByRole('img', { name: 'Nobody' })).toBeInTheDocument();
	});

	it('stacks people and counts the rest', () => {
		const users = [1, 2, 3, 4, 5, 6].map((id) => ({ id, name: `User ${id}`, avatar_url: null }));
		render(AvatarStack, { users, max: 4 });
		expect(screen.getAllByRole('img')).toHaveLength(4);
		expect(screen.getByRole('img', { name: '3 more' })).toHaveTextContent('+3');
	});

	it('shows one initial where the next picture lies over it', () => {
		const users = ['Ada Lovelace', 'Maja Honig'].map((name, id) => ({
			id,
			name,
			avatar_url: null
		}));
		const { unmount } = render(AvatarStack, { users });
		const text = (name: string) => screen.getByRole('img', { name }).textContent?.trim();
		expect([text('Ada Lovelace'), text('Maja Honig')]).toEqual(['A', 'MH']);
		unmount();
		// The "+1" covers, too.
		render(AvatarStack, { users, pictures: 1 });
		expect(text('Ada Lovelace')).toBe('A');
	});

	it('shows who does a task: up to three, and how many more', async () => {
		const users = [1, 2, 3, 4, 5].map((id) => ({ id, name: `User ${id}`, avatar_url: null }));
		const { rerender } = render(Assignees, { users });
		expect(screen.getAllByRole('img')).toHaveLength(4);
		expect(screen.getByRole('img', { name: '2 more' })).toHaveTextContent('+2');
		await rerender({ users: users.slice(0, 3) });
		expect(screen.getAllByRole('img')).toHaveLength(3);
		await rerender({ users: [] });
		expect(screen.queryByRole('img')).toBeNull();
	});
});

describe('task glyphs', () => {
	it('names priority and status for screen readers', () => {
		render(PriorityIcon, { priority: 'urgent' });
		expect(screen.getByRole('img', { name: 'Priority: Urgent' })).toBeInTheDocument();
		render(StatusDot, { category: 'active', label: 'In Progress' });
		expect(screen.getByRole('img', { name: 'In Progress' })).toBeInTheDocument();
	});

	it('reports progress', () => {
		render(ProgressBar, { value: 3, max: 5, label: '3 of 5 done' });
		const bar = screen.getByRole('progressbar', { name: '3 of 5 done' });
		expect(bar).toHaveAttribute('aria-valuenow', '3');
		expect((bar.firstElementChild as HTMLElement).style.width).toBe('60%');
	});

	it('counts down to a date', () => {
		const d = new Date();
		d.setDate(d.getDate() + 34);
		const iso = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
		render(Countdown, { date: iso });
		expect(screen.getByText('in 34 days')).toHaveAttribute('datetime', iso);
	});
});

describe('Tooltip', () => {
	it('opens on keyboard focus and describes its anchor', async () => {
		vi.useFakeTimers();
		render(Tooltip, {
			text: 'Close panel',
			children: createRawSnippet(() => ({ render: () => '<button>x</button>' }))
		});
		const btn = screen.getByRole('button');
		vi.spyOn(btn, 'matches').mockImplementation((sel: string) => sel === ':focus-visible');
		await fireEvent.keyDown(window, { key: 'Tab' });
		await fireEvent.focusIn(btn);
		await vi.advanceTimersByTimeAsync(10);
		const tip = screen.getByRole('tooltip');
		expect(tip).toHaveTextContent('Close panel');
		expect(btn).toHaveAttribute('aria-describedby', tip.id);
		await fireEvent.keyDown(btn, { key: 'Escape' });
		expect(screen.queryByRole('tooltip')).toBeNull();
		vi.useRealTimers();
	});
});

describe('toasts and confirm', () => {
	it('shows a toast with an action', async () => {
		render(Toaster);
		const run = vi.fn();
		toast.info('Marked as done', { action: { label: 'Undo', run }, duration: 0 });
		await fireEvent.click(await screen.findByRole('button', { name: 'Undo' }));
		expect(run).toHaveBeenCalled();
		expect(toast.items).toHaveLength(0);
	});

	it('resolves confirm() with the answer', async () => {
		render(ConfirmHost);
		const answer = confirm({ title: 'Delete this task?', confirmLabel: 'Delete', danger: true });
		expect(await screen.findByRole('dialog', { name: 'Delete this task?' })).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('button', { name: 'Delete' }));
		await expect(answer).resolves.toBe(true);

		const second = confirm({ title: 'Really?' });
		await fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }));
		await expect(second).resolves.toBe(false);
	});
});
