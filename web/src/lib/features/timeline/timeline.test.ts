import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { goto, setUrl } from '../../../test/app-mocks';
import Timeline from './Timeline.svelte';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

let mock: Mock;
let requests: { method: string; url: string; body: unknown }[];

beforeEach(async () => {
	mock = createMock();
	requests = [];
	vi.stubGlobal('fetch', (input: RequestInfo | URL, init?: RequestInit) => {
		requests.push({
			method: init?.method ?? 'GET',
			url: String(input),
			body: typeof init?.body === 'string' ? JSON.parse(init.body) : undefined
		});
		return mock.fetch(input, init);
	});
	i18n.set('en');
	tasks.reset();
	projects.reset();
	currentProject.clear();
	goto.mockClear();
	setUrl('/p/BAD/timeline', { key: 'BAD' });
	await session.load(true);
	await currentProject.load('BAD');
});

async function rendered() {
	render(Timeline);
	await waitFor(() => expect(document.querySelector('[data-row]')).not.toBeNull());
	return document.querySelectorAll<HTMLElement>('[data-row]');
}

describe('Timeline', () => {
	it('shows the tasks as rows with the axis, today and the legend', async () => {
		const rows = await rendered();
		// jsdom has no layout: only the first window of rows is rendered.
		expect(rows.length).toBeGreaterThan(4);
		const refs = new Set(tasks.inProject(currentProject.id!).map((task) => task.ref));
		for (const row of rows) expect(refs.has(row.dataset.row!)).toBe(true);
		expect(screen.getByText('Today', { selector: '.tl-pill' })).toBeInTheDocument();
		expect(screen.getByRole('list', { name: 'Legend' })).toBeInTheDocument();
		expect(screen.getByRole('radiogroup', { name: 'Zoom' })).toBeInTheDocument();
	});

	it('moves a bar with the arrow keys and sends the dates in one PATCH', async () => {
		await rendered();
		const bar = document.querySelector<HTMLElement>('.tl-due.tl-editable, .tl-bar.tl-editable');
		expect(bar).not.toBeNull();
		const id = Number(bar!.dataset.bar);
		const before = tasks.get(id)!;
		vi.useFakeTimers();
		try {
			await fireEvent.keyDown(bar!, { key: 'ArrowRight' });
			await fireEvent.keyDown(bar!, { key: 'ArrowRight' });
			expect(requests.filter((r) => r.method === 'PATCH')).toHaveLength(0);
			await vi.advanceTimersByTimeAsync(600);
		} finally {
			vi.useRealTimers();
		}
		const patches = requests.filter((r) => r.method === 'PATCH');
		expect(patches).toHaveLength(1);
		expect(patches[0].url).toContain(`/tasks/${id}`);
		const shift = (date: string | null) =>
			date === null
				? undefined
				: new Date(Date.parse(date + 'T00:00:00Z') + 2 * 86_400_000).toISOString().slice(0, 10);
		const expected: Record<string, string> = {};
		if (before.planned_start_date) expected.planned_start_date = shift(before.planned_start_date)!;
		if (before.due_date) expected.due_date = shift(before.due_date)!;
		expect(patches[0].body).toEqual(expected);
	});

	it('filters by text and keeps the filter in the URL', async () => {
		const rows = await rendered();
		const title = tasks.get(
			Number(rows[0].querySelector<HTMLElement>('[data-bar]')?.dataset.bar ?? 0)
		)?.title;
		const first = title ?? tasks.inProject(currentProject.id!)[0].title;
		const input = screen.getByRole('searchbox', { name: 'Find a task' });
		await fireEvent.input(input, { target: { value: first } });
		await waitFor(() =>
			expect(document.querySelectorAll('[data-row]').length).toBeLessThan(rows.length)
		);
		await waitFor(() => expect(goto).toHaveBeenCalled());
		expect(String(goto.mock.calls.at(-1)![0])).toContain('q=');
	});
});
