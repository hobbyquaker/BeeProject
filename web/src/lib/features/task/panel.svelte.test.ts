import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from '$lib/api';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { setUrl } from '../../../test/app-mocks';
import { TaskDetail } from './detail.svelte';
import TaskPanel from './TaskPanel.svelte';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

let mock: Mock;
beforeEach(async () => {
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	localStorage.clear();
	i18n.set('en');
	tasks.reset();
	projects.reset();
	currentProject.clear();
	await session.load(true);
	setUrl('/p/BAD/board?task=BAD-1', { key: 'BAD' }, '/(app)/p/[key]/board');
	await currentProject.load('BAD');
});

describe('TaskDetail', () => {
	it('shows a change at once, keeps the later of two and undoes a failed one', async () => {
		const detail = new TaskDetail('bad-1');
		await detail.load();
		const stop = $effect.root(() => {});
		const first = detail.update({ priority: 'low' }, { priority: 'low' });
		const second = detail.update({ priority: 'urgent' }, { priority: 'urgent' });
		expect(detail.task?.priority).toBe('urgent');
		expect(await first).toBe(true);
		expect(detail.task?.priority).toBe('urgent');
		expect(await second).toBe(true);
		expect((await api.tasks.byRef('BAD-1')).priority).toBe('urgent');

		vi.stubGlobal('fetch', () => Promise.reject(new TypeError('offline')));
		const text = detail.task!.description;
		const failing = detail.update({ description: 'lost?' });
		expect(detail.task?.description).toBe('lost?');
		expect(await failing).toBe(false);
		expect(detail.task?.description).toBe(text);
		stop();
	});
});

describe('TaskPanel', () => {
	it('shows the task, saves the title on Enter and takes it back on Escape', async () => {
		render(TaskPanel, { ref: 'BAD-1' });
		const title = (await screen.findByRole('textbox', { name: 'Title' })) as HTMLTextAreaElement;
		const before = title.value;
		await fireEvent.input(title, { target: { value: 'Nonsense' } });
		await fireEvent.keyDown(title, { key: 'Escape' });
		expect(title.value).toBe(before);
		title.focus();
		await fireEvent.input(title, { target: { value: 'Paint the  door' } });
		await fireEvent.keyDown(title, { key: 'Enter' });
		await waitFor(async () =>
			expect((await api.tasks.byRef('BAD-1')).title).toBe('Paint the door')
		);
	});
	it('says so when the task does not exist', async () => {
		render(TaskPanel, { ref: 'BAD-999' });
		expect(await screen.findByText('This task is not here')).toBeInTheDocument();
	});
	it('gives a viewer nothing to change', async () => {
		currentProject.patch({ role: 'viewer' });
		render(TaskPanel, { ref: 'BAD-1' });
		expect(await screen.findByText('Comments and history')).toBeInTheDocument();
		expect(screen.queryByRole('textbox')).toBeNull();
		expect(screen.queryByText('Write a comment…')).toBeNull();
	});
});

describe('the status of a subtask', () => {
	async function open(category = 'backlog') {
		const parent = await api.tasks.byRef('BAD-1');
		const status = currentProject.statuses.find((s) => s.category === category)!;
		const sub = await api.tasks.create(parent.project_id, {
			title: 'Prime the wall',
			parent_id: parent.id,
			status_id: status.id
		});
		render(TaskPanel, { ref: 'BAD-1' });
		return sub;
	}
	const active = () => currentProject.statuses.find((s) => s.category === 'active')!;
	const trigger = (name: string) =>
		screen.findByRole('button', { name: `Prime the wall, Status: ${name}` });

	it('is chosen from a menu with the S key on its row, and then stands on the row', async () => {
		const sub = await open();
		const row = await screen.findByRole('link', { name: /Prime the wall/ });
		row.focus();
		await fireEvent.keyDown(row, { key: 's' });
		const items = await screen.findAllByRole('menuitemradio');
		expect(items).toHaveLength(currentProject.statuses.length);
		// A live update meanwhile leaves the menu open.
		tasks.patch(sub.id, { priority: 'urgent' });
		const item = await screen.findByRole('menuitemradio', { name: active().name });
		await fireEvent.click(item);
		expect(await trigger(active().name)).toBeInTheDocument();
		await waitFor(async () => expect((await api.tasks.byRef(sub.ref)).status_id).toBe(active().id));
		await waitFor(() => expect(screen.queryByRole('menu')).toBeNull());
		// The task follows, and has no menu of its own: the key does nothing on it.
		expect((await api.tasks.byRef('BAD-1')).status_id).toBe(active().id);
		expect(await screen.findByText('Follows from the subtasks')).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: /^Status: / })).toBeNull();
		expect(screen.queryByRole('checkbox', { name: 'Mark as done' })).toBeNull();
		(document.activeElement as HTMLElement | null)?.blur();
		await fireEvent.keyDown(document.body, { key: 's' });
		expect(screen.queryByRole('menu')).toBeNull();
	});
	it('goes to done with one click, and back to where it was', async () => {
		const sub = await open('active');
		const tick = await screen.findByRole('checkbox', { name: /Prime the wall/ });
		await fireEvent.click(tick);
		expect(tick).toHaveAttribute('aria-checked', 'true');
		await fireEvent.click(tick);
		await waitFor(async () => expect((await api.tasks.byRef(sub.ref)).status_id).toBe(active().id));
	});
	it('is only shown to a viewer', async () => {
		currentProject.patch({ role: 'viewer' });
		await open('active');
		const row = (await screen.findByRole('link', { name: /Prime the wall/ })).closest('li')!;
		expect(within(row).getByText(active().name)).toBeInTheDocument();
		expect(within(row).queryByRole('button')).toBeNull();
		expect(within(row).queryByRole('checkbox')).toBeNull();
	});
});
