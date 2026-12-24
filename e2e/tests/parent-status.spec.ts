import { expect, test } from '@playwright/test';
import { column, newUser, panel, phone, signIn, watchForErrors } from './helpers';

test('a task follows its subtasks: seen live, not to be set by hand', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const nora = await newUser(browser, baseURL!, 'Nora');
	const noraErrors = watchForErrors(nora.page);
	const project = await api.project('Follow', [nora.id]);
	const task = await api.task(project, 'Build the shed');
	const floor = await api.task(project, 'Pour the floor', { parent_id: task.id });
	const walls = await api.task(project, 'Raise the walls', { parent_id: task.id });
	const status = async () => (await api.get(`/tasks/${task.id}`)).status_id;

	// Nora sees the task on her board, with the list on its card, while Olga works in the task panel.
	await nora.page.goto(`/p/${project.key}/board`);
	await nora.page.getByRole('radio', { name: 'On the card' }).click();
	const card = (name: string) => column(nora.page, name).getByRole('link', { name: new RegExp(`^${task.ref},`) });
	await expect(card('Ready')).toBeVisible();

	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	await expect(panel(page).getByText('Follows from the subtasks')).toBeVisible();
	await expect(panel(page).getByRole('button', { name: /^Status: / })).toHaveCount(0);
	await expect(panel(page).getByRole('checkbox', { name: 'Mark as done', exact: true })).toHaveCount(0);
	await panel(page).getByRole('checkbox', { name: /^Pour the floor/ }).click();
	await expect(card('In Progress')).toBeVisible();
	await expect(panel(page).getByText('In Progress', { exact: true }).first()).toBeVisible();
	await panel(page).getByRole('checkbox', { name: /^Raise the walls/ }).click();
	await expect(card('Done')).toBeVisible();
	await expect(panel(page).getByText(/The subtasks moved it from In Progress to Done/)).toBeVisible();

	// One more to do: the task is open again.
	const add = panel(page).getByRole('textbox', { name: 'Add a subtask' });
	await add.fill('Hang the door');
	await add.press('Enter');
	await expect(card('In Progress')).toBeVisible();

	// Dragged to another column it goes back, and the board says why.
	await card('In Progress').hover(); // waits until the card has glided to its place
	const from = (await card('In Progress').boundingBox())!;
	const to = (await column(nora.page, 'Ready').boundingBox())!;
	await nora.page.mouse.move(from.x + 60, from.y + 15);
	await nora.page.mouse.down();
	await nora.page.mouse.move(from.x + 90, from.y + 25, { steps: 4 });
	await nora.page.mouse.move(to.x + to.width / 2, to.y + 140, { steps: 12 });
	await expect(nora.page.getByText('The status follows from the subtasks')).toBeVisible();
	await nora.page.mouse.up();
	await expect(nora.page.getByText(/This status follows from the subtasks/)).toBeVisible();
	await expect(card('In Progress')).toBeVisible();
	expect(await status()).toBe(project.status['In Progress']);

	// Without subtasks it is free again, and stays where it was.
	const door = (await api.get(`/tasks/${task.id}`)).subtasks.at(-1);
	for (const id of [door.id, floor.id, walls.id]) await api.delete(`/tasks/${id}`);
	expect(await status()).toBe(project.status['Done']);
	await expect(panel(page).getByRole('button', { name: 'Status: Done' })).toBeVisible();

	expect(errors).toEqual([]);
	expect(noraErrors).toEqual([]);
	await nora.context.close();
});

test('up next offers the subtasks instead of ticking their task off', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Next');
	const task = await api.task(project, 'Plan the garden');
	await api.task(project, 'Measure it', { parent_id: task.id, status_id: project.status['Done'] });
	// The only open one is still an idea, so the task stands for itself.
	await api.task(project, 'Draw a plan', { parent_id: task.id, status_id: project.status['Idea'] });

	await page.goto(`/p/${project.key}/todo`);
	const entry = page.getByRole('article').filter({ hasText: 'Plan the garden' });
	await expect(entry.getByRole('link', { name: 'See the subtasks' })).toBeVisible();
	await expect(entry.getByRole('button', { name: /as done/ })).toHaveCount(0);
	await entry.getByRole('link', { name: 'See the subtasks' }).click();
	await expect(panel(page)).toBeVisible();

	const small = await phone(browser, baseURL!);
	await small.page.goto(`/m/${project.key}/todo`);
	const row = small.page.getByRole('article').filter({ hasText: 'Plan the garden' });
	await expect(row.getByRole('checkbox')).toHaveCount(0);
	await row.getByRole('button', { name: 'Show the subtasks', exact: true }).click();
	await row.getByRole('checkbox', { name: /Draw a plan/ }).click();
	await expect.poll(async () => (await api.get(`/tasks/${task.id}`)).status_id).toBe(project.status['Done']);
	await expect(row).toHaveCount(0);

	expect(errors).toEqual([]);
	await small.context.close();
});
