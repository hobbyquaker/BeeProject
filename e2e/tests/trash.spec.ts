import { expect, test } from '@playwright/test';
import { column, newUser, panel, phone, signIn, watchForErrors } from './helpers';

test('a deleted task comes back with undo, and later from the trash', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const nora = await newUser(browser, baseURL!, 'Nora');
	const project = await api.project('Trash', [nora.id]);
	const task = await api.task(project, 'Paint the fence');
	await api.task(project, 'Buy paint', { parent_id: task.id });
	await api.post(`/tasks/${task.id}/comments`, { body: 'The green one' });
	await api.task(project, 'Mow the lawn');
	const card = (p: typeof page, title: string) => column(p, 'Ready').getByRole('link', { name: new RegExp(title) });

	// Nora looks at the trash while Olga deletes: no question first, and it is there at once.
	await nora.page.goto(`/p/${project.key}/settings#trash`);
	await expect(nora.page.getByText('The trash is empty')).toBeVisible();
	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	const remove = async () => {
		await panel(page).getByRole('button', { name: 'More' }).first().click();
		await page.getByRole('menuitem', { name: 'Delete task' }).click();
		await expect(page.getByText(`${task.ref} deleted`)).toBeVisible();
	};
	await remove();
	await expect(panel(page)).toHaveCount(0);
	await expect(card(page, 'Buy paint')).toHaveCount(0);
	const rows = nora.page.getByTestId('trash').getByRole('listitem');
	await expect(rows).toHaveCount(1);
	await expect(rows).toContainText('Paint the fence');
	await expect(rows).toContainText('with a subtask');
	await expect(rows).toContainText('30 days left');

	// Undo: back on the board, out of the trash.
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect(card(page, 'Buy paint')).toBeVisible();
	await expect(nora.page.getByText('The trash is empty')).toBeVisible();

	// Nora, who is no owner, brings it back from the trash; Olga sees it live.
	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	await remove();
	await expect(rows).toHaveCount(1);
	await expect(rows.getByRole('button', { name: /for good/ })).toHaveCount(0);
	await rows.getByRole('button', { name: 'Restore “Paint the fence”' }).click();
	await expect(nora.page.getByText(`${task.ref} is back`)).toBeVisible();
	await expect(card(page, 'Buy paint')).toBeVisible();
	await nora.page.getByRole('button', { name: 'Show', exact: true }).click();
	await expect(panel(nora.page).getByText('The green one')).toBeVisible();

	// For good, by an owner, after a question.
	await api.delete(`/tasks/${task.id}`);
	await page.goto(`/p/${project.key}/settings#trash`);
	await page.getByRole('button', { name: 'Delete “Paint the fence” for good' }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Delete for good' }).click();
	await expect(page.getByText('The trash is empty')).toBeVisible();

	expect(errors).toEqual([]);
	await nora.context.close();
});

test('on the phone the trash is in the project settings, not for viewers', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const project = await api.project('Shed');
	const room = await api.task(project, 'Guest room');
	const curtains = await api.task(project, 'Hang the curtains', { parent_id: room.id });
	await api.delete(`/tasks/${curtains.id}`);
	await page.goto(`/m/${project.key}/settings#trash`);
	const row = page.getByTestId('trash').getByRole('listitem');
	await expect(row).toContainText('Guest room: Hang the curtains');
	const button = row.getByRole('button', { name: /^Restore/ });
	expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44);
	await button.tap();
	await expect(page.getByText('The trash is empty')).toBeVisible();
	expect((await api.get(`/tasks/${curtains.id}`)).parent_id).toBe(room.id);

	const vera = await newUser(browser, baseURL!, 'Vera');
	await api.put(`/projects/${project.id}/members/${vera.id}`, { role: 'viewer' });
	await vera.page.goto(`/p/${project.key}/settings#trash`);
	await expect(vera.page.getByRole('heading', { name: 'About this project' })).toBeVisible();
	await expect(vera.page.getByRole('link', { name: 'Trash', exact: true })).toHaveCount(0);
	await vera.context.close();
	await context.close();
});
