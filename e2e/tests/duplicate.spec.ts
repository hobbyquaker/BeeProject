import { expect, test } from '@playwright/test';
import { column, newUser, phone, signIn, watchForErrors } from './helpers';

test('last year’s archived project becomes this year’s, with its dates moved', async ({ browser, baseURL }) => {
	const { page, api, context } = await newUser(browser, baseURL!, 'Dora');
	const errors = watchForErrors(page);
	const old = await api.project('Birthday');
	await api.patch(`/projects/${old.id}`, { name: 'Birthday 2025', target_date: '2025-06-14' });
	const guests = await api.task(old, 'Invite the guests', { due_date: '2025-05-15' });
	const cake = await api.task(old, 'Bake the cake', { description: '- [x] flour' });
	await api.post(`/tasks/${cake.id}/dependencies`, { blocked_by_id: guests.id });
	await api.post(`/tasks/${cake.id}/shopping-items`, { name: 'Candles' });
	for (const t of [guests, cake]) await api.patch(`/tasks/${t.id}`, { status_id: old.status['Done'] });
	await api.patch(`/projects/${old.id}`, { archived: true });
	await api.project('Something else');

	await page.goto('/');
	await page.getByRole('button', { name: 'Show archived (1)' }).click();
	// By keyboard, from the card's menu to the end.
	await page.getByRole('button', { name: 'Actions for Birthday 2025' }).focus();
	await page.keyboard.press('Enter');
	await expect(page.getByRole('menuitem', { name: 'Duplicate project' })).toBeFocused();
	await page.keyboard.press('Enter');
	const dialog = page.getByRole('dialog', { name: 'Duplicate “Birthday 2025”' });
	await expect(dialog.getByLabel('Name')).toBeFocused();
	await expect(dialog.getByLabel('Name')).toHaveValue(/^Birthday 20\d\d$/);
	await page.keyboard.type('Birthday 2031');
	const key = `${old.key.slice(0, 4)}31`;
	await expect(dialog.getByLabel('Short key')).toHaveValue(key);
	for (const box of await dialog.getByRole('checkbox', { name: /^(Tasks|Decisions|Shopping)/ }).all()) await expect(box).toBeChecked();
	await dialog.getByRole('checkbox', { name: /^Shopping lists/ }).focus();
	await page.keyboard.press('Space');
	await dialog.getByRole('checkbox', { name: /^Move the dates/ }).focus();
	await page.keyboard.press('Space');
	await expect(dialog.getByRole('combobox', { name: 'New target date' })).toBeInViewport({ ratio: 1 });
	await dialog.getByRole('combobox', { name: 'New target date' }).fill('2031-06-16');
	await page.keyboard.press('Enter');

	await expect(page).toHaveURL(new RegExp(`/p/${key}/board$`));
	const cards = column(page, 'Idea').getByRole('article');
	await expect(cards).toHaveCount(2);
	await expect(cards.first()).toContainText('Invite the guests');

	const copy = (await api.get('/projects')).find((p: { key: string }) => p.key === key);
	expect(copy.target_date).toBe('2031-06-16');
	const first = await api.get(`/tasks/by-ref/${key}-1`);
	const second = await api.get(`/tasks/by-ref/${key}-2`);
	expect(first.due_date).toBe('2031-05-17');
	expect(second.description).toBe('- [ ] flour');
	expect(second.blocked_by.map((t: { ref: string }) => t.ref)).toEqual([`${key}-1`]);
	expect(await api.get(`/tasks/${second.id}/shopping-items`)).toEqual([]);
	expect(errors).toEqual([]);
	await context.close();
});

test('from the settings on the phone; a key somebody else uses is refused in place', async ({ browser, baseURL, context }) => {
	const jonas = await newUser(browser, baseURL!, 'Emil');
	const theirs = await jonas.api.project('Not to be seen');
	await jonas.context.close();
	const api = await signIn(context, baseURL!);
	const project = await api.project('Camping');
	await api.task(project, 'Pack the tent');
	const { page, context: device } = await phone(browser, baseURL!);

	await page.goto(`/m/${project.key}/settings`);
	await page.getByRole('button', { name: 'Duplicate project' }).tap();
	const dialog = page.getByRole('dialog');
	await expect(dialog.getByRole('checkbox', { name: /^Move the dates/ })).toHaveCount(0);
	const key = dialog.getByLabel('Short key');
	await key.fill(theirs.key);
	await dialog.getByRole('button', { name: 'Duplicate' }).tap();
	await expect(dialog.getByRole('alert')).toContainText('already in use');
	await key.fill('');
	await key.blur();
	await expect(key).toHaveValue(/^\w+2$/);
	const free = await key.inputValue();
	await dialog.getByRole('button', { name: 'Duplicate' }).tap();
	await expect(dialog).toHaveCount(0);
	await expect(page).toHaveURL(new RegExp(`/m/${free}/`));
	expect((await api.get(`/tasks/by-ref/${free}-1`)).title).toBe('Pack the tent');
	await device.close();
});
