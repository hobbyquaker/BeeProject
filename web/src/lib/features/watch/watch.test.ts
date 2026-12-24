import { fireEvent, render, screen } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Task, WatchReason } from '$lib/api';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { watchProject } from './projects';
import TaskWatch from './TaskWatch.svelte';

let mock: Mock;
let task: Task;
beforeEach(async () => {
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	i18n.set('en');
	toast.clear();
	await session.load(true);
	const id = mock.data.tasks[1].id;
	task = (await (await mock.fetch(`/api/v1/tasks/${id}`)).json()) as Task;
	task = { ...task, watching: false, watch_reason: null, watchers: [mock.data.users[1]] };
});

describe('TaskWatch', () => {
	it('watches with one press and shows who does', async () => {
		const onchange = vi.fn();
		render(TaskWatch, { task, onchange });
		await fireEvent.click(screen.getByRole('button', { name: 'Watch' }));
		expect(onchange).toHaveBeenCalledExactlyOnceWith(true);
		expect(await screen.findByRole('dialog')).toHaveTextContent('Willi Wachs');
	});

	it.each<[WatchReason, RegExp]>([
		['created', /because you created it/],
		['assigned', /because it was given to you/],
		['project', /because you watch the whole project/]
	])('says why (%s) and only stops when asked to', async (watch_reason, text) => {
		const onchange = vi.fn();
		render(TaskWatch, { task: { ...task, watching: true, watch_reason }, onchange });
		await fireEvent.click(screen.getByRole('button', { name: 'Watching' }));
		expect(await screen.findByText(text)).toBeInTheDocument();
		expect(onchange).not.toHaveBeenCalled();
		await fireEvent.click(screen.getByRole('button', { name: 'Stop watching' }));
		expect(onchange).toHaveBeenCalledExactlyOnceWith(false);
	});

	it('says on a subtask that the parent does not include it', async () => {
		render(TaskWatch, {
			task: { ...task, watching: true, watch_reason: 'manual' },
			parentTitle: 'Stairs',
			onchange: vi.fn()
		});
		await fireEvent.click(screen.getByRole('button', { name: 'Watching' }));
		expect(await screen.findByText(/Watching “Stairs” does not include it/)).toBeInTheDocument();
	});
});

describe('watchProject', () => {
	it('is shown at once and taken back when the server refuses', async () => {
		await projects.load(true);
		const id = projects.list[0].id;
		await watchProject(projects.list[0], true);
		expect(projects.byId(id)?.watching).toBe(true);
		expect(mock.data.projects.find((p) => p.id === id)?.watching).toBe(true);
		vi.stubGlobal('fetch', async () => new Response('{}', { status: 500 }));
		const done = watchProject(projects.byId(id)!, false);
		expect(projects.byId(id)?.watching).toBe(false);
		await done;
		expect(projects.byId(id)?.watching).toBe(true);
		expect(toast.items).toHaveLength(1);
	});
});
