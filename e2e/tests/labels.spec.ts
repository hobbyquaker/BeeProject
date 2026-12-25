import { expect, test } from '@playwright/test';
import { column, panel, phone, secondUser, signIn, watchForErrors } from './helpers';

// Item 108: a subtask has the labels of its task besides its own.

test('a subtask inherits the labels of its task: seen live, found by the filter, not to be taken off', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const other = await secondUser(browser, baseURL!);
	const project = await api.project('Bath', [await api.userId('jonas@example.org')]);
	const label = (name: string, color: string) => api.post(`/projects/${project.id}/labels`, { name, color });
	const power = await label('Electrics', '#eab308');
	const loud = await label('Loud', '#ef4444');
	const bath = await api.task(project, 'Renovate the bathroom');
	const lamp = await api.task(project, 'Hang the lamp', { parent_id: bath.id, label_ids: [loud.id] });
	await api.task(project, 'Mow the lawn');

	// Jonas looks at the board while Olga labels the task.
	await other.page.goto(`/p/${project.key}/board`);
	await expect(column(other.page, 'Ready').getByText('Loud', { exact: true })).toBeVisible();
	await expect(column(other.page, 'Ready').getByText('Electrics', { exact: true })).toHaveCount(0);
	await page.goto(`/p/${project.key}/board?task=${bath.ref}`);
	await panel(page).getByRole('button', { name: /^Labels:/ }).click();
	await page.getByRole('option', { name: 'Electrics' }).click();
	await expect(column(other.page, 'Ready').getByText('Electrics', { exact: true })).toBeVisible();

	// The filter finds the subtask by it.
	await other.page.goto(`/p/${project.key}/board?label=${power.id}`);
	await expect(column(other.page, 'Ready').getByText('Hang the lamp')).toBeVisible();
	await expect(column(other.page, 'Ready').getByText('Mow the lawn')).toHaveCount(0);

	// In the subtask it says where it comes from, and stays when it is clicked or chosen with the keyboard.
	await page.goto(`/p/${project.key}/board?task=${lamp.ref}`);
	const inherited = panel(page).locator('[data-inherited-labels]');
	await expect(inherited).toHaveText(/From “Renovate the bathroom”:\s*Electrics/);
	await panel(page).getByRole('button', { name: 'Labels: Loud' }).click();
	const option = page.getByRole('option', { name: /^Electrics/ });
	await expect(option).toHaveAttribute('aria-disabled', 'true');
	await expect(option).toHaveAttribute('aria-selected', 'true');
	await option.click({ force: true }); // Playwright itself waits for what is disabled
	await page.getByRole('combobox', { name: 'Find or create a label' }).fill('electr');
	await page.keyboard.press('Enter');
	await page.getByRole('combobox', { name: 'Find or create a label' }).fill('');
	await page.getByRole('option', { name: 'Loud' }).click();
	await expect(panel(page).getByRole('button', { name: 'Labels: not set' })).toBeAttached();
	await expect(inherited).toContainText('Electrics');
	const now = await api.get(`/tasks/${lamp.id}`);
	expect([now.label_ids, now.inherited_label_ids]).toEqual([[], [power.id]]);

	// Taken off the task it is gone here, too.
	await api.patch(`/tasks/${bath.id}`, { label_ids: [] });
	await expect(inherited).toHaveCount(0);
	expect(errors).toEqual([]);
	await other.context.close();
});

test('on the phone', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const project = await api.project('Bath');
	const power = await api.post(`/projects/${project.id}/labels`, { name: 'Electrics', color: '#eab308' });
	const bath = await api.task(project, 'Renovate the bathroom', { label_ids: [power.id] });
	const lamp = await api.task(project, 'Hang the lamp', { parent_id: bath.id });
	await page.goto(`/p/${project.key}/board?task=${lamp.ref}`);
	await expect(page.locator('[data-inherited-labels]')).toHaveText(/From “Renovate the bathroom”:\s*Electrics/);
	await context.close();
});
