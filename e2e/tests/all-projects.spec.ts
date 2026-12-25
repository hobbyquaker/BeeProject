import { expect, test, type Locator, type Page } from '@playwright/test';
import { column, newUser, panel, phone, signIn } from './helpers';

/** The refs of the cards in a column, top to bottom. */
async function refs(col: Locator): Promise<string[]> {
	const hrefs = await col.getByRole('article').evaluateAll((cards) => cards.map((card) => card.querySelector('a')?.getAttribute('href') ?? ''));
	return hrefs.map((href) => new URL(href, 'http://x').searchParams.get('task') ?? '');
}
const card = (page: Page, ref: string) => page.locator(`[data-card-id] a[href$="task=${ref}"]`);
/** The switch of a project above the view. */
const shown = (page: Page, name: string) => page.getByRole('group', { name: 'Show projects' }).getByRole('button', { name });

async function dragTo(page: Page, from: Locator, to: Locator, drop = true) {
	const a = (await from.boundingBox())!;
	const b = (await to.boundingBox())!;
	await page.mouse.move(a.x + 60, a.y + 15);
	await page.mouse.down();
	await page.mouse.move(a.x + 80, a.y + 25, { steps: 3 });
	await page.mouse.move(b.x + b.width / 2, b.y + 140, { steps: 8 });
	if (drop) await page.mouse.up();
}

test('the board over all projects: one set of columns, and a drop means the card’s own project', async ({ browser, baseURL }) => {
	const { page, api, context } = await newUser(browser, baseURL!, 'Ada');
	const attic = await api.project('Attic');
	const boat = await api.project('Boat');
	const lamp = await api.task(attic, 'Hang the lamp');
	const hull = await api.task(boat, 'Sand the hull');
	const paint = await api.task(boat, 'Paint the hull');
	// All six columns are on the screen: a mouse cannot go beyond its edge.
	await page.setViewportSize({ width: 2200, height: 900 });
	const parts = await api.post(`/projects/${boat.id}/statuses`, { name: 'Waiting for parts', category: 'active' });

	// The way there: from a project to all of them.
	await page.goto(`/p/${attic.key}/todo`);
	const nav = page.getByRole('navigation', { name: 'Main navigation' });
	await nav.getByRole('link', { name: 'All projects' }).click();
	await expect(page).toHaveURL('/all/todo');
	await expect(page.locator('main ol')).toContainText('Hang the lamp');
	await expect(page.locator('main ol')).toContainText('Sand the hull');
	await nav.getByRole('link', { name: 'Board' }).click();
	await expect(page).toHaveURL('/all/board');

	const ready = column(page, 'Ready');
	await expect(page.getByRole('region', { name: 'Ready' })).toHaveCount(1);
	await expect.poll(() => refs(ready)).toEqual([lamp.ref, hull.ref, paint.ref]);
	await expect(card(page, lamp.ref)).toHaveAccessibleName(new RegExp(attic.name));

	// Into the column of that name of its own project.
	await dragTo(page, card(page, hull.ref), column(page, 'In Progress'));
	await expect.poll(async () => (await api.get(`/tasks/${hull.id}`)).status_id).toBe(boat.status['In Progress']);
	// The attic has no "Waiting for parts": its first column of the kind, and the board says so.
	await dragTo(page, card(page, lamp.ref), column(page, 'Waiting for parts'), false);
	await expect(column(page, 'Waiting for parts')).toContainText('Set to “In Progress”');
	await page.mouse.up();
	await expect(page.getByText(`“${attic.name}” has no column “Waiting for parts”`)).toBeVisible();
	await expect.poll(() => refs(column(page, 'In Progress'))).toEqual([lamp.ref, hull.ref]);
	expect((await api.get(`/tasks/${lamp.id}`)).status_id).toBe(attic.status['In Progress']);

	// By keyboard, where the project has the column.
	await card(page, paint.ref).focus();
	await page.keyboard.press('Space');
	await page.keyboard.press('ArrowRight');
	await page.keyboard.press('ArrowRight');
	await page.keyboard.press('Space');
	await expect.poll(async () => (await api.get(`/tasks/${paint.id}`)).status_id).toBe(parts.id);

	// A new task: the project is asked for.
	await ready.getByRole('button', { name: 'Add a task to “Ready”' }).click();
	await ready.getByRole('combobox', { name: 'Project of the new task' }).click();
	await page.getByRole('option', { name: boat.name }).click();
	await expect(ready.getByRole('textbox')).toBeFocused();
	await page.keyboard.type('Buy a sail');
	await page.keyboard.press('Enter');
	await expect(ready.getByRole('article')).toContainText('Buy a sail');
	await expect.poll(() => refs(ready)).toEqual([`${boat.key}-3`]);
	await page.keyboard.press('Escape');

	// Switching a project off takes its cards and the column only it has, and is remembered.
	await shown(page, boat.name).click();
	await expect.poll(() => refs(column(page, 'In Progress'))).toEqual([lamp.ref]);
	await expect(column(page, 'Waiting for parts')).toHaveCount(0);
	await page.reload();
	await expect(shown(page, boat.name)).toHaveAttribute('aria-pressed', 'false');
	await expect(page.getByRole('article')).toHaveCount(1);
	await page.getByRole('button', { name: 'Show all' }).click();
	await expect(page.getByRole('article')).toHaveCount(4);

	// A task opens over the view, with what belongs to its project; closing it leads back.
	await card(page, lamp.ref).click();
	await expect(page).toHaveURL(`/all/board?task=${lamp.ref}`);
	await expect(panel(page)).toContainText('Hang the lamp');
	await panel(page).getByRole('button', { name: /In Progress/ }).first().click();
	await page.getByRole('menuitemradio', { name: 'Done' }).click();
	await expect.poll(() => refs(column(page, 'Done'))).toEqual([lamp.ref]);
	await context.close();
});

test('a task with subtasks keeps its status on the board over all projects, too', async ({ browser, baseURL }) => {
	const { page, api, context } = await newUser(browser, baseURL!, 'Bo');
	const a = await api.project('Cellar');
	await api.project('Door');
	const parent = await api.task(a, 'Shelf');
	await api.task(a, 'Saw the boards', { parent_id: parent.id });
	await page.goto('/all/board');
	await expect(page.getByRole('article')).toContainText('Shelf: Saw the boards');
	await page.getByRole('radiogroup', { name: 'Subtasks' }).getByRole('radio').nth(1).click();
	await dragTo(page, card(page, parent.ref), column(page, 'Done'));
	await expect(page.getByText(/follows from (its|the) subtasks/i).first()).toBeVisible();
	await expect.poll(() => refs(column(page, 'Ready'))).toEqual([parent.ref]);
	expect((await api.get(`/tasks/${parent.id}`)).status_id).toBe(a.status['Ready']);
	await context.close();
});

test('the timeline of all projects: a group for each with its own target date', async ({ browser, baseURL }) => {
	const { page, api, context } = await newUser(browser, baseURL!, 'Tim');
	const wall = await api.project('Wall');
	const zoo = await api.project('Zoo');
	await api.patch(`/projects/${zoo.id}`, { target_date: '2027-06-12' });
	const brick = await api.task(wall, 'Lay the bricks', { planned_start_date: '2027-03-01', due_date: '2027-03-10' });
	const fence = await api.task(zoo, 'Put up the fence', { planned_start_date: '2027-06-01', due_date: '2027-06-20' });
	await api.post(`/tasks/${fence.id}/dependencies`, { blocked_by_id: brick.id });
	await page.goto('/all/timeline');
	const group = (name: string) => page.getByRole('button', { name: 'Hide group' }).filter({ hasText: name });
	await expect(group(wall.name)).toBeVisible();
	await expect(group(zoo.name)).toBeVisible();
	await expect(page.getByText(/Target date · /)).toHaveCount(1);
	// Due after the date of its own project; the other project has none.
	await expect(page.getByRole('img', { name: 'Due after the target date' })).toHaveCount(1);
	await expect(page.locator('path.tl-arrow')).toHaveCount(1);
	// Moved by keyboard, in its own project.
	await page.locator(`[data-bar="${brick.id}"]`).focus();
	await page.keyboard.press('ArrowRight');
	await expect.poll(async () => (await api.get(`/tasks/${brick.id}`)).due_date).toBe('2027-03-11');
	await shown(page, zoo.name).click();
	await expect(group(zoo.name)).toHaveCount(0);
	await expect(page.locator('path.tl-arrow')).toHaveCount(0);
	await shown(page, zoo.name).click();
	await page.getByRole('button', { name: 'Group', exact: true }).click();
	await page.getByRole('menuitemradio', { name: 'By status' }).click();
	await expect(page).toHaveURL('/all/timeline?group=status');
	await expect(group('Ready')).toHaveCount(1);
	await context.close();
});

test('the dependencies of all projects: a frame for each, and the arrows between them', async ({ browser, baseURL }) => {
	const { page, api, context } = await newUser(browser, baseURL!, 'Gil');
	const pond = await api.project('Pond');
	const yard = await api.project('Yard');
	const dig = await api.task(yard, 'Rent a digger');
	const hole = await api.task(pond, 'Dig the hole');
	const foil = await api.task(pond, 'Lay the foil');
	await api.post(`/tasks/${foil.id}/dependencies`, { blocked_by_id: hole.id });
	await api.post(`/tasks/${hole.id}/dependencies`, { blocked_by_id: dig.id });
	await page.goto(`/p/${pond.key}/graph`);
	await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: 'All projects' }).click();
	await expect(page).toHaveURL('/all/graph');
	const graph = page.getByRole('region', { name: /^Dependency graph/ });
	await expect(graph.getByRole('heading', { name: pond.name })).toBeVisible();
	await expect(graph.getByRole('heading', { name: yard.name })).toBeVisible();
	const node = (id: number) => graph.locator(`a[data-node="${id}"]`);
	await expect(graph.locator('a[data-node]')).toHaveCount(3);
	// What the others wait for stands before them.
	expect((await node(dig.id).boundingBox())!.y).toBeLessThan((await node(hole.id).boundingBox())!.y);
	// The arrow keys follow an arrow into the other project.
	await node(hole.id).focus();
	await page.keyboard.press('ArrowLeft');
	await expect(node(dig.id)).toBeFocused();
	// Switched off, a project only shows where an arrow leads to it.
	await shown(page, yard.name).click();
	await expect(graph.getByRole('heading', { name: 'Other projects' })).toBeVisible();
	await expect(graph.locator('a[data-node]')).toHaveCount(3);
	await node(foil.id).click();
	await expect(page).toHaveURL(`/all/graph?task=${foil.ref}`);
	await expect(panel(page)).toContainText('Lay the foil');
	await context.close();
});

test('only one’s own projects, and changes of others show up at once', async ({ browser, baseURL }) => {
	const mia = await newUser(browser, baseURL!, 'Mia');
	const sam = await newUser(browser, baseURL!, 'Sam');
	const shared = await sam.api.project('Shared', [mia.id]);
	const secret = await sam.api.project('Secret');
	const own = await mia.api.project('Own');
	await sam.api.task(secret, 'Buy the present');
	await sam.api.task(shared, 'Mow the lawn');
	await mia.page.goto('/all/board');
	await expect(mia.page.getByRole('article')).toHaveCount(1);
	await expect(shown(mia.page, own.name)).toBeVisible();
	await expect(shown(mia.page, secret.name)).toHaveCount(0);

	const added = await sam.api.task(shared, 'Rake the leaves');
	await expect(card(mia.page, added.ref)).toBeVisible();
	await sam.api.patch(`/tasks/${added.id}`, { status_id: shared.status['Done'] });
	await expect.poll(() => refs(column(mia.page, 'Done'))).toEqual([added.ref]);
	// Taken into one more project: it comes in by itself, as somebody who may only read there.
	await sam.api.put(`/projects/${secret.id}/members/${mia.id}`, { role: 'viewer' });
	const present = card(mia.page, `${secret.key}-1`);
	await expect(present).toBeVisible();
	await present.hover();
	await expect(mia.page.getByRole('button', { name: `Actions for ${secret.key}-1` })).toHaveCount(0);
	await dragTo(mia.page, present, column(mia.page, 'Done'));
	expect((await sam.api.get(`/tasks/by-ref/${secret.key}-1`)).status_category).toBe('ready');
	await mia.context.close();
	await sam.context.close();
});

test('on the phone: the switch, the list and the board of all projects', async ({ browser, baseURL, browserName }) => {
	const setup = await newUser(browser, baseURL!, 'Kim');
	const a = await setup.api.project('Kitchen');
	const b = await setup.api.project('Lawn');
	await setup.api.task(a, 'Fix the tap', { assignee_ids: [setup.id] });
	const mow = await setup.api.task(b, 'Mow', { assignee_ids: [setup.id] });
	const { page, context } = await phone(browser, baseURL!, setup);
	await page.goto(`/p/${a.key}/todo`);
	await page.getByRole('button', { name: /Switch project/ }).click();
	await page.getByRole('dialog').getByRole('link', { name: /All projects/ }).click();
	await expect(page).toHaveURL('/m/all/todo');
	await expect(page.locator('main')).toContainText('Fix the tap');
	await expect(page.locator('main')).toContainText('Mow');
	await page.getByRole('link', { name: 'Board' }).click();
	await expect(page).toHaveURL('/m/all/board');
	await page.getByRole('button', { name: /Mow/ }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'In Progress' }).click();
	await expect.poll(async () => (await setup.api.get(`/tasks/${mow.id}`)).status_id).toBe(b.status['In Progress']);
	// The app opens where it was left.
	await page.goto('/m');
	await expect(page).toHaveURL('/m/all/board');
	// A new task says which project it is for.
	await page.getByRole('button', { name: 'New task' }).click();
	await expect(page.getByRole('dialog').getByRole('textbox')).toBeFocused();
	// No list of this kind opens in Playwright's Firefox while it plays a phone (the column's neither).
	const into = browserName === 'firefox' ? a : b;
	if (into === b) {
		await page.getByRole('dialog').getByRole('combobox', { name: 'Project' }).click();
		await page.getByRole('option', { name: b.name }).click();
	}
	await page.getByRole('dialog').getByRole('textbox').fill('Buy seeds');
	await page.getByRole('dialog').getByRole('button', { name: /Create|Add/ }).click();
	await expect.poll(async () => ((await setup.api.get(`/projects/${into.id}/tasks`)) as unknown as { title: string }[]).map((t) => t.title)).toContain('Buy seeds');
	await context.close();
	await setup.context.close();
});

test('outside a project the sidebar shows none', async ({ page, context, baseURL }) => {
	const api = await signIn(context, baseURL!);
	const project = await api.project('Left');
	await page.goto(`/p/${project.key}/board`);
	const nav = page.getByRole('navigation', { name: 'Main navigation' });
	await expect(nav.getByRole('link', { name: 'Shopping' })).toBeVisible();
	await nav.getByRole('link', { name: 'Wiki' }).click();
	await expect(page).toHaveURL(/\/wiki/);
	await expect(nav.getByRole('link', { name: 'Shopping' })).toHaveCount(0);
	await expect(page.getByRole('banner')).not.toContainText(project.name);
	await page.goBack();
	await expect(nav.getByRole('link', { name: 'Shopping' })).toBeVisible();
	await expect(page.getByRole('banner')).toContainText(project.name);
});
