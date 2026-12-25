import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { confirmState } from '$lib/components/ui/confirm.svelte';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { instance } from '$lib/stores/instance.svelte';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { taskPanel } from '$lib/stores/taskPanel.svelte';
import { ui } from '$lib/stores/ui.svelte';
import { goto, setUrl } from '../../../test/app-mocks';
import AppShell from './AppShell.svelte';
import {
	ALL,
	allProjectViews,
	isAllProjects,
	projectHref,
	projectKeyIn,
	projectNav,
	viewFromPath
} from './nav';
import { signOutEverywhere } from './sign-out';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

let mock: Mock;
const page = createRawSnippet(() => ({ render: () => '<p>page content</p>' }));

beforeEach(async () => {
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	i18n.set('en');
	ui.sidebarCollapsed = false;
	ui.paletteOpen = false;
	ui.newProjectOpen = false;
	projects.reset();
	currentProject.clear();
	goto.mockClear();
	await session.load(true);
	await projects.load();
});

describe('navigation model', () => {
	it('groups the eight project views: work, plan, and settings apart', () => {
		expect(projectNav.map((g) => [g.id, g.items.map((i) => i.view)])).toEqual([
			['work', ['board', 'todo', 'timeline', 'graph']],
			['plan', ['shopping', 'decisions', 'contractors']]
		]);
		expect(allProjectViews).toHaveLength(8);
		expect(projectHref('BEE', 'todo')).toBe('/p/BEE/todo');
		expect(viewFromPath('/p/BEE/shopping')).toBe('shopping');
		expect(viewFromPath('/p/BEE/nope')).toBeNull();
		expect(viewFromPath('/')).toBeNull();
	});

	it('tells all projects from one, and a project from what belongs to none', () => {
		expect(projectHref(ALL, 'todo')).toBe('/all/todo');
		expect(viewFromPath('/all/todo')).toBe('todo');
		expect(viewFromPath('/m/all/board')).toBe('board');
		for (const path of ['/all', '/all/board', '/m/all/todo']) {
			expect(isAllProjects(path)).toBe(true);
			expect(projectKeyIn(path)).toBeNull();
		}
		// A project may have the key ALL: keys are written in capitals.
		expect(isAllProjects('/p/ALL/board')).toBe(false);
		expect(projectKeyIn('/m/ALL/board')).toBe('ALL');
		expect(projectKeyIn('/p/BAD/settings')).toBe('BAD');
		expect(projectKeyIn('/t/BAD-12')).toBe('BAD');
		for (const path of ['/', '/wiki/BAD', '/settings', '/admin', '/m/projects', '/m/more'])
			expect(projectKeyIn(path)).toBeNull();
	});
});

describe('AppShell', () => {
	it('shows the projects, the search field, the bell and the account menu', async () => {
		setUrl('/');
		render(AppShell, { children: page });
		expect(screen.getByText('page content')).toBeInTheDocument();
		const nav = screen.getByRole('navigation', { name: 'Main navigation' });
		for (const name of ['Badezimmer renovieren', 'Garten & Hochbeet', 'Hochzeit Anna & Ben'])
			expect(within(nav).getByRole('link', { name: new RegExp(name) })).toBeInTheDocument();
		expect(within(nav).getAllByRole('link', { name: 'Overview' }).at(-1)).toHaveAttribute(
			'aria-current',
			'page'
		);
		expect(within(nav).getByRole('link', { name: 'All projects' })).toHaveAttribute(
			'href',
			'/all/board'
		);
		expect(screen.getByRole('button', { name: 'Notifications' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Account' })).toBeInTheDocument();
		// outside a project there is no project navigation
		expect(within(nav).queryByRole('link', { name: 'Board' })).toBeNull();

		await fireEvent.click(screen.getByRole('button', { name: /Search or jump to/ }));
		expect(ui.paletteOpen).toBe(true);
		await fireEvent.click(within(nav).getByRole('button', { name: 'New project' }));
		expect(ui.newProjectOpen).toBe(true);
	});

	it('shows the open project with its views and marks the current one', async () => {
		setUrl('/p/BAD/todo', { key: 'BAD' });
		await currentProject.load('BAD');
		render(AppShell, { children: page });
		const nav = screen.getByRole('navigation', { name: 'Main navigation' });
		const expected: [string, string][] = [
			['Board', '/p/BAD/board'],
			['Up next', '/p/BAD/todo'],
			['Timeline', '/p/BAD/timeline'],
			['Dependencies', '/p/BAD/graph'],
			['Shopping', '/p/BAD/shopping'],
			['Decisions', '/p/BAD/decisions'],
			['Service providers', '/p/BAD/contractors'],
			['Project settings', '/p/BAD/settings']
		];
		for (const [name, href] of expected)
			expect(within(nav).getByRole('link', { name })).toHaveAttribute('href', href);
		expect(within(nav).getByRole('link', { name: 'Up next' })).toHaveAttribute(
			'aria-current',
			'page'
		);
		expect(within(nav).getByRole('link', { name: 'Board' })).not.toHaveAttribute('aria-current');
		// the top bar says where we are
		const banner = screen.getByRole('banner');
		expect(within(banner).getByText('Badezimmer renovieren')).toBeInTheDocument();
		expect(within(banner).getByText('Up next')).toBeInTheDocument();
	});

	it('shows all projects at once with the views that can, and leads from one to the same view', async () => {
		setUrl('/all/todo');
		render(AppShell, { children: page });
		const nav = screen.getByRole('navigation', { name: 'Main navigation' });
		const views = within(nav).getByRole('region', { name: 'All projects' });
		expect(within(views).getByRole('link', { name: 'Board' })).toHaveAttribute(
			'href',
			'/all/board'
		);
		expect(within(views).getByRole('link', { name: 'Up next' })).toHaveAttribute(
			'aria-current',
			'page'
		);
		expect(within(nav).queryByRole('link', { name: 'Shopping' })).toBeNull();
		expect(within(nav).getByRole('link', { name: /Garten/ })).toHaveAttribute(
			'href',
			expect.stringMatching(/^\/p\/\w+\/todo$/)
		);
		expect(within(screen.getByRole('banner')).getByText('All projects')).toBeInTheDocument();
	});

	it('shows no project outside of one, even while the last one is still loaded (B-24)', async () => {
		setUrl('/wiki');
		await currentProject.load('BAD');
		render(AppShell, { children: page });
		const nav = screen.getByRole('navigation', { name: 'Main navigation' });
		expect(within(nav).queryByRole('link', { name: 'Board' })).toBeNull();
		expect(within(screen.getByRole('banner')).queryByText('Badezimmer renovieren')).toBeNull();
	});

	it('speaks German after the switch', async () => {
		setUrl('/p/BAD/board', { key: 'BAD' });
		await currentProject.load('BAD');
		i18n.set('de');
		render(AppShell, { children: page });
		const nav = screen.getByRole('navigation', { name: 'Hauptnavigation' });
		expect(within(nav).getByRole('link', { name: 'Dienstleister' })).toBeInTheDocument();
		expect(within(nav).getByRole('link', { name: 'Als Nächstes' })).toBeInTheDocument();
	});

	it('collapses to an icon rail that keeps the names for screen readers', async () => {
		setUrl('/p/BAD/board', { key: 'BAD' });
		await currentProject.load('BAD');
		render(AppShell, { children: page });
		await fireEvent.click(screen.getByRole('button', { name: 'Collapse sidebar' }));
		expect(ui.sidebarCollapsed).toBe(true);
		expect(localStorage.getItem('bee.sidebar')).toBe('collapsed');
		const nav = screen.getByRole('navigation', { name: 'Main navigation' });
		expect(within(nav).getByRole('link', { name: 'Decisions' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Expand sidebar' })).toBeInTheDocument();
	});

	it('names the three places for settings in the account menu, the administration for admins', async () => {
		const places = async () => {
			const view = render(AppShell, { children: page });
			const trigger = screen.getByRole('button', { name: 'Account' });
			await fireEvent.pointerDown(trigger, { button: 0, pointerType: 'mouse' });
			await fireEvent.pointerUp(trigger, { button: 0, pointerType: 'mouse' });
			await fireEvent.click(trigger);
			await screen.findByRole('menuitem', { name: 'Sign out' });
			const links = screen
				.getAllByRole('menuitem')
				.map((x) => x.getAttribute('href'))
				.filter((x) => x && x !== '/licenses' && x !== '/help');
			view.unmount();
			return links;
		};
		setUrl('/p/BAD/board', { key: 'BAD' });
		await currentProject.load('BAD');
		expect(await places()).toEqual(['/settings', '/p/BAD/settings', '/admin']);
		session.user!.admin = false;
		expect(await places()).toEqual(['/settings', '/p/BAD/settings']);
	});

	it('signs out through the account menu', async () => {
		setUrl('/');
		render(AppShell, { children: page });
		const trigger = screen.getByRole('button', { name: 'Account' });
		await fireEvent.pointerDown(trigger, { button: 0, pointerType: 'mouse' });
		await fireEvent.pointerUp(trigger, { button: 0, pointerType: 'mouse' });
		await fireEvent.click(trigger);
		const item = await screen.findByRole('menuitem', { name: 'Sign out' });
		expect(screen.getByRole('menuitemradio', { name: 'Dark' })).toBeInTheDocument();
		expect(screen.getByRole('menuitemradio', { name: 'Deutsch' })).toBeInTheDocument();
		await fireEvent.click(item);
		await waitFor(() => expect(goto).toHaveBeenCalledWith('/login'));
		expect(session.user).toBeNull();
	});

	it('links to the source only when the server names an address', async () => {
		const open = async () => {
			setUrl('/');
			const view = render(AppShell, { children: page });
			const trigger = screen.getByRole('button', { name: 'Account' });
			await fireEvent.pointerDown(trigger, { button: 0, pointerType: 'mouse' });
			await fireEvent.pointerUp(trigger, { button: 0, pointerType: 'mouse' });
			await fireEvent.click(trigger);
			await screen.findByRole('menuitem', { name: 'Sign out' });
			return view;
		};
		await instance.load();
		const view = await open();
		expect(screen.queryByRole('menuitem', { name: 'Source' })).toBeNull();
		// The licences are always there: they belong to the copy one was given.
		expect(screen.getByRole('menuitem', { name: 'Licences' })).toHaveAttribute('href', '/licenses');
		view.unmount();

		vi.stubGlobal('fetch', createMock({ sourceUrl: 'https://git.example/bee' }).fetch);
		await instance.load();
		await open();
		const link = screen.getByRole('menuitem', { name: 'Source' });
		expect(link).toHaveAttribute('href', 'https://git.example/bee');
		expect(link).toHaveAttribute('rel', 'noopener noreferrer');
	});

	it('signs out everywhere only after asking', async () => {
		setUrl('/');
		render(AppShell, { children: page });
		const fetched = vi.spyOn(globalThis, 'fetch');
		const asked = () => fetched.mock.calls.some(([url]) => String(url) === '/auth/logout-all');
		const leave = signOutEverywhere();
		expect(confirmState.current?.title).toBe('Sign out everywhere?');
		confirmState.answer(false);
		await leave;
		expect(asked()).toBe(false);
		expect(session.user).not.toBeNull();

		const again = signOutEverywhere();
		confirmState.answer(true);
		await again;
		expect(asked()).toBe(true);
		expect(session.user).toBeNull();
		expect(goto).toHaveBeenLastCalledWith('/login');
	});
});

describe('taskPanel', () => {
	it('reads and writes ?task= and keeps the rest of the URL', async () => {
		setUrl('/p/BAD/board?label=3');
		expect(taskPanel.ref).toBeNull();
		expect(taskPanel.href('BAD-1')).toBe('/p/BAD/board?label=3&task=BAD-1');
		await taskPanel.open('BAD-1');
		expect(goto).toHaveBeenLastCalledWith('/p/BAD/board?label=3&task=BAD-1', {
			reset: false,
			replace: false
		});
		expect(taskPanel.ref).toBe('BAD-1');
		await taskPanel.open('BAD-2');
		expect(goto).toHaveBeenLastCalledWith('/p/BAD/board?label=3&task=BAD-2', {
			reset: false,
			replace: true
		});
		await taskPanel.close();
		expect(goto).toHaveBeenLastCalledWith('/p/BAD/board?label=3', { reset: false });
	});
});
