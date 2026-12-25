import { expect, test } from '@playwright/test';
import { column, newUser, panel, phone, signIn, watchForErrors } from './helpers';

/** "28 Feb 2099": far enough away that the year is always shown. */
const day = (date: string) => new Date(`${date}T12:00:00`).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' });

test('a task that repeats: set once, ticked off, the next one appears live, undo takes it back', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const nora = await newUser(browser, baseURL!, 'Nora');
	const project = await api.project('Household', [nora.id]);
	const task = await api.task(project, 'Change the filter', { due_date: '2099-01-31', description: '- [x] buy one\n- [ ] put it in' });

	await nora.page.goto(`/p/${project.key}/board`);
	const cards = (name: string) => column(nora.page, name).getByRole('link', { name: /Change the filter/ });
	await expect(cards('Ready')).toHaveCount(1);

	// The field, with the keyboard.
	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	const field = panel(page).getByRole('button', { name: /^Repeat: / });
	await expect(field).toHaveAccessibleName('Repeat: never');
	await field.press('Enter');
	await page.getByRole('menuitemradio', { name: 'every month' }).press('Enter');
	await expect(field).toHaveAccessibleName('Repeat: every month');
	await expect(column(nora.page, 'Ready').getByText('Repeats every month')).toBeAttached();

	// Ticked off: the toast says when, the other browser gets the new card.
	const note = page.getByText(`The next one is planned for ${day('2099-02-28')}`);
	await panel(page).getByRole('checkbox', { name: 'Mark as done', exact: true }).click();
	await expect(note).toBeVisible();
	await expect(cards('Done')).toHaveCount(1);
	await expect(cards('Idea')).toHaveCount(1);
	await expect(column(nora.page, 'Idea').getByText('Repeats every month')).toBeAttached();
	await expect(column(nora.page, 'Done').getByText('Repeats every month')).toHaveCount(0);

	await page.getByRole('button', { name: 'Undo' }).click();
	await expect(cards('Idea')).toHaveCount(0);
	await expect(cards('Ready')).toHaveCount(1);
	await expect(field).toHaveAccessibleName('Repeat: every month');

	// Again, and on to the next one, whose list is open again.
	await panel(page).getByRole('checkbox', { name: 'Mark as done', exact: true }).click();
	await panel(page).getByRole('link', { name: /^Next time: / }).click();
	await expect(panel(page).getByRole('button', { name: /^Due: Saturday,? 28 February 2099$/ })).toBeVisible();
	await expect(panel(page).getByRole('checkbox', { name: 'buy one' })).not.toBeChecked();
	await expect(panel(page).getByText(`Planned when Olga Meier finished ${task.ref}`)).toBeVisible();

	// Never: ticking it off is the end of it.
	await field.click();
	await page.getByRole('menuitemradio', { name: 'never' }).click();
	await expect(field).toHaveAccessibleName('Repeat: never');
	await panel(page).getByRole('checkbox', { name: 'Mark as done', exact: true }).click();
	await expect(cards('Done')).toHaveCount(2);
	await expect(cards('Idea')).toHaveCount(0);

	expect(errors).toEqual([]);
	await nora.context.close();
});

test('on the phone, and with the last subtask', async ({ context, browser, baseURL }) => {
	const api = await signIn(context, baseURL!);
	const project = await api.project('Phone');
	await api.task(project, 'Water the plants', { repeat: 'week', due_date: '2099-03-02' });
	const party = await api.task(project, 'Birthday', { repeat: 'year', due_date: '2099-05-04' });
	const cake = await api.task(project, 'Bake the cake', { parent_id: party.id });

	const small = await phone(browser, baseURL!);
	const errors = watchForErrors(small.page);
	await small.page.goto(`/m/${project.key}/todo`);
	const row = small.page.getByRole('article').filter({ hasText: 'Water the plants' });
	await expect(row.getByText('Repeats every week')).toBeAttached();
	await row.getByRole('checkbox').tap();
	await expect(small.page.getByText(`The next one is planned for ${day('2099-03-09')}`)).toBeVisible();
	await small.page.getByRole('button', { name: 'Undo' }).tap();
	await expect(row).toBeVisible();
	const titles = async () => ((await api.get(`/projects/${project.id}/tasks`)) as unknown as { title: string }[]).map((t) => t.title).sort();
	await expect.poll(titles).toEqual(['Birthday', 'Water the plants']);

	await small.page.getByRole('article').filter({ hasText: 'Bake the cake' }).getByRole('checkbox').tap();
	await expect(small.page.getByText(`${party.ref} is done with it; the next one is planned for ${day('2100-05-04')}`)).toBeVisible();
	const done = await api.get(`/tasks/${party.id}`);
	const next = await api.get(`/tasks/${done.repeat_next.id}`);
	expect(next.subtasks.map((s: { title: string; status_category: string }) => `${s.title}: ${s.status_category}`)).toEqual(['Bake the cake: backlog']);
	await small.page.getByRole('button', { name: 'Undo' }).last().tap();
	await expect.poll(async () => (await api.get(`/tasks/${cake.id}`)).status_category).toBe('ready');
	await expect.poll(titles).toEqual(['Birthday', 'Water the plants']);

	expect(errors).toEqual([]);
	await small.context.close();
});
