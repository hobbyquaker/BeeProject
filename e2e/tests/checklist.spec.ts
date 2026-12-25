import { expect, test } from '@playwright/test';
import { column, panel, phone, secondUser, signIn, watchForErrors } from './helpers';

// The tick boxes in a task's description, as progress on its card.

const list = (count: number, done: number) =>
	Array.from({ length: count }, (_, i) => `- [${i < done ? 'x' : ' '}] thing ${i + 1}`).join('\n');

test('a card shows the progress of the checklists, live', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const other = await secondUser(browser, baseURL!);
	const project = await api.project('Camping', [await api.userId('jonas@example.org')]);
	const task = await api.task(project, 'Pack the car', { description: `To pack:\n\n${list(19, 3)}\n\n> - [ ] quoted` });
	const parent = await api.task(project, 'Plan the tour');
	const sub = await api.task(project, 'Book the ferry', { parent_id: parent.id, description: list(2, 1) });
	await api.task(project, 'Buy a map');

	await other.page.goto(`/p/${project.key}/board`);
	const card = (title: string) => column(other.page, 'Ready').getByRole('article').filter({ hasText: title });
	await expect(card('Pack the car')).toContainText('3/19 done');
	await expect(card('Pack the car').getByRole('link').first()).toHaveAccessibleName(/3 of 19 checklist items done/);
	await expect(card('Book the ferry')).toContainText('1/2 done');
	await expect(card('Buy a map')).not.toContainText('done');

	// Ticking a box in the description: the other session sees it.
	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	await panel(page).getByRole('checkbox', { name: 'thing 4', exact: true }).click();
	await expect(card('Pack the car')).toContainText('4/19 done');
	await api.patch(`/tasks/${task.id}`, { description: list(19, 19) });
	await expect(card('Pack the car')).toContainText('19/19 done');
	await api.patch(`/tasks/${task.id}`, { description: 'Packed.' });
	await expect(card('Pack the car')).not.toContainText('done');

	// The subtask in the list on its task's card.
	await other.page.getByRole('radiogroup', { name: 'Subtasks' }).getByRole('radio').nth(1).click();
	await expect(card('Plan the tour').getByRole('listitem')).toContainText('1/2 done');
	await expect(card('Plan the tour').getByRole('link', { name: new RegExp(sub.ref) })).toHaveAccessibleName(/1 of 2 checklist items done/);

	await other.page.goto(`/p/${project.key}/todo`);
	await expect(other.page.getByRole('article').filter({ hasText: 'Book the ferry' })).toContainText('1/2 done');
	await other.context.close();
	expect(errors).toEqual([]);
});

test('the phone shows it too', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const project = await api.project('Camping');
	await api.task(project, 'Pack the car', { description: list(19, 3) });
	await page.goto(`/m/${project.key}/todo`);
	await expect(page.getByRole('article').filter({ hasText: 'Pack the car' })).toContainText('3/19 done');
	await page.goto(`/m/${project.key}/board`);
	await expect(page.getByRole('listitem').filter({ hasText: 'Pack the car' })).toContainText('3/19 done');
	await context.close();
});
