import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { newTask } from '$lib/features/palette/new-task.svelte';
import { createMock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { ui } from '$lib/stores/ui.svelte';
import { goto, setUrl } from '../../../test/app-mocks';
import { advance, overlay, readKey, takesText } from './keys';
import { shortcuts } from './registry.svelte';
import Shortcuts from './Shortcuts.svelte';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

const key = (k: string, mods: Partial<KeyboardEvent> = {}) => ({
	key: k,
	ctrlKey: false,
	metaKey: false,
	altKey: false,
	shiftKey: false,
	...mods
});

describe('keys', () => {
	const entries = ['C', 'G B', 'G G', '?', 'Mod K'].map((keys) => ({ keys }));

	it('reads keys: Shift belongs to "?", but Shift+C is not C', () => {
		expect(readKey(key('?', { shiftKey: true }))).toEqual({ mod: false, key: '?' });
		expect(readKey(key('C', { shiftKey: true }))).toBeNull();
		expect(readKey(key('C'))).toEqual({ mod: false, key: 'c' }); // caps lock
		expect(readKey(key('k', { metaKey: true }))).toEqual({ mod: true, key: 'k' });
		expect(readKey(key('c', { altKey: true }))).toBeNull();
		expect(readKey(key('Shift', { shiftKey: true }))).toBeNull();
	});

	it('follows sequences and forgets a wrong second key', () => {
		const press = (pending: string[], k: string, mod = false) =>
			advance(pending, { mod, key: k }, entries);
		expect(press([], 'c').match?.keys).toBe('C');
		expect(press([], 'c', true).match).toBeUndefined();
		expect(press([], 'g')).toEqual({ pending: ['g'] });
		expect(press(['g'], 'g').match?.keys).toBe('G G');
		expect(press(['g'], 'c')).toEqual({ pending: [] });
		expect(press([], 'k', true).match?.keys).toBe('Mod K');
	});

	it('lets a view win over the global shortcut', () => {
		const view = { keys: 'C' };
		expect(advance([], { mod: false, key: 'c' }, [...entries, view]).match).toBe(view);
	});

	it('knows who takes text', () => {
		document.body.innerHTML = `<input id="a"><input id="b" type="checkbox"><div contenteditable="true"><p id="c"></p></div>
			<button id="d" role="combobox"></button><button id="e"></button><div data-shortcuts="off"><button id="f"></button></div>`;
		const at = (id: string) => takesText(document.getElementById(id));
		expect(['a', 'b', 'c', 'd', 'e', 'f'].map(at)).toEqual([true, false, true, true, false, true]);
	});

	it('works through the task panel, but not through a dialog', () => {
		document.body.innerHTML = '<div role="dialog" data-state="open"></div>';
		expect(overlay(false)).toBe('modal');
		expect(overlay(true)).toBe('panel');
		document.body.innerHTML += '<div role="menu" data-state="open"></div>';
		expect(overlay(true)).toBe('modal');
		document.body.innerHTML = '<div role="dialog" data-state="closed"></div>';
		expect(overlay(false)).toBe('none');
	});
});

describe('Shortcuts', () => {
	beforeEach(async () => {
		document.body.innerHTML = '';
		localStorage.clear();
		vi.stubGlobal('fetch', createMock().fetch);
		i18n.set('en');
		ui.paletteOpen = false;
		shortcuts.helpOpen = false;
		newTask.isOpen = false;
		goto.mockClear();
		await session.load(true);
		await projects.load(true);
		setUrl('/p/BAD/board', { key: 'BAD' });
		await currentProject.load('BAD');
	});
	afterEach(() => currentProject.clear());
	const press = (k: string, el: Element = document.body, mods = {}) =>
		fireEvent.keyDown(el, { key: k, ...mods });

	it('opens the palette and the capture dialog, and goes places', async () => {
		render(Shortcuts);
		await press('k', document.body, { ctrlKey: true });
		expect(ui.paletteOpen).toBe(true);
		ui.paletteOpen = false;
		await press('c');
		expect(newTask.isOpen).toBe(true);
		expect(newTask.projectId).toBe(currentProject.id);
		await press('g');
		await press('l');
		expect(goto).toHaveBeenCalledWith('/p/BAD/timeline');
	});

	it('is quiet while typing, while held, and when a view used the key', async () => {
		render(Shortcuts);
		const field = document.body.appendChild(document.createElement('input'));
		await press('c', field);
		const release = shortcuts.hold();
		await press('c');
		release();
		const view = document.body.appendChild(document.createElement('div'));
		view.addEventListener('keydown', (e) => e.preventDefault());
		await press('c', view);
		expect(newTask.isOpen).toBe(false);
		await press('k', field, { ctrlKey: true });
		expect(ui.paletteOpen).toBe(true);
	});

	it('fires what a view registered, and lists it in the cheat sheet instead of the known keys', async () => {
		render(Shortcuts);
		const run = vi.fn();
		const remove = shortcuts.register({
			id: 'view:board',
			title: () => 'My board',
			items: [{ keys: 'E', label: () => 'Edit it', run }]
		});
		await press('e');
		expect(run).toHaveBeenCalledOnce();
		await press('?', document.body, { shiftKey: true });
		await waitFor(() => expect(screen.getByText('Edit it')).toBeInTheDocument());
		expect(screen.queryByText('Move to …')).toBeNull();
		remove();
		await waitFor(() => expect(screen.getByText('Move to …')).toBeInTheDocument());
		await press('e');
		expect(run).toHaveBeenCalledOnce();
	});
});
