import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { tick } from 'svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ShoppingItem } from '$lib/api';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { setUrl } from '../../../test/app-mocks';
import { openTabs } from './browser';
import ShoppingOverview from './ShoppingOverview.svelte';
import { ProjectShopping, TaskShopping } from './store.svelte';
import TaskShoppingList from './TaskShoppingList.svelte';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

let mock: Mock;
const taskId = () => mock.data.tasks.find((t) => t.title === 'Fliesen aussuchen')!.id;
const names = (items: readonly ShoppingItem[]) => items.map((i) => i.name);

beforeEach(async () => {
	Element.prototype.animate ??= vi.fn(() => ({
		cancel() {},
		finished: Promise.resolve()
	})) as never;
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	i18n.set('en');
	tasks.reset();
	projects.reset();
	currentProject.clear();
	setUrl('/p/BAD/shopping');
	await session.load(true);
	await currentProject.load('BAD');
});

describe('TaskShopping', () => {
	it('shows a change at once and takes it back when the server refuses', async () => {
		const shop = new TaskShopping(taskId());
		await shop.load();
		const [tiles] = shop.items;
		mock.data.shopping.splice(0); // gone on the server
		const change = shop.setState(tiles, 'bought');
		expect(shop.items[0].state).toBe('bought');
		expect(shop.bought.cents).toBe(22455);
		await expect(change).rejects.toMatchObject({ code: 'not_found' });
		expect(shop.items[0].state).toBe('open');
	});

	it('does not let an answer from before a change overwrite it', async () => {
		const shop = new TaskShopping(taskId());
		await shop.load();
		let release = () => {};
		const gate = new Promise<void>((r) => (release = r));
		const stale = JSON.stringify(shop.items);
		vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
			if ((init?.method ?? 'GET') !== 'GET') return mock.fetch(url, init);
			await gate;
			return new Response(stale, { headers: { 'Content-Type': 'application/json' } });
		});
		const loading = shop.load();
		await shop.setState(shop.items[0], 'ordered');
		release();
		await loading;
		expect(shop.items[0].state).toBe('ordered');
	});

	it('reorders with the id of the item that follows, and undoes a removal in place', async () => {
		const shop = new TaskShopping(taskId());
		await shop.load();
		const [a, b] = shop.items;
		await shop.reorder([b, a], b.id);
		await shop.load();
		expect(names(shop.items)).toEqual([b.name, a.name]);
		const undo = await shop.remove(shop.items[0]);
		expect(names(shop.items)).toEqual([a.name]);
		await undo();
		await shop.load();
		expect(names(shop.items)).toEqual([b.name, a.name]);
	});
});

describe('ProjectShopping', () => {
	it('has the same figures as the server', async () => {
		const shop = new ProjectShopping(currentProject.id!);
		await shop.load();
		const res = await mock.fetch(`/api/v1/projects/${currentProject.id}/shopping`);
		const { totals } = await res.json();
		const h = shop.headline;
		expect(h.next.cents).toBe(totals.next_cents);
		expect(h.open.cents).toBe(totals.open_cents);
		expect(h.open.unpriced).toBe(totals.open_unpriced_count);
		expect(h.ordered.cents).toBe(totals.ordered_cents);
	});
});

describe('TaskShoppingList', () => {
	it('turns a pasted link into link, shop and name, and adds the item', async () => {
		render(TaskShoppingList, { taskId: taskId() });
		await fireEvent.click(await screen.findByRole('button', { name: 'Add item' }));
		const name = screen.getByLabelText<HTMLInputElement>('What do you need?');
		const link = 'https://www.amazon.de/Knauf-Flexfugengrau-5kg/dp/B07XYZ1234';
		await fireEvent.paste(name, { clipboardData: { getData: () => link } });
		expect(screen.getByLabelText('Link')).toHaveValue(link);
		expect(screen.getByLabelText('Shop')).toHaveAttribute('placeholder', 'amazon.de');
		await waitFor(() => expect(name).toHaveFocus());
		expect(name).toHaveValue('Knauf Flexfugengrau 5kg');
		await fireEvent.input(screen.getByLabelText('Price each'), { target: { value: '18,99' } });
		await fireEvent.submit(name.form!);
		await waitFor(() => expect(name).toHaveValue(''));
		expect(mock.data.shopping.at(-1)).toMatchObject({
			name: 'Knauf Flexfugengrau 5kg',
			vendor: 'amazon.de',
			unit_price_cents: 1899
		});
		const chip = await screen.findByRole('link', { name: 'Open at amazon.de (new tab)' });
		expect(chip).toHaveAttribute('rel', expect.stringContaining('noopener'));
	});

	it('keeps an open form when the task behind the prop is refreshed', async () => {
		// Like a parent that passes `task.id` of an object which live updates replace.
		let task = $state.raw({ id: taskId() });
		render(TaskShoppingList, {
			props: {
				get taskId() {
					return task.id;
				}
			}
		});
		await fireEvent.click(await screen.findByRole('button', { name: 'Add item' }));
		const name = screen.getByLabelText('What do you need?');
		await fireEvent.input(name, { target: { value: 'Grout' } });
		task = { id: taskId() };
		await tick();
		expect(screen.getByLabelText('What do you need?')).toHaveValue('Grout');
	});

	it('offers a viewer nothing to change', async () => {
		currentProject.patch({ role: 'viewer' });
		render(TaskShoppingList, { taskId: taskId() });
		await screen.findByText('Wandfliese Metro weiß, 1 m²');
		expect(screen.queryByRole('checkbox')).toBeNull();
		expect(screen.queryByRole('button')).toBeNull();
	});
});

describe('ShoppingOverview', () => {
	it('answers what to buy next and what it costs, and keeps a ticked item in view', async () => {
		render(ShoppingOverview, { projectId: currentProject.id! });
		const next = (await screen.findByText(/for 2 tasks/)).parentElement!;
		expect(next).toHaveTextContent('€250.53');
		expect(next).toHaveTextContent('3 items for 2 tasks, 1 without a price');
		const tick = screen.getByRole('checkbox', { name: 'Feuchtraum-Steckdose, 2-fach: bought' });
		await fireEvent.click(tick);
		expect(next).toHaveTextContent('€224.55');
		expect(
			screen.getByRole('checkbox', { name: 'Feuchtraum-Steckdose, 2-fach: bought' })
		).toBeChecked();
	});

	it('groups by shop from the URL', async () => {
		setUrl('/p/BAD/shopping?by=shop&state=all');
		render(ShoppingOverview, { projectId: currentProject.id! });
		const heads = await screen.findAllByRole('heading', { level: 3 });
		expect(heads.map((h) => h.textContent?.trim())).toEqual([
			'hornbach.de',
			'Baumarkt',
			'example.org'
		]);
		const card = heads[2].closest('header')!;
		expect(within(card).getByRole('button', { name: 'Open the link' })).toBeInTheDocument();
	});
});

describe('openTabs', () => {
	it('counts the tabs the browser held back and cuts the tie to the opened ones', () => {
		const tab = { opener: window, location: { replace: vi.fn() } };
		vi.spyOn(window, 'open')
			.mockReturnValueOnce(tab as never)
			.mockReturnValueOnce(null);
		expect(openTabs(['https://a.de/1', 'https://a.de/2'])).toBe(1);
		expect(tab.opener).toBeNull();
		expect(tab.location.replace).toHaveBeenCalledWith('https://a.de/1');
	});
});
