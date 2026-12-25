import { expect, test, type Page } from '@playwright/test';
import { column, panel, phone, secondUser, signIn, watchForErrors, type Api, type Project } from './helpers';

// Tasks that depend on an option of a decision (item 90): waiting, free, not needed.

/** A task with a decision on it; `tiles` depends on its first option, `vinyl` on the second. */
async function floor(api: Api, project: Project) {
	const plan = await api.task(project, 'Plan the floor');
	const decision = await api.post(`/tasks/${plan.id}/decisions`, {
		question: 'Tiles or vinyl?',
		options: [{ title: 'Tiles' }, { title: 'Vinyl' }]
	});
	const [a, b] = decision.options.map((o: { id: number }) => o.id);
	const tiles = await api.task(project, 'Hire the tiler');
	const vinyl = await api.task(project, 'Lay the vinyl');
	await api.post(`/tasks/${tiles.id}/option-dependencies`, { option_id: a });
	await api.post(`/tasks/${vinyl.id}/option-dependencies`, { option_id: b });
	return { plan, decision, tiles, vinyl, a, b };
}
const card = (page: Page, id: number) => page.locator(`[data-card-id="${id}"]`);

test('set from the task and from the decision, decided in another browser, and kept anyway', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const other = await secondUser(browser, baseURL!);
	const project = await api.project('Floor', [await api.userId('jonas@example.org')]);
	const plan = await api.task(project, 'Plan the floor');
	await api.post(`/tasks/${plan.id}/decisions`, { question: 'Tiles or vinyl?', options: [{ title: 'Tiles' }, { title: 'Vinyl' }] });
	const tiler = await api.task(project, 'Hire the tiler');

	// From the task: only needed if …
	await page.goto(`/p/${project.key}/board?task=${tiler.ref}`);
	await panel(page).getByRole('button', { name: 'Dependency', exact: true }).click();
	// The first of its lines opens by itself, a moment later.
	const first = page.getByRole('combobox', { name: 'What has to be done or decided first?' });
	await expect(first).toBeFocused();
	await page.keyboard.press('Escape');
	await expect(first).toBeHidden();
	await panel(page).getByRole('button', { name: 'Is only needed after a certain decision' }).click();
	await page.getByRole('combobox', { name: 'Only needed if this is chosen:' }).fill('tiles');
	await expect(page.getByRole('option', { name: 'Tiles' }).first()).toBeVisible();
	await page.keyboard.press('Enter');
	const waits = panel(page).locator('[data-waits-decision]');
	await expect(waits).toHaveText('Waiting for a decision: Tiles or vinyl?');

	// The link leads to the decision; there a new task is hung on the other option.
	await waits.getByRole('link').click();
	await expect(panel(page).getByRole('heading', { name: 'Tiles or vinyl?' })).toBeVisible();
	await panel(page).getByRole('button', { name: 'A task that is only needed for “Vinyl”' }).click();
	await page.getByRole('combobox', { name: 'A task that is only needed for “Vinyl”' }).fill('Lay the vinyl');
	await page.keyboard.press('Enter');
	await expect(panel(page).getByRole('link', { name: 'Lay the vinyl' })).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(card(page, tiler.id)).toContainText('Waiting for a decision');

	// Somebody else decides: the board changes by itself.
	const d = ((await api.get(`/tasks/${plan.id}/decisions`)) as unknown as { id: number; options: { id: number }[] }[])[0];
	await other.api.post(`/decisions/${d.id}/decide`, { option_id: d.options[1].id });
	await expect(card(page, tiler.id).locator('[data-not-needed]')).toHaveText('Not needed');
	await expect(column(page, 'Idea').getByRole('link', { name: /Lay the vinyl/ })).not.toContainText('Waiting');
	await other.api.post(`/decisions/${d.id}/reopen`);
	await expect(card(page, tiler.id)).toContainText('Waiting for a decision');
	await other.api.post(`/decisions/${d.id}/decide`, { option_id: d.options[1].id });

	// The task says why, and can be kept.
	await card(page, tiler.id).getByRole('link').first().click();
	const note = panel(page).locator('[data-not-needed-note]');
	await expect(note).toContainText('Not needed: “Vinyl” was chosen for “Tiles or vinyl?”');
	await note.getByRole('button', { name: 'Needed anyway' }).click();
	await expect(note).toBeHidden();
	await page.keyboard.press('Escape');
	await expect(card(page, tiler.id).locator('[data-not-needed]')).toHaveCount(0);
	expect(errors).toEqual([]);
	await other.context.close();
});

test('up next begins with the decision, on the desktop and on the phone', async ({ page, context, browser, baseURL }) => {
	const api = await signIn(context, baseURL!);
	const project = await api.project('Next');
	const f = await floor(api, project);
	// The button to decide slides in, and a click within the first frames of that goes past it.
	await page.emulateMedia({ reducedMotion: 'reduce' });
	await page.goto(`/p/${project.key}/todo`);
	const decision = page.locator('[data-todo-decision]');
	await expect(decision).toContainText('Tiles or vinyl?');
	await expect(decision).toContainText('2 tasks wait for this');
	await expect(page.locator('main [data-waits-decision]').first()).toHaveText('Decision: Tiles or vinyl?');
	await decision.getByRole('link').click();
	await panel(page).getByText('Tiles', { exact: true }).click();
	await panel(page).getByRole('button', { name: 'Decide', exact: true }).click();
	await expect(decision).toHaveCount(0);
	await page.keyboard.press('Escape');
	await expect(page.getByRole('list', { name: 'What to do next, most important first' })).toContainText('Hire the tiler');
	await expect(page.locator('main')).not.toContainText('Lay the vinyl');

	const mobile = await phone(browser, baseURL!);
	await mobile.api.post(`/decisions/${f.decision.id}/reopen`);
	await mobile.page.goto(`/m/${project.key}/todo?who=all`);
	await expect(mobile.page.locator('[data-todo-decision]')).toContainText('Tiles or vinyl?');
	await mobile.context.close();
});

test('the graph: a fork that is decided there, and changes live', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const other = await secondUser(browser, baseURL!);
	const project = await api.project('Fork', [await api.userId('jonas@example.org')]);
	const f = await floor(api, project);
	const branches = (p: Page, state: string) => p.locator(`g[data-branch="${state}"]`);
	const option = (p: Page, id: number) => p.locator(`[data-option="${id}"]`);
	const node = (p: Page, id: number) => p.locator(`a[data-node="${id}"]`);
	await page.goto(`/p/${project.key}/graph`);
	await other.page.goto(`/p/${project.key}/graph`);

	// Open: four lines, all of them possible; the text alternative says what the lines show.
	await expect(branches(page, 'open')).toHaveCount(4);
	const root = page.locator(`[data-decision="${f.decision.id}"]`);
	await expect(root).toHaveAccessibleName(
		'Open decision: Tiles or vinyl?. Option “Tiles”, still possible: Hire the tiler. Option “Vinyl”, still possible: Lay the vinyl'
	);

	// The keyboard follows the branches: decision, option, task, and chooses with Enter.
	await root.focus();
	await page.keyboard.press('ArrowRight');
	const reached = page.locator('[data-option]:focus');
	await expect(reached).toHaveCount(1);
	await page.keyboard.press('ArrowRight');
	await expect(page.locator('a[data-node]:focus')).toHaveAttribute('href', /task=/);
	await option(page, f.a).focus();
	await page.keyboard.press('Enter');
	const ask = page.getByRole('dialog', { name: 'Decide for “Tiles”?' }).or(page.getByRole('alertdialog', { name: 'Decide for “Tiles”?' }));
	await expect(ask).toContainText('1 task is needed then. 1 task is not needed.');
	await ask.getByRole('button', { name: 'Decide', exact: true }).click();
	for (const p of [page, other.page]) {
		await expect(branches(p, 'chosen')).toHaveCount(2);
		await expect(branches(p, 'lost')).toHaveCount(2);
		await expect(node(p, f.vinyl.id)).toContainText('Not needed');
	}
	// Not needed is still there to open.
	await node(other.page, f.vinyl.id).click();
	await expect(panel(other.page).locator('[data-not-needed-note]')).toBeVisible();

	await other.api.post(`/decisions/${f.decision.id}/reopen`);
	await expect(branches(page, 'open')).toHaveCount(4);
	await root.click();
	await expect(panel(page).getByRole('heading', { name: 'Tiles or vinyl?' })).toBeVisible();

	// The same fork over all projects.
	await page.goto('/all/graph');
	await expect(page.locator(`[data-decision="${f.decision.id}"]`)).toBeVisible();
	expect(errors).toEqual([]);
	await other.context.close();
});

test('the graph of one task holds its decision; deleting an option says what hangs on it', async ({ page, context, baseURL }) => {
	const api = await signIn(context, baseURL!);
	const project = await api.project('Room');
	const room = await api.task(project, 'Bathroom');
	const d = await api.post(`/tasks/${room.id}/decisions`, {
		question: 'Which tap?',
		options: ['In the wall', 'On the wall', 'From the ceiling', 'None', 'Later'].map((title) => ({ title }))
	});
	const slot = await api.task(project, 'Cut the slot', { parent_id: room.id });
	await api.task(project, 'Paint', { parent_id: room.id });
	await api.post(`/tasks/${slot.id}/option-dependencies`, { option_id: d.options[0].id });
	await page.goto(`/p/${project.key}/graph?focus=${room.ref}`);
	await expect(page.locator(`[data-decision="${d.id}"]`)).toBeVisible();
	// The options nobody depends on are one stub.
	await expect(page.locator('[data-option]')).toHaveCount(1);
	await expect(page.locator('section.graph')).toContainText('+4 more');

	await page.goto(`/p/${project.key}/board?task=${room.ref}#decisions`);
	await panel(page).getByRole('button', { name: 'Actions for “In the wall”' }).click();
	await page.getByRole('menuitem', { name: 'Delete option' }).click();
	await expect(page.getByText('1 task depends on this option. It stays and is an ordinary task again.')).toBeVisible();
	await page.getByRole('button', { name: 'Delete', exact: true }).click();
	await expect.poll(async () => (await api.get(`/tasks/${slot.id}`)).blocked).toBe(false);
});
