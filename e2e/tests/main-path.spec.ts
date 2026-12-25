import { expect, test } from '@playwright/test';
import { addSection, column, panel, uniqueKey, watchForErrors } from './helpers';

// The main path, all of it through the interface: sign in, create a project, tasks and subtasks,
// drag on the board, add a dependency and see the order of "Up next" change.
test('sign in, create a project, tasks, subtasks, drag, dependency, todo order', async ({ page }) => {
	const errors = watchForErrors(page);
	const key = uniqueKey();

	await test.step('sign in through the dev login', async () => {
		await page.goto('/');
		await expect(page).toHaveURL(/\/login/);
		await page.getByLabel('Name').fill('Olga Meier');
		await page.getByLabel('E-mail').fill('olga@example.org');
		await page.getByRole('button', { name: 'Sign in as this person' }).click();
		await expect(page.getByRole('heading', { level: 1, name: /Olga/ })).toBeVisible();
	});

	await test.step('create a project', async () => {
		await page.getByRole('main').getByRole('button', { name: 'New project' }).click();
		const dialog = page.getByRole('dialog', { name: 'New project' });
		await dialog.getByLabel('Name').fill(`Kitchen ${key}`);
		await dialog.getByLabel('Short key').fill(key);
		await dialog.getByRole('button', { name: 'Create project' }).click();
		await expect(page).toHaveURL(new RegExp(`/p/${key}/board`));
		// The columns come in the language of the person who creates the project (D-25).
		for (const name of ['Idea', 'To be refined', 'Ready', 'In Progress', 'Done']) {
			await expect(column(page, name)).toBeVisible();
		}
	});

	await test.step('add tasks on the board', async () => {
		const ready = column(page, 'Ready');
		await ready.getByRole('button', { name: /Add a task/ }).click();
		const input = ready.getByRole('textbox');
		for (const title of ['Paint the walls', 'Lay the floor']) {
			await input.fill(title);
			await input.press('Enter');
			await expect(ready.getByRole('link', { name: new RegExp(`${key}-\\d+, ${title}`) })).toBeVisible();
		}
		await input.press('Escape');
	});

	await test.step('add subtasks in the task panel', async () => {
		await column(page, 'Ready').getByRole('link', { name: new RegExp(`${key}-1, Paint the walls`) }).click();
		await expect(page).toHaveURL(new RegExp(`task=${key}-1`));
		await addSection(page, 'Subtasks');
		const add = panel(page).getByRole('textbox', { name: 'Add a subtask' });
		for (const title of ['Buy paint', 'Mask the windows']) {
			await add.fill(title);
			await add.press('Enter');
			await expect(panel(page).getByRole('link', { name: new RegExp(title) })).toBeVisible();
		}
		await panel(page).getByRole('checkbox', { name: 'Buy paint: Mark as done' }).click();
		await expect(panel(page).getByRole('progressbar', { name: '1 of 2 done' })).toBeVisible();
		await panel(page).getByRole('button', { name: 'Close' }).click();
		await expect(panel(page)).toBeHidden();
		// The subtasks stand on the board in place of their task, each in the column of its status.
		// Only the first one started where the task was, the second one in the first column.
		const mask = (status: string) => column(page, status).getByRole('link', { name: /Mask the windows, Subtask of .*Paint the walls/ });
		await expect(mask('Idea')).toBeVisible();
		await expect(column(page, 'Done').getByRole('link', { name: /Buy paint, Subtask of .*Paint the walls/ })).toBeVisible();
		await expect(page.getByRole('link', { name: new RegExp(`^${key}-1,`) })).toHaveCount(0);
		await mask('Idea').focus();
		for (const k of ['Space', 'ArrowRight', 'ArrowRight', 'Space']) await page.keyboard.press(k);
		await expect(mask('Ready')).toBeVisible();
	});

	await test.step('drag a card into another column', async () => {
		const card = column(page, 'Ready').getByRole('link', { name: new RegExp(`${key}-2, Lay the floor`) });
		const target = column(page, 'In Progress');
		const from = (await card.boundingBox())!;
		const to = (await target.boundingBox())!;
		await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
		await page.mouse.down();
		await page.mouse.move(from.x + from.width / 2 + 20, from.y + from.height / 2 + 10, { steps: 4 });
		await page.mouse.move(to.x + to.width / 2, to.y + 140, { steps: 12 });
		await page.mouse.up();
		await expect(target.getByRole('link', { name: /Lay the floor/ })).toBeVisible();
		await expect(column(page, 'Ready').getByRole('link', { name: /Lay the floor/ })).toHaveCount(0);
		// It is saved, not only shown: it is still there after a reload.
		await page.reload();
		await expect(column(page, 'In Progress').getByRole('link', { name: /Lay the floor/ })).toBeVisible();
	});

	await test.step('a dependency changes what is up next', async () => {
		await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: 'Up next' }).click();
		const next = page.getByRole('list', { name: 'What to do next, most important first' });
		// Started work comes first.
		await expect(next.getByRole('article')).toContainText(['Lay the floor', 'Paint the walls']);

		// "Lay the floor" has to wait for "Paint the walls".
		await next.getByRole('link', { name: 'Lay the floor' }).click();
		await addSection(page, 'Dependency');
		// By its number: the title would also find its subtasks ("Paint the walls: Buy paint").
		await page.getByRole('combobox').last().fill(`${key}-1`);
		// Wait for the answer to this search (one hit): until then the list holds the recent tasks and moves under the pointer.
		await expect(page.getByRole('option')).toHaveCount(1);
		await page.getByRole('option', { name: new RegExp(`${key}-1 Paint the walls`) }).click();
		await expect(panel(page).getByRole('link', { name: new RegExp(`${key}-1 Paint the walls`) })).toBeVisible();
		await panel(page).getByRole('button', { name: 'Close' }).click();

		await expect(next.getByRole('article')).toContainText(['Paint the walls']);
		const waiting = page.getByRole('region', { name: /Still waiting/ });
		await expect(waiting.getByRole('heading', { name: 'Lay the floor' })).toBeVisible();
		await expect(waiting.getByRole('link', { name: new RegExp(`${key}-1 Paint the walls`) })).toBeVisible();
	});

	expect(errors).toEqual([]);
});
