import { expect, test, type Locator, type Page } from '@playwright/test';
import { column, jonas, signIn, watchForErrors } from './helpers';

/** The cards of a column, top to bottom, as their task refs. */
async function refs(col: Locator): Promise<string[]> {
	// The first link of a card is the card itself; the others are the subtasks listed on it.
	const hrefs = await col.getByRole('article').evaluateAll((cards) => cards.map((card) => card.querySelector('a')?.getAttribute('href') ?? ''));
	return hrefs.map((href) => new URL(href, 'http://x').searchParams.get('task') ?? '');
}

const subtaskMode = (page: Page, index: number) => page.getByRole('radiogroup', { name: 'Subtasks' }).getByRole('radio').nth(index);

test('subtasks as cards of their own, on the card, and off', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Modes');
	const parent = await api.task(project, 'Tile the floor');
	const sub = await api.task(project, 'Buy the tiles', { parent_id: parent.id });
	const second = await api.task(project, 'Mix the grout', { parent_id: parent.id });
	const plain = await api.task(project, 'Hang the lamp');

	await page.goto(`/p/${project.key}/board`);
	const ready = column(page, 'Ready');
	const mode = (index: number) => subtaskMode(page, index);

	// Own cards (the default): the subtasks stand in for their task, below the tasks without any.
	await expect(mode(0)).toBeChecked();
	await expect(mode(0)).toHaveAccessibleName('Own cards');
	await expect.poll(() => refs(ready)).toEqual([plain.ref, sub.ref, second.ref]);
	await expect(ready.getByRole('article').nth(1).getByRole('paragraph')).toHaveText('Tile the floor: Buy the tiles');

	// Keyboard: a subtask card goes to the next column, and only its status changes.
	await ready.locator(`a[href$="task=${sub.ref}"]`).focus();
	await page.keyboard.press('Space');
	await page.keyboard.press('ArrowRight');
	await page.keyboard.press('Space');
	await expect.poll(() => refs(column(page, 'In Progress'))).toEqual([sub.ref]);
	await expect.poll(async () => (await api.get(`/tasks/${sub.id}`)).status_id).toBe(project.status['In Progress']);

	// The card's menu stands in for the task's card: one more subtask. It starts in the first column, though the task is in progress by now …
	await ready.locator(`a[href$="task=${second.ref}"]`).focus();
	await page.keyboard.press('m');
	await expect(page.getByRole('menu')).toContainText('Tile the floor · 0 of 2 done');
	await page.getByRole('menuitem', { name: 'Add another subtask' }).click();
	const active = column(page, 'In Progress');
	const field = column(page, 'Idea').getByRole('textbox', { name: 'New subtask of “Tile the floor”' });
	await expect(field).toBeFocused();
	await page.keyboard.type('Lay the tiles');
	await page.keyboard.press('Enter');
	const third = `${project.key}-5`;
	await expect.poll(() => refs(ready)).toEqual([plain.ref, second.ref]);
	await expect.poll(() => refs(column(page, 'Idea'))).toEqual([third]);
	expect(await refs(active)).toEqual([sub.ref]);
	expect((await api.get(`/tasks/${parent.id}`)).subtask_count).toBe(3);
	await expect(field).toBeFocused();
	await page.keyboard.press('Escape');
	// … and the way to the task itself.
	await ready.locator(`a[href$="task=${second.ref}"]`).focus();
	await page.keyboard.press('m');
	await page.getByRole('menuitem', { name: 'Open the task' }).click();
	await expect(page).toHaveURL(new RegExp(`task=${parent.ref}$`));
	await page.goto(`/p/${project.key}/board`);

	// On the card: the subtasks are listed, and the status changes right there.
	await mode(1).click();
	const card = active.getByRole('article').filter({ has: page.locator(`a[href*="task=${parent.ref}"]`) });
	const rows = card.getByRole('list').getByRole('listitem');
	await expect(rows).toHaveCount(3);
	await expect(page.getByRole('article')).toHaveCount(2);
	await rows.nth(1).getByRole('button').click();
	await page.getByRole('menuitemradio', { name: 'In Progress' }).click();
	await expect.poll(async () => (await api.get(`/tasks/${second.id}`)).status_id).toBe(project.status['In Progress']);
	// Ticking one off sets it to done; the card's count follows.
	await rows.nth(1).getByRole('checkbox').click();
	await expect(card.getByRole('link').first()).toHaveAccessibleName(/1 of 3/);

	// Off: only the parent with its count.
	await mode(2).click();
	await expect(page.getByRole('article')).toHaveCount(2);
	await expect(card.getByRole('list')).toHaveCount(0);
	await expect(card.getByRole('link').first()).toHaveAccessibleName(/1 of 3/);
	// The choice is remembered.
	await page.reload();
	await expect(mode(2)).toBeChecked();
	await expect(page.getByRole('article')).toHaveCount(2);
	expect(errors).toEqual([]);
});

test('quick-add at the top, drag within a column, move with the keyboard', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Order');
	const a = await api.task(project, 'Alpha');
	const b = await api.task(project, 'Beta');
	const c = await api.task(project, 'Gamma');

	await page.goto(`/p/${project.key}/board`);
	const ready = column(page, 'Ready');
	await expect.poll(() => refs(ready)).toEqual([a.ref, b.ref, c.ref]);

	// The button stands above the cards, and the new task goes to the top (item 45).
	const add = ready.getByRole('button').first();
	const first = ready.getByRole('article').first();
	expect((await add.boundingBox())!.y).toBeLessThan((await first.boundingBox())!.y);
	await add.click();
	await ready.getByRole('textbox').fill('Delta');
	await ready.getByRole('textbox').press('Enter');
	await expect(ready.getByRole('article')).toHaveCount(4);
	await ready.getByRole('textbox').press('Escape');
	const d = `${project.key}-4`;
	await expect.poll(() => refs(ready)).toEqual([d, a.ref, b.ref, c.ref]);

	// Drag the last card above the first.
	const from = (await ready.locator(`a[href*="task=${c.ref}"]`).boundingBox())!;
	const to = (await ready.getByRole('article').first().boundingBox())!;
	await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
	await page.mouse.down();
	await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2 - 12, { steps: 4 });
	await page.mouse.move(to.x + to.width / 2, to.y + 4, { steps: 12 });
	await page.mouse.up();
	await expect.poll(() => refs(ready)).toEqual([c.ref, d, a.ref, b.ref]);

	// Keyboard: pick Alpha up, one down, drop; then Beta into the next column.
	await ready.locator(`a[href*="task=${a.ref}"]`).focus();
	await page.keyboard.press('Space');
	await page.keyboard.press('ArrowDown');
	await page.keyboard.press('Space');
	await expect.poll(() => refs(ready)).toEqual([c.ref, d, b.ref, a.ref]);
	await ready.locator(`a[href*="task=${b.ref}"]`).focus();
	await page.keyboard.press('Space');
	await page.keyboard.press('ArrowRight');
	await page.keyboard.press('Space');
	await expect.poll(() => refs(column(page, 'In Progress'))).toEqual([b.ref]);
	// Escape puts a picked-up card back.
	await ready.locator(`a[href*="task=${d}"]`).focus();
	await page.keyboard.press('Space');
	await page.keyboard.press('ArrowRight');
	await page.keyboard.press('Escape');
	await expect.poll(() => refs(ready)).toEqual([c.ref, d, a.ref]);

	// All of it is saved.
	await expect.poll(async () => (await api.get(`/tasks/${b.id}`)).status_id).toBe(project.status['In Progress']);
	await page.reload();
	await expect.poll(() => refs(column(page, 'Ready'))).toEqual([c.ref, d, a.ref]);
	await expect.poll(() => refs(column(page, 'In Progress'))).toEqual([b.ref]);
	expect(errors).toEqual([]);
});

test('the board filters by text, person, priority and what waits', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const jonasId = await api.userId(jonas.email);
	const project = await api.project('Filters', [jonasId]);
	const urgent = await api.task(project, 'Call the plumber', { priority: 'urgent', assignee_id: jonasId });
	const plain = await api.task(project, 'Sweep the cellar');
	const waiting = await api.task(project, 'Paint the cellar');
	await api.post(`/tasks/${waiting.id}/dependencies`, { blocked_by_id: plain.id });

	await page.goto(`/p/${project.key}/board`);
	const ready = column(page, 'Ready');
	const bar = page.getByRole('search');
	await expect(ready.getByRole('article')).toHaveCount(3);

	await bar.getByRole('searchbox').fill('cellar');
	await expect.poll(() => refs(ready)).toEqual([plain.ref, waiting.ref]);
	await expect(page).toHaveURL(/q=cellar/);
	// The filter is part of the address: it survives a reload.
	await page.reload();
	await expect.poll(() => refs(column(page, 'Ready'))).toEqual([plain.ref, waiting.ref]);
	await bar.getByRole('searchbox').fill('');
	await expect(ready.getByRole('article')).toHaveCount(3);

	// A person's picture toggles their tasks.
	const person = bar.getByRole('group').getByRole('button').filter({ has: page.getByRole('img', { name: jonas.name }) });
	await person.click();
	await expect.poll(() => refs(ready)).toEqual([urgent.ref]);
	await person.click();

	await bar.getByRole('button', { name: 'Blocked' }).click();
	await expect.poll(() => refs(ready)).toEqual([waiting.ref]);
	await bar.getByRole('button', { name: 'Blocked' }).click();

	await bar.getByRole('button', { name: 'Priority' }).click();
	await page.getByRole('menuitemcheckbox').first().click();
	await page.keyboard.press('Escape');
	await expect.poll(() => refs(ready)).toEqual([urgent.ref]);
	await bar.getByRole('button', { name: 'Clear filters' }).click();
	await expect(ready.getByRole('article')).toHaveCount(3);
	await expect(page).toHaveURL(new RegExp(`/board$`));
	expect(errors).toEqual([]);
});

test('a subtask waits with its task, but not for its own siblings', async ({ page, context, baseURL }) => {
	const api = await signIn(context, baseURL!);
	const project = await api.project('Waiting');
	const hall = await api.task(project, 'Hall');
	const paint = await api.task(project, 'Paint the walls', { parent_id: hall.id });
	const floor = await api.task(project, 'Lay the floor', { parent_id: hall.id });
	const screed = await api.task(project, 'Pour the screed');
	await api.post(`/tasks/${hall.id}/dependencies`, { blocked_by_id: paint.id });

	await page.goto(`/p/${project.key}/board`);
	const card = (t: { ref: string }) => page.getByRole('article').filter({ has: page.locator(`a[href$="task=${t.ref}"]`) });
	await expect(card(floor)).toBeVisible();
	await expect(card(floor).getByText('Waiting', { exact: true })).toHaveCount(0);
	await expect(card(paint).getByText('Waiting', { exact: true })).toHaveCount(0);

	// Something else holds the task up as well: both wait now, and only for that.
	await api.post(`/tasks/${hall.id}/dependencies`, { blocked_by_id: screed.id });
	await expect(card(paint).getByText('Waiting', { exact: true })).toBeVisible();
	await card(floor).getByText('Waiting', { exact: true }).hover();
	await expect(page.getByRole('tooltip')).toContainText('Pour the screed');
	await expect(page.getByRole('tooltip')).not.toContainText('Paint the walls');

	// Done: nothing waits any more, although the task's own subtask is still open.
	await api.patch(`/tasks/${screed.id}`, { status_id: project.status['Done'] });
	await expect(card(floor).getByText('Waiting', { exact: true })).toHaveCount(0);
	await expect(card(paint).getByText('Waiting', { exact: true })).toHaveCount(0);
});
