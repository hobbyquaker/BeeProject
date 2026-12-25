import { expect, test } from '@playwright/test';
import { addSection, panel, phone, secondUser, signIn, watchForErrors, type Api } from './helpers';

// Item 94: what a task waits for is made right in its dependencies, from one line; and a task can
// wait for a decision as a whole.

const pick = 'What has to be done or decided first?';
const detail = (api: Api, id: number) => api.get(`/tasks/${id}`);

test('a new task and a new decision from one line, with the keyboard alone', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Door');
	const door = await api.task(project, 'Fit the door');
	// A title of its own: the search goes over all projects.
	const measure = `Measure ${project.key}`;
	const paint = `Paint ${project.key}`;
	const other = await api.task(project, measure);
	await page.goto(`/p/${project.key}/board?task=${door.ref}`);

	// The first dependency: the line is there at once. Enter right after typing, before the search has answered.
	await addSection(page, 'Dependency');
	const field = page.getByRole('combobox', { name: pick });
	await expect(field).toBeFocused();
	await page.keyboard.type(paint);
	await page.keyboard.press('Enter');
	await expect(panel(page).getByRole('link', { name: paint }).first()).toBeVisible();
	await expect(field).toBeHidden();
	const add = panel(page).getByRole('button', { name: 'Has to wait for a task or a decision' });
	await expect(add).toBeFocused();

	// What is there already is found first and not made again.
	await page.keyboard.press('Enter');
	await expect(field).toBeFocused();
	await page.keyboard.type(measure.toLowerCase());
	await expect(page.getByRole('option', { name: other.ref })).toHaveAttribute('aria-selected', 'true');
	await expect(page.getByRole('option', { name: `New task “${measure.toLowerCase()}”` })).toBeVisible();
	await page.keyboard.press('Enter');
	await expect.poll(async () => (await detail(api, door.id)).blocked_by.map((x: { id: number }) => x.id)).toContain(other.id);

	// A question becomes a decision, and its options follow in the same place.
	await expect(field).toBeHidden();
	await expect(add).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(field).toBeFocused();
	await page.keyboard.type(`Which ${project.key}?`);
	await expect(page.getByRole('option', { name: `New decision “Which ${project.key}?”` })).toHaveAttribute('aria-selected', 'true');
	await page.keyboard.press('Enter');
	const options = panel(page).getByRole('textbox', { name: `Add an option to “Which ${project.key}?”` });
	await expect(options).toBeFocused();
	await page.keyboard.type('White');
	await page.keyboard.press('Enter');
	await expect(options).toHaveValue('');
	await page.keyboard.type('Green');
	await page.keyboard.press('Enter');
	await expect(options).toHaveValue('');
	await page.keyboard.press('Escape');
	await expect(panel(page)).toBeVisible();
	await expect(panel(page).getByRole('button', { name: `Add an option to “Which ${project.key}?”` })).toBeFocused();
	await expect(panel(page).locator('[data-waits-decision]')).toHaveText(`Waiting for a decision: Which ${project.key}?`);

	const task = await detail(api, door.id);
	expect(task.blocked_by.map((x: { title: string }) => x.title).sort()).toEqual([measure, paint]);
	expect(task.depends_on_decisions.map((d: { question: string; options: { title: string }[] }) => [d.question, d.options.map((o) => o.title)])).toEqual([
		[`Which ${project.key}?`, ['White', 'Green']]
	]);

	// The other direction makes a task, too.
	await panel(page).getByRole('button', { name: 'Holds up another task' }).click();
	await expect(page.getByRole('combobox', { name: 'What is waiting for this?' })).toBeFocused();
	await page.keyboard.type(`Hang ${project.key}?`);
	await page.keyboard.press('Enter');
	await expect.poll(async () => (await detail(api, door.id)).blocks.map((x: { title: string }) => x.title)).toEqual([`Hang ${project.key}?`]);
	expect(errors).toEqual([]);
});

test('waits whatever is chosen, freed live, and narrowed to one option', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const other = await secondUser(browser, baseURL!);
	const project = await api.project('Walls', [await api.userId('jonas@example.org')]);
	const tiles = await api.task(project, 'Lay the tiles');
	const paint = await api.task(project, 'Paint the walls');
	const d = await api.post(`/tasks/${tiles.id}/decisions`, { question: 'Which tiles?', options: [{ title: 'Grey' }, { title: 'Blue' }] });

	// An open decision of another task is offered.
	await page.goto(`/p/${project.key}/board?task=${paint.ref}`);
	await addSection(page, 'Dependency');
	await page.getByRole('combobox', { name: pick }).fill('which tiles');
	// Those of this project stand first.
	await page.getByRole('option', { name: 'Which tiles? Lay the tiles' }).first().click();
	const row = panel(page).locator(`[data-waits-for="${d.id}"]`);
	await expect(row).toContainText('not decided yet');
	const note = panel(page).locator('[data-waits-decision]');
	await expect(note).toBeVisible();

	// The graph leads from the decision itself to the task, and both follow what somebody else decides.
	await other.page.goto(`/p/${project.key}/graph`);
	const branches = (state: string) => other.page.locator(`g[data-branch="${state}"]`);
	await expect(branches('open')).toHaveCount(3);
	await expect(other.page.locator(`[data-decision="${d.id}"]`)).toHaveAccessibleName(/Wait for it whatever is chosen: Paint the walls/);
	await other.page.locator(`[data-option="${d.options[1].id}"]`).click();
	const ask = other.page.getByRole('dialog').or(other.page.getByRole('alertdialog'));
	await expect(ask).toContainText('1 task no longer waits.');
	await ask.getByRole('button', { name: 'Decide', exact: true }).click();
	await expect(branches('chosen')).toHaveCount(2);
	await expect(note).toHaveCount(0);
	await expect(row).toContainText('decided: Blue');
	await other.api.post(`/decisions/${d.id}/reopen`);
	await expect(note).toBeVisible();

	// Only for one option after all: the task is not needed when another one is chosen.
	await row.getByRole('button', { name: 'Is only needed for a certain option of “Which tiles?”' }).click();
	await page.getByRole('menuitem', { name: 'Only if “Grey”' }).click();
	await expect(row).toHaveCount(0);
	await expect(panel(page).locator('[data-only-if]')).toContainText('Grey');
	await other.api.post(`/decisions/${d.id}/decide`, { option_id: d.options[1].id });
	await expect(panel(page).locator('[data-not-needed-note]')).toBeVisible();
	expect(errors).toEqual([]);
	await other.context.close();
});

test('on the phone: the first decision from the line, with taps', async ({ browser, baseURL }) => {
	const { page, api, context } = await phone(browser, baseURL!);
	const project = await api.project('Shed');
	const shed = await api.task(project, 'Paint the shed');
	await page.goto(`/m/${project.key}/board?task=${shed.ref}`);
	await addSection(page, 'Dependency');
	await page.getByRole('combobox', { name: pick }).fill('Red or green?');
	await page.getByRole('option', { name: 'New decision “Red or green?”' }).tap();
	const line = panel(page).getByRole('textbox', { name: 'Add an option to “Red or green?”' });
	await expect(line).toBeInViewport();
	await line.fill('Red');
	await line.press('Enter');
	await expect.poll(async () => (await detail(api, shed.id)).depends_on_decisions[0].options.length).toBe(1);

	// What comes next is to decide, and the task waits.
	await page.goto(`/m/${project.key}/todo?who=all`);
	await expect(page.locator('[data-todo-decision]')).toContainText('Red or green?');
	await context.close();
});
