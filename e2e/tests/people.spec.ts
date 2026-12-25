import { expect, test, type Locator } from '@playwright/test';
import { column, newUser, panel, secondUser, signIn, watchForErrors } from './helpers';

type Json = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any

const bell = (page: import('@playwright/test').Page) => page.getByRole('banner').getByRole('button', { name: /^Notifications/ });

test('a mention and an assignment arrive as notifications', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const nora = await newUser(browser, baseURL!, 'Nora');
	const noraErrors = watchForErrors(nora.page);
	const project = await api.project('Notify', [nora.id]);
	const task = await api.task(project, 'Choose the sofa');
	const other = await api.task(project, 'Measure the room');

	// Nora has the board open and nothing unread.
	await nora.page.goto(`/p/${project.key}/board`);
	await expect(bell(nora.page)).toBeVisible();
	await expect(bell(nora.page)).not.toHaveAccessibleName(/\d/);

	// Olga mentions her in a comment: typing @ offers the people of the project.
	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	await panel(page).getByRole('button', { name: 'Write a comment…' }).click();
	await panel(page).getByRole('textbox', { name: 'Comment' }).click();
	await page.keyboard.type('What do you think, @Nor');
	await expect(page.getByRole('listbox').getByRole('option')).toHaveCount(1);
	await page.keyboard.press('Enter');
	await panel(page).getByRole('button', { name: 'Send' }).click();
	await expect(panel(page).getByRole('article').first()).toContainText(`@${nora.name}`);
	// … and gives her the other task.
	await api.patch(`/tasks/${other.id}`, { assignee_id: nora.id });

	// Both arrive without a reload, also in the other browser Nora has open.
	const elsewhere = await secondUser(browser, baseURL!, { name: nora.name, email: nora.email });
	const second = elsewhere.page;
	await second.goto('/');
	await expect(bell(second)).toHaveAccessibleName(/2/);
	await expect(bell(nora.page)).toHaveAccessibleName(/2/);
	await bell(nora.page).click();
	const list = nora.page.getByRole('dialog', { name: 'Notifications' });
	await expect(list.getByRole('listitem')).toHaveCount(2);
	await expect(list.locator(`a[href*="task=${other.ref}"]`)).toBeVisible();
	// Opening one leads to the task and marks it as read.
	await list.locator(`a[href*="task=${task.ref}"]`).click();
	await expect(panel(nora.page).getByRole('heading', { name: 'Choose the sofa' })).toBeVisible();
	await expect(panel(nora.page).getByRole('article').first()).toContainText(`@${nora.name}`);
	await expect(bell(nora.page)).toHaveAccessibleName(/1/);
	await expect(bell(second)).toHaveAccessibleName(/1/);
	await panel(nora.page).getByRole('button', { name: 'Close' }).click();
	await bell(nora.page).click();
	await list.getByRole('banner').getByRole('button').click();
	await expect(bell(nora.page)).not.toHaveAccessibleName(/\d/);
	await expect(bell(second)).not.toHaveAccessibleName(/\d/);
	expect(((await nora.api.get('/notifications')) as Json).unread_count ?? 0).toBe(0);

	expect(errors).toEqual([]);
	expect(noraErrors).toEqual([]);
	await elsewhere.context.close();
	await nora.context.close();
});

test('a profile picture is chosen, cropped and shown', async ({ browser, baseURL }) => {
	const kim = await newUser(browser, baseURL!, 'Kim');
	const { page } = kim;
	const errors = watchForErrors(page);
	await page.goto('/');
	const account = page.getByRole('banner').getByRole('button', { name: 'Account' });
	// No picture yet: initials.
	await expect(account.locator('img[src]')).toHaveCount(0);

	// A picture of 600 × 400, drawn here.
	const data = await page.evaluate(() => {
		const canvas = document.createElement('canvas');
		canvas.width = 600;
		canvas.height = 400;
		const c = canvas.getContext('2d')!;
		c.fillStyle = '#e9a800';
		c.fillRect(0, 0, 600, 400);
		c.fillStyle = '#2b2b2b';
		c.fillRect(150, 100, 300, 200);
		return canvas.toDataURL('image/png').split(',')[1];
	});
	await account.click();
	await page.getByRole('menuitem', { name: 'Profile picture' }).click();
	const dialog = page.getByRole('dialog', { name: 'Profile picture' });
	await dialog.getByTestId('avatar-file').setInputFiles({ name: 'me.png', mimeType: 'image/png', buffer: Buffer.from(data, 'base64') });

	// The crop: larger with the button, moved by dragging and with the keyboard.
	const stage = dialog.getByTestId('crop-stage');
	await expect(stage).toBeVisible();
	const size = dialog.getByRole('slider');
	const before = Number(await size.inputValue().catch(() => size.getAttribute('aria-valuenow')));
	await dialog.getByRole('button', { name: 'Larger' }).click();
	await expect.poll(async () => Number(await size.inputValue().catch(() => size.getAttribute('aria-valuenow')))).toBeGreaterThan(before);
	const box = (await stage.boundingBox())!;
	await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
	await page.mouse.down();
	await page.mouse.move(box.x + box.width / 2 - 30, box.y + box.height / 2, { steps: 5 });
	await page.mouse.up();
	await stage.focus();
	await page.keyboard.press('ArrowRight');
	await dialog.getByRole('contentinfo').getByRole('button').last().click();

	// Saved: the server has a square picture, and the top bar shows it.
	await expect.poll(async () => (await kim.api.get('/me')).avatar_url).toMatch(/^\/api\/v1\/avatars\//);
	const img = account.getByRole('img');
	await expect.poll(() => img.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBeGreaterThan(0);
	expect(await img.evaluate((el: HTMLImageElement) => el.naturalWidth === el.naturalHeight)).toBe(true);
	expect(errors).toEqual([]);
	await kim.context.close();
});

test('project settings: columns, labels, people; a viewer can look but not touch', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const vera = await newUser(browser, baseURL!, 'Vera');
	const veraErrors = watchForErrors(vera.page);
	const project = await api.project('Settings');
	const task = await api.task(project, 'Paint the fence');
	await api.task(project, 'Buy the paint', { parent_id: task.id });
	const detail = () => api.get(`/projects/${project.id}`);
	const main = page.getByRole('main');
	const sections = main.getByRole('navigation', { name: 'Sections' }).getByRole('link');

	await test.step('columns: rename one, add one', async () => {
		await page.goto(`/p/${project.key}/settings`);
		await sections.nth(1).click();
		await expect(page).toHaveURL(/#columns$/);
		const rows = main.locator('[data-section]').getByRole('list').first().getByRole('listitem');
		await expect(rows).toHaveCount(5);
		const name = rows.first().getByRole('textbox');
		await name.fill('Someday');
		await name.press('Enter');
		await expect.poll(async () => (await detail()).statuses[0].name).toBe('Someday');
		await main.getByRole('textbox', { name: 'New column' }).fill('Waiting for delivery');
		await main.getByRole('textbox', { name: 'New column' }).press('Enter');
		await expect(rows).toHaveCount(6);
		await expect.poll(async () => (await detail()).statuses.map((s: Json) => s.name)).toContain('Waiting for delivery');
	});

	await test.step('labels: add one', async () => {
		await sections.nth(2).click();
		await main.getByRole('textbox', { name: 'New label' }).fill('Garden');
		await main.getByRole('textbox', { name: 'New label' }).press('Enter');
		await expect.poll(async () => (await detail()).labels.map((l: Json) => l.name)).toEqual(['Garden']);
		await expect(main.locator('[data-section]')).toContainText('Garden');
	});

	await test.step('people: add somebody as a viewer', async () => {
		await sections.nth(3).click();
		// In the open menu only: the one just chosen from is still there while it fades.
		const option = (by: { name: string | RegExp }) => page.locator('[role="listbox"][data-state="open"]').getByRole('option', by);
		const add = main.getByRole('region').nth(1);
		await add.getByRole('combobox').first().click();
		await option({ name: new RegExp(vera.name) }).click();
		await add.getByRole('combobox').nth(1).click();
		await option({ name: 'Viewer' }).click();
		await add.getByRole('button').last().click();
		const role = async () => ((await detail()).members as Json[]).find((m) => m.user.id === vera.id)?.role;
		await expect.poll(role).toBe('viewer');
		const people = main.getByRole('region').first().getByRole('listitem');
		await expect(people).toHaveCount(2);
		// The role is changed in the list: member, and back.
		const select = people.filter({ hasText: vera.name }).getByRole('combobox');
		await select.click();
		await option({ name: 'Member' }).click();
		await expect.poll(role).toBe('member');
		await select.click();
		await option({ name: 'Viewer' }).click();
		await expect.poll(role).toBe('viewer');
	});

	await test.step('the board has the new and the renamed column', async () => {
		await page.goto(`/p/${project.key}/board`);
		await expect(column(page, 'Someday')).toBeVisible();
		await expect(column(page, 'Waiting for delivery')).toBeVisible();
	});

	await test.step('the viewer sees everything and no control that changes something', async () => {
		const v = vera.page;
		await v.goto(`/p/${project.key}/board`);
		const board = v.getByRole('main');
		await v.getByRole('radio', { name: 'On the card' }).click();
		const card = column(v, 'Ready').getByRole('article');
		await expect(card).toHaveCount(1);
		// No "add a task", no move menu, no checkbox on the subtasks, no status button.
		for (const name of ['Someday', 'Ready', 'Done']) await expect(column(v, name).getByRole('button')).toHaveCount(0);
		await expect(board.getByRole('article').getByRole('button')).toHaveCount(0);
		await expect(card.getByRole('checkbox')).toHaveCount(0);
		await expect(card.getByRole('listitem')).toHaveCount(1);
		// Dragging does nothing.
		const from = (await card.boundingBox())!;
		const to = (await column(v, 'In Progress').boundingBox())!;
		await v.mouse.move(from.x + from.width / 2, from.y + 20);
		await v.mouse.down();
		await v.mouse.move(to.x + to.width / 2, to.y + 140, { steps: 10 });
		await v.mouse.up();
		await expect(column(v, 'Ready').getByRole('article')).toHaveCount(1);
		expect((await api.get(`/tasks/${task.id}`)).status_id).toBe(project.status['Ready']);

		// The task panel: read only, no comment box, nothing to add.
		await v.goto(`/p/${project.key}/board?task=${task.ref}`);
		const p = panel(v);
		await expect(p.getByRole('heading', { name: 'Paint the fence' })).toBeVisible();
		await expect(p.getByRole('textbox')).toHaveCount(0);
		await expect(p.getByRole('checkbox', { disabled: false })).toHaveCount(0);
		await expect(p.getByRole('group', { name: 'Add to this task' })).toHaveCount(0);
		await expect(p.getByRole('definition').getByRole('button')).toHaveCount(0);

		// "Up next" without buttons to start or finish.
		await v.goto(`/p/${project.key}/todo`);
		const next = v.getByRole('main').getByRole('list').first();
		await expect(next.getByRole('article')).toHaveCount(1);
		await expect(next.getByRole('button')).toHaveCount(0);

		// The settings: to look at only; leaving is the one thing a viewer may do.
		await v.goto(`/p/${project.key}/settings`);
		const settings = v.getByRole('main');
		await expect(settings.getByRole('textbox', { disabled: false })).toHaveCount(0);
		await settings.getByRole('navigation', { name: 'Sections' }).getByRole('link').nth(1).click();
		await expect(settings.locator('[data-section]').getByRole('listitem')).toHaveCount(6);
		await expect(settings.locator('[data-section]').getByRole('textbox', { disabled: false })).toHaveCount(0);
		await expect(settings.locator('[data-section]').getByRole('button', { disabled: false })).toHaveCount(0);
		await settings.getByRole('navigation', { name: 'Sections' }).getByRole('link').nth(3).click();
		await expect(settings.locator('[data-section]').getByRole('combobox', { disabled: false })).toHaveCount(0);
		await expect(settings.locator('[data-section]').getByRole('button', { disabled: false })).toHaveCount(1);
		// And the server says the same.
		const res = await vera.context.request.patch(`/api/v1/tasks/${task.id}`, { data: { title: 'Mine now' }, headers: { Origin: baseURL! } });
		expect(res.status()).toBe(403);
	});

	expect(errors).toEqual([]);
	expect(veraErrors).toEqual([]);
	await vera.context.close();
});

// B-11: for the tenth of a second a menu takes to fade it used to swallow the next click.
test('a menu that is only fading does not stand in the way of the next click', async ({ page, context, browser, baseURL }) => {
	const api = await signIn(context, baseURL!);
	const [upper, lower] = [await newUser(browser, baseURL!, 'Anna'), await newUser(browser, baseURL!, 'Bert')];
	const project = await api.project('Quick', [upper.id, lower.id]);
	await page.goto(`/p/${project.key}/settings?section=members`);
	const people = page.getByRole('main').getByRole('region').first().getByRole('listitem');
	const role = (name: string) => people.filter({ hasText: name }).getByRole('combobox');
	const open = page.locator('[role="listbox"][data-state="open"]');
	const middle = async (l: Locator) => {
		const box = (await l.boundingBox())!;
		return [box.x + box.width / 2, box.y + box.height / 2] as const;
	};
	const next = await middle(role(lower.name));
	await role(upper.name).click();
	const choice = open.getByRole('option', { name: 'Viewer' });
	await choice.click({ trial: true }); // it has finished appearing
	const chosen = await middle(choice);
	// The mouse itself: click() would wait until nothing is in the way.
	await page.mouse.click(...chosen);
	await page.mouse.click(...next);
	await expect(role(lower.name)).toHaveAttribute('aria-expanded', 'true');
	await expect(open).toHaveCount(1);
	await expect(role(upper.name)).toContainText('Viewer');
	await expect(role(lower.name)).toContainText('Member');
	await upper.context.close();
	await lower.context.close();
});
