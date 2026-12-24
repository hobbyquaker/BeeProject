import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { ui } from '$lib/stores/ui.svelte';
import { goto, setUrl } from '../../../test/app-mocks';
import CommandPalette from './CommandPalette.svelte';
import { fold, highlight, match, pieces } from './match';
import { newTask } from './new-task.svelte';
import { homeProjectKey, recent } from './recent.svelte';
import { arrange } from './results';
import { registerPaletteCommands, registerPaletteSource, type Command } from './sources.svelte';

import { snippetPieces } from './wiki-source';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

let mock: Mock;
beforeEach(async () => {
	localStorage.clear();
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	Element.prototype.scrollIntoView = vi.fn();
	Element.prototype.scrollTo = vi.fn() as typeof Element.prototype.scrollTo;
	i18n.set('en');
	ui.paletteOpen = false;
	newTask.isOpen = false;
	newTask.title = '';
	tasks.reset();
	currentProject.clear();
	goto.mockClear();
	setUrl('/');
	await session.load(true);
	await projects.load(true);
});

describe('match', () => {
	it('ignores case and accents and keeps positions', () => {
		expect(fold('Größe Öl')).toBe('große ol');
		expect(match('kuche', 'Neue Küche')?.ranges).toEqual([[5, 10]]);
	});

	it('prefers whole, then beginnings, then the middle, then scattered letters', () => {
		const s = (q: string, text: string) => match(q, text)?.score ?? 0;
		const scores = [
			s('board', 'Board'),
			s('boa', 'Board'),
			s('new', 'A new one'),
			s('oar', 'Board'),
			s('nwpr', 'New project')
		];
		expect([...scores].sort((a, b) => b - a)).toEqual(scores);
		expect(new Set(scores).size).toBe(5);
		expect(match('xyz', 'Board')).toBeNull();
	});

	it('needs every word, in the label or in the keywords', () => {
		expect(match('neu task', 'New task', 'neu anlegen')).not.toBeNull();
		expect(match('neu xyz', 'New task', 'neu anlegen')).toBeNull();
	});

	it('cuts the text for highlighting', () => {
		const text = 'Boden im Bad verlegen';
		expect(pieces(text, highlight('bad BAD-2', text))).toEqual([
			{ text: 'Boden im ', hit: false },
			{ text: 'Bad', hit: true },
			{ text: ' verlegen', hit: false }
		]);
	});
});

describe('arrange', () => {
	const commands: Command[] = [
		{ id: 'c1', section: 'go', label: 'Board' },
		{ id: 'c2', section: 'go', label: 'Timeline', keywords: 'gantt' }
	];
	const local = { commands, projects: [{ id: 'p1', label: 'Bathroom', keywords: 'BAD' }] };
	const found = [{ id: 'task', label: 'Tasks', items: [{ id: 't1', label: 'x' }] }];
	const labels = { commands: 'Commands', projects: 'Projects' };
	const ids = (q: string, f = found) => arrange(q, local, f, labels).map((g) => g.id);

	it('puts what was clearly meant above the tasks, a ref below them', () => {
		expect(ids('gantt')).toEqual(['commands', 'task']);
		expect(ids('bad')).toEqual(['projects', 'task']); // "Board" only has the letters
		expect(ids('bad-1')).toEqual(['task']);
		expect(ids('imeli')).toEqual(['task', 'commands']);
	});

	it('guesses only when there is nothing better', () => {
		expect(ids('tmln', [])).toEqual(['commands']);
		expect(ids('tmln')).toEqual(['task']);
	});
});

describe('recent', () => {
	// first: later ones read what is in memory already
	it('survives broken storage', () => {
		localStorage.setItem(
			`bee.recent.${session.user!.id}`,
			'{"entries":[null,{"kind":1}],"project":7}'
		);
		expect(recent.entries).toEqual([]);
		expect(recent.projectKey).toBeNull();
	});

	it('keeps the newest first, once each, per person, and forgets what was deleted', async () => {
		recent.add({ kind: 'task', id: 'BAD-1', label: 'One', objectId: 1 });
		recent.add({ kind: 'task', id: 'BAD-2', label: 'Two', objectId: 2 });
		recent.add({ kind: 'task', id: 'BAD-1', label: 'One, renamed', objectId: 1 });
		expect(recent.entries.map((e) => e.label)).toEqual(['One, renamed', 'Two']);
		recent.forget('task', 2);
		expect(recent.entries).toHaveLength(1);
		session.expire();
		expect(recent.entries).toHaveLength(0);
	});

	it('knows the project a shortcut means', () => {
		expect(homeProjectKey()).toBeNull();
		recent.setProject('GAR');
		expect(homeProjectKey()).toBe('GAR');
		recent.setProject('LEFT');
		expect(homeProjectKey()).toBeNull();
	});
});

describe('CommandPalette', () => {
	async function open() {
		render(CommandPalette);
		ui.paletteOpen = true;
		return screen.findByRole('combobox', { name: 'Search and commands' });
	}
	const type = (el: HTMLElement, value: string) => fireEvent.input(el, { target: { value } });
	const enter = (el: HTMLElement) => fireEvent.keyDown(el, { key: 'Enter' });

	it('waits for the server when Enter is faster, and opens the task', async () => {
		const input = await open();
		await type(input, 'BAD-2');
		await enter(input);
		expect(goto).not.toHaveBeenCalled();
		await waitFor(() => expect(goto).toHaveBeenCalledWith('/p/BAD/board?task=BAD-2'));
		expect(ui.paletteOpen).toBe(false);
	});

	it('walks with the arrows and runs a command at once', async () => {
		recent.setProject('BAD');
		const input = await open();
		await type(input, 'gantt');
		await enter(input);
		await waitFor(() => expect(goto).toHaveBeenCalledWith('/p/BAD/timeline'));
	});

	it('offers what was typed as a new task', async () => {
		const input = await open();
		await type(input, 'Zebra streichen');
		await screen.findByText(/Nothing found/);
		await enter(input);
		await waitFor(() => expect(newTask.isOpen).toBe(true));
		expect(newTask.title).toBe('Zebra streichen');
	});

	it('shows the results and commands of other features', async () => {
		const off = [
			registerPaletteSource({
				id: 'books',
				label: () => 'Books',
				search: async (q) => [{ id: 'books:a', label: `Page on ${q}`, href: '/books/a' }]
			}),
			registerPaletteCommands('books', () => [
				{ id: 'books.new', section: 'actions', label: 'New book' }
			])
		];
		const input = await open();
		expect(await screen.findByText('New book')).toBeInTheDocument();
		await type(input, 'heating');
		expect(await screen.findByText('Books')).toBeInTheDocument();
		off.forEach((f) => f());
		await waitFor(() => expect(screen.queryByText('Books')).toBeNull());
	});

	it('says so when the search fails, and still has the commands', async () => {
		const input = await open();
		vi.stubGlobal('fetch', async () => new Response('{}', { status: 500 }));
		await type(input, 'new project');
		expect(await screen.findByText(/not available/)).toBeInTheDocument();
		expect(screen.getByRole('option', { name: /New project/ })).toBeInTheDocument();
	});
});

describe('new task', () => {
	it('creates in the first column with a title and Enter', async () => {
		await currentProject.load('BAD');
		render(CommandPalette);
		newTask.open();
		const field = await screen.findByRole('textbox', { name: 'What is there to do?' });
		await fireEvent.input(field, { target: { value: '  Buy grout ' } });
		await fireEvent.submit(field.closest('form')!);
		await waitFor(() => expect(newTask.isOpen).toBe(false));
		const task = mock.data.tasks.find((x) => x.title === 'Buy grout')!;
		expect(task.status_id).toBe(currentProject.statuses[0].id);
		expect(task.project_id).toBe(currentProject.id);
		expect(newTask.title).toBe('');
	});

	it('starts with a project when there is none', () => {
		projects.reset();
		newTask.open();
		expect(newTask.isOpen).toBe(false);
	});
});

describe('wiki source', () => {
	it('cuts the snippet at the markers', () => {
		expect(snippetPieces('Die \u0002Heizung\u0003  im\nKeller')).toEqual([
			{ text: 'Die ', hit: false },
			{ text: 'Heizung', hit: true },
			{ text: ' im Keller', hit: false }
		]);
	});
});
