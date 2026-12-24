import { expect, test, type Locator, type Page } from '@playwright/test';
import { column, jonas, signIn, watchForErrors } from './helpers';

/** The cards of a column, top to bottom, as their task refs. */
async function refs(col: Locator): Promise<string[]> {
	// The first link of a card is the card itself; the others are the subtasks listed on it.
	const hrefs = await col.getByRole('article').evaluateAll((cards) => cards.map((card) => card.querySelector('a')?.getAttribute('href') ?? ''));
	return hrefs.map((href) => new URL(href, 'http://x').searchParams.get('task') ?? '');
}

const subtaskMode = (page: Page, index: number) => page.getByRole('radiogroup', { name: 'Subtasks' }).getByRole('radio').nth(index);

test('subtasks on the card, as cards of their own, and off', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Modes');
	const parent = await api.task(project, 'Tile the floor');
	const sub = await api.task(project, 'Buy the tiles', { parent_id: parent.id });
	await api.task(project, 'Mix the grout', { parent_id: parent.id });

	await page.goto(`/p/${project.key}/board`);
	const ready = column(page, 'Ready');
	const card = ready.getByRole('article').filter({ has: page.locator(`a[href*="task=${parent.ref}"]`) });

	// On the card (the default): the subtasks are listed, and the status changes right there.
	await expect(page.getByRole('radiogroup', { name: 'Subtasks' }).getByRole('radio').first()).toBeChecked();
	const rows = card.getByRole('list').getByRole('listitem');
	await expect(rows).toHaveCount(2);
	await rows.first().getByRole('button').click();
	await page.getByRole('menuitemradio', { name: 'In Progress' }).click();
	await expect.poll(async () => (await api.get(`/tasks/${sub.id}`)).status_id).toBe(project.status['In Progress']);
	// Ticking one off sets it to done; the card's count follows.
	await rows.nth(1).getByRole('checkbox').click();
	await expect(card.getByRole('link').first()).toHaveAccessibleName(/1 of 2/);
	await expect.poll(() => refs(ready)).toEqual([parent.ref]);

	// Own cards: each subtask stands in the column of its status, named with its parent.
	await subtaskMode(page, 1).click();
	const own = column(page, 'In Progress').getByRole('article');
	await expect(own).toHaveCount(1);
	await expect(own.getByRole('paragraph')).toHaveText('Tile the floor: Buy the tiles');
	await expect(column(page, 'Done').getByRole('article')).toHaveCount(1);
	await expect(card.getByRole('list')).toHaveCount(0);

	// Off: only the parent with its count.
	await subtaskMode(page, 2).click();
	await expect(page.getByRole('article')).toHaveCount(1);
	await expect(card.getByRole('link').first()).toHaveAccessibleName(/1 of 2/);
	// The choice is remembered.
	await page.reload();
	await expect(page.getByRole('radiogroup', { name: 'Subtasks' }).getByRole('radio').nth(2)).toBeChecked();
	await expect(page.getByRole('article')).toHaveCount(1);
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
